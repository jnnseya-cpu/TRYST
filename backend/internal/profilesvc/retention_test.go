package profilesvc

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Area history is deleted after 14 days and the daily list once its day ends, even for a
// member who never comes back (02 §7).
func TestRetentionSweepDeletesAreaHistoryAndOldLists(t *testing.T) {
	w, _ := introWorld(t, "ana", "ben")
	w.ready("ana", "Islington")
	w.ready("ben", "Camden")
	w.intake("ana", "woman", `"men"`, `"ongoing"`, ``)
	w.intake("ben", "man", `"women"`, `"ongoing"`, ``)
	w.now = w.now.Add(8 * 24 * time.Hour)
	if c, _ := w.do("ben", "PUT", "/v1/profile", `{"area_id":"`+area("Hackney")+`"}`); c != 200 {
		t.Fatal("move")
	}
	w.slate("ana")
	ctx := context.Background()
	if _, err := w.s.st.Get(ctx, "slate", "acc-ana"); err != nil {
		t.Fatalf("today's list not stored: %v", err)
	}

	w.s.SweepRetention(ctx) // same day, inside 14 days: both kept
	if len(w.s.data["acc-ben"].AreaHistory) != 1 {
		t.Fatal("recent area history dropped")
	}
	if _, err := w.s.st.Get(ctx, "slate", "acc-ana"); err != nil {
		t.Fatal("today's list deleted early")
	}

	w.now = w.now.Add(15 * 24 * time.Hour)
	w.s.SweepRetention(ctx)
	if n := len(w.s.data["acc-ben"].AreaHistory); n != 0 {
		t.Fatalf("area history kept past 14 days: %d", n)
	}
	if _, err := w.s.st.Get(ctx, "slate", "acc-ana"); err == nil {
		t.Fatal("an old day's list survived the sweep")
	}
	b, err := w.s.st.Get(ctx, "profile", "acc-ben")
	if err != nil || len(b) == 0 {
		t.Fatalf("profile not saved: %v", err)
	}
	if strings.Contains(string(b), "AreaHistory") {
		t.Fatalf("stored profile still holds area history: %s", b)
	}
}
