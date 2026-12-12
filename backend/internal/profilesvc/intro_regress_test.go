package profilesvc

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// linkCouple links a and b (b co-signs), with step-up, and returns the couple id.
func (w *world) linkCouple(a, b string) string {
	w.t.Helper()
	w.stepUp(a, true)
	w.stepUp(b, true)
	_, inv := w.do(a, "POST", "/v1/couple/invite", `{"device_id":"`+a+`-device-1"}`)
	c, out := w.do(b, "POST", "/v1/couple/cosign", fmt.Sprintf(`{"token":"%s","device_id":"%s-device-1","approved_version":1}`, inv["token"], b))
	if c != 201 {
		w.t.Fatalf("cosign %d %v", c, out)
	}
	return out["couple"].(map[string]any)["id"].(string)
}

// Finding 4: a couple's partner is held to the same Stage 0 gates (here the partner shield).
func TestCouplePartnerIsHeldToStage0Gates(t *testing.T) {
	w, _ := introWorld(t, "ana", "ben", "cy")
	keys := map[string]string{"acc-ana": "k-ana", "acc-ben": "k-ben", "acc-cy": "k-cy"}
	w.s.ShieldKeyOf = func(a string) string { return keys[a] }
	w.s.BlindShield = func(d string) string { return "k-" + d[:3] }
	w.ready("ana", "Islington")
	w.ready("ben", "Camden")
	w.ready("cy", "Hackney")
	w.intake("ana", "woman", `"women"`, `"ongoing"`, ``)
	w.intake("ben", "man", `"women"`, `"ongoing"`, ``)
	w.intake("cy", "woman", `"couples"`, `"ongoing"`, ``)
	if c, _ := w.do("cy", "POST", "/v1/discretion/shield", `{"add":["ben`+strings.Repeat("0", 61)+`"]}`); c != 200 {
		t.Fatal("shield")
	}
	w.linkCouple("ana", "ben")
	if _, ok := w.slate("ana")["Cy"]; ok {
		t.Fatal("Cy shielded Ben, but the couple's other partner was shown her")
	}
	if _, ok := w.slate("cy")["Ana"]; ok {
		t.Fatal("Cy was shown the couple that includes the person she shielded")
	}
}

func dissolveWorld(t *testing.T) (*world, string, string) {
	w, _ := introWorld(t, "ana", "ben", "cy")
	w.ready("ana", "Islington")
	w.ready("ben", "Camden")
	w.ready("cy", "Hackney")
	w.intake("ana", "woman", `"women"`, `"ongoing"`, ``)
	w.intake("ben", "man", `"women"`, `"ongoing"`, ``)
	w.intake("cy", "woman", `"couples","women"`, `"ongoing"`, ``)
	id := w.linkCouple("ana", "ben")
	w.do("ana", "PUT", "/v1/couple/"+id+"/veto-mode", `{"veto_mode":"both"}`)
	w.do("ben", "PUT", "/v1/couple/"+id+"/veto-mode", `{"veto_mode":"both"}`)
	w.do("ana", "POST", "/v1/intent", `{"target":"`+w.slate("ana")["Cy"]+`"}`)
	_, r := w.do("cy", "POST", "/v1/intent", `{"target":"`+w.slate("cy")["Ana"]+`"}`)
	return w, id, r["handshake"].(string)
}

// Finding 3: after a dissolve the ex-partner has no access to or say in open handshakes.
func TestDissolvedPartnerLosesHandshake(t *testing.T) {
	w, id, hs := dissolveWorld(t)
	w.do("ana", "DELETE", "/v1/couple/"+id, "")
	if c, _ := w.do("ben", "GET", "/v1/handshake/"+hs+"/brief", ""); c != 404 {
		t.Fatalf("ex-partner still reads the brief: %d", c)
	}
	if c, _ := w.do("ben", "POST", "/v1/handshake/"+hs+"/decision", `{"decision":"accept"}`); c != 404 {
		t.Fatalf("ex-partner still decides: %d", c)
	}
	_, out := w.do("ben", "GET", "/v1/intents", "")
	if len(out["handshakes"].([]any)) != 0 {
		t.Fatal("ex-partner still lists the handshake")
	}
	w.do("cy", "POST", "/v1/handshake/"+hs+"/decision", `{"decision":"accept"}`)
	_, d := w.do("ana", "GET", "/v1/handshake/"+hs+"/brief", "")
	if d["state"] != "open" {
		t.Fatalf("opened without Ana: %v", d)
	}
	if _, d = w.do("ana", "POST", "/v1/handshake/"+hs+"/decision", `{"decision":"accept"}`); d["state"] != "accepted" {
		t.Fatalf("Ana alone decides for herself now: %v", d)
	}
}

// The veto mode is the one recorded when the handshake opened.
func TestHandshakeKeepsItsVetoMode(t *testing.T) {
	w, id, hs := dissolveWorld(t)
	w.do("ana", "PUT", "/v1/couple/"+id+"/veto-mode", `{"veto_mode":"either"}`)
	w.do("ben", "PUT", "/v1/couple/"+id+"/veto-mode", `{"veto_mode":"either"}`)
	w.do("cy", "POST", "/v1/handshake/"+hs+"/decision", `{"decision":"accept"}`)
	if _, d := w.do("ben", "POST", "/v1/handshake/"+hs+"/decision", `{"decision":"accept"}`); d["state"] != "open" {
		t.Fatalf("a later veto-mode change let one partner decide: %v", d)
	}
}

// Finding 6: at most 18 cards a day, whatever is passed or changed.
func TestSlateIsCappedPerDay(t *testing.T) {
	names := []string{"ana"}
	for i := 0; i < 40; i++ {
		names = append(names, fmt.Sprintf("m%02d", i))
	}
	w, _ := introWorld(t, names...)
	w.ready("ana", "Islington")
	w.intake("ana", "woman", `"men"`, `"ongoing"`, ``)
	for _, n := range names[1:] {
		w.ready(n, "Camden")
		w.intake(n, "man", `"women"`, `"ongoing"`, ``)
	}
	seen := map[string]bool{}
	for round := 0; round < 5; round++ {
		for name, h := range w.slate("ana") {
			seen[name] = true
			w.do("ana", "POST", "/v1/pass", `{"handle":"`+h+`"}`)
		}
		if round < 2 { // changing answers doesn't bring more cards either
			w.intake("ana", "woman", `"men","women"`, `"ongoing"`, ``)
		}
	}
	if len(seen) != slateSize {
		t.Fatalf("members seen in a day: %d", len(seen))
	}
	w.now = w.now.Add(24 * time.Hour)
	if len(w.slate("ana")) == 0 {
		t.Fatal("no new slate the next day")
	}
}

func TestAreaAndIntakeChangesAreLimited(t *testing.T) {
	w, _ := introWorld(t, "ana")
	w.ready("ana", "Islington")
	if c, out := w.do("ana", "PUT", "/v1/profile", `{"area_id":"`+area("Camden")+`"}`); c != 429 || out["code"] != "area_cooldown" {
		t.Fatalf("second area change within a week: %d %v", c, out)
	}
	if c, _ := w.do("ana", "PUT", "/v1/profile", `{"area_id":"`+area("Islington")+`"}`); c != 200 {
		t.Fatal("re-saving the same area refused")
	}
	w.now = w.now.Add(8 * 24 * time.Hour)
	if c, _ := w.do("ana", "PUT", "/v1/profile", `{"area_id":"`+area("Camden")+`"}`); c != 200 {
		t.Fatal("area change after a week refused")
	}
	w.intake("ana", "woman", `"men"`, `"ongoing"`, ``)
	w.intake("ana", "man", `"men"`, `"ongoing"`, ``) // first change of who you are: allowed
	if c, out := w.do("ana", "POST", "/v1/intake/vector/confirm", `{"identity":"woman","seeking":["men"],"intent_shape":["ongoing"],"hard_limits":[],"interests":[]}`); c != 429 || out["code"] != "identity_cooldown" {
		t.Fatalf("identity flip-flop: %d %v", c, out)
	}
	w.intake("ana", "man", `"women"`, `"ongoing"`, ``)
	if c, out := w.do("ana", "POST", "/v1/intake/vector/confirm", `{"identity":"man","seeking":["men"],"intent_shape":["ongoing"],"hard_limits":[],"interests":[]}`); c != 429 || out["code"] != "intake_cooldown" {
		t.Fatalf("fourth intake change in a day: %d %v", c, out)
	}
}

// Finding 7: a city-only member's card shows the city, never a band or "nearby".
func TestCityOnlyShowsCityLevelDistance(t *testing.T) {
	w, _ := introWorld(t, "ana", "ben")
	w.ready("ana", "Islington")
	w.ready("ben", "Islington")
	w.do("ben", "PUT", "/v1/profile", `{"city_only":true}`)
	w.intake("ana", "woman", `"men"`, `"ongoing"`, ``)
	w.intake("ben", "man", `"women"`, `"ongoing"`, ``)
	_, out := w.do("ana", "GET", "/v1/slate", "")
	cards := out["cards"].([]any)
	if len(cards) != 1 {
		t.Fatalf("cards: %v", cards)
	}
	c := cards[0].(map[string]any)
	if c["distance"] != "In London" || c["area"] != "London" || strings.Contains(fmt.Sprint(c["explanation_codes"]), "nearby") {
		t.Fatalf("city-only card: %v", c)
	}
}

// Finding 8: hidden areas still apply after the hidden member moves.
func TestHiddenAreaSurvivesAMove(t *testing.T) {
	w := newWorld(t, "dev", "ana", "ben")
	w.ready("ana", "Islington")
	w.ready("ben", "Camden")
	w.do("ana", "PUT", "/v1/discretion/zones", `{"zones":["`+area("Camden")+`"]}`)
	w.now = w.now.Add(8 * 24 * time.Hour)
	if c, _ := w.do("ben", "PUT", "/v1/profile", `{"area_id":"`+area("Hackney")+`"}`); c != 200 {
		t.Fatal("move")
	}
	w.on("ana", "ben")
	if w.sees("ben", "Ana") || w.sees("ana", "Ben") {
		t.Fatal("moving out of a hidden area got round it")
	}
	w.now = w.now.Add(15 * 24 * time.Hour)
	w.on("ana", "ben")
	if !w.sees("ben", "Ana") {
		t.Fatal("an area held more than 14 days ago still hides")
	}
}

// Finding 9: slate handles don't work in Tonight, and Tonight handles obey the radius.
func TestTonightHandlesAreSeparateAndRadiusBound(t *testing.T) {
	w, _ := introWorld(t, "ana", "ben")
	w.ready("ana", "Islington")
	w.ready("ben", "Richmond")
	w.intake("ana", "woman", `"men"`, `"ongoing"`, ``)
	w.intake("ben", "man", `"women"`, `"ongoing"`, ``)
	sh := w.slate("ana")["Ben"]
	w.do("ana", "PUT", "/v1/tonight", `{"hours":1,"radius_km":25}`)
	w.do("ben", "PUT", "/v1/tonight", `{"hours":1,"radius_km":25}`)
	if c, _ := w.do("ana", "GET", "/v1/tonight/photos/"+sh+"/0", ""); c != 404 {
		t.Fatalf("slate handle worked in Tonight: %d", c)
	}
	_, tv := w.do("ana", "GET", "/v1/tonight", "")
	ps := people(tv, "people")
	if len(ps) != 1 {
		t.Fatalf("tonight: %v", ps)
	}
	th := ps[0]["handle"].(string)
	if c, _ := w.do("ana", "GET", "/v1/tonight/photos/"+th+"/0", ""); c != 200 {
		t.Fatalf("tonight photo: %d", c)
	}
	if c, _ := w.do("ana", "POST", "/v1/pass", `{"handle":"`+th+`"}`); c != 404 {
		t.Fatal("tonight handle worked on the slate")
	}
	w.do("ben", "PUT", "/v1/tonight", `{"hours":1,"radius_km":5}`)
	if c, _ := w.do("ana", "GET", "/v1/tonight/photos/"+th+"/0", ""); c != 404 {
		t.Fatalf("handle outlived the radius: %d", c)
	}
}

const (
	jwkC = `{"kty":"EC","crv":"P-256","x":"f83OJ3D2xF1Bg8vub9tLe1gHMzV76e8Tus9uPHvRVEU","y":"x_FEzRu9m36HLN_tue659LNpXW6pCyStikYjKIWI5a0"}`
)

// Finding 11: a new decryption device needs step-up, is announced, and never pushes out an
// older one.
func TestDeviceKeysNeedStepUpAndNeverEvict(t *testing.T) {
	w := newWorld(t, "dev", "ana")
	var mu sync.Mutex
	var notices []string
	w.s.Notify = func(a, kind, _ string) { mu.Lock(); notices = append(notices, a+"|"+kind); mu.Unlock() }
	put := func(id string) (int, map[string]any) {
		return w.do("ana", "PUT", "/v1/devices/key", `{"device_id":"`+id+`","public_jwk":`+jwkC+`}`)
	}
	if c, _ := put("device-0000"); c != 201 {
		t.Fatal("first device")
	}
	if c, out := put("device-0001"); c != 403 || out["code"] != "step_up_required" {
		t.Fatalf("second device without step-up: %d %v", c, out)
	}
	if c, _ := put("device-0000"); c != 200 {
		t.Fatal("refreshing a known device refused")
	}
	w.stepUp("ana", true)
	for i := 1; i < maxDevices; i++ {
		if c, _ := put(fmt.Sprintf("device-%04d", i)); c != 201 {
			t.Fatalf("device %d", i)
		}
	}
	if c, out := put("device-9999"); c != 409 || out["code"] != "devices_full" {
		t.Fatalf("sixth device: %d %v", c, out)
	}
	if d := w.s.th.devices["acc-ana"]; len(d) != maxDevices || d[0].ID != "device-0000" {
		t.Fatalf("oldest device evicted: %v", d)
	}
	if len(notices) != maxDevices-1 || notices[0] != "acc-ana|new_device" {
		t.Fatalf("notices: %v", notices)
	}
	w.s.ClearDeviceKeys("acc-ana")
	if len(w.s.th.devices["acc-ana"]) != 0 {
		t.Fatal("keys left")
	}
	if _, err := w.s.st.Get(t.Context(), "devicekeys", "acc-ana"); err == nil {
		t.Fatal("stored keys left")
	}
}

// Finding 13: a frozen conversation's messages are held: no retention change, no sweep.
func TestFrozenThreadIsHeld(t *testing.T) {
	w, tid := mutualPair(t)
	w.do("ana", "PUT", "/v1/devices/key", `{"device_id":"ana-phone-1","public_jwk":`+jwkA+`}`)
	w.do("ben", "PUT", "/v1/devices/key", `{"device_id":"ben-phone-1","public_jwk":`+jwkB+`}`)
	send(w, "ana", tid, "ana-phone-1", "c1", "ben-phone-1")
	w.do("ben", "POST", "/v1/threads/"+tid+"/signal", `{"kind":"extortion","model":"g1","about":"received"}`)
	if c, _ := w.do("ana", "PUT", "/v1/threads/"+tid+"/retention", `{"days":7}`); c != 409 {
		t.Fatalf("retention change on a frozen thread: %d", c)
	}
	w.now = w.now.Add(100 * 24 * time.Hour)
	w.s.SweepMessages(t.Context())
	w.do("ben", "GET", "/v1/threads/"+tid+"/messages?device_id=ben-phone-1", "")
	if docs, _ := w.s.st.All(t.Context(), "msg:"+tid); len(docs) != 1 {
		t.Fatalf("held message swept: %d", len(docs))
	}
}
