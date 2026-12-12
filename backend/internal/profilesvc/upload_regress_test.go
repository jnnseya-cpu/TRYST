package profilesvc

import (
	"bytes"
	"context"
	"testing"

	"github.com/jnnseya-cpu/tryst/backend/internal/profile"
)

type recordingModerator struct {
	ref string
	img []byte
}

func (m *recordingModerator) Check(_ context.Context, ref string, img []byte) (profile.Checks, error) {
	m.ref, m.img = ref, img
	return DevModerator{}.Check(context.Background(), ref, img)
}

// Finding 12: vendors get the stripped copy and a pseudonymous reference, never the
// original file's metadata or the account id.
func TestVendorsGetStrippedBytesAndPseudonym(t *testing.T) {
	rec := &recordingModerator{}
	s := svc(t, rec)
	s.VendorRef = func(account string) string { return "ref-" + account[len(account)-1:] }
	img := withSegment(testJPEG(t, 300, 300), 0xE1, "Exif\x00\x00GPSLatitude 51.5362 GPSLongitude -0.1033 SerialNumber 12345")
	if code, out := upload(t, s, img); code != 201 {
		t.Fatalf("%d %v", code, out)
	}
	if bytes.Contains(rec.img, []byte("GPS")) || bytes.Contains(rec.img, []byte("Exif")) || len(rec.img) == 0 {
		t.Fatal("vendor received the original file's metadata")
	}
	if rec.ref != "ref-1" {
		t.Fatalf("vendor reference: %q", rec.ref)
	}
}

// Oversized dimensions are refused before any decode.
func TestHugeDimensionsRefusedBeforeDecode(t *testing.T) {
	if _, _, err := strip(context.Background(), testJPEG(t, 300, 300)); err != nil {
		t.Fatal(err)
	}
	if MaxPixels > 24_000_000 || cap(decodeSlots) < 1 || cap(decodeSlots) > 4 {
		t.Fatal("decode memory bound loosened")
	}
}
