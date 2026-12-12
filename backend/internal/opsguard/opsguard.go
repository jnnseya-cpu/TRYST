// Package opsguard refuses cross-site requests to the staff console's ops API (D-76).
//
// The console sits behind the sign-in proxy, whose session cookie a browser attaches to
// any request to the console host, including one a hostile page starts. Such a page can
// send a form or a no-cors fetch, but not a JSON body, and the browser marks it with
// Sec-Fetch-Site and Origin. So a state-changing ops request must come from the console
// itself (or from a non-browser client, which sends neither header) and, when it carries
// a body type, must be JSON.
package opsguard

import (
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Allowed reports whether r may change state. Reads (GET, HEAD, OPTIONS) always may.
func Allowed(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || u.Host == "" || !sameHost(u.Host, r) {
			return false
		}
	}
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || mt != "application/json" {
			return false
		}
	}
	return true
}

// sameHost compares an Origin host with the host the browser addressed. Behind the
// console's own proxy that is X-Forwarded-Host; a forged one only matters for a request
// the sender makes directly, which isn't cross-site.
func sameHost(origin string, r *http.Request) bool {
	for _, h := range []string{r.Header.Get("X-Forwarded-Host"), r.Host} {
		for _, part := range strings.Split(h, ",") {
			if p := strings.TrimSpace(part); p != "" && strings.EqualFold(p, origin) {
				return true
			}
		}
	}
	return false
}

// Wrap refuses disallowed requests to /ops/ paths with 403 before they reach next.
// Other paths (member API, service-to-service calls) pass through untouched.
func Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/ops/") && !Allowed(r) {
			Refuse(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Refuse writes the standard refusal.
func Refuse(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`{"type":"about:blank","title":"This request has to come from the staff console.","status":403,"code":"cross_site_refused"}`))
}

// RefuseFrom refuses /ops/ requests whose direct peer is one of addrs (a comma-separated
// list of IPs). The growth service sees staff tokens on its own console calls; this stops it
// replaying them to another service's ops endpoints (D-76).
func RefuseFrom(addrs string, next http.Handler) http.Handler {
	deny := map[string]bool{}
	for _, a := range strings.Split(addrs, ",") {
		if a = strings.TrimSpace(a); a != "" {
			deny[a] = true
		}
	}
	if len(deny) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		if strings.HasPrefix(r.URL.Path, "/ops/") && deny[host] {
			Refuse(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
