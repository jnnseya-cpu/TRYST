// Package identity is the TRYST identity service: sign-up, passkey registration and
// account-holder-only two-factor login (docs/spec/02_Shared_Contracts.md §3.3; 03 §6.7;
// FR-056..FR-062, D-16).
//
// Storage is behind Store so the in-memory implementation used here can be replaced by the
// IDENTITY-DB (PostgreSQL) adapter without touching the handlers.
package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/jnnseya-cpu/tryst/backend/internal/auth"
	"github.com/jnnseya-cpu/tryst/backend/internal/gate"
)

// Credential kinds (02 §4.1 authenticator.kind).
const (
	KindPlatformBiometric = "platform_biometric" // native, attested biometric-only (not reachable from web)
	KindPlatformUV        = "platform_uv"        // web platform authenticator with user verification
	KindRoamingKey        = "roaming_key"        // FIDO2 security key
)

// StoredCredential is one registered passkey.
type StoredCredential struct {
	Cred      webauthn.Credential
	Surface   auth.Surface
	Kind      string
	CreatedAt time.Time
	Revoked   bool
}

// Identity is an account. It holds no name, no contact in clear and no biometric data.
type Identity struct {
	Handle       []byte // WebAuthn user handle: 32 random bytes
	ContactHash  string // HMAC(pepper, normalised contact)
	Tier         gate.Tier
	Jurisdiction string
	Sealed       bool // true after the first full two-factor login; device adds then need step-up
	Credentials  []*StoredCredential
	Failures     int
	LockedUntil  time.Time
	CreatedAt    time.Time
	Events       []AuthEvent // own security activity, kept 90 days (NFR-11)
	BirthYM      string      // "YYYY-MM" from the ID document at V2; the day is never stored (D-37)
	// Assurance (02 §3.1, D-61). AnchorDoc is a one-way code of the ID document (never the
	// number), kept to stop a second account on the same document and to match recovery.
	AnchorDoc      string    `json:",omitempty"`
	LivenessAt     time.Time `json:",omitempty"`
	AgeCheckedAt   time.Time `json:",omitempty"`
	ConductAt      time.Time `json:",omitempty"` // conduct declaration (ToS 3.5) accepted
	ConductVersion string    `json:",omitempty"`
	Refused        string    `json:",omitempty"` // under_18 | not_eligible: the account can't be used
	// Emergency lock (FR-064): keyed hash of the one-time code; Locked until recovery.
	EmergencyHash string `json:",omitempty"`
	Locked        bool   `json:",omitempty"`
	// ShieldKey is the keyed value of the account's own contact for partner-shield matches.
	ShieldKey string `json:",omitempty"`
}

// AuthEvent is one security event on the member's own account (02 §4.1 auth_event). It holds
// no IP, location or device fingerprint: only what the member's own security view needs.
type AuthEvent struct {
	At      time.Time
	Kind    string // login_ok | login_failed | passkey_added | burn
	Surface string // mobile_pwa | mobile_app | desktop | ""
}

const eventRetention = 90 * 24 * time.Hour

// record appends an event and drops anything older than the retention window. Caller holds
// the store lock.
func (i *Identity) record(now time.Time, kind, surface string) {
	cut := now.Add(-eventRetention)
	kept := i.Events[:0]
	for _, e := range i.Events {
		if e.At.After(cut) {
			kept = append(kept, e)
		}
	}
	i.Events = append(kept, AuthEvent{At: now, Kind: kind, Surface: surface})
}

// ID is the hex form of the handle.
func (i *Identity) ID() string { return hex.EncodeToString(i.Handle) }

// webauthnUser adapts Identity to webauthn.User. Names are neutral: they appear in the
// device's passkey manager, so they must not reveal anything (A1).
type webauthnUser struct{ id *Identity }

func (u webauthnUser) WebAuthnID() []byte          { return u.id.Handle }
func (u webauthnUser) WebAuthnName() string        { return "member" }
func (u webauthnUser) WebAuthnDisplayName() string { return "Member" }
func (u webauthnUser) WebAuthnCredentials() []webauthn.Credential {
	out := make([]webauthn.Credential, 0, len(u.id.Credentials))
	for _, c := range u.id.Credentials {
		if !c.Revoked {
			out = append(out, c.Cred)
		}
	}
	return out
}

// SessionKind distinguishes onboarding sessions (sign-up device only, may register passkeys)
// from full sessions issued after two-factor login.
type SessionKind string

const (
	Onboarding SessionKind = "onboarding"
	Full       SessionKind = "full"
	// RecoverySession may only register a new passkey, after a completed recovery.
	RecoverySession SessionKind = "recovery"
)

// Session is server-side; only the SHA-256 of the bearer token is stored.
type Session struct {
	IdentityID string
	Kind       SessionKind
	Surface    auth.Surface
	ExpiresAt  time.Time
	IdleFor    time.Duration
	LastSeen   time.Time
	// StepUpUntil: both sign-in checks were repeated in this session; sensitive actions
	// are allowed until then (5 minutes, 02 §3.3).
	StepUpUntil time.Time `json:",omitempty"`
	// Creds are the hex IDs of the passkeys that signed this session in (the first factor
	// and, on a computer, the approving phone or second key). Revoking one of them ends it.
	Creds []string `json:",omitempty"`
	// seenSaved is when LastSeen was last written to storage (throttled; not stored).
	seenSaved time.Time
}

// LoginAttempt is an in-flight two-factor login.
type LoginAttempt struct {
	// StepUpFor is the session (token hash) being stepped up; ExpectID its identity.
	StepUpFor   string
	ExpectID    string
	IdentityID  string
	Attempt     *auth.Attempt
	FirstCredID []byte
	// SecondCredID is the phone or second key that completed a computer sign-in.
	SecondCredID []byte
	Assertion    *webauthn.SessionData // pending ceremony (first or second key)
	QRToken      string
	LivenessRef  string // provider session for the face check (B2), set by liveness/begin
	Approved     bool
	Denied       bool
	Delivered    bool
	ExpiresAt    time.Time
}

type otpEntry struct {
	CodeHash  string
	Attempts  int
	ExpiresAt time.Time
}

type enrolEntry struct {
	IdentityID string
	ExpiresAt  time.Time
}

type approvalEntry struct {
	LoginID   string
	Assertion *webauthn.SessionData
	ExpiresAt time.Time
}

// Store is the persistence boundary.
type Store struct {
	mu          sync.Mutex
	identities  map[string]*Identity // by ID
	byContact   map[string]string    // contact hash -> ID
	sessions    map[string]*Session  // token hash -> session
	regPending  map[string]*webauthn.SessionData
	logins      map[string]*LoginAttempt
	otps        map[string]*otpEntry // contact hash -> otp
	enrols      map[string]*enrolEntry
	approvals   map[string]*approvalEntry // qr token -> approval
	startCounts map[string][]time.Time    // contact hash -> recent OTP sends

	// Write-through persistence (D-50): identities and sessions touched by a request are
	// saved when it finishes. Pending logins, OTPs and approvals are short-lived and stay
	// in memory.
	dirty     map[string]bool     // identity IDs to save
	sessDirty map[string]*Session // token hash -> session to save (nil = delete)
	// revoked lists accounts whose sessions were all ended during the request; the
	// OnSessionsRevoked hook runs for each once the lock is released.
	revoked map[string]bool
}

// get returns an identity and marks it to be saved after the request.
func (st *Store) get(id string) *Identity {
	if i, ok := st.identities[id]; ok {
		st.dirty[id] = true
		return i
	}
	return nil
}

func NewStore() *Store {
	return &Store{
		identities: map[string]*Identity{}, byContact: map[string]string{}, sessions: map[string]*Session{},
		regPending: map[string]*webauthn.SessionData{}, logins: map[string]*LoginAttempt{}, otps: map[string]*otpEntry{},
		enrols: map[string]*enrolEntry{}, approvals: map[string]*approvalEntry{}, startCounts: map[string][]time.Time{},
		dirty: map[string]bool{}, sessDirty: map[string]*Session{}, revoked: map[string]bool{},
	}
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand failure is unrecoverable
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func tokenHash(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}

func mustDecodeB64(s string) []byte {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}
