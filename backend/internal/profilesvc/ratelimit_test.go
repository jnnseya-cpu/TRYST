package profilesvc

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jnnseya-cpu/tryst/backend/internal/gate"
	"github.com/jnnseya-cpu/tryst/backend/internal/identity"
)

func TestAccountLimit(t *testing.T) {
	auth := multiAuth{"ana": {ID: "acc-ana", Tier: gate.V2}, "ben": {ID: "acc-ben", Tier: gate.V2}}
	l := NewAccountLimit(auth, 10)
	now := time.Date(2026, 10, 11, 20, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	h := l.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	hitPath := func(who, path string) int {
		r := httptest.NewRequest("GET", path, nil)
		if who != "" {
			r.Header.Set("Authorization", "Bearer "+who)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	hit := func(who string) int { return hitPath(who, "/v1/slate") }
	for i := 0; i < 10; i++ {
		if hit("ana") != 204 {
			t.Fatalf("request %d limited", i)
		}
	}
	if hit("ana") != 429 {
		t.Fatal("11th request in a minute allowed")
	}
	if hitPath("ana", "/v1/safety/panic") != 204 || hitPath("ana", "/v1/meets/mt_1/checkin") != 204 {
		t.Fatal("panic or check-in throttled")
	}
	if hit("ben") != 204 || hit("") != 204 {
		t.Fatal("limit leaked across accounts or onto unauthenticated requests")
	}
	now = now.Add(30 * time.Second)
	if hit("ana") != 204 {
		t.Fatal("bucket didn't refill")
	}
	_ = identity.Account{}
}
