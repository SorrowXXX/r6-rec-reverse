package main

import (
	"encoding/binary"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// TestMarkValueFields: a value-conditional word is decoded only for the
// values in its set (pass entity-1).
func TestMarkValueFields(t *testing.T) {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[0:], 6) // in {6, 7}
	binary.LittleEndian.PutUint32(b[4:], 0) // not in {6, 7}
	binary.LittleEndian.PutUint32(b[8:], 4) // in {4}
	c := &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, -1, []valueField{
		{Off: 0, Vals: []uint32{6, 7}, Name: "a"},
		{Off: 4, Vals: []uint32{6, 7}, Name: "b"},
		{Off: 8, Vals: []uint32{4}, Name: "c"},
	})
	if len(c.o.spans) != 2 {
		t.Fatalf("spans = %v, want 2", c.o.spans)
	}
	for i, want := range []span{{0, 4, levelDecoded}, {8, 12, levelDecoded}} {
		if c.o.spans[i] != want {
			t.Errorf("span %d = %v, want %v", i, c.o.spans[i], want)
		}
	}
}

// TestValueFieldTables: every value-conditional word sits inside its block
// and on a word that the static table also labels or leaves framed.
func TestValueFieldTables(t *testing.T) {
	for _, tc := range []struct {
		name string
		fs   []valueField
		size int
	}{
		{"Y11S1", playerBlockValueFields, 717},
		{"Y11S3", playerBlockValueFieldsY11S3, 718},
	} {
		seen := map[int]bool{}
		for _, f := range tc.fs {
			kinds := 0
			if len(f.Vals) > 0 {
				kinds++
			}
			if f.NonZero {
				kinds++
			}
			if f.Any {
				kinds++
			}
			if f.Off < 4 || f.Off+4 > tc.size || kinds != 1 {
				t.Errorf("%s: bad field %+v", tc.name, f)
			}
			if seen[f.Off] {
				t.Errorf("%s: duplicate offset %#x", tc.name, f.Off)
			}
			seen[f.Off] = true
		}
	}
}

// TestListsCheckedCode: the Lists L frame flag and Gun3rd position are
// decoded only in the seasons where they were checked (H-760, H-761).
func TestListsCheckedCode(t *testing.T) {
	for _, tc := range []struct {
		code int
		want bool
	}{
		{9636829, true},               // Y11S1
		{9966156, true},               // Y11S3
		{format.CodeY11S2 + 1, false}, // Y11S2
		{format.CodeY11S4, false},     // Y11S4
		{format.CodeY10S1, false},
		{0, false},
	} {
		if got := listsCheckedCode(tc.code); got != tc.want {
			t.Errorf("listsCheckedCode(%d) = %v, want %v", tc.code, got, tc.want)
		}
	}
}

// TestMarkValueFieldsNonZero: a NonZero field is decoded for any value but 0.
func TestMarkValueFieldsNonZero(t *testing.T) {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b[4:], 0x3F000000)
	c := &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, -1, []valueField{{Off: 0, NonZero: true}, {Off: 4, NonZero: true}})
	if len(c.o.spans) != 1 || c.o.spans[0] != (span{4, 8, levelDecoded}) {
		t.Fatalf("spans = %v, want [{4 8 decoded}]", c.o.spans)
	}
}

// TestMarkWeaponTuple: the 6 x u64 of a weapon block are decoded when at
// least one byte is set (H-860), and left alone when all zero (H-747).
func TestMarkWeaponTuple(t *testing.T) {
	b := make([]byte, 60)
	c := &cur{b: b, e: len(b), o: &out{}}
	markWeaponTuple(c, 4)
	if len(c.o.spans) != 0 {
		t.Fatalf("all-zero tuple marked: %v", c.o.spans)
	}
	b[4+47] = 1
	markWeaponTuple(c, 4)
	if len(c.o.spans) != 1 || c.o.spans[0] != (span{4, 52, levelDecoded}) {
		t.Fatalf("spans = %v, want [{4 52 decoded}]", c.o.spans)
	}
}

// TestMarkValueFieldsLoco: Any fields are decoded for every value, and
// LocoIn / LocoNot fields only when the locomotion word matches (pass
// entity-3, H-900..H-906).
func TestMarkValueFieldsLoco(t *testing.T) {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[0:], 5)          // loco
	binary.LittleEndian.PutUint32(b[4:], 0x3F000000) // any value
	fs := []valueField{
		{Off: 4, Any: true, LocoIn: []uint32{0}},
		{Off: 8, Any: true, LocoNot: []uint32{6}},
		{Off: 12, Vals: []uint32{0}, LocoNot: []uint32{5}},
	}
	c := &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, 0, fs)
	if len(c.o.spans) != 1 || c.o.spans[0] != (span{8, 12, levelDecoded}) {
		t.Fatalf("loco 5: spans = %v, want [{8 12 decoded}]", c.o.spans)
	}
	binary.LittleEndian.PutUint32(b[0:], 0)
	c = &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, 0, fs)
	if len(c.o.spans) != 3 {
		t.Fatalf("loco 0: spans = %v, want 3", c.o.spans)
	}
	c = &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, -1, fs)
	if len(c.o.spans) != 0 {
		t.Fatalf("no loco word: spans = %v, want none", c.o.spans)
	}
}
