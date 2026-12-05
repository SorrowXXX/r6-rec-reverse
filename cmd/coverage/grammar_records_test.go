package main

import (
	"encoding/binary"
	"math"
	"testing"
)

// dGroup builds a player D group with its fields in wire order (synthetic
// values). list is the number of bit 19 items.
func dGroup(mask uint32, list int, bit20Hash uint32) []byte {
	var b []byte
	u32 := func(v uint32) { b = binary.LittleEndian.AppendUint32(b, v) }
	f32 := func(v float32) { u32(math.Float32bits(v)) }
	has := func(bit uint) bool { return mask>>bit&1 == 1 }
	u32(mask)
	if has(1) {
		for _, v := range []float32{0, 0, 0, 1} {
			f32(v)
		}
	}
	if has(3) {
		f32(0.5)
	}
	if has(19) {
		u32(uint32(list))
		for i := 0; i < list; i++ {
			u32(0xDB16A235)
			f32(1)
		}
	}
	if has(20) {
		u32(bit20Hash)
		f32(3)
	}
	if has(15) {
		b = append(b, 1)
	}
	if has(16) {
		b = append(b, 2)
	}
	return append(b, 0) // empty tail
}

func readsExactly(b []byte) bool {
	c := &cur{b: b, e: len(b), o: &out{}}
	gPlayerD(c, playerModeY11S1)
	return !c.bad && c.p == c.e
}

func TestPlayerDFieldOrder(t *testing.T) {
	const (
		b1, b3, b15, b16, b19, b20 = 1 << 1, 1 << 3, 1 << 15, 1 << 16, 1 << 19, 1 << 20
	)
	for _, tc := range []struct {
		name string
		mask uint32
		list int
	}{
		{"aim only", b1, 0},
		{"bit 20 alone", b1 | b20, 0},
		{"bit 16 after bit 20", b1 | b16 | b20, 0},
		{"bit 15 after bit 20", b1 | b3 | b15 | b20, 0},
		{"bits 15 and 16 after bit 20", b1 | b15 | b16 | b20, 0},
		{"bit 16 after the bit 19 list", b1 | b16 | b19, 3},
		{"bit 16 after bits 19 and 20", b1 | b16 | b19 | b20, 2},
	} {
		if !readsExactly(dGroup(tc.mask, tc.list, playerDBit20Hash)) {
			t.Errorf("%s: not read exactly", tc.name)
		}
	}
}

func TestPlayerDRejects(t *testing.T) {
	if readsExactly(dGroup(1<<1|1<<20, 0, 0x12345678)) {
		t.Error("a bit 20 field with another hash must be rejected")
	}
	if readsExactly(dGroup(1<<1|1<<25, 0, playerDBit20Hash)) {
		t.Error("a mask with an unknown bit must be rejected")
	}
}

func TestCameraFieldOfView(t *testing.T) {
	for _, tc := range []struct {
		fov  float32
		want bool
	}{{50, true}, {60, true}, {65, true}, {0, false}, {200, false}} {
		b := make([]byte, 120)
		binary.LittleEndian.PutUint32(b[9:], math.Float32bits(tc.fov))
		b[15] = 1 // long form: ids and position
		c := &cur{b: b, e: len(b), o: &out{}}
		gCamera725A(c)
		if got := !c.bad && c.p == c.e; got != tc.want {
			t.Errorf("f32 %v: read exactly = %v, want %v", tc.fov, got, tc.want)
		}
	}
}

func TestWeaponDLongTags(t *testing.T) {
	long2 := append([]byte{1, 0x02, 0x00, 0x10}, make([]byte, 32)...)
	longA := append([]byte{1, 0x0A, 0x00, 0x00, 8, 0, 0, 0}, make([]byte, 16)...)
	shortA := append([]byte{1, 0x0A, 0x00, 0x00, 4, 0, 0, 0}, make([]byte, 8)...)
	for name, b := range map[string][]byte{
		"tag 02 long": long2, "tag 02": {1, 0x02, 0x00, 0x00}, "tag 0A long": longA, "tag 0A": shortA,
	} {
		c := &cur{b: b, e: len(b), o: &out{}}
		gD266(c, true)
		if c.bad || c.p != c.e {
			t.Errorf("%s: not read exactly (bad %v, %d of %d)", name, c.bad, c.p, c.e)
		}
	}
}
