package format_test

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

func TestDecodePlayerMoves(t *testing.T) {
	for hash, off := range map[uint32][4]int{
		0x42D554AB: {0x0A0, 0x188, 0x1D0, 0x080}, 0x93FD52AC: {0x0A4, 0x18C, 0x1D4, 0x04C},
		0x2405010A: {0x078, 0x190, 0x1D4, 0x0B0}, 0x1DA01F18: {0x080, 0x190, 0x1D8, 0x0B0},
	} {
		b := make([]byte, 600)
		put := func(o int, v uint32) { binary.LittleEndian.PutUint32(b[o:], v) }
		put(0, hash)
		put(4+off[0], format.VaultUp)
		put(4+off[1], math.Float32bits(2.5))
		put(4+off[2], format.EffectConcussion)
		put(4+off[2]+4, math.Float32bits(9))
		put(4+off[3], format.RopeWindow)
		want := format.PlayerMoves{Vault: format.VaultUp, FallHeight: 2.5, Effect: format.EffectConcussion, EffectSeconds: 9, RopePhase: format.RopeWindow}
		if m, ok := format.DecodePlayerMoves(b); !ok || m != want {
			t.Errorf("%08X: %+v, %v", hash, m, ok)
		}
		if _, ok := format.DecodePlayerMoves(b[:300]); ok {
			t.Errorf("%08X: a short block is read", hash)
		}
	}
	if _, ok := format.DecodePlayerMoves(make([]byte, 600)); ok {
		t.Error("a block of another season is read")
	}
	if _, ok := format.DecodePlayerMoves(nil); ok {
		t.Error("an empty block is read")
	}
}
