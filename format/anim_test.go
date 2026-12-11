package format

import (
	"encoding/binary"
	"testing"
)

func TestMeleeState(t *testing.T) {
	for hash, off := range map[uint32]int{0x42D554AB: 0x11C, 0x93FD52AC: 0x118, 0x2405010A: 0x124} {
		b := make([]byte, 722)
		binary.LittleEndian.PutUint32(b, hash)
		binary.LittleEndian.PutUint32(b[off:], 6)
		if st, ok := MeleeState(b); !ok || st != 6 {
			t.Errorf("%08X: MeleeState = %d, %v", hash, st, ok)
		}
	}
	b := make([]byte, 726)
	binary.LittleEndian.PutUint32(b, 0x1DA01F18) // Y11S4: not measured
	if _, ok := MeleeState(b); ok {
		t.Error("Y11S4 blob: ok = true")
	}
	if _, ok := MeleeState([]byte{1, 2}); ok {
		t.Error("short blob: ok = true")
	}
}
