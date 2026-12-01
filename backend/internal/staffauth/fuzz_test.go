package staffauth

import (
	"strings"
	"testing"
)

// FuzzParseRoster: a malformed roster never crashes the service, and an accepted one only
// ever grants the known roles to an address (D-75).
func FuzzParseRoster(f *testing.F) {
	for _, s := range []string{"a@b:moderator", "a@b:lead,moderator;c@d:growth", "x:admin", ";;", "a@b:", "A@B :editor ; c@d:lead"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, err := ParseRoster(s)
		if err != nil {
			return
		}
		for email, roles := range r {
			if !strings.Contains(email, "@") {
				t.Fatalf("accepted %q", email)
			}
			for _, role := range roles {
				switch role {
				case "moderator", "lead", "growth", "editor":
				default:
					t.Fatalf("granted unknown role %q", role)
				}
			}
		}
	})
}
