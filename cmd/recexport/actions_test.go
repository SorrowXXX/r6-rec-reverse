package main

import (
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// TestActionRow decodes a Y11S4 player block and checks the actions.csv row.
func TestActionRow(t *testing.T) {
	blob := make([]byte, 726)
	binary.LittleEndian.PutUint32(blob, 0x1DA01F18)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(blob[4+off:], v) }
	put(72, 1)   // category: throw
	put(84, 3)   // phase: release
	put(68, 544) // Razorbloom Shell
	a, ok := format.DecodePlayerActions(blob)
	if !ok {
		t.Fatal("Y11S4 block rejected")
	}
	if got, want := actionRow("P3", a), []string{"P3", "throw", "release", "544", "Razorbloom Shell"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	put(72, 9) // unmapped category and phase: the game's numbers
	put(84, 8)
	put(68, 999) // unnamed item
	a, _ = format.DecodePlayerActions(blob)
	if got, want := actionRow("P3", a), []string{"P3", "9", "8", "999", ""}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	if got, want := actionRow("P1", format.PlayerActions{}), []string{"P1", "none", "", "", ""}; !reflect.DeepEqual(got, want) {
		t.Fatalf("idle: got %v, want %v", got, want)
	}
}
