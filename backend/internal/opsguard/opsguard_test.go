package opsguard

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAllowed(t *testing.T) {
	cases := []struct {
		name, method string
		hdr          map[string]string
		want         bool
	}{
		{"get from anywhere", "GET", map[string]string{"Sec-Fetch-Site": "cross-site"}, true},
		{"console json", "POST", map[string]string{"Sec-Fetch-Site": "same-origin", "Content-Type": "application/json; charset=utf-8", "Origin": "https://ops.example.com"}, true},
		{"script client", "POST", map[string]string{"Content-Type": "application/json"}, true},
		{"no body", "POST", nil, true},
		{"cross-site fetch", "POST", map[string]string{"Sec-Fetch-Site": "cross-site", "Content-Type": "application/json"}, false},
		{"same-site sibling", "DELETE", map[string]string{"Sec-Fetch-Site": "same-site"}, false},
		{"form post", "POST", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, false},
		{"text plain", "PUT", map[string]string{"Content-Type": "text/plain"}, false},
		{"foreign origin", "POST", map[string]string{"Origin": "https://evil.example"}, false},
		{"null origin", "POST", map[string]string{"Origin": "null"}, false},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, "https://ops.example.com/ops/v1/cases", nil)
		for k, v := range c.hdr {
			r.Header.Set(k, v)
		}
		if got := Allowed(r); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
	r := httptest.NewRequest("POST", "http://safety:8082/ops/v1/cases", nil)
	r.Header.Set("Origin", "https://ops.example.com")
	r.Header.Set("X-Forwarded-Host", "ops.example.com")
	if !Allowed(r) {
		t.Error("forwarded host not honoured")
	}
}

func TestRefuseFrom(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	h := RefuseFrom("172.30.3.10", ok)
	for _, c := range []struct {
		addr, path string
		want       int
	}{{"172.30.3.10:5555", "/ops/v1/vouchers", 403}, {"172.30.3.10:5555", "/internal/v1/growth", 200}, {"172.30.2.21:5555", "/ops/v1/vouchers", 200}} {
		r := httptest.NewRequest("POST", c.path, nil)
		r.RemoteAddr = c.addr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s %s: %d", c.addr, c.path, w.Code)
		}
	}
}
