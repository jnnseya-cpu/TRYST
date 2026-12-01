package growth

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jnnseya-cpu/tryst/backend/internal/staffauth"
	"github.com/jnnseya-cpu/tryst/backend/internal/store"
)

// Fuzz targets for everything growth-svc parses from outside (D-75). go test runs the
// seeds; the nightly security workflow runs each with -fuzz.

func FuzzBriefContract(f *testing.F) {
	f.Add(`{"schema_version":1}`)
	f.Add(`{"schema_version":1,"brief_id":"gb_1","evidence_ids":["a","a"],"allowed_channels":["seo","x"]}`)
	f.Add(`[]`)
	f.Fuzz(func(t *testing.T, s string) {
		var b map[string]any
		if json.Unmarshal([]byte(s), &b) != nil || b == nil {
			return
		}
		if len(BriefSchemaErrors(b)) == 0 {
			for k := range b {
				if !strings.Contains(strings.Join(BriefFields, " "), k) {
					t.Fatalf("closed object accepted extra field %q", k)
				}
			}
			if len(b) != len(BriefFields) {
				t.Fatalf("accepted a brief missing fields: %v", b)
			}
		}
	})
}

func FuzzLoadProfile(f *testing.F) {
	f.Add(string(trystProfile))
	f.Add(`{"schema_version":1,"mode":"live"}`)
	f.Add(`{"schema_version":1,"api_key":"x"}`)
	f.Fuzz(func(t *testing.T, s string) {
		p, err := LoadProfile([]byte(s))
		if err != nil {
			return
		}
		if len(p.Revision) != 12 {
			t.Fatal("loaded profile has no revision")
		}
		for _, c := range p.Claims {
			if p.Prohibited(c.Text) != "" {
				t.Fatalf("accepted a claim with prohibited wording: %q", c.Text)
			}
		}
	})
}

func FuzzTopicFor(f *testing.F) {
	for _, s := range []string{"discreet dating London", "LONDON!!", "Zürich café", "\x00\xff", "couples meeting a third"} {
		f.Add(s)
	}
	p := TrystProfile()
	f.Fuzz(func(t *testing.T, s string) {
		c := CanonicalTerm(s)
		if CanonicalTerm(c) != c {
			t.Fatalf("canonical form not stable: %q -> %q -> %q", s, c, CanonicalTerm(c))
		}
		id := p.TopicFor(s)
		if p.Topic(id) == nil && !strings.HasPrefix(id, "unmapped-") {
			t.Fatalf("topic %q is neither a profile topic nor unmapped", id)
		}
	})
}

// FuzzIngest: no batch crashes the service, and no personal data is ever stored.
func FuzzIngest(f *testing.F) {
	f.Add("search_console", "rec-1", "discreet dating london", "GB", "en-GB", 12.0, 1.0)
	f.Add("platform_tonight", "x", "mail me@example.com", "GB", "en-GB", 60.0, 1.0)
	f.Add("search_console", "r", "call +44 7700 900123", "gb", "", -1.0, 2.0)
	svc, err := New(context.Background(), store.NewMemory(), TrystProfile(), staffauth.Auth{Env: "dev"}, func() time.Time { return t0 })
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, source, rec, term, market, locale string, value, coverage float64) {
		o := Observation{SourceID: source, SourceRecordID: rec, Term: term, Market: market, Locale: locale, Metric: "clicks",
			Value: value, Unit: "count", Coverage: coverage, WindowStart: weekEnd.AddDate(0, 0, -7), WindowEnd: weekEnd, ObservedAt: weekEnd}
		if _, err := svc.Ingest(context.Background(), []Observation{o}, "fuzz"); err != nil {
			return
		}
		if emailRe.MatchString(term) || phoneRe.MatchString(term) {
			t.Fatalf("stored personal data: %q", term)
		}
		if svc.prof.Source(source).AccessPath == "first_party" {
			t.Fatal("staff import stored the member platform's counts")
		}
	})
}
