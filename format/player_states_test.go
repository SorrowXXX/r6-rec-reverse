package format

import (
	"encoding/binary"
	"testing"
)

func TestDecodeY11S3PlayerStates(t *testing.T) {
	b := make([]byte, y11s3PlayerBlockLen)
	binary.LittleEndian.PutUint32(b, y11s3PlayerBlockHash)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[4+off:], v) }
	put(0x27C, 1)
	b[4+0x298] = 1
	put(0x1A8, 6)
	put(0x0A0, LadderClimbing)
	put(0x0A8, 3)
	put(0x03C, 7)
	s, ok := DecodeY11S3PlayerStates(b)
	want := PlayerStates{AbilityAmmo: 1, Tablet: true, ChargeEpisode: 6, Ladder: LadderClimbing, DBNOMoving: 3, Locomotion: 7}
	if !ok || s != want {
		t.Fatalf("got %+v, %v; want %+v", s, ok, want)
	}
	binary.LittleEndian.PutUint32(b, y11s4PlayerBlockHash)
	if _, ok := DecodeY11S3PlayerStates(b); ok {
		t.Error("a block of another season was read")
	}
	if _, ok := DecodeY11S3PlayerStates(b[:100]); ok {
		t.Error("a short block was read")
	}
}

func TestDecodeY11S4PlayerStates(t *testing.T) {
	b := make([]byte, y11s4PlayerBlockLen)
	binary.LittleEndian.PutUint32(b, y11s4PlayerBlockHash)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[4+off:], v) }
	put(0x288, 1)
	put(0x29C, 0x0001) // byte 0 is not the tablet
	put(0x1A8, 6)
	put(0x0A0, LadderSliding)
	put(0x0A8, 4)
	put(0x060, 7)
	want := PlayerStates{AbilityAmmo: 1, ChargeEpisode: 6, Ladder: LadderSliding, DBNOMoving: 4, Locomotion: 7}
	if s, ok := DecodePlayerStates(b); !ok || s != want {
		t.Fatalf("got %+v, %v; want %+v", s, ok, want)
	}
	put(0x29C, 0x0100)
	want.Tablet = true
	if s, ok := DecodePlayerStates(b); !ok || s != want {
		t.Fatalf("got %+v, %v; want %+v", s, ok, want)
	}
	if _, ok := DecodePlayerStates(b[:100]); ok {
		t.Error("a short block was read")
	}
}

func TestY11S4ReviveRoleAndDuration(t *testing.T) {
	b := make([]byte, y11s4PlayerBlockLen)
	binary.LittleEndian.PutUint32(b, y11s4PlayerBlockHash)
	binary.LittleEndian.PutUint32(b[4+96:], LocomotionRevive)
	binary.LittleEndian.PutUint32(b[4+196:], 4)
	binary.LittleEndian.PutUint32(b[4+588:], 0x3F000000)
	if a, ok := DecodePlayerActions(b); !ok || a.Locomotion != LocomotionRevive || a.ReviveRole != 4 || a.ActionDuration != 0.5 {
		t.Fatalf("got %+v, %v", a, ok)
	}
}

// The death marker is one byte: the bytes above it are not initialised and keep
// a value that is not 0 for whole matches (H-1700).
func TestDeathFlagIgnoresUninitialisedBytes(t *testing.T) {
	for _, hash := range []uint32{0x42D554AB, y11s4PlayerBlockHash} {
		b := make([]byte, y11s4PlayerBlockLen)
		binary.LittleEndian.PutUint32(b, hash)
		copy(b[8:], []byte{0, 0, 0, 0x54})
		if _, ok := DecodeDeathReaction(b); ok {
			t.Errorf("%08X: a living player was read as dead", hash)
		}
		b[8] = 1
		if _, ok := DecodeDeathReaction(b); !ok {
			t.Errorf("%08X: the death was not read", hash)
		}
	}
}
