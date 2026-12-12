package profilesvc

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// AccountLimit is a per-account request limit for the member APIs mounted beside identity
// (profile, commerce, notices), whose own handlers have none. It is a token bucket: perMin
// requests a minute on average, with bursts up to perMin. Requests that don't authenticate
// pass through untouched: those handlers refuse them anyway, and signed webhooks must never
// be throttled by account. Identity's per-address limit still applies in front.
type AccountLimit struct {
	auth    Authenticator
	perMin  float64
	now     func() time.Time
	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

const (
	DefaultAccountPerMin = 300
	maxBuckets           = 200_000
)

// NewAccountLimit returns a limiter; perMin <= 0 means DefaultAccountPerMin.
func NewAccountLimit(auth Authenticator, perMin int) *AccountLimit {
	if perMin <= 0 {
		perMin = DefaultAccountPerMin
	}
	return &AccountLimit{auth: auth, perMin: float64(perMin), now: time.Now, buckets: map[string]*bucket{}}
}

// Allow takes one request from the account's bucket.
func (l *AccountLimit) Allow(account string) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[account]
	if b == nil {
		if len(l.buckets) >= maxBuckets {
			l.sweep(now)
		}
		b = &bucket{tokens: l.perMin, last: now}
		l.buckets[account] = b
	}
	b.tokens += now.Sub(b.last).Minutes() * l.perMin
	if b.tokens > l.perMin {
		b.tokens = l.perMin
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// sweep drops buckets that have refilled (nothing to remember). Caller holds l.mu.
func (l *AccountLimit) sweep(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.last) >= time.Minute {
			delete(l.buckets, k)
		}
	}
}

// Wrap puts the limit in front of h.
func (l *AccountLimit) Wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Panic and check-ins are never throttled: they have their own limits (one
		// emergency dispatch per 10 minutes; wrong PINs escalate as duress).
		if p := r.URL.Path; strings.HasPrefix(p, "/v1/safety/") || (strings.HasPrefix(p, "/v1/meets/") && strings.HasSuffix(p, "/checkin")) {
			h.ServeHTTP(w, r)
			return
		}
		if acc, ok := l.auth.Authenticate(r); ok && !l.Allow(acc.ID) {
			w.Header().Set("Retry-After", "60")
			fail(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Try again in a minute.")
			return
		}
		h.ServeHTTP(w, r)
	})
}
