package format

import (
	"encoding/binary"
	"math"
	"testing"
)

func putU16(b []byte, off int, v uint16) { binary.LittleEndian.PutUint16(b[off:], v) }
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

// eventA0V4 builds the event-class 0x20 form with a non-0xFFFFFF
// field mask: [u8 01][f32 dt][u8 0xFF][u16 count][count bytes]
// [u8 0].
func eventA0V4(dt float32, payload []byte) []byte {
	b := []byte{0x01}
	f := make([]byte, 4)
	putF32(f, 0, dt)
	b = append(b, f...)
	b = append(b, 0xFF)
	n := make([]byte, 2)
	putU16(n, 0, uint16(len(payload)))
	b = append(b, n...)
	b = append(b, payload...)
	b = append(b, 0x00)
	return b
}

func TestFrameUpdateV4EventA0(t *testing.T) {
	// ClassEventV4, M=0xA0: transform + the A0-form event group
	// (14 B, count 5).
	d := []byte{0x60, 0x73, 0x85, 0xFE, 0xA0, 0x03}
	pos := make([]byte, 16)
	putF32(pos, 0, 1)
	d = append(d, pos...)
	quat := make([]byte, 16)
	putF32(quat, 12, 1)
	d = append(d, quat...)
	d = append(d, eventA0V4(0.019, []byte{0x9f, 0x15, 0x48, 0xbe, 0x00})...)
	if !FrameUpdateV4(ClassEventV4, d) {
		t.Error("event-class M=0xA0 record did not frame")
	}
	// The 37-byte form (count 28, mostly zeros).
	d2 := []byte{0x60, 0x73, 0x85, 0xFE, 0xA0, 0x03}
	d2 = append(d2, pos...)
	d2 = append(d2, quat...)
	payload := append([]byte{0x94, 0xcf, 0xf5, 0x00}, make([]byte, 24)...)
	d2 = append(d2, eventA0V4(0.017, payload)...)
	if !FrameUpdateV4(ClassEventV4, d2) {
		t.Error("event-class M=0xA0 37-byte record did not frame")
	}
	// A wrong terminator must fail.
	bad := append([]byte{}, d...)
	bad[len(bad)-1] = 0x01
	if FrameUpdateV4(ClassEventV4, bad) {
		t.Error("A0 record with a bad terminator framed")
	}
	// A standard-form event with a corrupted mask must fail.
	bad2 := []byte{0x60, 0x73, 0x85, 0xFE, 0x20}
	ev := event11V4()
	ev[7] = 0xFE
	bad2 = append(bad2, ev...)
	if FrameUpdateV4(ClassEventV4, bad2) {
		t.Error("standard event with a corrupted mask framed")
	}
}

// animGroupV4 builds a synthetic player animation-form 0x40 group:
// [a][b][lists][u64 0][sin 0.6][cos 0.8][1.0][1.0][u16 120]
// [UID?][0x80 field?][u32 0][u32 5][u16 256][two sections][u16 0].
// The sections are a 64-byte pose entry (N=3) and a 77-byte entry (N=1),
// both ending in [N][FF FF FF][-1.0][-1.0].
func animGroupV4(a, b byte) []byte {
	g := []byte{a, b}
	if a&0x08 != 0 {
		g = append(g, 0x01)
		var u [8]byte
		putU64(u[:], 0, 0xF001B2BE)
		g = append(g, u[:]...)
	}
	if a&0x02 != 0 {
		var u [2]byte
		binary.LittleEndian.PutUint16(u[:], 1)
		g = append(g, u[:]...)
		var v [8]byte
		putU64(v[:], 0, 0xF001B980)
		g = append(g, v[:]...)
	}
	var tmp [8]byte
	putU64(tmp[:], 0, 0) // [u64 X] = 0
	g = append(g, tmp[:]...)
	var f [4]byte
	putF32(f[:], 0, 0.6) // sin
	g = append(g, f[:]...)
	putF32(f[:], 0, 0.8) // cos
	g = append(g, f[:]...)
	putF32(f[:], 0, 1) // f18
	g = append(g, f[:]...)
	putF32(f[:], 0, 1) // f22
	g = append(g, f[:]...)
	var u16 [2]byte
	binary.LittleEndian.PutUint16(u16[:], 120)
	g = append(g, u16[:]...)
	if a&0x40 != 0 {
		var u [8]byte
		putU64(u[:], 0, 0xF001AE66)
		g = append(g, u[:]...)
	}
	if a&0x80 != 0 {
		var h [8]byte
		putU64(h[:], 0, 0x3DA486F8BDA9821A)
		g = append(g, h[:]...)
		g = append(g, 0, 0, 0) // u24 0
		putF32(f[:], 0, -0.04)
		g = append(g, f[:]...)
		putF32(f[:], 0, -0.16)
		g = append(g, f[:]...)
	}
	var w [4]byte
	putU32(w[:], 0, 0)
	g = append(g, w[:]...)
	putU32(w[:], 0, 5)
	g = append(g, w[:]...)
	binary.LittleEndian.PutUint16(u16[:], 0x0100)
	g = append(g, u16[:]...)
	// Section 1: 64 bytes, N=3.
	s1 := make([]byte, 64)
	putU64(s1, 0, 0x472CEAA0B675F36C)
	putU32(s1, 8, 0xF001AE53)
	putF32(s1, 32, 1)
	putF32(s1, 48, 1)
	s1[52] = 3
	s1[53], s1[54], s1[55] = 0xFF, 0xFF, 0xFF
	putF32(s1, 56, -1)
	putF32(s1, 60, -1)
	g = append(g, s1...)
	// Section 2: 77 bytes, N=1.
	s2 := make([]byte, 77)
	putU32(s2, 4, 0x00030000)
	copy(s2[12:], []byte{0x6c, 0xf3, 0x75, 0xb6, 0x6e, 0x2f, 0x5d, 0x2e, 0xcf, 0xb2, 0x01, 0xf0})
	putU32(s2, 24, 0xF0)
	putU32(s2, 48, 63)
	putF32(s2, 60, math.Float32frombits(0x80000000)) // -0.0
	s2[64] = 0x3F
	s2[65] = 1
	s2[66], s2[67], s2[68] = 0xFF, 0xFF, 0xFF
	putF32(s2, 69, -1)
	putF32(s2, 73, -1)
	g = append(g, s2...)
	g = append(g, 0, 0) // u16 0
	return g
}

// animRecordV4 builds a synthetic player update record carrying the
// animation-form 0x40 group, with a transform when mask&0x80.
func animRecordV4(mask, a, b byte) []byte {
	d := []byte{0x60, 0x73, 0x85, 0xFE, mask}
	if mask&0x80 != 0 {
		d = append(d, 0x03) // S = pos + quat
		pos := make([]byte, 16)
		putF32(pos, 0, 1)
		d = append(d, pos...)
		quat := make([]byte, 16)
		putF32(quat, 12, 1)
		d = append(d, quat...)
	}
	d = append(d, animGroupV4(a, b)...)
	return d
}

func TestPlayerAnimLenV4(t *testing.T) {
	g := animGroupV4(0x04, 0x00)
	if l := playerAnimLenV4(g, len(g)); l != len(g) {
		t.Errorf("playerAnimLenV4 base form = %d, want %d", l, len(g))
	}
	// UID variant (a&0x40) and 0x80-field variant.
	if l := playerAnimLenV4(animGroupV4(0x64, 0x01), len(animGroupV4(0x64, 0x01))); l < 0 {
		t.Error("playerAnimLenV4 rejected the a=0x64 (UID) form")
	}
	if l := playerAnimLenV4(animGroupV4(0x84, 0x00), len(animGroupV4(0x84, 0x00))); l < 0 {
		t.Error("playerAnimLenV4 rejected the a=0x84 (0x80 field) form")
	}
	// UID-list variants (a&0x08, a&0x02).
	if l := playerAnimLenV4(animGroupV4(0x0C, 0x02), len(animGroupV4(0x0C, 0x02))); l < 0 {
		t.Error("playerAnimLenV4 rejected the a=0x0C (u8 list) form")
	}
	if l := playerAnimLenV4(animGroupV4(0x06, 0x00), len(animGroupV4(0x06, 0x00))); l < 0 {
		t.Error("playerAnimLenV4 rejected the a=0x06 (u16 list) form")
	}
	// Bad 0x0100 anchor must fail.
	bad := animGroupV4(0x04, 0x00)
	bad[36], bad[37] = 0, 0
	if playerAnimLenV4(bad, len(bad)) >= 0 {
		t.Error("playerAnimLenV4 accepted a group with a corrupt 0x0100 anchor")
	}
	// Bad terminator (neither float -1.0) must fail. The last section's
	// terminator floats sit at len-10 (A) and len-6 (B).
	bad = animGroupV4(0x04, 0x00)
	putF32(bad, len(bad)-10, 0.5)
	putF32(bad, len(bad)-6, 0.5)
	if playerAnimLenV4(bad, len(bad)) >= 0 {
		t.Error("playerAnimLenV4 accepted a group with a corrupt terminator")
	}
	// Bit 0x01 of a is not a known list selector.
	if playerAnimLenV4(animGroupV4(0x05, 0x03), len(animGroupV4(0x05, 0x03))) >= 0 {
		t.Error("playerAnimLenV4 accepted the a=0x05 form")
	}
	// Truncation must fail.
	if playerAnimLenV4(g[:len(g)-1], len(g)-1) >= 0 {
		t.Error("playerAnimLenV4 accepted a truncated group")
	}
}

func TestFrameUpdateV4PlayerAnim(t *testing.T) {
	// M=0x68: animation form running to the record end.
	if !FrameUpdateV4(ClassPlayerV4, animRecordV4(0x68, 0x04, 0x00)) {
		t.Error("player M=0x68 anim record did not frame")
	}
	// M=0xE8: transform + animation form to the record end.
	if !FrameUpdateV4(ClassPlayerV4, animRecordV4(0xE8, 0x04, 0x00)) {
		t.Error("player M=0xE8 anim record did not frame")
	}
	// M=0xE8 with the UID variant.
	if !FrameUpdateV4(ClassPlayerV4, animRecordV4(0xE8, 0x64, 0x01)) {
		t.Error("player M=0xE8 anim record (a=0x64) did not frame")
	}
	// M=0xC8: animation form followed by a trailing 78-byte state
	// block (suffix-delimited, the pre-existing acceptance path).
	d := animRecordV4(0xC8, 0x04, 0x00)
	d = append(d, stateBlockV4()...)
	if !FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("player M=0xC8 anim record with a trailing state block did not frame")
	}
	// A corrupt terminator must not frame.
	d = animRecordV4(0x68, 0x04, 0x00)
	putF32(d, len(d)-10, 0.5)
	putF32(d, len(d)-6, 0.5)
	if FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("anim record with a corrupt terminator framed")
	}
	// A corrupt 0x0100 anchor must not frame.
	d = animRecordV4(0x68, 0x04, 0x00)
	d[5+36], d[5+37] = 0, 0
	if FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("anim record with a corrupt 0x0100 anchor framed")
	}
}

// spliceZeros returns g with n zero bytes inserted at offset off.
func spliceZeros(g []byte, off, n int) []byte {
	out := make([]byte, 0, len(g)+n)
	out = append(out, g[:off]...)
	out = append(out, make([]byte, n)...)
	out = append(out, g[off:]...)
	return out
}

func TestPlayerAnimLenV4ShiftedAnchor(t *testing.T) {
	// In animGroupV4(0x04, b) the [u32 0][u32 5][u16 0x0100] anchor
	// triple starts at offset 28. Bodies whose b byte carries the
	// 0x02/0x04/0x40 bits insert measured fields before it (12 bytes
	// per 0x02/0x04 bit, 8 bytes for 0x40).
	base := animGroupV4(0x04, 0x02)
	if l := playerAnimLenV4(spliceZeros(base, 28, 12), len(base)+12); l != len(base)+12 {
		t.Error("playerAnimLenV4 rejected the b=0x02 (+12) anchor shift")
	}
	base = animGroupV4(0x24, 0x43)
	if l := playerAnimLenV4(spliceZeros(base, 28, 20), len(base)+20); l != len(base)+20 {
		t.Error("playerAnimLenV4 rejected the b=0x43 (+20) anchor shift")
	}
	base = animGroupV4(0x24, 0x41)
	if l := playerAnimLenV4(spliceZeros(base, 28, 8), len(base)+8); l != len(base)+8 {
		t.Error("playerAnimLenV4 rejected the b=0x41 (+8) anchor shift")
	}
	// A shifted group whose sections are then truncated must fail.
	g := spliceZeros(animGroupV4(0x04, 0x02), 28, 12)
	if playerAnimLenV4(g[:len(g)-1], len(g)-1) >= 0 {
		t.Error("playerAnimLenV4 accepted a truncated shifted-anchor group")
	}
	// Full record: M=0x68 (no transform group under this mask),
	// shifted-anchor anim group running to the record end.
	d := []byte{0x60, 0x73, 0x85, 0xFE, 0x68}
	d = append(d, spliceZeros(animGroupV4(0x04, 0x02), 28, 12)...)
	if !FrameUpdateV4(ClassPlayerV4, d) {
		t.Error("player M=0x68 record with a b=0x02 shifted anchor did not frame")
	}
}

func TestPlayerAnimLenV4GateVariants(t *testing.T) {
	// A direction pair scaled well below the common range: sin=0.2,
	// cos=0.1 gives norm^2 = 0.05, measured on valid corpus bodies.
	g := animGroupV4(0x04, 0x00)
	putF32(g, 10, 0.2)
	putF32(g, 14, 0.1)
	if l := playerAnimLenV4(g, len(g)); l != len(g) {
		t.Error("playerAnimLenV4 rejected a low-norm direction pair")
	}
	// The variant anchor 0x0101 (with [f32][2] before it).
	g = animGroupV4(0x04, 0x01)
	putF32(g, 28, 0.15)
	putU32(g, 32, 2)
	binary.LittleEndian.PutUint16(g[36:], 0x0101)
	if l := playerAnimLenV4(g, len(g)); l != len(g) {
		t.Error("playerAnimLenV4 rejected the 0x0101 anchor variant")
	}
	// An unmeasured anchor value must still fail.
	g = animGroupV4(0x04, 0x00)
	binary.LittleEndian.PutUint16(g[36:], 0x0102)
	if playerAnimLenV4(g, len(g)) >= 0 {
		t.Error("playerAnimLenV4 accepted anchor 0x0102")
	}
}

func TestPlayerAnimLenV4LongPrefix(t *testing.T) {
	// A b=0x02 body with a 76-byte structured prefix before the
	// anchor, and a direction pair with norm^2 ~1.15.
	g := animGroupV4(0x24, 0x02)
	putF32(g, 10, -0.484)
	putF32(g, 14, 0.955)
	g = spliceZeros(g, 28, 76)
	if l := playerAnimLenV4(g, len(g)); l != len(g) {
		t.Error("playerAnimLenV4 rejected the 76-byte prefix form")
	}
}

func TestFrameUpdateV4MapPlaced(t *testing.T) {
	// One block (flag 1) with one entry: 4 + 109 + 40 = 153 bytes,
	// the modal corpus length for this group.
	g := make([]byte, 153)
	putU32(g, 0, 1) // K
	g[4] = 1        // block flag
	putF32(g, 4+13, 1)
	binary.LittleEndian.PutUint16(g[4+39:], 0xFFFF)
	putU32(g, 4+101, 0xFFFFFFFF)
	putU32(g, 4+105, 1) // N
	ent := 4 + 109
	putF32(g, ent+12, 0)    // entry pos w
	putF32(g, ent+16+12, 1) // entry quat w (unit)
	putF32(g, ent+36, 0.5)  // entry weight
	if l := mapPlacedLenV4(g); l != len(g) {
		t.Fatalf("mapPlacedLenV4 = %d, want %d", l, len(g))
	}
	d := []byte{0x60, 0x73, 0x85, 0xFE, 0x40}
	d = append(d, g...)
	if !FrameUpdateV4(CompPlaced, d) {
		t.Error("map-object M=0x40 record did not frame")
	}
	// An out-of-range entry weight must fail.
	bad := append([]byte(nil), g...)
	putF32(bad, ent+36, 1.5)
	if mapPlacedLenV4(bad) >= 0 {
		t.Error("mapPlacedLenV4 accepted weight 1.5")
	}
	// K = 0 must fail.
	bad = append([]byte(nil), g...)
	putU32(bad, 0, 0)
	if mapPlacedLenV4(bad) >= 0 {
		t.Error("mapPlacedLenV4 accepted K=0")
	}
}

func TestFrameUpdateV4EventTraj(t *testing.T) {
	// M=0xA8: transform, then the trajectory block (n=0) and a
	// trailing empty event group.
	d := []byte{0x60, 0x73, 0x85, 0xFE, 0xA8, 0x03}
	pos := make([]byte, 16)
	putF32(pos, 0, 1)
	d = append(d, pos...)
	quat := make([]byte, 16)
	putF32(quat, 12, 1)
	d = append(d, quat...)
	traj := make([]byte, 65)
	putU32(traj, 0, 0xF0051C10)
	putF32(traj, 8, 1)
	putF32(traj, 12, 2)
	putF32(traj, 16, 3)
	putF32(traj, 32, 0.6)
	putF32(traj, 36, 0.8)
	putU32(traj, 40, 1)
	copy(traj[44:], eventTrajConst)
	d = append(d, traj...)
	d = append(d, 0x00) // empty event group
	if !FrameUpdateV4(ClassEventV4, d) {
		t.Error("event M=0xA8 trajectory record did not frame")
	}
	// A broken header constant must fail.
	bad := append([]byte(nil), d...)
	bad[5+33+50] ^= 0xFF
	if FrameUpdateV4(ClassEventV4, bad) {
		t.Error("trajectory record with a corrupted constant block framed")
	}
}

func heldBlock49() []byte {
	b := make([]byte, 49)
	b[4] = 1
	putF32(b, 7, 1)
	putF32(b, 11, 1)
	for i := 15; i < 47; i++ {
		b[i] = 0xFF
	}
	return b
}

func heldRecord(mask byte, groups ...[]byte) []byte {
	d := []byte{0x60, 0x73, 0x85, 0xFE, mask, 0x03}
	pos := make([]byte, 16)
	putF32(pos, 0, 1)
	d = append(d, pos...)
	quat := make([]byte, 16)
	putF32(quat, 12, 1)
	d = append(d, quat...)
	for _, g := range groups {
		d = append(d, g...)
	}
	return d
}

func TestFrameUpdateV4CompHeldForms(t *testing.T) {
	// M=0xA0: the 49-byte block as the last group (the eventLen
	// shadowing regression: a leading zero byte must not win).
	if !FrameUpdateV4(CompHeld, heldRecord(0xA0, heldBlock49())) {
		t.Error("CompHeld M=0xA0 block49 record did not frame")
	}
	// M=0xC0: the trajectory-list 0x40 group, one item.
	item := make([]byte, 51)
	item[0] = 0x06
	putF32(item, 11, 0.5)
	putF32(item, 15, 1)
	item[43] = 0xFF
	grp := append([]byte{0x01}, item...)
	if !FrameUpdateV4(CompHeld, heldRecord(0xC0, grp)) {
		t.Error("CompHeld M=0xC0 trajectory-list record did not frame")
	}
	// M=0xB0: block49 in the 0x20 slot, then the 11-byte 0x10 form.
	tail := []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x00, 0x00, 0x00}
	putF32(tail, 1, 0.02)
	if !FrameUpdateV4(CompHeld, heldRecord(0xB0, heldBlock49(), tail)) {
		t.Error("CompHeld M=0xB0 block49 + 0x10-form record did not frame")
	}
	// A corrupted item marker must fail.
	bad := heldRecord(0xC0, grp)
	bad[5+33+1] = 0x07
	if FrameUpdateV4(CompHeld, bad) {
		t.Error("trajectory-list record with a corrupted item framed")
	}
}

func heldTrajItem(short bool) []byte {
	if short {
		it := make([]byte, 48)
		it[0] = 0x06
		putF32(it, 7, -22.6)
		putF32(it, 11, 0.5)
		putF32(it, 15, 1)
		putF32(it, 36, 22.9)
		it[40] = 0xFF
		return it
	}
	it := make([]byte, 51)
	it[0] = 0x06
	putF32(it, 7, -22.6)
	putF32(it, 11, 0.5)
	putF32(it, 15, 1)
	putF32(it, 39, 99.6)
	it[43] = 0xFF
	return it
}

// heldFormA20 builds the CompHeld 0x20 form A (49 B) with the
// [A B C D 0 B C D 0] f32 pattern and NN header byte nn.
func heldFormA20(nn byte) []byte {
	b := make([]byte, 49)
	b[0], b[1], b[4], b[5] = 1, 1, 1, 1
	b[6] = nn
	putF32(b, 7, 1)
	putF32(b, 11, 0.75)
	putF32(b, 15, -0.8)
	putF32(b, 19, -21.6)
	putF32(b, 23, 0.42)
	putF32(b, 27, 0)
	putF32(b, 31, -0.8)
	putF32(b, 35, -21.6)
	putF32(b, 39, 0.42)
	putF32(b, 43, 0)
	b[47] = 1
	return b
}

// heldBlock49x builds the relaxed 49-byte shared block form with
// header flags (f1, f2) and weights (w1, w2); when prefixed is true
// it prepends the 8-byte [f32 1.0][u32 0] prefix (57 B total).
func heldBlock49x(f1, f2 byte, w1, w2 float32, prefixed bool) []byte {
	b := make([]byte, 49)
	b[0] = 1
	b[1] = f1
	b[2] = f2
	b[4] = 1
	putF32(b, 7, w1)
	putF32(b, 11, w2)
	for i := 15; i < 47; i++ {
		b[i] = 0xFF
	}
	if !prefixed {
		return b
	}
	p := make([]byte, 8)
	putF32(p, 0, 1)
	return append(p, b...)
}

func held10tail() []byte {
	tail := []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x00, 0x00, 0x00}
	putF32(tail, 1, 0.02)
	return tail
}

func TestFrameUpdateV4CompHeldF0(t *testing.T) {
	// M=0xF0, form-A 0x20 (NN=02): element list [06 long][03][06
	// long][03][04] (5 elements) + form A + held10.
	listA := []byte{0x05}
	listA = append(listA, heldTrajItem(false)...)
	listA = append(listA, 0x03, 0x10, 0x00)
	listA = append(listA, heldTrajItem(false)...)
	listA = append(listA, 0x03, 0x10, 0x00)
	g04 := []byte{0x04, 0x00, 0x01, 0x00, 0x00, 0x80, 0x3f}
	listA = append(listA, g04...)
	if !FrameUpdateV4(CompHeld, heldRecord(0xF0, listA, heldFormA20(0x02), held10tail())) {
		t.Error("CompHeld M=0xF0 form-A record did not frame")
	}
	// M=0xF0, relaxed block49 0x20 (f1=1, w1=0): element list [06
	// short][03][02 04 08 + 32 zeros][0a] (4 elements) + block49
	// + held10.
	listB := []byte{0x04}
	listB = append(listB, heldTrajItem(true)...)
	listB = append(listB, 0x03, 0x10, 0x00)
	listB = append(listB, 0x02, 0x04, 0x08)
	listB = append(listB, make([]byte, 32)...)
	g0a := []byte{0x0a, 0x02, 0x00, 0x03, 0x00, 0x00, 0x00, 0x00}
	putF32(g0a, 4, -42.9)
	listB = append(listB, g0a...)
	if !FrameUpdateV4(CompHeld, heldRecord(0xF0, listB, heldBlock49x(1, 0, 0, 1, false), held10tail())) {
		t.Error("CompHeld M=0xF0 relaxed-block49 record did not frame")
	}
	// M=0xF0, prefixed 57-byte block49 0x20 (f2=1): element list
	// [01][03] (2 elements) + prefixed block49 + held10.
	listC := []byte{0x02, 0x01, 0x04, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x03, 0x00, 0x00}
	if !FrameUpdateV4(CompHeld, heldRecord(0xF0, listC, heldBlock49x(0, 1, 1, 1, true), held10tail())) {
		t.Error("CompHeld M=0xF0 prefixed-block49 record did not frame")
	}
	// A corrupted element marker must fail.
	bad := heldRecord(0xF0, listA, heldFormA20(0x02), held10tail())
	bad[38+1] = 0x07
	if FrameUpdateV4(CompHeld, bad) {
		t.Error("F0 record with a corrupted element marker framed")
	}
	// A broken form-A repeat pattern must fail.
	bad2 := heldRecord(0xF0, listA, heldFormA20(0x02), held10tail())
	bad2[38+len(listA)+31] ^= 0xFF
	if FrameUpdateV4(CompHeld, bad2) {
		t.Error("F0 record with a broken form-A repeat framed")
	}
}

func TestFrameUpdateV4CompHeldE0(t *testing.T) {
	// M=0xE0, 0a 40-byte form: [0a 01 08][32B X0X0 payload]
	// [0a][f32] (1 element) + held10 0x20.
	x := []byte{0x90, 0xb5, 0x35, 0xb2, 0x0f, 0x00, 0x00, 0x00}
	payload := append(append(append(append([]byte{}, x...), make([]byte, 8)...), x...), make([]byte, 8)...)
	g0a40 := append([]byte{0x0a, 0x01, 0x08}, payload...)
	g0a40 = append(g0a40, 0x0a, 0x00, 0x00, 0x00, 0x00)
	putF32(g0a40, len(g0a40)-4, -47.6)
	listA := append([]byte{0x01}, g0a40...)
	if !FrameUpdateV4(CompHeld, heldRecord(0xE0, listA, held10tail())) {
		t.Error("CompHeld M=0xE0 0a-40B record did not frame")
	}
	// M=0xE0, 07 element + 0a-long: [07][u64 1<<16][u16 0][u32 H]
	// [u32 15] + [0a 02 00 08][f32][f32 1.0][f32 0.79] (2
	// elements) + held10 0x20.
	g07 := make([]byte, 19)
	g07[0] = 0x07
	g07[3] = 0x01
	putU32(g07, 11, 0xd326b1bc)
	putU32(g07, 15, 15)
	g0aLong := make([]byte, 8)
	g0aLong[0], g0aLong[1], g0aLong[2], g0aLong[3] = 0x0a, 0x02, 0x00, 0x08
	putF32(g0aLong, 4, -47.6)
	g0aLong = append(g0aLong, []byte{0x00, 0x00, 0x80, 0x3f, 0x00, 0x00, 0x00, 0x00}...)
	putF32(g0aLong, 12, 0.79)
	listB := append([]byte{0x02}, g07...)
	listB = append(listB, g0aLong...)
	if !FrameUpdateV4(CompHeld, heldRecord(0xE0, listB, held10tail())) {
		t.Error("CompHeld M=0xE0 07 + 0a-long record did not frame")
	}
	// M=0xE0, 02 element with a 32B X0X0 payload (b*4, not a*b).
	g02 := append([]byte{0x02, 0x04, 0x08}, payload...)
	listC := append([]byte{0x01}, g02...)
	if !FrameUpdateV4(CompHeld, heldRecord(0xE0, listC, held10tail())) {
		t.Error("CompHeld M=0xE0 02-X0X0 record did not frame")
	}
	// A broken X0X0 payload (non-zero byte in a zero slot) must
	// fail.
	bad := heldRecord(0xE0, listA, held10tail())
	bad[38+1+3+8] = 0x01
	if FrameUpdateV4(CompHeld, bad) {
		t.Error("E0 record with a broken X0X0 payload framed")
	}
	// A 07 element with C=15 but H=0 must fail.
	bad2 := heldRecord(0xE0, listB, held10tail())
	bad2[38+1+11] = 0
	bad2[38+1+12] = 0
	bad2[38+1+13] = 0
	bad2[38+1+14] = 0
	if FrameUpdateV4(CompHeld, bad2) {
		t.Error("E0 record with a broken 07 H/C pair framed")
	}
}

func TestFrameUpdateV4Drone30(t *testing.T) {
	// Drone 0x30 = 0x20 event + 0x10 drone group, no transform.
	// The 51-byte 0x10 form: [00 01][9 flag bytes, each 0/1]
	// [10 u32 slots: 8 finite f32s + 2 small ints <= 3].
	droneRecord := func(groups ...[]byte) []byte {
		// No 0x80, so no transform and no S byte: the 0x20
		// group starts right after the 5-byte header.
		d := []byte{0x60, 0x73, 0x85, 0xFE, 0x30}
		for _, g := range groups {
			d = append(d, g...)
		}
		return d
	}
	g51 := make([]byte, 51)
	g51[0], g51[1] = 0, 1
	g51[2], g51[3], g51[4], g51[5], g51[6], g51[7], g51[8], g51[9], g51[10] = 0, 1, 1, 0, 0, 1, 1, 1, 1
	putF32(g51, 11, 1)
	putF32(g51, 15, 0.23)
	putF32(g51, 19, 0.13)
	putU32(g51, 23, 0)
	putU32(g51, 27, 1)
	putU32(g51, 31, 2)
	putF32(g51, 35, 1)
	putF32(g51, 39, 0.23)
	putF32(g51, 43, 0.13)
	putU32(g51, 47, 0)
	if !FrameUpdateV4(ClassDroneV4, droneRecord(held10tail(), g51)) {
		t.Error("drone M=0x30 51-byte record did not frame")
	}
	// The 107-byte 0x10 form: [01][48 B head][00]
	// [7 x [u32][u32 <= 255]][00 00].
	g107 := make([]byte, 107)
	g107[0] = 1
	putF32(g107, 1, 0.707)
	putF32(g107, 41, 1)
	for e := 0; e < 7; e++ {
		putU32(g107, 49+e*8, 0x66fc1e7b)
		putU32(g107, 49+e*8+4, uint32(65+e))
	}
	if !FrameUpdateV4(ClassDroneV4, droneRecord(held10tail(), g107)) {
		t.Error("drone M=0x30 107-byte record did not frame")
	}
	// A flag byte outside {0,1} must fail.
	bad := droneRecord(held10tail(), g51)
	bad[5+11+2] = 2
	if FrameUpdateV4(ClassDroneV4, bad) {
		t.Error("drone record with a bad flag byte framed")
	}
	// A small-int slot above 3 must fail.
	bad2 := droneRecord(held10tail(), g51)
	putU32(bad2, 5+11+27, 4)
	if FrameUpdateV4(ClassDroneV4, bad2) {
		t.Error("drone record with a bad small-int slot framed")
	}
}

func TestFrameUpdateV4PlayerC0FF(t *testing.T) {
	// Player M=0xC0: transform + the 12-byte 0x40 form
	// [u32 0xFFFFFFFF][u16][u8 round][u8 0xF0][u32 0].
	playerC0 := func(round byte) []byte {
		d := []byte{0x60, 0x73, 0x85, 0xFE, 0xC0, 0x03}
		pos := make([]byte, 16)
		putF32(pos, 0, 1)
		d = append(d, pos...)
		quat := make([]byte, 16)
		putF32(quat, 12, 1)
		d = append(d, quat...)
		body := []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x32, 0x8a, round, 0xF0, 0x00, 0x00, 0x00, 0x00}
		return append(d, body...)
	}
	if !FrameUpdateV4(ClassPlayerV4, playerC0(2)) {
		t.Error("player M=0xC0 FF-form record did not frame")
	}
	if !FrameUpdateV4(ClassPlayerV4, playerC0(5)) {
		t.Error("player M=0xC0 FF-form record (round 5) did not frame")
	}
	// A round number of 0 must fail.
	if FrameUpdateV4(ClassPlayerV4, playerC0(0)) {
		t.Error("player C0 record with round 0 framed")
	}
	// A wrong tag byte must fail.
	bad := playerC0(2)
	bad[len(bad)-5] = 0xF1
	if FrameUpdateV4(ClassPlayerV4, bad) {
		t.Error("player C0 record with a bad tag byte framed")
	}
}

func TestFrameUpdateV4PlayerShortFormSuffix(t *testing.T) {
	// The static-pose short form measured on the corpus: an 8-byte
	// 0x40 group [01 04 00 01 00 00 00 00], delimited by the trailing
	// state section.
	short := []byte{0x01, 0x04, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00}
	build := func(mask byte, middle ...[]byte) []byte {
		d := []byte{0x60, 0x73, 0x85, 0xFE, mask, 0x03}
		pos := make([]byte, 16)
		putF32(pos, 0, 1)
		d = append(d, pos...)
		quat := make([]byte, 16)
		putF32(quat, 12, 1)
		d = append(d, quat...)
		d = append(d, short...)
		for _, m := range middle {
			d = append(d, m...)
		}
		return d
	}
	// M=0xC8: [short group][state block].
	if !FrameUpdateV4(ClassPlayerV4, build(0xC8, stateBlockV4())) {
		t.Error("player M=0xC8 short-form record did not frame")
	}
	// M=0xE8: [short group][event][state block].
	if !FrameUpdateV4(ClassPlayerV4, build(0xE8, event11V4(), stateBlockV4())) {
		t.Error("player M=0xE8 short-form record did not frame")
	}
	// A state block whose twin hashes disagree must not frame.
	blk := stateBlockV4()
	putU32(blk, 16, 0xDEADBEEF)
	if FrameUpdateV4(ClassPlayerV4, build(0xC8, blk)) {
		t.Error("short-form record with a mismatched state block framed")
	}
	// A truncated state block must not frame.
	d := build(0xC8, stateBlockV4())
	if FrameUpdateV4(ClassPlayerV4, d[:len(d)-1]) {
		t.Error("short-form record with a truncated state block framed")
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
