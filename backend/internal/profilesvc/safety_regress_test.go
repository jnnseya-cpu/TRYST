package profilesvc

import (
	"context"
	"fmt"
	"testing"
	"time"
)

const anaPlan = `{"every_minutes":30,"pin":"2468","duress_pin":"1357","trusted_contact":"friend@example.com"}`

// Finding 1: a running plan can't be replaced without the current PIN.
func TestSafetyRestartNeedsCurrentPIN(t *testing.T) {
	w, al, id := confirmedMeet(t)
	if c, _ := w.do("ana", "POST", "/v1/meets/"+id+"/safety", anaPlan); c != 200 {
		t.Fatal("start")
	}
	attacker := `{"every_minutes":180,"pin":"0000","duress_pin":"0001","trusted_contact":"attacker@example.com"`
	if c, out := w.do("ana", "POST", "/v1/meets/"+id+"/safety", attacker+`}`); c != 409 || out["code"] != "safety_running" {
		t.Fatalf("restart without PIN: %d %v", c, out)
	}
	if c, _ := w.do("ana", "POST", "/v1/meets/"+id+"/safety", attacker+`,"current_pin":"9999"}`); c != 422 {
		t.Fatalf("restart with a wrong PIN: %d", c)
	}
	if w.s.mt.sessions[id+"|acc-ana"].Trusted != "friend@example.com" {
		t.Fatal("plan replaced")
	}
	// The duress PIN looks like it worked, and alerts the original contact at once.
	c, out := w.do("ana", "POST", "/v1/meets/"+id+"/safety", attacker+`,"current_pin":"1357"}`)
	if c != 200 || out["safety_active"] != true {
		t.Fatalf("duress replace: %d %v", c, out)
	}
	w.s.WaitAlerts()
	if len(al.Trusted) != 1 || al.Trusted[0] != "friend@example.com" || !al.Urgent[0] {
		t.Fatalf("duress on replace must alert the original contact urgently: %v %v", al.Trusted, al.Urgent)
	}
	// The member's own PIN replaces it.
	if c, _ := w.do("ana", "POST", "/v1/meets/"+id+"/safety", anaPlan[:len(anaPlan)-1]+`,"current_pin":"0000"}`); c != 200 {
		t.Fatalf("replace with current PIN: %d", c)
	}
}

// Finding 5: PIN guessing escalates silently as duress, and the replies stop differing.
func TestPINGuessingEscalatesAsDuress(t *testing.T) {
	w, al, id := confirmedMeet(t)
	w.do("ana", "POST", "/v1/meets/"+id+"/safety", `{"every_minutes":30,"pin":"7311","duress_pin":"9024","trusted_contact":"friend@example.com"}`)
	var replies []string
	for i := 0; i < 8; i++ {
		c, out := w.do("ana", "POST", "/v1/meets/"+id+"/checkin", fmt.Sprintf(`{"pin":"%04d","end":true}`, i))
		replies = append(replies, fmt.Sprint(c, out["ended"]))
	}
	for i := 0; i < 4; i++ {
		if replies[i] != "422 <nil>" {
			t.Fatalf("guess %d: %s", i, replies[i])
		}
	}
	if replies[4] != "200 true" {
		t.Fatalf("fifth wrong PIN must look like an end: %s", replies[4])
	}
	w.s.WaitAlerts()
	if len(al.Trusted) != 1 || !al.Urgent[0] {
		t.Fatalf("guessing must alert the trusted contact urgently: %v %v", al.Trusted, al.Urgent)
	}
	// From here, a right and a wrong PIN get the same answer.
	c1, o1 := w.do("ana", "POST", "/v1/meets/"+id+"/checkin", `{"pin":"1111","end":true}`)
	c2, o2 := w.do("ana", "POST", "/v1/meets/"+id+"/checkin", `{"pin":"7311","end":true}`)
	if c1 != c2 || fmt.Sprint(o1) != fmt.Sprint(o2) {
		t.Fatalf("answers differ: %d %v / %d %v", c1, o1, c2, o2)
	}
	if _, m := w.do("ana", "GET", "/v1/meets/"+id, ""); m["safety_active"] == true {
		t.Fatal("meet view tells the guesser it's still running")
	}
}

// Finding 2: erasing one member's account leaves the other's running plan, meet and frozen
// conversation alone.
func TestEraseKeepsCounterpartSafety(t *testing.T) {
	w, al, id := confirmedMeet(t)
	if c, _ := w.do("ana", "POST", "/v1/meets/"+id+"/safety", anaPlan); c != 200 {
		t.Fatal("start")
	}
	if c, _ := w.do("ben", "POST", "/v1/meets/"+id+"/safety", `{"every_minutes":30,"pin":"8642","duress_pin":"7531","trusted_contact":"benfriend@example.com"}`); c != 200 {
		t.Fatal("start ben")
	}
	tid := w.s.mt.meets[id].Thread
	rc, err := w.s.Erase(context.Background(), "acc-ben")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := w.s.mt.sessions[id+"|acc-ben"]; ok {
		t.Fatal("erased member's own plan kept")
	}
	if _, ok := w.s.mt.sessions[id+"|acc-ana"]; !ok {
		t.Fatal("counterpart's plan erased")
	}
	if c, m := w.do("ana", "GET", "/v1/meets/"+id, ""); c != 200 || m["safety_active"] != true {
		t.Fatalf("counterpart lost the meet: %d %v", c, m)
	}
	if _, ok := w.s.th.threads[tid]; ok {
		t.Fatal("ordinary conversation kept after erasure")
	}
	_ = rc
	w.now = w.now.Add(6 * time.Hour)
	w.s.SweepSafety(context.Background())
	w.s.WaitAlerts()
	if len(al.Trusted) != 1 || al.Trusted[0] != "friend@example.com" {
		t.Fatalf("Ana's missed check-in must still escalate: %v", al.Trusted)
	}
	// Once Ana ends it, the meet goes too.
	w.do("ana", "POST", "/v1/meets/"+id+"/checkin", `{"pin":"2468","end":true}`)
	if _, ok := w.s.mt.meets[id]; ok {
		t.Fatal("orphaned meet kept after the plan ended")
	}
}

func TestEraseKeepsFrozenThreadUnderHold(t *testing.T) {
	w, tid := mutualPair(t)
	if c, _ := w.do("ana", "POST", "/v1/threads/"+tid+"/signal", `{"kind":"extortion","model":"g1","about":"received"}`); c != 200 {
		t.Fatal("signal")
	}
	rc, err := w.s.Erase(context.Background(), "acc-ben")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := w.s.th.threads[tid]; !ok {
		t.Fatal("frozen conversation (safety evidence) erased")
	}
	if len(rc.Retained) == 0 {
		t.Fatalf("hold not declared: %+v", rc)
	}
	if _, ok := w.s.data["acc-ben"]; ok {
		t.Fatal("erased member's profile kept")
	}
}

// Finding 10: Panic floods are deduplicated and bad coordinates are dropped.
func TestPanicIsDedupedAndValidated(t *testing.T) {
	w := newWorld(t, "dev", "ana")
	w.ready("ana", "Islington")
	al := &LogAlerting{}
	w.s.Alerts = al
	var first any
	for i := 0; i < 50; i++ {
		_, out := w.do("ana", "POST", "/v1/safety/panic", `{"lat":951.5,"lon":-0.1}`)
		if i == 0 {
			first = out["alert"]
		} else if out["alert"] != first {
			t.Fatalf("repeat press got a new alert: %v", out)
		}
	}
	w.s.WaitAlerts()
	if len(al.Panics) != 1 || al.Panics[0].Location != "not shared" {
		t.Fatalf("panics: %+v", al.Panics)
	}
	w.now = w.now.Add(11 * time.Minute)
	w.do("ana", "POST", "/v1/safety/panic", `{}`)
	w.s.WaitAlerts()
	if len(al.Panics) != 2 {
		t.Fatalf("a later panic must go out: %d", len(al.Panics))
	}
	// Nothing sent (no alarm centre): no alert id is claimed.
	w2 := newWorld(t, "dev", "ana")
	w2.ready("ana", "Islington")
	w2.s.Alerts, w2.s.NoSafetyLine = &LogAlerting{}, true
	if _, out := w2.do("ana", "POST", "/v1/safety/panic", `{}`); out["alert"] != nil {
		t.Fatalf("alert id without a dispatch: %v", out)
	}
}
