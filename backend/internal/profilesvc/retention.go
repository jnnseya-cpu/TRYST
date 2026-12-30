package profilesvc

import (
	"context"
	"log"
)

// SweepRetention enforces the retention of two records kept for abuse limits (02 §7):
//
//   - area history: the areas a member held, kept 14 days so hidden areas cover a recent
//     move, then deleted (not only ignored);
//   - the daily list: each member's introductions for the day, kept until the day ends.
//
// Run it hourly.
func (s *Service) SweepRetention(ctx context.Context) {
	s.mu.Lock()
	now := s.now()
	cut := now.Add(-areaMemory)
	for id, p := range s.data {
		if len(p.AreaHistory) == 0 {
			continue
		}
		kept := p.AreaHistory[:0]
		for _, h := range p.AreaHistory {
			if h.Until.After(cut) {
				kept = append(kept, h)
			}
		}
		if len(kept) != len(p.AreaHistory) {
			if len(kept) == 0 {
				kept = nil
			}
			p.AreaHistory = kept
			s.dirty[id] = true
		}
	}
	today := now.UTC().Format("2006-01-02")
	var stale []string
	for viewer, ds := range s.in.slates {
		if ds.Day != today {
			delete(s.in.slates, viewer)
			stale = append(stale, viewer)
		}
	}
	s.mu.Unlock()
	s.flush(ctx)
	for _, viewer := range stale {
		if err := s.st.Delete(ctx, "slate", viewer); err != nil {
			log.Printf("slate sweep: %v", err)
		}
	}
}
