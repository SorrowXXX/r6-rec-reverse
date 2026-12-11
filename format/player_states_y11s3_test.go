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
