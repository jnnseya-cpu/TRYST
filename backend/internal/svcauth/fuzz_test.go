package svcauth

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// FuzzForgedCallsNeverPass: whatever an attacker puts in the caller, timestamp, signature,
// method, path and body, an unsigned or mis-signed call never reaches the handler (D-75).
func FuzzForgedCallsNeverPass(f *testing.F) {
	now := time.Now()
	f.Add("safety", strconv.FormatInt(now.Unix(), 10), "deadbeef", "GET", "/internal/v1/ping", []byte(""))
	f.Add("growth", "0", "", "POST", "/internal/v1/erase", []byte(`{"account":"acc-1"}`))
	f.Add("", "-1", "zz", "DELETE", "/%00", []byte{0xff})
	secret := bytes.Repeat([]byte{7}, 32)
	f.Fuzz(func(t *testing.T, caller, ts, sig, method, path string, body []byte) {
		reached := false
		v := &Verifier{Secrets: map[string][]byte{"safety": secret, "growth": secret}, Now: func() time.Time { return now }}
		h := v.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
		if !validMethod(method) || path == "" || path[0] != '/' {
			return
		}
		r, err := http.NewRequestWithContext(context.Background(), method, "http://x"+path, bytes.NewReader(body))
		if err != nil {
			return
		}
		r.Header.Set(headerCaller, caller)
		r.Header.Set(headerTime, ts)
		r.Header.Set(headerSig, sig)
		h.ServeHTTP(httptest.NewRecorder(), r)
		if reached && sig != digest(secret, caller, ts, r.Header.Get(headerNonce), method, r.URL.RequestURI(), body) {
			t.Fatalf("a forged call reached the handler: caller=%q ts=%q", caller, ts)
		}
	})
}

func validMethod(m string) bool {
	switch m {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
		return true
	}
	return false
}
