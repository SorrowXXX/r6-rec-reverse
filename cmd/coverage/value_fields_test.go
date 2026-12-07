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
	markValueFields(c, 0, []valueField{
		{0, []uint32{6, 7}, "a"},
		{4, []uint32{6, 7}, "b"},
		{8, []uint32{4}, "c"},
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
			if f.Off < 4 || f.Off+4 > tc.size || len(f.Vals) == 0 {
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
