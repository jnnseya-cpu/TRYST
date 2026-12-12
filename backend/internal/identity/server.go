package identity

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/jnnseya-cpu/tryst/backend/internal/auth"
	"github.com/jnnseya-cpu/tryst/backend/internal/gate"
	"github.com/jnnseya-cpu/tryst/backend/internal/problem"
	"github.com/jnnseya-cpu/tryst/backend/internal/store"
)

const (
	maxBody             = 64 << 10
	onboardingTTL       = time.Hour
	loginTTL            = 5 * time.Minute
	qrTTL               = 60 * time.Second
	enrolTTL            = 10 * time.Minute
	maxOnboardingCreds  = 5
	lockoutThreshold    = 5
	lockoutDuration     = 15 * time.Minute
	perIPRequestsPerMin = 120
)

// Config configures the identity service.
type Config struct {
	RPID          string
	RPDisplayName string
	RPOrigins     []string
	Env           string // "dev" or "prod"
	ContactPepper []byte // HSM-held in production
	Liveness      LivenessProvider
	Sender        Sender
	// EmailOnly: no SMS channel exists, so sign-up takes email addresses only.
	EmailOnly bool
	// Notify records a masked notice for a member (notification service). May be nil.
	Notify        func(account, kind, link string)
	Jurisdictions gate.Jurisdictions
	Now           func() time.Time
	// TrustedProxies are the addresses (e.g. the web app's proxy, the edge gateway) whose
	// X-Forwarded-For header is believed. Everyone else is limited by their own address.
	TrustedProxies []string
	// RateLimitPerMin per client address; default 120.
	RateLimitPerMin int
	// Persist saves identities and sessions (PostgreSQL in production, D-50). Nil keeps
	// everything in memory (tests).
	Persist store.Store
	// DevBirthYM stands in for the age-assurance provider in dev only: new accounts get this
	// verified birth year-month so profile screens can show an age. Refused in prod.
	DevBirthYM string
	// Assurance runs the V1/V2 checks (D-61). Nil: verification unavailable (503).
	Assurance AssuranceProvider
	// AssuranceRoute, if set, refuses to start a check when no certified provider can run
	// it (internal/assurance; G-NG-4).
	AssuranceRoute     func() error
	AssuranceReturnURL string
	// RecoveryReturnURL is where the provider sends a recovering member back (/recover).
	RecoveryReturnURL string
	// LivenessReturnURL is where the hosted sign-in face check ends (/liveness-done).
	LivenessReturnURL string
	// AnchorPepper keys the one-way document codes (HSM-held in production; ≥ 32 bytes).
	AnchorPepper []byte
	// Consent appends a grant to the member's consent ledger. May be nil.
	Consent func(account, kind, version string)
	// ConsentGranted reads the ledger: the face check (biometric processing) needs
	// biometric_login. Nil: not enforced (unit tests).
	ConsentGranted func(account, kind string) bool
	// OnLock runs after an emergency lock (true) or the recovery that lifts it (false):
	// the profile service hides or restores the profile. May be nil.
	OnLock func(account string, locked bool)
	// OnSessionsRevoked runs (outside the identity lock) whenever every session of an
	// account has been ended: Burn, emergency lock, a completed recovery, refusal and
	// erasure. The profile service clears the account's message device keys. May be nil.
	OnSessionsRevoked func(account string)
}

// Server is the identity HTTP service.
type Server struct {
	cfg   Config
	wa    *webauthn.WebAuthn
	store *Store
	mux   *http.ServeMux
	rl    map[string][]time.Time
	as    *assuranceState
	rec   *recoveryState

	// persistMu makes this process a single writer: each flush takes its snapshot and
	// writes it while holding persistMu, so writes land in the order the state changed
	// and an older snapshot can never overwrite a newer one or undo a deletion.
	persistMu sync.Mutex
	lastSweep time.Time      // guarded by store.mu
	drops     []rowRef       // stored rows to delete at the next flush; guarded by store.mu
	bg        sync.WaitGroup // background saves and notices (tests wait on it)
}

// New validates configuration. It refuses dev-only shortcuts outside the dev environment.
func New(cfg Config, store *Store) (*Server, error) {
	if cfg.Env != "dev" && cfg.Env != "prod" {
		return nil, errors.New("env must be dev or prod")
	}
	if cfg.Liveness == nil {
		cfg.Liveness = NoLiveness{}
	}
	if _, isDev := cfg.Liveness.(DevLiveness); isDev && cfg.Env != "dev" {
		return nil, errors.New("DevLiveness is forbidden outside the dev environment")
	}
	if cfg.DevBirthYM != "" && cfg.Env != "dev" {
		return nil, errors.New("DevBirthYM is forbidden outside the dev environment")
	}
	if cfg.Env != "dev" && len(cfg.ContactPepper) < 32 {
		return nil, errors.New("ContactPepper must be at least 32 bytes in prod")
	}
	if _, isDev := cfg.Assurance.(DevAssurance); isDev && cfg.Env != "dev" {
		return nil, errors.New("DevAssurance is forbidden outside the dev environment")
	}
	if len(cfg.AnchorPepper) == 0 {
		if cfg.Env != "dev" {
			return nil, errors.New("AnchorPepper is required in prod")
		}
		cfg.AnchorPepper = []byte("dev-only-anchor-pepper")
	}
	if cfg.Env != "dev" && len(cfg.AnchorPepper) < 32 {
		return nil, errors.New("AnchorPepper must be at least 32 bytes in prod")
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Jurisdictions == nil {
		cfg.Jurisdictions = gate.Jurisdictions{"GB": true, "IE": true}
	}
	wa, err := webauthn.New(&webauthn.Config{RPID: cfg.RPID, RPDisplayName: cfg.RPDisplayName, RPOrigins: cfg.RPOrigins})
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, wa: wa, store: store, mux: http.NewServeMux(), rl: map[string][]time.Time{}}
	if err := s.load(context.Background()); err != nil {
		return nil, fmt.Errorf("loading identities: %w", err)
	}
	if err := s.loadAssurance(context.Background()); err != nil {
		return nil, fmt.Errorf("loading assurance: %w", err)
	}
	if err := s.loadRecovery(context.Background()); err != nil {
		return nil, fmt.Errorf("loading recoveries: %w", err)
	}
	s.routes()
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if strings.HasPrefix(r.URL.Path, "/v1/") && !s.allow(r) {
		w.Header().Set("Retry-After", "60")
		fail(w, http.StatusTooManyRequests, "rate_limited", "Too many requests")
		return
	}
	s.mux.ServeHTTP(w, r)
	s.flush(r.Context())
	s.fireRevoked()
	s.maybeSweep(r.Context())
}

// flush writes identities and sessions changed by the request (D-50).
func (s *Server) flush(ctx context.Context) {
	if s.cfg.Persist == nil {
		s.store.mu.Lock()
		s.store.dirty, s.store.sessDirty, s.drops = map[string]bool{}, map[string]*Session{}, nil
		s.store.mu.Unlock()
		return
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	s.store.mu.Lock()
	dirty, sess := s.store.dirty, s.store.sessDirty
	s.store.dirty, s.store.sessDirty = map[string]bool{}, map[string]*Session{}
	docs := map[string][]byte{}
	for id := range dirty {
		if i, ok := s.store.identities[id]; ok {
			b, err := json.Marshal(i)
			if err == nil {
				docs[id] = b
			}
		} else {
			docs[id] = nil
		}
	}
	sdocs := map[string][]byte{}
	for th, se := range sess {
		if se == nil {
			sdocs[th] = nil
			continue
		}
		b, _ := json.Marshal(se)
		sdocs[th] = b
	}
	drops := s.drops
	s.drops = nil
	s.store.mu.Unlock()
	for _, d := range drops {
		if err := s.cfg.Persist.Delete(ctx, d.kind, d.key); err != nil {
			log.Printf("persist %s delete failed: %v", d.kind, err)
		}
	}
	for id, b := range docs {
		var err error
		if b == nil {
			err = s.cfg.Persist.Delete(ctx, "identity", id)
		} else {
			err = s.cfg.Persist.Put(ctx, "identity", id, b)
		}
		if err != nil {
			log.Printf("persist identity failed: %v", err) // no identifiers logged
		}
	}
	for th, b := range sdocs {
		var err error
		if b == nil {
			err = s.cfg.Persist.Delete(ctx, "session", th)
		} else {
			err = s.cfg.Persist.Put(ctx, "session", th, b)
		}
		if err != nil {
			log.Printf("persist session failed: %v", err)
		}
	}
}

// load restores identities and sessions at start-up. Sessions that expired, or sat idle
// longer than their idle limit since they were last used, are dropped.
func (s *Server) load(ctx context.Context) error {
	if s.cfg.Persist == nil {
		return nil
	}
	ids, err := s.cfg.Persist.All(ctx, "identity")
	if err != nil {
		return err
	}
	for k, b := range ids {
		var i Identity
		if err := json.Unmarshal(b, &i); err != nil {
			return fmt.Errorf("identity %s: %w", k, err)
		}
		s.store.identities[i.ID()] = &i
		s.store.byContact[i.ContactHash] = i.ID()
	}
	sess, err := s.cfg.Persist.All(ctx, "session")
	if err != nil {
		return err
	}
	now := s.cfg.Now()
	for th, b := range sess {
		var se Session
		if json.Unmarshal(b, &se) != nil || now.After(se.ExpiresAt) || (se.IdleFor > 0 && now.Sub(se.LastSeen) > se.IdleFor) {
			_ = s.cfg.Persist.Delete(ctx, "session", th)
			continue
		}
		se.seenSaved = se.LastSeen
		s.store.sessions[th] = &se
	}
	return nil
}

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("POST /v1/auth/start", s.handleStart)
	m.HandleFunc("POST /v1/auth/verify", s.handleVerify)
	m.HandleFunc("POST /v1/auth/passkeys/register/begin", s.handleRegisterBegin)
	m.HandleFunc("POST /v1/auth/passkeys/register/finish", s.handleRegisterFinish)
	m.HandleFunc("POST /v1/auth/enrol-device", s.handleEnrolBegin)
	m.HandleFunc("POST /v1/auth/enrol-device/redeem", s.handleEnrolRedeem)
	m.HandleFunc("POST /v1/auth/login/begin", s.handleLoginBegin)
	m.HandleFunc("POST /v1/auth/login/passkey", s.handleLoginPasskey)
	m.HandleFunc("POST /v1/auth/login/liveness/begin", s.handleLoginLivenessBegin)
	m.HandleFunc("POST /v1/auth/login/liveness", s.handleLoginLiveness)
	m.HandleFunc("POST /v1/auth/login/cross-device", s.handleCrossDeviceBegin)
	m.HandleFunc("GET /v1/auth/login/cross-device/{qr}", s.handleCrossDeviceStatus)
	m.HandleFunc("POST /v1/auth/approvals/{qr}/begin", s.handleApprovalBegin)
	m.HandleFunc("POST /v1/auth/approvals/{qr}", s.handleApprovalFinish)
	m.HandleFunc("POST /v1/auth/login/second-key/begin", s.handleSecondKeyBegin)
	m.HandleFunc("POST /v1/auth/login/second-key", s.handleSecondKeyFinish)
	m.HandleFunc("GET /v1/me", s.handleMe)
	m.HandleFunc("GET /v1/me/security", s.handleSecurity)
	m.HandleFunc("POST /v1/auth/logout", s.handleLogout)
	m.HandleFunc("POST /v1/burn", s.handleBurn)
	m.HandleFunc("POST /v1/auth/step-up", s.handleStepUpBegin)
	m.HandleFunc("GET /v1/auth/devices", s.handleDevices)
	m.HandleFunc("DELETE /v1/auth/devices/{id}", s.handleDeviceRevoke)
	m.HandleFunc("POST /v1/auth/recovery/begin", s.handleRecoveryBegin)
	m.HandleFunc("GET /v1/auth/recovery/{id}", s.handleRecoveryStatus)
	m.HandleFunc("POST /v1/auth/recovery/{id}/check", s.handleRecoveryCheck)
	m.HandleFunc("POST /v1/auth/recovery/{id}/finish", s.handleRecoveryFinish)
	m.HandleFunc("POST /v1/auth/recovery/cancel", s.handleRecoveryCancel)
	m.HandleFunc("POST /v1/emergency-lock", s.handleEmergencyLock)
	m.HandleFunc("POST /v1/auth/emergency-code", s.handleEmergencyCode)
	m.HandleFunc("POST /v1/assurance/session", s.handleAssuranceStart)
	m.HandleFunc("POST /v1/assurance/callback", s.handleAssuranceCallback)
	m.HandleFunc("GET /v1/assurance/status", s.handleAssuranceStatus)
	m.HandleFunc("POST /v1/assurance/dev/complete", s.handleDevComplete)
	m.HandleFunc("POST /v1/attestations/conduct", s.handleConduct)
}

// ---------------------------------------------------------------- helpers

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code, title string) {
	problem.Write(w, problem.Problem{Title: title, Status: status, Code: code})
}

// genericLoginFailure never says which factor failed (04 §4.0).
func genericLoginFailure(w http.ResponseWriter) {
	fail(w, http.StatusUnauthorized, "auth_required", "We couldn't sign you in. Please try again.")
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// clientIP is the caller's address. Behind trusted proxies (for example Google's load
// balancer, then the web server), X-Forwarded-For is read from the right, skipping every
// trusted hop: the first address that isn't a trusted proxy is the client. A client can't
// spoof it by sending its own header, because only entries appended by trusted hops are
// passed over.
// TrustedAddr reports whether ip is in list, whose entries are addresses or CIDR ranges
// (a container network, for example).
func TrustedAddr(list []string, ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range list {
		p = strings.TrimSpace(p)
		if pre, err := netip.ParsePrefix(p); err == nil {
			if pre.Contains(a) {
				return true
			}
		} else if b, err := netip.ParseAddr(p); err == nil && b.Unmap() == a {
			return true
		}
	}
	return false
}

func (s *Server) clientIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if !TrustedAddr(s.cfg.TrustedProxies, ip) {
		return ip
	}
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(parts[i])
		if hop == "" {
			continue
		}
		if !TrustedAddr(s.cfg.TrustedProxies, hop) {
			return hop
		}
		ip = hop
	}
	return ip
}

func (s *Server) allow(r *http.Request) bool {
	ip := s.clientIP(r)
	limit := s.cfg.RateLimitPerMin
	if limit <= 0 {
		limit = perIPRequestsPerMin
	}
	now := s.cfg.Now()
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	cut := now.Add(-time.Minute)
	if _, known := s.rl[ip]; !known && len(s.rl) >= maxRateKeys {
		s.sweepLocked(now)
		if len(s.rl) >= maxRateKeys {
			return true // too many addresses to track: other limits still apply
		}
	}
	kept := s.rl[ip][:0]
	for _, t := range s.rl[ip] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		s.rl[ip] = kept
		log.Printf("rate_limited path=%q", r.URL.Path) // #nosec G706 -- quoted, so no forged log lines; no address logged (NFR-11)
		return false
	}
	s.rl[ip] = append(kept, now)
	return true
}

var mobileUA = regexp.MustCompile(`(?i)Android|iPhone|iPad|iPod|Mobile`)

// surfaceForRegistration records which login path a credential belongs to. Platform passkeys
// on a mobile browser take the mobile path (B1+B2); everything else takes the desktop path
// (F1+F2). Both paths need two factors, so a spoofed user agent gains nothing: claiming
// "mobile" adds a liveness match, claiming "desktop" needs a second registered authenticator.
func surfaceForRegistration(r *http.Request, attachment protocol.AuthenticatorAttachment) (auth.Surface, string) {
	if attachment == protocol.CrossPlatform {
		return auth.Desktop, KindRoamingKey
	}
	if mobileUA.MatchString(r.UserAgent()) {
		return auth.MobilePWA, KindPlatformUV
	}
	return auth.Desktop, KindPlatformUV
}

func factorsFor(s auth.Surface) []string {
	f := auth.RequiredFactors(s)
	return []string{string(f[0]), string(f[1])}
}

// sessionFrom authenticates a bearer token. Caller must hold the store lock.
func (s *Server) sessionFrom(r *http.Request) (*Session, string, bool) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil, "", false
	}
	th := tokenHash(strings.TrimPrefix(h, "Bearer "))
	sess, ok := s.store.sessions[th]
	if !ok {
		return nil, "", false
	}
	now := s.cfg.Now()
	if now.After(sess.ExpiresAt) || (sess.IdleFor > 0 && now.Sub(sess.LastSeen) > sess.IdleFor) {
		delete(s.store.sessions, th)
		s.store.sessDirty[th] = nil
		return nil, "", false
	}
	sess.LastSeen = now
	if sess.IdleFor > 0 && now.Sub(sess.seenSaved) >= seenSaveEvery {
		// Save when the session was last used (at most once a minute), so a restart can't
		// revive a session that went idle.
		sess.seenSaved = now
		s.store.sessDirty[th] = sess
	}
	return sess, th, true
}

// Account is what another service learns about a signed-in caller (Authenticate).
type Account struct {
	ID      string
	Tier    gate.Tier
	BirthYM string
	StepUp  bool // both sign-in checks repeated in the last 5 minutes
}

// Authenticate checks the caller's bearer token and returns their account. Only full
// sessions count (both sign-in factors done); onboarding sessions are refused. Services
// mounted beside identity (the profile API in dev) use this instead of their own auth.
func (s *Server) Authenticate(r *http.Request) (Account, bool) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	sess, _, ok := s.sessionFrom(r)
	if !ok || sess.Kind != Full {
		return Account{}, false
	}
	id, ok := s.store.identities[sess.IdentityID] // read-only: not marked for saving
	if !ok || id.Refused != "" || id.Locked {
		return Account{}, false
	}
	return Account{ID: id.ID(), Tier: id.Tier, BirthYM: id.BirthYM, StepUp: s.stepUpOK(sess)}, true
}

func (s *Server) issueSession(id *Identity, kind SessionKind, surface auth.Surface, creds ...[]byte) map[string]any {
	now := s.cfg.Now()
	tok := randomToken(32)
	sess := &Session{IdentityID: id.ID(), Kind: kind, Surface: surface, LastSeen: now, seenSaved: now}
	for _, c := range creds {
		if len(c) > 0 {
			sess.Creds = append(sess.Creds, hex.EncodeToString(c))
		}
	}
	if kind == Onboarding {
		sess.ExpiresAt = now.Add(onboardingTTL)
	} else {
		max, idle := auth.SessionPolicy(surface)
		sess.ExpiresAt, sess.IdleFor = now.Add(max), idle
	}
	s.store.sessions[tokenHash(tok)] = sess
	s.store.sessDirty[tokenHash(tok)] = sess
	return map[string]any{"access_token": tok, "expires_at": sess.ExpiresAt.UTC().Format(time.RFC3339), "surface": surface, "kind": kind}
}

func (s *Server) recordFailure(id *Identity) {
	s.store.dirty[id.ID()] = true
	id.record(s.cfg.Now(), "login_failed", "")
	id.Failures++
	if id.Failures >= lockoutThreshold {
		id.LockedUntil = s.cfg.Now().Add(lockoutDuration)
		id.Failures = 0
	}
}

func (s *Server) locked(id *Identity) bool { return s.cfg.Now().Before(id.LockedUntil) }

// ---------------------------------------------------------------- sign-up (contact OTP, V0)

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Contact string `json:"contact"`
	}
	if err := decode(r, &req); err != nil || !ValidContact(NormaliseContact(req.Contact)) {
		fail(w, 422, "validation_failed", "Enter a valid email or phone number in international format")
		return
	}
	if s.cfg.EmailOnly && !strings.Contains(req.Contact, "@") {
		fail(w, 422, "email_only", "Sign up with your email address. Codes by text message aren't available yet.")
		return
	}
	if c := NormaliseContact(req.Contact); !strings.Contains(c, "@") && !UKOrIrishPhone(c) {
		// TRYST is for the UK and Ireland; refusing other numbers also stops text messages
		// being sent to premium-rate numbers abroad at our cost.
		fail(w, 422, "phone_not_supported", "Use a UK (+44) or Irish (+353) mobile number, or your email address.")
		return
	}
	ch := contactHash(s.cfg.ContactPepper, req.Contact)
	now := s.cfg.Now()
	s.store.mu.Lock()
	if _, known := s.store.startCounts[ch]; !known && (len(s.store.startCounts) >= maxPending || len(s.store.otps) >= maxPending) {
		s.sweepLocked(now)
		if len(s.store.startCounts) >= maxPending || len(s.store.otps) >= maxPending {
			s.store.mu.Unlock()
			w.Header().Set("Retry-After", "60")
			fail(w, 503, "busy", "We can't send codes right now. Please try again in a minute.")
			return
		}
	}
	sends := s.store.startCounts[ch][:0]
	for _, t := range s.store.startCounts[ch] {
		if now.Sub(t) < time.Hour {
			sends = append(sends, t)
		}
	}
	if len(sends) >= otpMaxSends {
		s.store.startCounts[ch] = sends
		s.store.mu.Unlock()
		w.Header().Set("Retry-After", "3600")
		fail(w, 429, "rate_limited", "Too many codes requested")
		return
	}
	s.store.startCounts[ch] = append(sends, now)
	code := newOTP()
	s.store.otps[ch] = &otpEntry{CodeHash: tokenHash(ch + ":" + code), ExpiresAt: now.Add(otpTTL)}
	s.store.mu.Unlock()

	if s.cfg.Sender != nil {
		if err := s.cfg.Sender.Send(NormaliseContact(req.Contact), code); err != nil {
			log.Printf("otp send failed: %v", err) // never log the contact or the code
		}
	}
	if s.cfg.Env == "dev" {
		w.Header().Set("X-Dev-OTP", code)
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"}) // uniform: never reveals whether an account exists
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Contact      string `json:"contact"`
		OTP          string `json:"otp"`
		Jurisdiction string `json:"jurisdiction"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	jur := strings.ToUpper(strings.TrimSpace(req.Jurisdiction))
	if jur == "" {
		jur = "GB"
	}
	if !s.cfg.Jurisdictions[jur] {
		fail(w, 403, "jurisdiction_blocked", "TRYST is not available here")
		return
	}
	ch := contactHash(s.cfg.ContactPepper, req.Contact)
	now := s.cfg.Now()
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	e, ok := s.store.otps[ch]
	if !ok || now.After(e.ExpiresAt) || e.Attempts >= otpMaxAttempts {
		if ok && now.After(e.ExpiresAt) {
			delete(s.store.otps, ch)
		}
		fail(w, 422, "validation_failed", "That code is invalid or has expired")
		return
	}
	e.Attempts++
	if subtle.ConstantTimeCompare([]byte(e.CodeHash), []byte(tokenHash(ch+":"+strings.TrimSpace(req.OTP)))) != 1 {
		fail(w, 422, "validation_failed", "That code is invalid or has expired")
		return
	}
	delete(s.store.otps, ch)

	if existingID, exists := s.store.byContact[ch]; exists {
		id := s.store.get(existingID)
		// An OTP can never add a passkey to an account that already has one: that would make
		// the contact handle a login factor (FR-056). Members sign in with passkeys.
		if id.Sealed || len(id.Credentials) > 0 {
			fail(w, 409, "account_exists_sign_in", "You already have an account. Sign in with your passkey.")
			return
		}
		writeJSON(w, 200, s.issueSession(id, Onboarding, ""))
		return
	}
	handle := mustDecodeB64(randomToken(32)) // 32 random bytes; never derived from the contact
	id := &Identity{Handle: handle, ContactHash: ch, Tier: gate.V0, Jurisdiction: jur, CreatedAt: now, BirthYM: s.cfg.DevBirthYM,
		ShieldKey: s.shieldKeyForContact(req.Contact)}
	code := s.issueEmergencyCode(id)
	s.store.identities[id.ID()] = id
	s.store.dirty[id.ID()] = true
	s.store.byContact[ch] = id.ID()
	out := s.issueSession(id, Onboarding, "")
	out["emergency_code"] = code // shown once (FR-064)
	writeJSON(w, 201, out)
}

// ---------------------------------------------------------------- passkey registration

// canRegister: during onboarding (before the account is sealed), after a step-up (adding
// a device), or in the short session a completed recovery issues.
func (s *Server) canRegister(sess *Session, id *Identity) bool {
	return (sess.Kind == Onboarding && !id.Sealed) || (sess.Kind == Full && s.stepUpOK(sess)) || sess.Kind == RecoverySession
}

func (s *Server) handleRegisterBegin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Attachment string `json:"attachment"` // "platform" (default) or "cross-platform"
	}
	_ = decode(r, &req)
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	sess, th, ok := s.sessionFrom(r)
	if !ok {
		fail(w, 401, "auth_required", "Sign in required")
		return
	}
	id := s.store.get(sess.IdentityID)
	if !s.canRegister(sess, id) {
		fail(w, 403, "step_up_required", "Adding a device to an existing account needs both sign-in checks")
		return
	}
	active := 0
	for _, c := range id.Credentials {
		if !c.Revoked {
			active++
		}
	}
	if active >= maxOnboardingCreds {
		fail(w, 422, "validation_failed", "Too many passkeys")
		return
	}
	attach := protocol.Platform
	if req.Attachment == string(protocol.CrossPlatform) {
		attach = protocol.CrossPlatform
	}
	user := webauthnUser{id}
	excl := make([]protocol.CredentialDescriptor, 0, len(id.Credentials))
	for _, c := range user.WebAuthnCredentials() {
		excl = append(excl, c.Descriptor())
	}
	creation, data, err := s.wa.BeginRegistration(user,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			AuthenticatorAttachment: attach,
			ResidentKey:             protocol.ResidentKeyRequirementRequired,
			RequireResidentKey:      protocol.ResidentKeyRequired(),
			UserVerification:        protocol.VerificationRequired,
		}),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
		webauthn.WithExclusions(excl),
	)
	if err != nil {
		fail(w, 500, "validation_failed", "Could not start registration")
		return
	}
	s.store.regPending[th] = data
	writeJSON(w, 200, creation)
}

func (s *Server) handleRegisterFinish(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(body)
	if err != nil {
		fail(w, 422, "validation_failed", "Malformed passkey response")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	sess, th, ok := s.sessionFrom(r)
	if !ok {
		fail(w, 401, "auth_required", "Sign in required")
		return
	}
	id := s.store.get(sess.IdentityID)
	data, pending := s.store.regPending[th]
	if !pending || !s.canRegister(sess, id) {
		fail(w, 403, "step_up_required", "Registration not allowed")
		return
	}
	delete(s.store.regPending, th)
	cred, err := s.wa.CreateCredential(webauthnUser{id}, *data, parsed)
	if err != nil || !cred.Flags.UserVerified {
		fail(w, 422, "validation_failed", "Passkey could not be verified")
		return
	}
	surface, kind := surfaceForRegistration(r, parsed.AuthenticatorAttachment)
	first := len(id.Credentials) == 0
	id.Credentials = append(id.Credentials, &StoredCredential{Cred: *cred, Surface: surface, Kind: kind, CreatedAt: s.cfg.Now()})
	id.record(s.cfg.Now(), "passkey_added", string(surface))
	if !first && s.cfg.Notify != nil {
		s.cfg.Notify(id.ID(), "new_device", "/account") // masked notice to the member's other devices (03 §6.7)
	}
	writeJSON(w, 201, map[string]any{"registered": true, "surface": surface, "kind": kind, "passkeys": len(id.Credentials)})
}

// ---------------------------------------------------------------- phone enrolment during onboarding

func (s *Server) handleEnrolBegin(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	sess, _, ok := s.sessionFrom(r)
	if !ok {
		fail(w, 401, "auth_required", "Sign in required")
		return
	}
	id := s.store.get(sess.IdentityID)
	if !s.canRegister(sess, id) {
		fail(w, 403, "step_up_required", "Adding a device to an existing account needs both sign-in checks")
		return
	}
	tok := randomToken(24)
	exp := s.cfg.Now().Add(enrolTTL)
	s.store.enrols[tokenHash(tok)] = &enrolEntry{IdentityID: id.ID(), ExpiresAt: exp}
	writeJSON(w, 201, map[string]any{"enrol_token": tok, "enrol_path": "/enrol?t=" + tok, "expires_at": exp.UTC().Format(time.RFC3339)})
}

func (s *Server) handleEnrolRedeem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EnrolToken string `json:"enrol_token"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	th := tokenHash(req.EnrolToken)
	e, ok := s.store.enrols[th]
	delete(s.store.enrols, th) // single use
	if !ok || s.cfg.Now().After(e.ExpiresAt) {
		fail(w, 422, "validation_failed", "This link has expired")
		return
	}
	id := s.store.get(e.IdentityID)
	if id.Sealed {
		fail(w, 403, "step_up_required", "Adding a device to an existing account needs both sign-in checks")
		return
	}
	writeJSON(w, 200, s.issueSession(id, Onboarding, ""))
}

// ---------------------------------------------------------------- login: first factor (B1 or F1)

func (s *Server) handleLoginBegin(w http.ResponseWriter, _ *http.Request) {
	assertion, data, err := s.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		fail(w, 500, "auth_required", "Could not start sign-in")
		return
	}
	loginID := randomToken(24)
	s.store.mu.Lock()
	if !s.roomForLogin() {
		s.store.mu.Unlock()
		w.Header().Set("Retry-After", "60")
		fail(w, 503, "busy", "Sign-in is busy. Please try again in a minute.")
		return
	}
	s.store.logins[tokenHash(loginID)] = &LoginAttempt{Assertion: data, ExpiresAt: s.cfg.Now().Add(loginTTL)}
	s.store.mu.Unlock()
	writeJSON(w, 200, map[string]any{"login_id": loginID, "options": assertion})
}

type credentialEnvelope struct {
	LoginID    string          `json:"login_id"`
	Credential json.RawMessage `json:"credential"`
}

// loginFrom loads an unexpired attempt. Caller must hold the lock.
func (s *Server) loginFrom(loginID string) (*LoginAttempt, bool) {
	la, ok := s.store.logins[tokenHash(loginID)]
	if !ok || s.cfg.Now().After(la.ExpiresAt) {
		if ok {
			delete(s.store.logins, tokenHash(loginID))
		}
		return nil, false
	}
	return la, true
}

func findCred(id *Identity, credID []byte) *StoredCredential {
	for _, c := range id.Credentials {
		if !c.Revoked && bytes.Equal(c.Cred.ID, credID) {
			return c
		}
	}
	return nil
}

func (s *Server) handleLoginPasskey(w http.ResponseWriter, r *http.Request) {
	var env credentialEnvelope
	if err := decode(r, &env); err != nil {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(env.Credential)
	if err != nil {
		genericLoginFailure(w)
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	la, ok := s.loginFrom(env.LoginID)
	if !ok || la.Assertion == nil || la.Attempt != nil {
		fail(w, 400, "auth_required", "This sign-in has expired. Start again.")
		return
	}
	var owner *Identity
	handler := func(_, userHandle []byte) (webauthn.User, error) {
		id := s.store.identities[hex.EncodeToString(userHandle)] // marked for saving only if changed
		if id == nil {
			return nil, errors.New("unknown user")
		}
		owner = id
		return webauthnUser{id}, nil
	}
	_, cred, err := s.wa.ValidatePasskeyLogin(handler, *la.Assertion, parsed)
	la.Assertion = nil // single use
	if owner != nil && s.locked(owner) {
		genericLoginFailure(w)
		return
	}
	if err != nil || owner == nil || !cred.Flags.UserVerified || cred.Authenticator.CloneWarning {
		// Count a failure against the account only when the assertion names one of its
		// registered passkeys. A user handle alone (anyone who learns an account ID can put
		// it in a forged assertion) must not be able to lock the member out.
		if owner != nil && findCred(owner, parsed.RawID) != nil {
			s.recordFailure(owner)
		}
		genericLoginFailure(w)
		return
	}
	sc := findCred(owner, cred.ID)
	if sc == nil || (la.ExpectID != "" && owner.ID() != la.ExpectID) {
		genericLoginFailure(w)
		return
	}
	sc.Cred.Authenticator, sc.Cred.Flags = cred.Authenticator, cred.Flags
	s.store.dirty[owner.ID()] = true

	first := auth.F1
	if sc.Surface != auth.Desktop {
		first = auth.B1
	}
	la.IdentityID, la.FirstCredID = owner.ID(), sc.Cred.ID
	la.Attempt = auth.NewAttempt(sc.Surface, s.cfg.Now())
	if err := la.Attempt.Pass(first, s.cfg.Now()); err != nil {
		genericLoginFailure(w)
		return
	}
	writeJSON(w, 200, map[string]any{"state": "factor1_ok", "surface": sc.Surface, "required_factors": factorsFor(sc.Surface), "next_factor": string(auth.RequiredFactors(sc.Surface)[1])})
}

// finish issues the full session once both factors passed and seals the account.
func (s *Server) finish(w http.ResponseWriter, la *LoginAttempt) {
	id := s.store.get(la.IdentityID)
	if !la.Attempt.Complete() {
		genericLoginFailure(w)
		return
	}
	if la.StepUpFor != "" {
		s.finishStepUp(w, la)
		return
	}
	if id.Locked {
		fail(w, 403, "account_locked", "This account is locked. Recover it to unlock it.")
		return
	}
	if id.Refused != "" {
		fail(w, 403, "account_refused", "This account can't be used. TRYST is for adults only, and each person may hold one account.")
		return
	}
	// Tier is not raised here: a full session proves the account holder, not age. V1/V2 come
	// from the assurance service (02 §3.2).
	id.Sealed, id.Failures = true, 0
	id.record(s.cfg.Now(), "login_ok", string(la.Attempt.Surface))
	writeJSON(w, 200, s.issueSession(id, Full, la.Attempt.Surface, la.FirstCredID, la.SecondCredID))
}

// ---------------------------------------------------------------- mobile second factor: B2 liveness

// livenessHosted is how long a sign-in waits for the hosted face check once it has started.
const livenessHosted = 10 * time.Minute

// handleLoginLivenessBegin opens the provider's hosted face check for a phone sign-in or
// step-up and returns its address. The provider's session stays on the server.
func (s *Server) handleLoginLivenessBegin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LoginID string `json:"login_id"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	s.store.mu.Lock()
	la, ok := s.loginFrom(req.LoginID)
	if !ok || la.Attempt == nil || la.Attempt.Surface == auth.Desktop || la.Attempt.Complete() {
		s.store.mu.Unlock()
		fail(w, 400, "auth_required", "This sign-in has expired. Start again.")
		return
	}
	identityID := la.IdentityID
	verified := s.faceVerified(identityID)
	s.store.mu.Unlock()
	if verified && !s.biometricConsent(identityID) {
		faceConsentWithdrawn(w)
		return
	}
	starter, ok := s.cfg.Liveness.(LivenessStarter)
	if !ok {
		fail(w, 503, "liveness_unavailable", "Live face check is unavailable. Please try again later.")
		return
	}
	ref, url, err := starter.Start(r.Context(), identityID, s.cfg.LivenessReturnURL)
	if err != nil || ref == "" || url == "" {
		log.Printf("liveness start: %v", err)
		fail(w, 503, "liveness_unavailable", "Live face check is unavailable. Please try again later.")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	la.LivenessRef = ref
	until := s.cfg.Now().Add(livenessHosted)
	if la.ExpiresAt.Before(until) {
		la.ExpiresAt = until
	}
	if la.Attempt != nil {
		la.Attempt.ExtendTo(until) // the factor deadline matches the sign-in's
	}
	writeJSON(w, 200, map[string]any{"url": url})
}

func (s *Server) handleLoginLiveness(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LoginID string `json:"login_id"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	s.store.mu.Lock()
	la, ok := s.loginFrom(req.LoginID)
	if !ok || la.Attempt == nil || la.Attempt.Surface == auth.Desktop || la.Attempt.Complete() {
		s.store.mu.Unlock()
		fail(w, 400, "auth_required", "This sign-in has expired. Start again.")
		return
	}
	identityID, ref := la.IdentityID, la.LivenessRef
	verified := s.faceVerified(identityID)
	s.store.mu.Unlock()
	if ref == "" {
		fail(w, 409, "liveness_not_started", "Start the live check first.")
		return
	}
	if verified && !s.biometricConsent(identityID) {
		faceConsentWithdrawn(w)
		return
	}

	match, err := s.cfg.Liveness.Verify(context.Background(), identityID, ref)

	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if err != nil {
		// The provider couldn't answer (down, timed out). That says nothing about the
		// member, so it isn't a failed sign-in; the same capture can be checked again.
		if !errors.Is(err, ErrLivenessUnavailable) {
			log.Printf("liveness verify: %v", err)
		}
		fail(w, 503, "liveness_unavailable", "Live face check is unavailable. Please try again later.")
		return
	}
	id := s.store.get(identityID)
	la.LivenessRef = "" // each provider session is checked once
	if !match {
		s.recordFailure(id)
		genericLoginFailure(w)
		return
	}
	if err := la.Attempt.Pass(auth.B2, s.cfg.Now()); err != nil {
		genericLoginFailure(w)
		return
	}
	s.finish(w, la)
}

// ---------------------------------------------------------------- desktop second factor: F2

func (s *Server) handleCrossDeviceBegin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LoginID string `json:"login_id"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	la, ok := s.loginFrom(req.LoginID)
	if !ok || la.Attempt == nil || la.Attempt.Surface != auth.Desktop || la.Attempt.Complete() {
		fail(w, 400, "auth_required", "This sign-in has expired. Start again.")
		return
	}
	qr := randomToken(24)
	la.QRToken = tokenHash(qr)
	exp := s.cfg.Now().Add(qrTTL)
	s.store.approvals[tokenHash(qr)] = &approvalEntry{LoginID: tokenHash(req.LoginID), ExpiresAt: exp}
	writeJSON(w, 200, map[string]any{"qr_token": qr, "approve_path": "/approve?qr=" + qr, "expires_at": exp.UTC().Format(time.RFC3339)})
}

// handleCrossDeviceStatus is polled by the desktop. It requires the login_id as well as the QR
// token, so someone who only photographs the QR code cannot collect the session.
func (s *Server) handleCrossDeviceStatus(w http.ResponseWriter, r *http.Request) {
	qr, loginID := r.PathValue("qr"), r.Header.Get("X-Login-Id")
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	la, ok := s.loginFrom(loginID)
	if !ok || la.QRToken == "" || subtle.ConstantTimeCompare([]byte(la.QRToken), []byte(tokenHash(qr))) != 1 {
		fail(w, 404, "not_found", "Not found")
		return
	}
	switch {
	case la.Denied:
		fail(w, 401, "auth_required", "Sign-in was declined on your phone.")
	case la.Approved && !la.Delivered:
		la.Delivered = true
		s.finish(w, la)
	case la.Delivered:
		fail(w, 404, "not_found", "Not found")
	default:
		writeJSON(w, 200, map[string]string{"state": "approval_pending"})
	}
}

func (s *Server) mobileCreds(id *Identity) []protocol.CredentialDescriptor {
	var out []protocol.CredentialDescriptor
	for _, c := range id.Credentials {
		if !c.Revoked && c.Surface != auth.Desktop {
			out = append(out, c.Cred.Descriptor())
		}
	}
	return out
}

func (s *Server) handleApprovalBegin(w http.ResponseWriter, r *http.Request) {
	qr := r.PathValue("qr")
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	ap, ok := s.store.approvals[tokenHash(qr)]
	if !ok || s.cfg.Now().After(ap.ExpiresAt) {
		fail(w, 404, "not_found", "This code has expired")
		return
	}
	la := s.store.logins[ap.LoginID]
	if la == nil || la.Attempt == nil {
		fail(w, 404, "not_found", "This code has expired")
		return
	}
	id := s.store.get(la.IdentityID)
	allowed := s.mobileCreds(id)
	if len(allowed) == 0 {
		fail(w, 422, "validation_failed", "No registered phone. Use your second security key instead.")
		return
	}
	assertion, data, err := s.wa.BeginLogin(webauthnUser{id}, webauthn.WithAllowedCredentials(allowed), webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		fail(w, 500, "auth_required", "Could not start approval")
		return
	}
	ap.Assertion = data
	writeJSON(w, 200, map[string]any{"options": assertion})
}

func (s *Server) handleApprovalFinish(w http.ResponseWriter, r *http.Request) {
	qr := r.PathValue("qr")
	var req struct {
		Decision   string          `json:"decision"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := decode(r, &req); err != nil || (req.Decision != "approve" && req.Decision != "deny") {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(req.Credential)
	if err != nil {
		fail(w, 422, "validation_failed", "Malformed passkey response")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	ap, ok := s.store.approvals[tokenHash(qr)]
	if !ok || ap.Assertion == nil || s.cfg.Now().After(ap.ExpiresAt) {
		fail(w, 404, "not_found", "This code has expired")
		return
	}
	data := ap.Assertion
	delete(s.store.approvals, tokenHash(qr)) // single use
	la := s.store.logins[ap.LoginID]
	if la == nil || la.Attempt == nil {
		fail(w, 404, "not_found", "This code has expired")
		return
	}
	id := s.store.get(la.IdentityID)
	cred, err := s.wa.ValidateLogin(webauthnUser{id}, *data, parsed)
	if err != nil || !cred.Flags.UserVerified || cred.Authenticator.CloneWarning {
		s.recordFailure(id)
		fail(w, 401, "auth_required", "Approval could not be verified")
		return
	}
	sc := findCred(id, cred.ID)
	if sc == nil || sc.Surface == auth.Desktop {
		fail(w, 401, "auth_required", "Approve from your registered phone")
		return
	}
	sc.Cred.Authenticator, sc.Cred.Flags = cred.Authenticator, cred.Flags
	s.store.dirty[id.ID()] = true
	if req.Decision == "deny" {
		la.Denied = true
		writeJSON(w, 200, map[string]string{"state": "denied"})
		return
	}
	if err := la.Attempt.Pass(auth.F2, s.cfg.Now()); err != nil {
		fail(w, 401, "auth_required", "This sign-in has expired")
		return
	}
	la.Approved, la.SecondCredID = true, sc.Cred.ID
	writeJSON(w, 200, map[string]string{"state": "approved"})
}

func (s *Server) handleSecondKeyBegin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LoginID string `json:"login_id"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	la, ok := s.loginFrom(req.LoginID)
	if !ok || la.Attempt == nil || la.Attempt.Surface != auth.Desktop || la.Attempt.Complete() {
		fail(w, 400, "auth_required", "This sign-in has expired. Start again.")
		return
	}
	id := s.store.get(la.IdentityID)
	var allowed []protocol.CredentialDescriptor
	for _, c := range id.Credentials {
		if !c.Revoked && c.Kind == KindRoamingKey && !bytes.Equal(c.Cred.ID, la.FirstCredID) {
			allowed = append(allowed, c.Cred.Descriptor())
		}
	}
	if len(allowed) == 0 {
		fail(w, 422, "validation_failed", "No second security key registered. Approve on your phone instead.")
		return
	}
	assertion, data, err := s.wa.BeginLogin(webauthnUser{id}, webauthn.WithAllowedCredentials(allowed), webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		fail(w, 500, "auth_required", "Could not start")
		return
	}
	la.Assertion = data
	writeJSON(w, 200, map[string]any{"options": assertion})
}

func (s *Server) handleSecondKeyFinish(w http.ResponseWriter, r *http.Request) {
	var env credentialEnvelope
	if err := decode(r, &env); err != nil {
		fail(w, 422, "validation_failed", "Malformed request")
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(env.Credential)
	if err != nil {
		genericLoginFailure(w)
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	la, ok := s.loginFrom(env.LoginID)
	if !ok || la.Attempt == nil || la.Assertion == nil || la.Attempt.Surface != auth.Desktop {
		fail(w, 400, "auth_required", "This sign-in has expired. Start again.")
		return
	}
	data := la.Assertion
	la.Assertion = nil
	id := s.store.get(la.IdentityID)
	cred, err := s.wa.ValidateLogin(webauthnUser{id}, *data, parsed)
	if err != nil || !cred.Flags.UserVerified || cred.Authenticator.CloneWarning || bytes.Equal(cred.ID, la.FirstCredID) {
		s.recordFailure(id)
		genericLoginFailure(w)
		return
	}
	sc := findCred(id, cred.ID)
	if sc == nil || sc.Kind != KindRoamingKey {
		genericLoginFailure(w)
		return
	}
	sc.Cred.Authenticator, sc.Cred.Flags = cred.Authenticator, cred.Flags
	if err := la.Attempt.Pass(auth.F2, s.cfg.Now()); err != nil {
		genericLoginFailure(w)
		return
	}
	la.SecondCredID = sc.Cred.ID
	s.finish(w, la)
}

// ---------------------------------------------------------------- session endpoints

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	sess, _, ok := s.sessionFrom(r)
	if !ok {
		fail(w, 401, "auth_required", "Sign in required")
		return
	}
	id := s.store.get(sess.IdentityID)
	active := 0
	for _, c := range id.Credentials {
		if !c.Revoked {
			active++
		}
	}
	writeJSON(w, 200, map[string]any{
		"session_kind": sess.Kind, "surface": sess.Surface, "tier": id.Tier.String(),
		"passkeys": active, "expires_at": sess.ExpiresAt.UTC().Format(time.RFC3339),
		"step_up": s.stepUpOK(sess), "recovery_pending": s.recoveryPending(id.ID()),
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if _, th, ok := s.sessionFrom(r); ok {
		delete(s.store.sessions, th)
		s.store.sessDirty[th] = nil
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleBurn signs the member out everywhere. It is never gated by step-up (02 §3.3); the
// client wipes its local data.
func (s *Server) handleBurn(w http.ResponseWriter, r *http.Request) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	sess, _, ok := s.sessionFrom(r)
	if !ok {
		w.WriteHeader(http.StatusNoContent) // uniform: nothing to reveal
		return
	}
	s.revokeAll(sess.IdentityID)
	s.store.get(sess.IdentityID).record(s.cfg.Now(), "burn", "")
	w.WriteHeader(http.StatusNoContent)
}

// handleSecurity returns the member's own sign-in activity as daily counts for the security
// charts (FR-081). Only full sessions may read it.
func (s *Server) handleSecurity(w http.ResponseWriter, r *http.Request) {
	days := 30
	switch r.URL.Query().Get("days") {
	case "7":
		days = 7
	case "90":
		days = 90
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	sess, _, ok := s.sessionFrom(r)
	if !ok || sess.Kind != Full {
		fail(w, 401, "auth_required", "Sign in required")
		return
	}
	id := s.store.get(sess.IdentityID)
	now := s.cfg.Now().UTC()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
	type day struct {
		Date     string `json:"date"`
		Phone    int    `json:"phone"`
		Computer int    `json:"computer"`
		Failed   int    `json:"failed"`
	}
	series := make([]day, days)
	for i := range series {
		series[i].Date = start.AddDate(0, 0, i).Format("2006-01-02")
	}
	totals := map[string]int{}
	for _, e := range id.Events {
		at := e.At.UTC()
		if at.Before(start) {
			continue
		}
		idx := int(at.Sub(start).Hours() / 24)
		if idx < 0 || idx >= days {
			continue
		}
		switch {
		case e.Kind == "login_ok" && e.Surface == "desktop":
			series[idx].Computer++
		case e.Kind == "login_ok":
			series[idx].Phone++
		case e.Kind == "login_failed":
			series[idx].Failed++
		}
		totals[e.Kind]++
	}
	active := 0
	for _, other := range s.store.sessions {
		if other.IdentityID == id.ID() && other.Kind == Full && now.Before(other.ExpiresAt) {
			active++
		}
	}
	passkeys := map[string]int{}
	for _, c := range id.Credentials {
		if !c.Revoked {
			passkeys[c.Kind]++
		}
	}
	writeJSON(w, 200, map[string]any{
		"days": days, "series": series, "totals": totals,
		"active_sessions": active, "passkeys": passkeys,
		"locked": s.locked(id),
	})
}
