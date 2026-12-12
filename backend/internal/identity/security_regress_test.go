package identity

// Regression tests for the identity security review (findings 1-14).

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jnnseya-cpu/tryst/backend/internal/store"
)

// rigServer is newHarness that also returns the server.
func rigServer(t *testing.T, st store.Store, liveness LivenessProvider) (*harness, *Server) {
	t.Helper()
	ck := &clock{t: time.Now()}
	cfg := Config{
		RPID: "localhost", RPDisplayName: "Member services", RPOrigins: []string{"http://localhost:3000"},
		Env: "dev", ContactPepper: []byte("dev-pepper"), Liveness: liveness, Now: ck.now, RateLimitPerMin: 1000,
	}
	if st != nil {
		cfg.Persist = st
	}
	s, err := New(cfg, NewStore())
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, srv: httptest.NewServer(s), clock: ck}
	t.Cleanup(h.srv.Close)
	return h, s
}

func (h *harness) phoneLogin(a *softAuth) string {
	h.t.Helper()
	loginID, _ := h.firstFactor(a, uaIPhone)
	r := h.live(loginID)
	h.mustStatus(r, 200)
	return r.json(h.t)["access_token"].(string)
}

// Finding 1: a stranger who knows the contact can't use up the emergency-lock limit and
// stop the member's genuine code from locking the account.
func TestEmergencyLockCannotBeBlockedByStranger(t *testing.T) {
	h := newHarness(t, DevLiveness{})
	r := h.do("POST", "/v1/auth/start", map[string]string{"contact": "v@example.com"}, "", "")
	r = h.do("POST", "/v1/auth/verify", map[string]string{"contact": "v@example.com", "otp": r.header.Get("X-Dev-OTP")}, "", "")
	h.mustStatus(r, 201)
	m := r.json(t)
	code := m["emergency_code"].(string)
	phone := newSoftAuth(t, "platform")
	h.register(m["access_token"].(string), uaIPhone, phone)
	tok := h.phoneLogin(phone)

	lock := func(c string) int {
		return h.do("POST", "/v1/emergency-lock", map[string]string{"contact": "v@example.com", "code": c}, "", "").status
	}
	for range emergencyMaxPerDay {
		if s := lock("AAAA-AAAA-AAAA"); s != 202 {
			t.Fatalf("wrong code within the limit: %d", s)
		}
	}
	if s := lock("AAAA-AAAA-AAAA"); s != 429 {
		t.Fatalf("wrong codes past the limit: %d", s)
	}
	if s := lock(code); s != 202 {
		t.Fatalf("genuine code after a stranger's guesses: %d", s)
	}
	h.mustStatus(h.me(tok), 401)
}

// Finding 1: recovery begins are limited per contact and caller, so a stranger elsewhere
// can't use up the account holder's attempts.
func TestRecoveryBeginLimitIsPerCaller(t *testing.T) {
	g := newAssuranceRig(t, store.NewMemory(), DevAssurance{})
	g.srv.cfg.TrustedProxies = []string{"127.0.0.1", "::1"}
	_, tok := g.phoneMember("vic@example.com")
	g.verify(tok, "1990-01", "V1234567")
	begin := func(ip string) resp {
		return g.h.do("POST", "/v1/auth/recovery/begin", map[string]string{"contact": "vic@example.com"}, "", "", "X-Forwarded-For", ip)
	}
	for range recoveryMaxPerDay {
		g.h.mustStatus(begin("203.0.113.9"), 202)
	}
	g.h.mustStatus(begin("203.0.113.9"), 429) // the stranger's own limit
	r := begin("198.51.100.7")                // the member, elsewhere
	g.h.mustStatus(r, 202)
	rid := r.json(t)["recovery_id"].(string)
	g.recoveryCheck(rid, "liveness", AssuranceResult{Result: "pass"})
	if s := g.recoveryCheck(rid, "age", AssuranceResult{Result: "pass", IsAdult: true, BirthYM: "1990-01", DocumentNumber: "V1234567"}); s != "passed" {
		t.Fatalf("member's recovery: %s", s)
	}
	g.srv.bg.Wait()
}

// Finding 2: a session that went idle isn't revived by a restart; one in use survives.
func TestIdleSessionNotRevivedAfterRestart(t *testing.T) {
	st := store.NewMemory()
	ck := &clock{t: time.Now()}
	h := harnessOn(t, st, ck)
	phone := newSoftAuth(t, "platform")
	h.register(h.signUp("idle2@example.com"), uaIPhone, phone)
	idle := h.phoneLogin(phone)
	active := h.phoneLogin(phone)
	ck.add(90 * time.Second)
	h.mustStatus(h.me(active), 200) // used: LastSeen is saved
	h.srv.Close()

	ck.add(60 * time.Second) // idle 150 s (> 2 min limit), active 60 s
	h2 := harnessOn(t, st, ck)
	if r := h2.me(idle); r.status != 401 {
		t.Fatalf("idle session revived after restart: %d", r.status)
	}
	h2.mustStatus(h2.me(active), 200)
	h2.srv.Close()
	ck.add(3 * time.Hour)
	h3 := harnessOn(t, st, ck)
	h3.mustStatus(h3.me(active), 401)
}

// Finding 3: revoking a passkey ends the sessions it signed in.
func TestRevokingDeviceEndsItsSessions(t *testing.T) {
	g := newAssuranceRig(t, store.NewMemory(), DevAssurance{})
	a, tokA := g.phoneMember("two@example.com")
	if c := g.stepUp(tokA, a); c != 200 {
		t.Fatalf("step-up: %d", c)
	}
	b := newSoftAuth(t, "platform")
	g.h.register(tokA, uaIPhone, b)
	tokB := g.login(b)
	if c := g.stepUp(tokB, b); c != 200 {
		t.Fatalf("step-up: %d", c)
	}
	idA := hex.EncodeToString(a.credID[:8])
	g.h.mustStatus(g.h.do("DELETE", "/v1/auth/devices/"+idA, nil, tokB, uaIPhone), 204)
	g.h.mustStatus(g.h.me(tokA), 401)
	g.h.mustStatus(g.h.me(tokB), 200)
}

// Finding 7: pending state expires, is swept and is capped.
func TestPendingStateIsSweptAndCapped(t *testing.T) {
	h, s := rigServer(t, nil, DevLiveness{})
	for range 20 {
		h.mustStatus(h.do("POST", "/v1/auth/login/begin", nil, "", uaIPhone), 200)
		h.do("POST", "/v1/auth/start", map[string]string{"contact": "x" + randomHex(4) + "@example.com"}, "", "")
	}
	h.clock.add(25 * time.Hour)
	s.Sweep(context.Background())
	s.store.mu.Lock()
	n := len(s.store.logins) + len(s.store.otps) + len(s.store.startCounts) + len(s.rl)
	s.store.mu.Unlock()
	if n != 0 {
		t.Fatalf("expired state left after a sweep: %d", n)
	}

	old := maxPending
	maxPending = 3
	t.Cleanup(func() { maxPending = old })
	for range 3 {
		h.mustStatus(h.do("POST", "/v1/auth/login/begin", nil, "", uaIPhone), 200)
	}
	h.mustStatus(h.do("POST", "/v1/auth/login/begin", nil, "", uaIPhone), 503)
	h.clock.add(loginTTL + time.Second)
	h.mustStatus(h.do("POST", "/v1/auth/login/begin", nil, "", uaIPhone), 200) // expired ones make room
}

// Finding 7: recovery rows that can't be used any more leave storage.
func TestEndedAndExpiredRecoveriesAreDeleted(t *testing.T) {
	st := store.NewMemory()
	g := newAssuranceRig(t, st, DevAssurance{})
	_, tok := g.phoneMember("rows@example.com")
	g.verify(tok, "1990-01", "R1234567")
	rows := func() int { all, _ := st.All(context.Background(), "recovery"); return len(all) }

	ghost, _ := g.beginRecovery("ghost@example.com")
	rid, _ := g.beginRecovery("rows@example.com")
	g.srv.bg.Wait()
	if rows() != 2 {
		t.Fatalf("rows: %d", rows())
	}
	g.recoveryCheck(rid, "liveness", AssuranceResult{Result: "pass"})
	g.recoveryCheck(rid, "age", AssuranceResult{Result: "pass", IsAdult: true, BirthYM: "1990-01", DocumentNumber: "WRONG"})
	if rows() != 1 {
		t.Fatalf("failed recovery still stored: %d rows", rows())
	}
	if s := g.recoveryState(rid)["state"]; s != "failed" {
		t.Fatalf("state: %v", s)
	}
	g.h.clock.add(recoveryChecksTTL + time.Hour)
	g.srv.Sweep(context.Background())
	if rows() != 0 {
		t.Fatalf("expired recovery still stored: %d rows", rows())
	}
	g.h.mustStatus(g.h.do("GET", "/v1/auth/recovery/"+ghost, nil, "", ""), 404)
	g.h.mustStatus(g.h.do("GET", "/v1/auth/recovery/"+rid, nil, "", ""), 404)
}

// Finding 8: a forged assertion carrying a member's user handle doesn't count against them.
func TestForgedUserHandleCannotLockOut(t *testing.T) {
	h := newHarness(t, DevLiveness{})
	victim := newSoftAuth(t, "platform")
	h.register(h.signUp("victim@example.com"), uaIPhone, victim)
	attacker := newSoftAuth(t, "platform")
	attacker.userHandle = victim.userHandle
	type begin struct {
		LoginID string          `json:"login_id"`
		Options json.RawMessage `json:"options"`
	}
	for range lockoutThreshold + 2 {
		r := h.do("POST", "/v1/auth/login/begin", nil, "", uaIPhone)
		var b begin
		_ = json.Unmarshal(r.body, &b)
		cred, _ := attacker.get(b.Options, false)
		h.mustStatus(h.do("POST", "/v1/auth/login/passkey", map[string]any{"login_id": b.LoginID, "credential": cred}, "", uaIPhone), 401)
	}
	h.phoneLogin(victim)
}

// Finding 9: erasure removes the account's identity checks and recoveries too.
func TestEraseRemovesChecksAndRecoveries(t *testing.T) {
	st := store.NewMemory()
	g := newAssuranceRig(t, st, DevAssurance{})
	_, tok := g.phoneMember("gone@example.com")
	g.verify(tok, "1990-01", "G1234567")
	acc, _ := g.account(tok)
	g.beginRecovery("gone@example.com")
	g.srv.bg.Wait()
	if _, err := g.srv.Erase(context.Background(), acc.ID); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"assurance", "recovery", "identity", "session"} {
		all, _ := st.All(context.Background(), kind)
		for _, b := range all {
			var row struct {
				Account    string `json:"account"`
				IdentityID string
			}
			_ = json.Unmarshal(b, &row)
			if row.Account == acc.ID || row.IdentityID == acc.ID || kind == "identity" {
				t.Fatalf("%s row left after erasure: %s", kind, b)
			}
		}
	}
}

// countingStore counts writes by kind.
type countingStore struct {
	*store.Memory
	mu     sync.Mutex
	writes map[string]int
}

func (c *countingStore) Put(ctx context.Context, kind, id string, doc []byte) error {
	c.mu.Lock()
	c.writes[kind]++
	c.mu.Unlock()
	return c.Memory.Put(ctx, kind, id, doc)
}

func (c *countingStore) count(kind string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.writes[kind]
}

// Finding 10: a wrong emergency code writes nothing for a real account, exactly as for an
// unknown contact.
func TestWrongEmergencyCodeWritesNothing(t *testing.T) {
	st := &countingStore{Memory: store.NewMemory(), writes: map[string]int{}}
	h, _ := rigServer(t, st, DevLiveness{})
	h.signUp("quiet@example.com")
	before := st.count("identity")
	h.mustStatus(h.do("POST", "/v1/emergency-lock", map[string]string{"contact": "quiet@example.com", "code": "AAAA-AAAA-AAAA"}, "", ""), 202)
	h.mustStatus(h.do("POST", "/v1/emergency-lock", map[string]string{"contact": "nobody@example.com", "code": "AAAA-AAAA-AAAA"}, "", ""), 202)
	if n := st.count("identity") - before; n != 0 {
		t.Fatalf("a wrong code saved the account %d times", n)
	}
}

// blockingStore holds the first identity write until released.
type blockingStore struct {
	*store.Memory
	armed   atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (b *blockingStore) Put(ctx context.Context, kind, id string, doc []byte) error {
	if kind == "identity" && b.armed.CompareAndSwap(true, false) {
		close(b.entered)
		<-b.release
	}
	return b.Memory.Put(ctx, kind, id, doc)
}

// Finding 11: an older snapshot can't land after a newer change and bring an erased
// account back.
func TestFlushCannotResurrectErasedAccount(t *testing.T) {
	st := &blockingStore{Memory: store.NewMemory(), entered: make(chan struct{}), release: make(chan struct{})}
	h, s := rigServer(t, st, DevLiveness{})
	phone := newSoftAuth(t, "platform")
	h.register(h.signUp("race@example.com"), uaIPhone, phone)
	tok := h.phoneLogin(phone)
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	acc, _ := s.Authenticate(req)

	st.armed.Store(true)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { // a request that saves the account, held mid-write
		defer wg.Done()
		r, _ := http.NewRequest("GET", h.srv.URL+"/v1/me/security", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		if res, err := http.DefaultClient.Do(r); err == nil {
			res.Body.Close()
		}
	}()
	<-st.entered
	go func() { defer wg.Done(); _, _ = s.Erase(context.Background(), acc.ID) }()
	time.Sleep(200 * time.Millisecond) // let the erasure get as far as it can
	close(st.release)
	wg.Wait()
	if b, _ := st.Get(context.Background(), "identity", acc.ID); b != nil {
		t.Fatal("erased account written back by an older snapshot")
	}
}

// Finding 12: face checks stop once the member withdraws biometric consent.
func TestFaceChecksRespectWithdrawnConsent(t *testing.T) {
	g := newAssuranceRig(t, store.NewMemory(), DevAssurance{})
	var mu sync.Mutex
	given := true
	g.srv.cfg.ConsentGranted = func(_, kind string) bool { mu.Lock(); defer mu.Unlock(); return kind == "biometric_login" && given }
	phone, tok := g.phoneMember("wd@example.com")
	g.verify(tok, "1990-01", "W1234567")
	mu.Lock()
	given = false
	mu.Unlock()

	loginID, _ := g.h.firstFactor(phone, uaIPhone)
	r := g.h.do("POST", "/v1/auth/login/liveness/begin", map[string]string{"login_id": loginID}, "", uaIPhone)
	if r.status != 403 || r.json(t)["consent_kind"] != "biometric_login" {
		t.Fatalf("sign-in face check after withdrawal: %d %s", r.status, r.body)
	}
	r = g.h.do("POST", "/v1/auth/login/liveness", map[string]string{"login_id": loginID}, "", uaIPhone)
	if r.status == 200 {
		t.Fatal("signed in without consent")
	}
	rid, _ := g.beginRecovery("wd@example.com")
	r = g.h.do("POST", "/v1/auth/recovery/"+rid+"/check", map[string]string{"kind": "liveness"}, "", uaIPhone)
	if r.status != 403 || r.json(t)["code"] != "consent_required" {
		t.Fatalf("recovery face check after withdrawal: %d %s", r.status, r.body)
	}
	g.srv.bg.Wait()
}

// Finding 13: sign-up texts only UK and Irish numbers.
func TestSignUpPhonesUKAndIrelandOnly(t *testing.T) {
	h := newHarness(t, DevLiveness{})
	r := h.do("POST", "/v1/auth/start", map[string]string{"contact": "+19005550123"}, "", "")
	if r.status != 422 || r.json(t)["code"] != "phone_not_supported" {
		t.Fatalf("foreign number: %d %s", r.status, r.body)
	}
	h.mustStatus(h.do("POST", "/v1/auth/start", map[string]string{"contact": "+44 7700 900123"}, "", ""), 202)
	h.mustStatus(h.do("POST", "/v1/auth/start", map[string]string{"contact": "+353851234567"}, "", ""), 202)
}

// flakyLiveness times out until told to work.
type flakyLiveness struct{ ok atomic.Bool }

func (f *flakyLiveness) Verify(context.Context, string, string) (bool, error) {
	if !f.ok.Load() {
		return false, errors.New("provider timeout")
	}
	return true, nil
}
func (f *flakyLiveness) Start(context.Context, string, string) (string, string, error) {
	return "ref", "https://provider.example/capture", nil
}

// Finding 14: a provider error isn't a failed sign-in, and the capture can be checked again.
func TestProviderErrorIsNotAFailedSignIn(t *testing.T) {
	lv := &flakyLiveness{}
	h := newHarness(t, lv)
	phone := newSoftAuth(t, "platform")
	h.register(h.signUp("flaky@example.com"), uaIPhone, phone)
	var loginID string
	for range lockoutThreshold + 1 {
		loginID, _ = h.firstFactor(phone, uaIPhone)
		h.mustStatus(h.live(loginID), 503)
	}
	lv.ok.Store(true)
	r := h.do("POST", "/v1/auth/login/liveness", map[string]string{"login_id": loginID}, "", uaIPhone)
	h.mustStatus(r, 200)
}

// Finding 14: a face check finished within its 10-minute window completes the sign-in.
func TestFaceCheckWindowOutlastsAttempt(t *testing.T) {
	h := newHarness(t, DevLiveness{})
	phone := newSoftAuth(t, "platform")
	h.register(h.signUp("slow@example.com"), uaIPhone, phone)
	loginID, _ := h.firstFactor(phone, uaIPhone)
	h.mustStatus(h.do("POST", "/v1/auth/login/liveness/begin", map[string]string{"login_id": loginID}, "", uaIPhone), 200)
	h.clock.add(livenessHosted - time.Minute)
	h.mustStatus(h.do("POST", "/v1/auth/login/liveness", map[string]string{"login_id": loginID}, "", uaIPhone), 200)
}

// OnSessionsRevoked runs whenever every session of an account ends.
func TestSessionsRevokedHook(t *testing.T) {
	g := newAssuranceRig(t, store.NewMemory(), DevAssurance{})
	var mu sync.Mutex
	got := map[string]int{}
	g.srv.cfg.OnSessionsRevoked = func(a string) { mu.Lock(); got[a]++; mu.Unlock() }
	count := func(a string) int { mu.Lock(); defer mu.Unlock(); return got[a] }

	phone, tok := g.phoneMember("hook@example.com")
	acc, _ := g.account(tok)
	g.h.mustStatus(g.h.do("POST", "/v1/burn", nil, tok, uaIPhone), 204)
	if count(acc.ID) != 1 {
		t.Fatalf("burn: %d", count(acc.ID))
	}
	tok = g.login(phone)
	g.srv.RevokeAll(acc.ID)
	g.h.mustStatus(g.h.me(tok), 401)
	if count(acc.ID) != 2 {
		t.Fatalf("RevokeAll: %d", count(acc.ID))
	}
	if _, err := g.srv.Erase(context.Background(), acc.ID); err != nil {
		t.Fatal(err)
	}
	if count(acc.ID) != 3 {
		t.Fatalf("erase: %d", count(acc.ID))
	}

	// Emergency lock.
	r := g.h.do("POST", "/v1/auth/start", map[string]string{"contact": "lock@example.com"}, "", "")
	r = g.h.do("POST", "/v1/auth/verify", map[string]string{"contact": "lock@example.com", "otp": r.header.Get("X-Dev-OTP")}, "", "")
	m := r.json(t)
	p2 := newSoftAuth(t, "platform")
	g.h.register(m["access_token"].(string), uaIPhone, p2)
	tok2 := g.login(p2)
	acc2, _ := g.account(tok2)
	g.verify(tok2, "1990-01", "H1234567")
	g.h.mustStatus(g.h.do("POST", "/v1/emergency-lock", map[string]string{"contact": "lock@example.com", "code": m["emergency_code"].(string)}, "", ""), 202)
	if count(acc2.ID) != 1 {
		t.Fatalf("emergency lock: %d", count(acc2.ID))
	}
	// Recovery finish.
	rid, _ := g.beginRecovery("lock@example.com")
	g.recoveryCheck(rid, "liveness", AssuranceResult{Result: "pass"})
	g.recoveryCheck(rid, "age", AssuranceResult{Result: "pass", IsAdult: true, BirthYM: "1990-01", DocumentNumber: "H1234567"})
	g.h.clock.add(RecoveryHold + time.Minute)
	g.h.mustStatus(g.h.do("POST", "/v1/auth/recovery/"+rid+"/finish", nil, "", ""), 200)
	if count(acc2.ID) != 2 {
		t.Fatalf("recovery finish: %d", count(acc2.ID))
	}
	g.srv.bg.Wait()
}
