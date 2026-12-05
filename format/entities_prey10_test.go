package format_test

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Synthetic pre-Y10 bytes (no replay data): builders for SPAWN bodies and
// update groups in the layouts of H-520..H-525.

type bw struct{ b []byte }

func (w *bw) u8(v ...byte)  { w.b = append(w.b, v...) }
func (w *bw) u16(v uint16)  { w.b = binary.LittleEndian.AppendUint16(w.b, v) }
func (w *bw) u32(v uint32)  { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *bw) u64(v uint64)  { w.b = binary.LittleEndian.AppendUint64(w.b, v) }
func (w *bw) f32(v float32) { w.u32(math.Float32bits(v)) }
func (w *bw) zero(n int)    { w.b = append(w.b, make([]byte, n)...) }

var playerChainPreY10 = []uint32{format.CompPlayerD, format.CompPawn, format.CompPacket, format.CompLink, format.CompLists}
var weaponChainPreY10 = []uint32{format.CompWeaponD, format.CompPacket, format.CompLink, format.CompLists}

// spawnBodyPreY10 builds a SPAWN body: ref, u32 0, u32 serial, XYZ, quat,
// flag (u8, or u32 for Y7S4), parent, optional [u32 k][k x u64], chain.
func spawnBodyPreY10(flagU32, withList bool, chain []uint32) []byte {
	w := &bw{}
	w.u64(0xF0001234)
	w.u32(0)
	w.u32(0x00123456)
	w.f32(1)
	w.f32(2)
	w.f32(3)
	w.zero(12)
	w.f32(1)
	if flagU32 {
		w.u32(1)
	} else {
		w.u8(1)
	}
	w.u64(0xF0001200)
	if withList {
		w.u32(2)
		w.u64(0x0D_AC0A4C99)
		w.u64(0x2A_9CB9B840)
	}
	w.u32(uint32(len(chain)))
	for _, h := range chain {
		w.u32(h)
	}
	w.u64(0x37_802D16C1) // asset id
	w.u32(0)
	w.u32(0)
	w.u64(0)
	return w.b
}

func TestSpawnChainPreY10Layouts(t *testing.T) {
	for _, tc := range []struct {
		name            string
		flagU32, list   bool
		wantCountOffset int
	}{
		{"Y8S4/Y9S1", false, false, 53},
		{"Y8S1/Y8S2", false, true, 53 + 4 + 16},
		{"Y7S4", true, true, 56 + 4 + 16},
	} {
		ch, off, ok := format.SpawnChainPreY10(spawnBodyPreY10(tc.flagU32, tc.list, playerChainPreY10))
		if !ok || off != tc.wantCountOffset || len(ch) != 5 || ch[0] != format.CompPlayerD || ch[4] != format.CompLists {
			t.Errorf("%s: chain %x at %d ok=%v", tc.name, ch, off, ok)
		}
	}
	if _, _, ok := format.SpawnChainPreY10(spawnBodyPreY10(false, false, []uint32{0x12345678})); ok {
		t.Error("a chain of unknown hashes must be rejected")
	}
}

func TestPreY10ErasForCode(t *testing.T) {
	for _, tc := range []struct {
		code int
		want []format.PreY10Era
	}{
		{0, nil},
		{7338571, []format.PreY10Era{format.PreY10EraA}},
		{7958800, []format.PreY10Era{format.PreY10EraA}},
		{8000000, []format.PreY10Era{format.PreY10EraA, format.PreY10EraB}},
		{8119619, []format.PreY10Era{format.PreY10EraB}},
		{8211379, []format.PreY10Era{format.PreY10EraB}},
		{8300000, []format.PreY10Era{format.PreY10EraB, format.PreY10EraA}},
		{8365666, nil},
		{9319182, nil},
	} {
		got := format.PreY10ErasForCode(tc.code)
		if len(got) != len(tc.want) {
			t.Errorf("code %d: %v, want %v", tc.code, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("code %d: %v, want %v", tc.code, got, tc.want)
			}
		}
	}
}

// transformPQ writes a transform with position and orientation.
func transformPQ(w *bw) {
	w.u8(0x03)
	w.f32(10)
	w.f32(-5)
	w.f32(1)
	w.u32(0)
	w.zero(8)
	w.f32(0.6)
	w.f32(0.8)
}

// packetPreY10 writes [01][n|FF][n x 8][u16 len][hash][len-4 B][u8 m][m x 15].
func packetPreY10(w *bw, tags, body, tail int) {
	w.u8(1)
	if tags == 0 {
		w.u8(0xFF)
	} else {
		w.u8(byte(tags))
		for i := 0; i < tags; i++ {
			w.u32(0x4192B22B)
			w.u32(0x8C97120A)
		}
	}
	w.u16(uint16(4 + body))
	w.u32(0x1A0F3C42)
	w.zero(body)
	w.u8(byte(tail))
	w.zero(15 * tail)
}

// listsPreY10 writes one list [X][?][0][a][cnt=2] of two feet items, Y = 0x0101.
func listsPreY10(w *bw) {
	w.u8(1)
	w.u8(0, 0, 0, 0, 2)
	for _, h := range []uint32{0x58988870, 0x9B14362C} {
		w.u8(0x00)
		w.u32(h)
		w.zero(12)
		w.f32(1)
		w.zero(12)
		w.f32(1)
		w.f32(1)
	}
	w.u16(0x0101)
}

func walks(t *testing.T, era format.PreY10Era, chain []uint32, b []byte) []format.UpdateField {
	t.Helper()
	fs, ok := format.WalkUpdatePreY10(era, chain, b)
	if !ok {
		return nil
	}
	p := 0
	for _, f := range fs {
		if f.Off != p || f.Len < 0 {
			t.Fatalf("fields not contiguous at %d: %+v", p, f)
		}
		p += f.Len
	}
	if p != len(b) {
		t.Fatalf("fields cover %d of %d bytes", p, len(b))
	}
	return fs
}

func playerUpdateEraA() []byte {
	w := &bw{}
	w.u8(0xD4) // transform, player D, packet, lists
	transformPQ(w)
	w.u16(0x8006) // bits 1, 2, 15
	w.zero(12)
	w.f32(1)
	w.f32(0.9)
	w.u8(2)
	packetPreY10(w, 0, 40, 0)
	listsPreY10(w)
	return w.b
}

func TestWalkUpdatePreY10PlayerEraA(t *testing.T) {
	b := playerUpdateEraA()
	fs := walks(t, format.PreY10EraA, playerChainPreY10, b)
	if fs == nil {
		t.Fatal("era A player update not read exactly")
	}
	kinds := map[format.UpdateFieldKind]int{}
	for _, f := range fs {
		kinds[f.Kind]++
	}
	if kinds[format.FQuat] != 1 || kinds[format.FAnimBody] != 1 || kinds[format.FItemPayload] != 2 || kinds[format.FPlayerDField] != 3 {
		t.Errorf("field kinds %v", kinds)
	}
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraA, playerChainPreY10, b[:len(b)-1]); ok {
		t.Error("a truncated update must be rejected")
	}
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraA, playerChainPreY10, append(b, 0)); ok {
		t.Error("an update with a trailing byte must be rejected")
	}
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraB, playerChainPreY10, b); ok {
		t.Error("the era A player D group must not read as era B")
	}
}

func TestWalkUpdatePreY10PlayerEraB(t *testing.T) {
	w := &bw{}
	w.u8(0x54) // player D, packet, lists
	w.u32(0x00010006)
	w.zero(12)
	w.f32(1) // bit 1 aim
	w.zero(12)
	w.f32(1) // bit 2 quaternion
	w.u8(1)  // bit 16
	w.u8(1, 0xAA)
	packetPreY10(w, 2, 20, 1)
	listsPreY10(w)
	if walks(t, format.PreY10EraB, playerChainPreY10, w.b) == nil {
		t.Fatal("era B player update not read exactly")
	}
}

func TestWalkUpdatePreY10PlayerDBit6(t *testing.T) {
	for _, tc := range []struct {
		name string
		bit6 func(w *bw)
	}{
		{"three empty lists", func(w *bw) { w.zero(12) }},
		{"third list", func(w *bw) { w.u32(0); w.u32(0); w.u32(2); w.zero(96) }},
		{"65-byte entries", func(w *bw) { w.u32(2); w.zero(130) }},
	} {
		w := &bw{}
		w.u8(0x40)
		w.u16(0x00C0) // bits 6, 7
		tc.bit6(w)
		w.f32(0.5)
		if walks(t, format.PreY10EraA, playerChainPreY10, w.b) == nil {
			t.Errorf("%s: not read exactly", tc.name)
		}
	}
}

func TestWalkUpdatePreY10WeaponD(t *testing.T) {
	shot := func(w *bw) { w.u8(0x06); w.zero(46) }
	for _, tc := range []struct {
		name string
		era  format.PreY10Era
		tags func(w *bw)
		n    byte
	}{
		{"era A 0A short", format.PreY10EraA, func(w *bw) { w.u8(0x0A); w.u16(1); w.u8(3); w.f32(-53) }, 1},
		{"era A 0A sub 8", format.PreY10EraA, func(w *bw) { w.u8(0x0A); w.u16(1); w.u8(8); w.f32(-53); w.zero(8) }, 1},
		{"era B 0A sub 9", format.PreY10EraB, func(w *bw) { w.u8(0x0A); w.u16(1); w.u32(9); w.f32(-47) }, 1},
		{"era B 0A sub 8", format.PreY10EraB, func(w *bw) { w.u8(0x0A); w.u16(2); w.u32(8); w.f32(-47); w.zero(8) }, 1},
		{"02 long, 03, 04, shot", format.PreY10EraA, func(w *bw) {
			w.u8(0x02)
			w.u16(0x1004)
			w.zero(32)
			w.u8(0x03)
			w.u16(0x10)
			w.u8(0x04)
			w.zero(6)
			shot(w)
		}, 4},
	} {
		w := &bw{}
		w.u8(0x60) // weapon D, packet
		w.u8(tc.n)
		tc.tags(w)
		packetPreY10(w, 0, 28, 0)
		if walks(t, tc.era, weaponChainPreY10, w.b) == nil {
			t.Errorf("%s: not read exactly", tc.name)
		}
	}
	w := &bw{}
	w.u8(0x40)
	w.u8(1, 0x07, 0, 0)
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraA, weaponChainPreY10, w.b); ok {
		t.Error("an unknown weapon D tag must be rejected")
	}
}

func TestWalkUpdatePreY10TransformAttachments(t *testing.T) {
	w := &bw{}
	w.u8(0x80)
	w.u8(0x14) // S&4 u8, S&0x10 attachments
	w.u8(0)
	w.u8(2)
	w.u8(0xFE)
	w.u8(0xFF)
	w.u64(0xF0000001)
	w.u64(0xF0000002)
	for i := 0; i < 4; i++ {
		w.u32(0x6FA387E3)
	}
	w.u8(0)
	if walks(t, format.PreY10EraA, weaponChainPreY10, w.b) == nil {
		t.Fatal("attachment list not read exactly")
	}
	w.b[3] = 0x01 // unknown attachment kind
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraA, weaponChainPreY10, w.b); ok {
		t.Error("an unknown attachment kind must be rejected")
	}
}

func TestWalkUpdatePreY10RejectsBitsOutsideChain(t *testing.T) {
	// The weapon chain has 4 components: bits 0x40..0x08. Bit 0x04 is outside.
	w := &bw{}
	w.u8(0x04)
	w.u8(0)
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraA, weaponChainPreY10, w.b); ok {
		t.Error("a mask bit outside the chain must be rejected")
	}
}

// Era B player D bit 7 is a history list (H-532): [u32 n] n x ([type][24 | 64 B]).
func TestWalkUpdatePreY10PlayerDHistory(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items func(w *bw)
		n     int
	}{
		{"empty", func(w *bw) { w.u32(0) }, 0},
		{"types 1 and 3", func(w *bw) {
			w.u32(2)
			w.u8(1)
			w.u64(0x7FF71724D918)
			w.zero(16)
			w.u8(3)
			w.u64(0x7FF71724D938)
			w.zero(56)
		}, 2},
	} {
		w := &bw{}
		w.u8(0x40)
		w.u32(0x80) // bit 7
		tc.items(w)
		w.u8(0) // tail
		fs := walks(t, format.PreY10EraB, playerChainPreY10, w.b)
		if fs == nil {
			t.Errorf("%s: not read exactly", tc.name)
			continue
		}
		items := 0
		for _, f := range fs {
			if f.Kind == format.FPlayerDHistItem {
				items++
			}
		}
		if items != tc.n {
			t.Errorf("%s: %d history items, want %d", tc.name, items, tc.n)
		}
	}
	w := &bw{}
	w.u8(0x40)
	w.u32(0x80)
	w.u32(1)
	w.u8(4) // unknown item type
	w.zero(24)
	w.u8(0)
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraB, playerChainPreY10, w.b); ok {
		t.Error("history item type 4 must be rejected")
	}
}

// A list header with third byte 1 is followed by a 195-byte block and
// [a][cnt] before its items (H-532).
func TestWalkUpdatePreY10ListBlock(t *testing.T) {
	build := func(flag, hdrCnt byte) []byte {
		w := &bw{}
		w.u8(0x04) // lists only
		w.u8(1)
		w.u8(4, 5, flag, 0, hdrCnt)
		w.zero(195)
		w.u8(1, 1) // a, cnt
		w.u8(0x07)
		w.u32(0x02325860)
		w.u16(0x87)
		w.u64(0xF001ACFE)
		w.u32(0)
		w.u32(0xFFFFFF0B)
		w.u16(0)
		return w.b
	}
	fs := walks(t, format.PreY10EraA, playerChainPreY10, build(1, 0))
	if fs == nil {
		t.Fatal("flagged list not read exactly")
	}
	blocks := 0
	for _, f := range fs {
		if f.Kind == format.FListBlock && f.Len == 195 {
			blocks++
		}
	}
	if blocks != 1 {
		t.Errorf("%d blocks", blocks)
	}
	for _, b := range [][]byte{build(2, 0), build(1, 1)} {
		if _, ok := format.WalkUpdatePreY10(format.PreY10EraA, playerChainPreY10, b); ok {
			t.Errorf("header % x must be rejected", b[2:7])
		}
	}
}

var droneChainPreY10 = []uint32{format.CompDrone, format.CompPawn, format.CompCamera, 0x16F69084}

// droneUpdatePreY10 writes transform + drone (21 or 22 B) + camera with tail
// selector f2 (H-533).
func droneUpdatePreY10(d22 bool, f2 byte, eraB bool) []byte {
	w := &bw{}
	w.u8(0xD0)
	transformPQ(w)
	w.zero(8) // drone quaternion
	w.f32(0.6)
	w.f32(0.8)
	w.zero(5)
	if d22 {
		w.u8(1)
	}
	w.u64(0xF001AC15) // camera: own ref
	w.f32(10)
	w.f32(-5)
	w.f32(1)
	w.u32(0)
	w.zero(8)
	w.f32(0.6)
	w.f32(0.8)
	w.u8(0)
	w.f32(60)
	w.u16(1)
	w.u8(f2)
	switch {
	case f2 == 0:
		w.zero(8)
	case eraB:
		w.zero(79 + 12 + 13)
	default:
		w.zero(60 + 12 + 12)
	}
	return w.b
}

func TestWalkUpdatePreY10DroneCamera(t *testing.T) {
	for _, tc := range []struct {
		name string
		era  format.PreY10Era
		b    []byte
	}{
		{"era A, 21 B drone, short tail", format.PreY10EraA, droneUpdatePreY10(false, 0, false)},
		{"era A, 21 B drone, world tail", format.PreY10EraA, droneUpdatePreY10(false, 1, false)},
		{"era A, 22 B drone (Y8S4)", format.PreY10EraA, droneUpdatePreY10(true, 1, false)},
		{"era B, 22 B drone", format.PreY10EraB, droneUpdatePreY10(true, 1, true)},
	} {
		fs := walks(t, tc.era, droneChainPreY10, tc.b)
		if fs == nil {
			t.Errorf("%s: not read exactly", tc.name)
			continue
		}
		kinds := map[format.UpdateFieldKind]int{}
		for _, f := range fs {
			kinds[f.Kind]++
		}
		if kinds[format.FDroneQuat] != 1 || kinds[format.FCamRef] != 1 || kinds[format.FCamFOV] != 1 {
			t.Errorf("%s: field kinds %v", tc.name, kinds)
		}
	}
	b := droneUpdatePreY10(false, 1, false)
	b[1+33+21+44] = 0 // FOV high byte: not a degree value
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraA, droneChainPreY10, b); ok {
		t.Error("a camera FOV outside 10..150 must be rejected")
	}
}

// H-534: weapon D tag 0x08 (6 B), tag 0x02 with fl&0x0800 (+32 B), the
// Y8S4 tag 0x0A with [sub u32] under era A.
func TestWalkUpdatePreY10WeaponDLate(t *testing.T) {
	for _, tc := range []struct {
		name string
		tags func(w *bw)
		n    byte
	}{
		{"08", func(w *bw) { w.u8(0x08); w.u16(0x0200); w.f32(0.5) }, 1},
		{"02 fl 0x0804", func(w *bw) { w.u8(0x02); w.u16(0x0804); w.zero(32) }, 1},
		{"Y8S4 0A sub u32", func(w *bw) { w.u8(0x0A); w.u16(1); w.u32(0); w.f32(56.8) }, 1},
	} {
		w := &bw{}
		w.u8(0x60)
		w.u8(tc.n)
		tc.tags(w)
		packetPreY10(w, 0, 28, 0)
		if walks(t, format.PreY10EraA, weaponChainPreY10, w.b) == nil {
			t.Errorf("%s: not read exactly", tc.name)
		}
	}
}

// H-534: S&0x20 adds one byte after the attachment list; S = 0xFF (Y7S4,
// Y8S1) reads as S = 0x3F; other high bits are rejected.
func TestWalkUpdatePreY10TransformHighBits(t *testing.T) {
	build := func(s byte) []byte {
		w := &bw{}
		w.u8(0x80)
		w.u8(s)
		w.f32(1)
		w.f32(2)
		w.f32(3)
		w.u32(0)
		w.zero(12)
		w.f32(1)
		w.u8(1)
		w.u16(0x0700)
		w.u8(1)
		w.u8(0xFE)
		w.u8(0) // S&0x20 byte
		return w.b
	}
	for _, s := range []byte{0x3F, 0xFF} {
		if walks(t, format.PreY10EraA, weaponChainPreY10, build(s)) == nil {
			t.Errorf("S = %02X: not read exactly", s)
		}
	}
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraA, weaponChainPreY10, build(0x7F)); ok {
		t.Error("S = 0x7F must be rejected")
	}
}

// H-536: RealBlast (S = 0x3F transform + 0 groups; one group with a hole)
// and polyline updates.
func TestWalkUpdatePreY10RealBlastPolyline(t *testing.T) {
	rb := []uint32{format.CompRealBlast}
	w := &bw{}
	w.u8(0xC0)
	w.u8(0x3F)
	w.zero(16)
	w.zero(12)
	w.f32(1)
	w.u8(1)
	w.u16(0x8000)
	w.u8(0) // no attachments
	w.u8(0) // S&0x20 byte
	w.u32(0)
	if walks(t, format.PreY10EraB, rb, w.b) == nil {
		t.Error("transform + empty RealBlast not read exactly")
	}
	w = &bw{}
	w.u8(0x40)
	w.u32(2)
	w.u8(0xFE)
	w.u8(1)
	w.zero(100)
	w.u32(0xFFFFFFFF)
	w.u32(1)
	w.zero(16)
	w.f32(1) // unit direction x
	w.zero(20)
	if walks(t, format.PreY10EraA, rb, w.b) == nil {
		t.Error("RealBlast group not read exactly")
	}
	w.b[1+4+1+1+100] = 0x10 // sentinel 0xFFFFFF10: neither -1 nor <= 1024
	if _, ok := format.WalkUpdatePreY10(format.PreY10EraA, rb, w.b); ok {
		t.Error("a bad RealBlast sentinel must be rejected")
	}
	w = &bw{}
	w.u8(0x40)
	w.u32(2)
	w.zero(12)
	w.f32(1)
	w.zero(12)
	w.f32(3)
	if walks(t, format.PreY10EraA, []uint32{format.CompPolyline}, w.b) == nil {
		t.Error("polyline not read exactly")
	}
}

// H-537: era A player D bits 8 (1 B) and 9 (24 B), era B bits 9..13 (the
// Y9S2 sizes), and an attachment of kind 0xFF with a zero parent ref only.
func TestWalkUpdatePreY10PlayerDBitsAndZeroParent(t *testing.T) {
	w := &bw{}
	w.u8(0x40)
	w.u16(0x0380) // bits 7, 8, 9
	w.f32(0.5)
	w.u8(1)
	w.zero(24)
	if walks(t, format.PreY10EraA, playerChainPreY10, w.b) == nil {
		t.Error("era A bits 7, 8, 9 not read exactly")
	}
	w = &bw{}
	w.u8(0x40)
	w.u32(0x3E00) // bits 9..13
	w.u8(1)
	w.zero(24)
	w.zero(9)
	w.u8(0)
	w.f32(1)
	w.u8(0) // tail
	if walks(t, format.PreY10EraB, playerChainPreY10, w.b) == nil {
		t.Error("era B bits 9..13 not read exactly")
	}
	w = &bw{}
	w.u8(0x80)
	w.u8(0x10)
	w.u8(1)
	w.u8(0xFF)
	w.u64(0)
	if walks(t, format.PreY10EraA, weaponChainPreY10, w.b) == nil {
		t.Error("zero-parent attachment not read exactly")
	}
}
