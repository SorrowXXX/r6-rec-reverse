package rec_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// OpenHeader gives the header of Open, for a V8 file and for the others, and
// does not read the content of a V8 file.
func TestOpenHeader(t *testing.T) {
	v8, err := rectest.EncodeV8(sampleV8Container(), true)
	if err != nil {
		t.Fatal(err)
	}
	v4, err := rectest.EncodeV4(sampleV4Container())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.rec")
	for name, raw := range map[string][]byte{"V8": v8, "V4": v4} {
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		r, err := rec.Open(path)
		if err != nil {
			t.Fatal(name, err)
		}
		if h, err := rec.OpenHeader(path); err != nil || !reflect.DeepEqual(h, r.Header) {
			t.Errorf("%s: %v, %v, want %v", name, h, err, r.Header)
		}
	}
	if err := os.WriteFile(path, v8[:len(v8)-40], 0o644); err != nil {
		t.Fatal(err)
	}
	if h, err := rec.OpenHeader(path); err != nil || h.GameVersion() != "Y11S1_Alpha03" {
		t.Errorf("cut V8 file: %v, %v", h, err)
	}
	for _, raw := range []string{"", "dis", "dissect\x00 damaged", "something else"} {
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := rec.OpenHeader(path); err == nil {
			t.Errorf("%q is read", raw)
		}
	}
	if _, err := rec.OpenHeader(path + "x"); err == nil {
		t.Error("a missing file is read")
	}
}
