package format

import (
	"encoding/binary"
	"math"
	"testing"
)

func putU32(b []byte, off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
func putU64(b []byte, off int, v uint64) { binary.LittleEndian.PutUint64(b[off:], v) }
func putF32(b []byte, off int, v float32) {
	binary.LittleEndian.PutUint32(b[off:], math.Float32bits(v))
}

// buildSpawnV4 assembles a synthetic V4 baseline: a 0x62 map-object spawn
// with one component and a one-entry loadout tail.
func buildSpawnV4() []byte {
	p := make([]byte, 0, 128)
	hdr := make([]byte, 64)
	putU32(hdr, 0, 0xFE857362)
	putU64(hdr, 4, 0xF001B212)
	putU32(hdr, 16, 0) // serial: always 0 on 0x62
	putF32(hdr, 20, 10.5)
	putF32(hdr, 24, -3.25)
	putF32(hdr, 28, 1.0)
	putF32(hdr, 32, 0) // pos.w
	putF32(hdr, 36, 0)
	putF32(hdr, 40, 0)
	putF32(hdr, 44, 0)
	putF32(hdr, 48, 1.0) // identity quat
	putU32(hdr, 52, 1)   // flags: 1 on 0x62 spawns
	p = append(p, hdr...)
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], 0) // n1 = 0
	p = append(p, tmp[:]...)
	binary.LittleEndian.PutUint32(tmp[:], 1) // n2 = 1
	p = append(p, tmp[:]...)
	binary.LittleEndian.PutUint32(tmp[:], ClassMapObjectV4)
	p = append(p, tmp[:]...)
	tail := make([]byte, 24)
	putU64(tail, 0, 0x37802D2204) // asset
	putU32(tail, 12, 10)          // category: weapon-like
	p = append(p, tail...)
	return p
}

func TestDecodeSpawnV4(t *testing.T) {
	p := buildSpawnV4()
	s, ok := DecodeSpawnV4(p)
	if !ok {
		t.Fatal("DecodeSpawnV4 rejected a valid baseline")
	}
	if s.Kind != 0x62 || s.UID != 0xF001B212 || s.Flags != 1 {
		t.Errorf("header fields wrong: %+v", s)
	}
	if s.Pos[0] != 10.5 || s.Pos[1] != -3.25 || s.Pos[2] != 1.0 || s.Pos[3] != 0 {
		t.Errorf("pos wrong: %v", s.Pos)
	}
	qn := 0.0
	for _, q := range s.Quat {
		qn += float64(q) * float64(q)
	}
	if math.Abs(qn-1) > 0.001 {
		t.Errorf("quat not unit: %v", s.Quat)
	}
	if s.Class != ClassMapObjectV4 || len(s.Components) != 1 {
		t.Errorf("class/components wrong: %+v", s)
	}
	if len(s.Loadout) != 1 || s.Loadout[0].Value != 0x37802D2204 || s.Loadout[0].Category != 10 {
		t.Errorf("loadout wrong: %+v", s.Loadout)
	}
	if got := EntityClassV4(p); got != ClassMapObjectV4 {
		t.Errorf("EntityClassV4 = 0x%08X", got)
	}
	// A tail that is not a whole number of 24-byte entries must fail.
	if _, ok := DecodeSpawnV4(append(append([]byte{}, p...), 0)); ok {
		t.Error("DecodeSpawnV4 accepted a tail of 25 bytes")
	}
	// Truncation must fail.
	if _, ok := DecodeSpawnV4(p[:40]); ok {
		t.Error("DecodeSpawnV4 accepted a truncated baseline")
	}
}

// transformOnlyRecord builds an update carrying only a transform group
// (S = pos + quat).
func transformOnlyRecord() []byte {
	d := make([]byte, 0, 38)
	hdr := []byte{0x60, 0x73, 0x85, 0xFE, 0x80, 0x03}
	d = append(d, hdr...)
	pos := make([]byte, 16)
	putF32(pos, 0, 1)
	putF32(pos, 4, 2)
	putF32(pos, 8, 3)
	d = append(d, pos...)
	quat := make([]byte, 16)
	putF32(quat, 12, 1)
	d = append(d, quat...)
	return d
}

func TestFrameUpdateV4Transform(t *testing.T) {
	if !FrameUpdateV4(ClassPlayerV4, transformOnlyRecord()) {
		t.Error("transform-only record did not frame (player class)")
	}
	if !FrameUpdateV4(CompHeld, transformOnlyRecord()) {
		t.Error("transform-only record did not frame (held class)")
	}
	// Attach list: S = pos + attach, one empty 0xFF item.
	d := []byte{0x60, 0x73, 0x85, 0xFE, 0x80, 0x11}
	pos := make([]byte, 16)
	putF32(pos, 8, -100)
	d = append(d, pos...)
	d = append(d, 0x01, 0xFF, 0, 0, 0, 0, 0, 0, 0, 0) // n=1, one empty item
	if !FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("transform with attach list did not frame")
	}
	// Corrupt the attach tag: framing must fail.
	d[23] = 0x42
	if FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("record with a corrupt attach item framed")
	}
}

// stateBlockV4 builds the minimal 78-byte player state block.
func stateBlockV4() []byte {
	b := make([]byte, 78)
	b[0], b[1], b[7], b[11] = 1, 1, 1, 1
	putU32(b, 12, 0x092BA12D)
	putU32(b, 16, 0x092BA12D)
	putU64(b, 20, 0xF001B981)
	putF32(b, 44, 1)
	putF32(b, 60, 1)
	putU32(b, 64, 0xFFFFFFFF)
	putF32(b, 68, 1)
	putF32(b, 72, -1)
	return b
}

// event11V4 builds the minimal event group (one entry, mask 0xFFFFFF,
// payload count 0).
func event11V4() []byte {
	b := []byte{0x01}
	f := make([]byte, 4)
	putF32(f, 0, 0.0167)
	b = append(b, f...)
	b = append(b, 0xFF, 0xFF, 0xFF, 0x00, 0x00, 0x00)
	return b
}

func TestFrameUpdateV4PlayerStateSection(t *testing.T) {
	// M=0x28: [event][state block].
	d := []byte{0x60, 0x73, 0x85, 0xFE, 0x28}
	d = append(d, event11V4()...)
	d = append(d, stateBlockV4()...)
	if !FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("player M=0x28 record did not frame")
	}
	// M=0x08: [state block] alone.
	d = []byte{0x60, 0x73, 0x85, 0xFE, 0x08}
	d = append(d, stateBlockV4()...)
	if !FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("player M=0x08 record did not frame")
	}
	// A block whose twin hash fields disagree must not frame.
	bad := []byte{0x60, 0x73, 0x85, 0xFE, 0x08}
	blk := stateBlockV4()
	putU32(blk, 16, 0xDEADBEEF)
	bad = append(bad, blk...)
	if FrameUpdateV4(ClassPlayerV4, bad) {
		t.Error("state block with mismatched hashes framed")
	}
}

func TestFrameUpdateV4EventClasses(t *testing.T) {
	// ClassEventV4, M=0x20: the event group alone.
	d := []byte{0x60, 0x73, 0x85, 0xFE, 0x20}
	d = append(d, event11V4()...)
	if !FrameUpdateV4(ClassEventV4, d) {
		t.Error("event-class M=0x20 record did not frame")
	}
	// Polyline class, M=0x40: [u32 2][2 x vec4].
	d = []byte{0x60, 0x73, 0x85, 0xFE, 0x40}
	n := make([]byte, 4)
	putU32(n, 0, 2)
	d = append(d, n...)
	d = append(d, make([]byte, 32)...)
	if !FrameUpdateV4(ClassPolylineV4, d) {
		t.Error("polyline record did not frame")
	}
	// One point short: must not frame.
	if FrameUpdateV4(ClassPolylineV4, d[:len(d)-16]) {
		t.Error("truncated polyline record framed")
	}
}

// TestFrameUpdateV4NegativeControl: the V4 grammar must not frame records
// of the modern (V7+) framing, whose packets carry a [ref][size] header
// and whose entries are prefixed by a [u16 count].
func TestFrameUpdateV4NegativeControl(t *testing.T) {
	// A modern merged-entry fragment: [u16 count=1][ref u64][size u32]
	// [archetype][mask][S=0 transform] — the shape WalkEntities reads.
	d := []byte{0x01, 0x00}
	d = append(d, make([]byte, 8)...) // ref
	sz := make([]byte, 4)
	putU32(sz, 0, 5)
	d = append(d, sz...)
	d = append(d, 0x60, 0x73, 0x85, 0xFE, 0x80, 0x00)
	if FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("V4 grammar framed a modern-framed entry")
	}
	// A modern spawn payload (with its [u32 n][components] at +53 and the
	// 17-byte trailer) must not decode as a V4 spawn: build one whose
	// V4 loadout tail is not a multiple of 24 bytes.
	p := buildSpawnV4()
	p = append(p, make([]byte, 17)...)
	if _, ok := DecodeSpawnV4(p); ok {
		t.Error("DecodeSpawnV4 accepted a payload with a 17-byte trailer")
	}
	// An update of the wrong packet type must not frame.
	d = transformOnlyRecord()
	d[0] = 0x61
	if FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("FrameUpdateV4 framed a non-update packet")
	}
}
