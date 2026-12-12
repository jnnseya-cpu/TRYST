package identity

// Housekeeping: everything held in memory for callers who haven't signed in (sign-in
// attempts, sign-up codes, rate-limit counters, recoveries, identity checks) expires when
// it is next touched, is swept regularly, and is capped, so nobody can grow it without
// bound. Rows that can never be used again are deleted from storage too.

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jnnseya-cpu/tryst/backend/internal/problem"
)

// Hard caps (variables so tests can lower them).
var (
	maxPending    = 100_000 // sign-in attempts; sign-up codes; emergency-lock counters
	maxRateKeys   = 200_000 // addresses tracked by the per-address request limit
	maxRecoveries = 100_000 // recoveries held in memory
	maxStartKeys  = 300_000 // recovery-begin counters
	maxAssurance  = 200_000 // identity-check sessions held in memory
)

const (
	// seenSaveEvery throttles saving a session's LastSeen.
	seenSaveEvery = time.Minute
	// SweepEvery is how often Sweep should run; the server also runs it itself after a
	// request when it is due.
	SweepEvery = time.Minute
	// assurancePendingTTL: a check the provider never reported on is dropped after this.
	assurancePendingTTL = 24 * time.Hour
	// assuranceKeep: finished checks are kept this long for the member's status view.
	assuranceKeep = 30 * 24 * time.Hour
)

// rowRef names a stored row to delete at the next flush.
type rowRef struct{ kind, key string }

// Sweep drops expired sign-in attempts, codes, counters, sessions, recoveries and checks,
// in memory and in storage. Call it every SweepEvery (cmd/identity-svc does).
func (s *Server) Sweep(ctx context.Context) {
	s.store.mu.Lock()
	now := s.cfg.Now()
	s.sweepLocked(now)
	s.lastSweep = now
	s.store.mu.Unlock()
	s.flush(ctx)
	s.fireRevoked()
}

// maybeSweep runs Sweep when it is due.
func (s *Server) maybeSweep(ctx context.Context) {
	s.store.mu.Lock()
	due := s.cfg.Now().Sub(s.lastSweep) >= SweepEvery
	s.store.mu.Unlock()
	if due {
		s.Sweep(context.WithoutCancel(ctx))
	}
}

// sweepLocked drops everything expired from memory and queues stored rows for deletion.
// Caller holds the store lock.
func (s *Server) sweepLocked(now time.Time) {
	st := s.store
	for k, la := range st.logins {
		if now.After(la.ExpiresAt) {
			delete(st.logins, k)
		}
	}
	for k, e := range st.otps {
		if now.After(e.ExpiresAt) {
			delete(st.otps, k)
		}
	}
	for k, list := range st.startCounts {
		if kept := recent(list, now, time.Hour); len(kept) == 0 {
			delete(st.startCounts, k)
		} else {
			st.startCounts[k] = kept
		}
	}
	for k, e := range st.enrols {
		if now.After(e.ExpiresAt) {
			delete(st.enrols, k)
		}
	}
	for k, e := range st.approvals {
		if now.After(e.ExpiresAt) {
			delete(st.approvals, k)
		}
	}
	for th, se := range st.sessions {
		if now.After(se.ExpiresAt) || (se.IdleFor > 0 && now.Sub(se.LastSeen) > se.IdleFor) {
			delete(st.sessions, th)
			st.sessDirty[th] = nil
		}
	}
	for th := range st.regPending {
		if _, ok := st.sessions[th]; !ok {
			delete(st.regPending, th)
		}
	}
	for k, list := range s.rl {
		if kept := recent(list, now, time.Minute); len(kept) == 0 {
			delete(s.rl, k)
		} else {
			s.rl[k] = kept
		}
	}
	for _, m := range []map[string][]time.Time{s.rec.starts, s.rec.lockTries} {
		for k, list := range m {
			if kept := recent(list, now, 24*time.Hour); len(kept) == 0 {
				delete(m, k)
			} else {
				m[k] = kept
			}
		}
	}
	for h, rc := range s.rec.byHash {
		switch {
		case rc.ended() && now.Sub(rc.Ended) > recoveryEndedKeep:
			delete(s.rec.byHash, h) // its row went when it ended
			s.drops = append(s.drops, rowRef{"recovery", h})
		case !rc.ended() && rc.state(now) == "expired":
			delete(s.rec.byHash, h)
			s.drops = append(s.drops, rowRef{"recovery", h})
		}
	}
	for sid, a := range s.as.sessions {
		if (a.State == "pending" && now.Sub(a.Created) > assurancePendingTTL) ||
			(a.State != "pending" && now.Sub(a.Finished) > assuranceKeep) {
			delete(s.as.sessions, sid)
			s.drops = append(s.drops, rowRef{"assurance", sid})
		}
	}
}

// roomForLogin reports whether another sign-in attempt may be held. Caller holds the lock.
func (s *Server) roomForLogin() bool {
	if len(s.store.logins) < maxPending {
		return true
	}
	s.sweepLocked(s.cfg.Now())
	return len(s.store.logins) < maxPending
}

// roomForAssurance reports whether another identity check may be held. Caller holds the lock.
func (s *Server) roomForAssurance() bool {
	if len(s.as.sessions) < maxAssurance {
		return true
	}
	s.sweepLocked(s.cfg.Now())
	return len(s.as.sessions) < maxAssurance
}

// roomForRecovery reports whether another recovery and its counters may be held. Caller
// holds the lock.
func (s *Server) roomForRecovery(keys ...string) bool {
	fits := func() bool {
		if len(s.rec.byHash) >= maxRecoveries {
			return false
		}
		n := 0
		for _, k := range keys {
			if _, ok := s.rec.starts[k]; !ok {
				n++
			}
		}
		return len(s.rec.starts)+n+1 <= maxStartKeys // +1: the notice counter
	}
	if fits() {
		return true
	}
	s.sweepLocked(s.cfg.Now())
	return fits()
}

// roomForLockTries reports whether another contact's failed emergency-lock attempts may
// be counted. Caller holds the lock.
func (s *Server) roomForLockTries() bool {
	if len(s.rec.lockTries) < maxPending {
		return true
	}
	s.sweepLocked(s.cfg.Now())
	return len(s.rec.lockTries) < maxPending
}

// RevokeAll ends every session of an account (erasure calls it first) and runs the
// OnSessionsRevoked hook.
func (s *Server) RevokeAll(account string) {
	s.store.mu.Lock()
	s.revokeAll(account)
	s.store.mu.Unlock()
	s.flush(context.Background())
	s.fireRevoked()
}

// fireRevoked runs OnSessionsRevoked for every account whose sessions were all ended.
// Must be called without the store lock.
func (s *Server) fireRevoked() {
	s.store.mu.Lock()
	if len(s.store.revoked) == 0 {
		s.store.mu.Unlock()
		return
	}
	accounts := make([]string, 0, len(s.store.revoked))
	for a := range s.store.revoked {
		accounts = append(accounts, a)
	}
	s.store.revoked = map[string]bool{}
	hook := s.cfg.OnSessionsRevoked
	s.store.mu.Unlock()
	if hook == nil {
		return
	}
	for _, a := range accounts {
		hook(a)
	}
}

// async runs work after the response, off the request path.
func (s *Server) async(f func(ctx context.Context)) {
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		f(context.Background())
	}()
}

// UKOrIrishPhone reports whether a normalised phone number is a UK (+44) or Irish (+353)
// number, the only ones sign-up sends codes to.
func UKOrIrishPhone(c string) bool {
	return strings.HasPrefix(c, "+44") || strings.HasPrefix(c, "+353")
}

// biometricConsent reports whether the account holder's consent to biometric processing
// (biometric_login) stands. Face checks need it (02 §3.3 B2).
func (s *Server) biometricConsent(account string) bool {
	return s.cfg.ConsentGranted == nil || s.cfg.ConsentGranted(account, "biometric_login")
}

// faceVerified reports an account that passed the V1 face check, which needed
// biometric_login consent: if the ledger no longer shows it, the member withdrew it.
// Caller holds the store lock.
func (s *Server) faceVerified(account string) bool {
	id := s.store.identities[account]
	return id != nil && !id.LivenessAt.IsZero()
}

// faceConsentWithdrawn refuses a face check after the member withdrew consent to
// biometric processing: no face is sent to the provider.
func faceConsentWithdrawn(w http.ResponseWriter) {
	problem.Write(w, problem.Problem{Title: "You've withdrawn consent to face checks, so this check can't run. To use it again, give consent in your account's privacy settings.", Status: 403, Code: "consent_required", ConsentKind: "biometric_login"})
}
