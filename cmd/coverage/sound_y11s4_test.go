package main

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// TestSoundWordsY11S4: the sound words of H-1788 to H-1800 are decoded for the
// checked values, in Y11S4 only.
func TestSoundWordsY11S4(t *testing.T) {
	const carrier = 0xF006000000001234
	le := binary.LittleEndian
	start := func(id, ref uint64, cat uint32) []byte {
		b := []byte{0x01, 0, 1, 0}
		r := make([]byte, 56+2)
		le.PutUint64(r[12:], id)
		le.PutUint64(r[40:], ref)
		le.PutUint32(r[48:], cat)
		return append(b, r...)
	}
	pair := func(list int, h, v uint32) []byte {
		b := []byte{1 << list, 0, 1, 0}
		r := make([]byte, 16)
		le.PutUint32(r[8:], h)
		le.PutUint32(r[12:], v)
		return append(b, r...)
	}
	f := math.Float32bits
	for _, tc := range []struct {
		name string
		b    []byte
		off  int
		want level
	}{
		{"crouch sound", start(0x61AC2AD27D, 0, 4), 4 + 12, levelDecoded},
		{"footstep", start(0x61AC2AD309, 0, 4), 4 + 12, levelProbable},
		{"carrier spawned", start(1, carrier, 1), 4 + 40, levelDecoded},
		{"carrier unknown", start(1, carrier+1, 1), 4 + 40, levelProbable},
		{"category weapon", start(1, 0, 1), 4 + 48, levelDecoded},
		{"category 3", start(1, 0, 3), 4 + 48, levelProbable},
		{"rifle", pair(3, 0xC856C2C9, 0x80CA888C), 4 + 12, levelDecoded},
		{"machine gun", pair(3, 0xC856C2C9, 0x60D2D808), 4 + 12, levelProbable},
		{"rifle value in another group", pair(3, 0xE23C7634, 0x80CA888C), 4 + 12, levelProbable},
		{"enemy", pair(4, 0x9AD37751, f(2)), 4 + 12, levelDecoded},
		{"role 3", pair(4, 0x9AD37751, f(3)), 4 + 12, levelProbable},
		{"defender", pair(4, 0x51E1C244, f(1)), 4 + 8, levelDecoded},
		{"silencer", pair(4, 0x22564766, f(1)), 4 + 12, levelProbable},
	} {
		for _, code := range []int{format.CodeY11S4, format.CodeY11S3} {
			s := newScanner(tc.b)
			s.codeVer = code
			s.snd = &soundKeys{spawned: map[uint64]bool{carrier: true}}
			c := &cur{b: tc.b, e: len(tc.b), o: &out{}}
			s.gD354(c, "test")
			if c.bad || c.p != c.e {
				t.Fatalf("%s: not read exactly", tc.name)
			}
			want := tc.want
			if code < format.CodeY11S4 {
				want = levelProbable
			}
			if lv := spanLevels(len(tc.b), c.o); lv[tc.off] != want {
				t.Errorf("%s, code %d: %v, want %v", tc.name, code, lv[tc.off], want)
			}
		}
	}
}

// TestControllerLifeY11S4: the low bits of the first flag byte and the byte 255
// of the players who do not record (H-1780, H-1781).
func TestControllerLifeY11S4(t *testing.T) {
	for _, tc := range []struct {
		f, v        byte
		wantF, want level
	}{
		{0x21, 255, levelDecoded, levelDecoded},
		{0x20, 0, levelDecoded, levelUnknown},
		{0x23, 255, levelUnknown, levelDecoded},
	} {
		b := append([]byte{1, 1, 2, 3, 4, 5, 6, 7, 8}, tc.f, 0, tc.v)
		c := &cur{b: b, e: len(b), o: &out{}}
		g35C4Y11S4(c)
		if c.bad || c.p != c.e {
			t.Fatal("not read exactly")
		}
		lv := spanLevels(len(b), c.o)
		if lv[9] != tc.wantF || lv[11] != tc.want {
			t.Errorf("f %#x v %d: %v %v, want %v %v", tc.f, tc.v, lv[9], lv[11], tc.wantF, tc.want)
		}
	}
}
