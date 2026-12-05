package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// spanLevels applies the spans a grammar produced to a level slice.
func spanLevels(n int, o *out) []level {
	lv := make([]level, n)
	for _, sp := range o.spans {
		for p := sp.a; p < sp.z; p++ {
			if sp.l > lv[p] {
				lv[p] = sp.l
			}
		}
	}
	return lv
}

func wantLevels(t *testing.T, what string, lv []level, base int, want map[[2]int]level) {
	t.Helper()
	for rg, l := range want {
		for off := rg[0]; off < rg[1]; off++ {
			if lv[base+off] != l {
				t.Fatalf("%s +%d: level %v, want %v", what, off, lv[base+off], l)
			}
		}
	}
}

// H-560: pre-Y9S4 List 0 layouts read field by field.
func TestSoundOldEraList0Fields(t *testing.T) {
	for _, tc := range []struct {
		name   string
		prefix int
		want   map[[2]int]level
	}{
		{"Y8S2-Y9S3 53 B", 53, map[[2]int]level{
			{0, 8}: levelProbable, {8, 12}: levelUnknown, {12, 28}: levelProbable,
			{28, 36}: levelUnknown, {36, 40}: levelDecoded, {40, 53}: levelProbable,
		}},
		{"Y7S4-Y8S1 37 B", 37, map[[2]int]level{
			{0, 8}: levelProbable, {8, 12}: levelUnknown, {12, 37}: levelProbable,
		}},
	} {
		var b bytes.Buffer
		b.Write([]byte{0x01, 0x00, 0x01, 0x00}) // mask = list 0, n = 1
		rec := make([]byte, tc.prefix)
		binary.LittleEndian.PutUint64(rec, 0xF0063E5F) // emitter ref
		b.Write(rec)
		b.WriteByte(0) // kn = 0
		if tc.prefix == 53 {
			b.WriteByte(0) // second slot
		}
		s := newScanner(b.Bytes())
		c := &cur{b: b.Bytes(), e: b.Len(), o: &out{}}
		s.gD354(c, "test")
		if c.bad || c.p != c.e {
			t.Fatalf("%s: not read exactly", tc.name)
		}
		wantLevels(t, tc.name, spanLevels(b.Len(), c.o), 4, tc.want)
	}
}

// H-560: pre-Y9S4 List 5 is [f32 fade][u32 AkPlayingID].
func TestSoundOldEraList5(t *testing.T) {
	b := []byte{0x20, 0x00, 0x01, 0x00, 0xcd, 0xcc, 0x4c, 0x3e, 0x10, 0x00, 0x1d, 0x66}
	s := newScanner(b)
	c := &cur{b: b, e: len(b), o: &out{}}
	s.gD354(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	wantLevels(t, "L5", spanLevels(len(b), c.o), 4, map[[2]int]level{{0, 8}: levelProbable})
}

// H-561: the HUD lot root ref is probable, class/n stay framed for an unknown class.
func TestHUDLotRootRef(t *testing.T) {
	var lot bytes.Buffer
	lot.WriteByte(0x18)
	var tmp [8]byte
	binary.LittleEndian.PutUint64(tmp[:], 0x1D9F92B3F20)
	lot.Write(tmp[:])
	binary.LittleEndian.PutUint32(tmp[:4], 0x12345678) // unknown class
	lot.Write(tmp[:4])
	binary.LittleEndian.PutUint32(tmp[:4], 0) // n = 0
	lot.Write(tmp[:4])
	var b bytes.Buffer
	b.WriteByte(1)
	binary.LittleEndian.PutUint32(tmp[:4], uint32(lot.Len()))
	b.Write(tmp[:4])
	b.Write(lot.Bytes())
	s := newScanner(b.Bytes())
	c := &cur{b: b.Bytes(), e: b.Len(), o: &out{}}
	s.gOps(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	wantLevels(t, "lot", spanLevels(b.Len(), c.o), 5, map[[2]int]level{
		{0, 1}: levelUnknown, {1, 9}: levelProbable, {9, 17}: levelUnknown,
	})
}

// H-562: an FX kind-3 scalar of a named parameter keeps 4 B of value and
// leaves 12 B of stale bytes framed.
func TestFXKind3ScalarValue(t *testing.T) {
	var fx bytes.Buffer
	fx.WriteByte(0x80)
	fx.Write([]byte{1, 0, 0, 0})
	rec := make([]byte, 41)
	rec[0] = 3
	binary.LittleEndian.PutUint32(rec[5:], 0x3E3DC88F) // list-2 enum parameter
	rec[9] = 0                                         // u32 value
	binary.LittleEndian.PutUint64(rec[17:], 0xF00F7557)
	binary.LittleEndian.PutUint32(rec[25:], 4)
	for i := 29; i < 41; i++ {
		rec[i] = 0xAB
	}
	fx.Write(rec)
	s := newScanner(fx.Bytes())
	c := &cur{b: fx.Bytes(), e: fx.Len(), o: &out{}}
	s.g3D6A(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	wantLevels(t, "kind3", spanLevels(fx.Len(), c.o), 5, map[[2]int]level{
		{10, 17}: levelUnknown, {17, 25}: levelProbable, {25, 29}: levelProbable, {29, 41}: levelUnknown,
	})
}
