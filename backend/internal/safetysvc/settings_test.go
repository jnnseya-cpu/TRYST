package safetysvc

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jnnseya-cpu/tryst/backend/internal/store"
	"github.com/jnnseya-cpu/tryst/backend/internal/vendorkeys"
)

// Vendor keys: leads only, checked before storing, write-only, and audited by name only.
func TestVendorKeysAreLeadOnlyWriteOnlyAndAudited(t *testing.T) {
	g := newRig(t, store.NewMemory())
	keys := &vendorkeys.Memory{}
	g.svc.Settings = keys

	if w, _ := g.do("GET", "/ops/v1/settings/vendor-keys", "", tokMod1, nil); w.Code != 403 {
		t.Fatalf("moderator saw vendor keys: %d", w.Code)
	}
	if w, _ := g.do("PUT", "/ops/v1/settings/vendor-keys/ARC_SECRET", "", tokMod1, map[string]any{"value": "a-moderator-secret-123"}); w.Code != 403 {
		t.Fatalf("moderator set a key: %d", w.Code)
	}

	_, out := g.do("GET", "/ops/v1/settings/vendor-keys", "", tokLead, nil)
	if out["launch_ready"] != false {
		t.Fatal("ready with nothing set")
	}

	// Checked before storing: nothing invalid ever reaches the store.
	for name, bad := range map[string]string{"ARC_URL": "http://arc.example", "STRIPE_SECRET_KEY": "pk_live_publishable",
		"ASSURANCE_CALLBACK_SECRET": "too-short", "OTP_EMAIL_FROM": "TRYST <hello@example.org>", "ASSURANCE_CERTS": `["yoti"]`} {
		if w, _ := g.do("PUT", "/ops/v1/settings/vendor-keys/"+name, "", tokLead, map[string]any{"value": bad}); w.Code != 422 {
			t.Fatalf("%s accepted %q: %d", name, bad, w.Code)
		}
	}
	if w, _ := g.do("PUT", "/ops/v1/settings/vendor-keys/DATA_KEK", "", tokLead, map[string]any{"value": "00112233445566778899aabbccddeeff"}); w.Code != 404 {
		t.Fatalf("internal key settable from the console: %d", w.Code)
	}
	if len(keys.Values) != 0 {
		t.Fatalf("invalid values stored: %v", keys.Values)
	}

	const secret = "arc-signing-secret-do-not-show"
	w, _ := g.do("PUT", "/ops/v1/settings/vendor-keys/ARC_SECRET", "", tokLead, map[string]any{"value": "  " + secret + "\n"})
	if w.Code != 200 || keys.Values["ARC_SECRET"] != secret {
		t.Fatalf("set: %d %q", w.Code, keys.Values["ARC_SECRET"])
	}
	w, _ = g.do("GET", "/ops/v1/settings/vendor-keys", "", tokLead, nil)
	if strings.Contains(w.Body.String(), secret) {
		t.Fatal("a stored value was returned")
	}
	var view struct {
		Groups []struct {
			Key      string `json:"key"`
			Settings []struct {
				Name string `json:"name"`
				Set  bool   `json:"set"`
			} `json:"settings"`
		} `json:"groups"`
	}
	json.Unmarshal(w.Body.Bytes(), &view)
	found := false
	for _, gr := range view.Groups {
		for _, st := range gr.Settings {
			if st.Name == "ARC_SECRET" && st.Set {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("ARC_SECRET not shown as set")
	}

	if w, _ := g.do("POST", "/ops/v1/settings/vendor-keys/apply", "", tokLead, nil); w.Code != 202 || keys.Applied != 1 {
		t.Fatalf("apply: %d applied=%d", w.Code, keys.Applied)
	}
	var setEntry, applyEntry bool
	for _, e := range g.svc.chain {
		if strings.Contains(e.Detail, secret) || strings.Contains(e.Case, secret) {
			t.Fatal("a value reached the audit log")
		}
		setEntry = setEntry || (e.Action == "vendor_key_set" && e.Detail == "ARC_SECRET" && e.Staff == "lead1")
		applyEntry = applyEntry || (e.Action == "vendor_keys_apply" && e.Staff == "lead1")
	}
	if !setEntry || !applyEntry {
		t.Fatal("change or apply not audited")
	}
}

// A lead who changes a service address or webhook secret can't also apply it (D-76).
func TestSensitiveVendorKeyNeedsSecondLead(t *testing.T) {
	g := newRig(t, store.NewMemory())
	keys := &vendorkeys.Memory{}
	g.svc.Settings = keys
	if w, _ := g.do("PUT", "/ops/v1/settings/vendor-keys/ARC_URL", "", tokLead, map[string]any{"value": "https://arc.example.com/v1"}); w.Code != 200 {
		t.Fatalf("set: %d %s", w.Code, w.Body)
	}
	if w, _ := g.do("POST", "/ops/v1/settings/vendor-keys/apply", "", tokLead, nil); w.Code != 403 || keys.Applied != 0 {
		t.Fatalf("same lead applied a sensitive change: %d", w.Code)
	}
	if w, _ := g.do("POST", "/ops/v1/settings/vendor-keys/apply", "", tokLead2, nil); w.Code != 202 || keys.Applied != 1 {
		t.Fatalf("second lead apply: %d", w.Code)
	}
	// Cleared once applied: the first lead can apply ordinary changes again.
	if w, _ := g.do("POST", "/ops/v1/settings/vendor-keys/apply", "", tokLead, nil); w.Code != 202 {
		t.Fatalf("pending not cleared: %d", w.Code)
	}
}

// A hostile page can't drive the console with the lead's sign-in cookie (D-76).
func TestOpsRefusesCrossSitePosts(t *testing.T) {
	g := newRig(t, store.NewMemory())
	keys := &vendorkeys.Memory{}
	g.svc.Settings = keys
	for _, h := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site", "Content-Type": "application/json"},
		{"Content-Type": "application/x-www-form-urlencoded"},
		{"Origin": "https://evil.example", "Content-Type": "application/json"},
	} {
		r := httptest.NewRequest("POST", "/ops/v1/settings/vendor-keys/apply", nil)
		r.Header.Set("Authorization", "Staff "+tokLead)
		for k, v := range h {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		g.svc.ServeHTTP(w, r)
		if w.Code != 403 || keys.Applied != 0 {
			t.Fatalf("%v: %d applied=%d", h, w.Code, keys.Applied)
		}
	}
}
