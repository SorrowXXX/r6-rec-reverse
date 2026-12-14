package format

import (
	"encoding/binary"
	"math"
)

// V4 player updates (class ClassPlayerV4, Y6S1): explicit group grammar.
//
// A player update is [archetype u32][mask M u8] followed by one group per
// mask bit, in the order 0x80, 0x40, 0x20, 0x10, 0x08:
//
//	0x80 transform        (transformLenV4)
//	0x40 animation head   (playerHeadLenV4: the "A" form or the item list)
//	0x20 event list       (eventLenAnyV4)
//	0x10 [u32 0 / 0xFFFFFFFF / 0xFFFFFFFE][u64 uid] (12 bytes)
//	0x08 pose             (PoseLenV4)
//
// Masks 0xA0 and 0x20 (a 0x20 bit without 0x40, 0x10, 0x08) carry a pose
// group in the 0x20 slot instead of an event list.
//
// Measured on the ten Y6S1 rounds: with this order and these group forms the
// records of the common player masks (0xE8, 0x68, 0x88, 0xA8, 0x28, 0x08) end
// exactly at the record end. The pose group is what the earlier framing
// called the "state block" (its 78-byte form is a one-layer pose) and the
// "pose sections" (the node terminators [N][FF FF FF][f32][f32] are the last
// 12 bytes of each 64-byte node).

// PoseNodeLenV4 is the size of one pose node.
const PoseNodeLenV4 = 64

// PoseNodeV4 is one 64-byte node of a V4 pose layer:
//
//	+0  u32 node hash (13 values in Y6S1)
//	+4  u32 second hash (0xFFFFFFFF, the node hash again, or one of a closed set)
//	+8  u64 entity reference: 0, the stream's own spawn parent, or another
//	        entity of the registry (every non-zero value resolves in Y6S1)
//	+16 u32 0
//	+20 vec4 position, w = 1 (zero for most nodes; the hand-target nodes
//	        move continuously between consecutive records)
//	+36 quaternion (unit; identity when the position is zero)
//	+52 u8 slot (0xFF none, else a small index), then FF FF FF
//	+56 f32 A, +60 f32 B (1 / -1 / 0 / blend values near 1)
type PoseNodeV4 struct {
	Node   uint32
	Sub    uint32
	Entity uint64
	Pos    [4]float32
	Quat   [4]float32
	Slot   byte
	A, B   float32
}

// PoseLayerV4 is one layer of a V4 pose group:
// [u32 X][u16 Y][u32 Z][u8 n][n x 64-byte node][u8 F1][u8 F2].
// F1 = F2 = 1 on the hand-target layers (X = Y = Z = 0), else 0.
type PoseLayerV4 struct {
	Off    int // offset of the layer within the pose group
	X      uint32
	Y      uint16
	Z      uint32
	Nodes  []PoseNodeV4
	F1, F2 byte
}

func f32le(b []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b)) }

func finite32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

func unitQuatV4(b []byte) bool {
	n2 := 0.0
	for i := 0; i < 4; i++ {
		v := f32le(b[i*4:])
		if !finite32(v) {
			return false
		}
		n2 += float64(v) * float64(v)
	}
	return n2 >= 0.98 && n2 <= 1.02
}

// isEntityUIDV4 reports a V4 entity uid 0xF0nnxxxx with nn != 0 (the
// spawn uids and parents of the Y6S1 registry have this form).
func isEntityUIDV4(u uint64) bool {
	return u>>32 == 0 && uint32(u)>>24 == 0xF0 && uint32(u)>>16&0xFF != 0
}

// poseNodeOKV4 checks the fixed parts of a 64-byte pose node.
func poseNodeOKV4(b []byte) bool {
	if len(b) < PoseNodeLenV4 {
		return false
	}
	if binary.LittleEndian.Uint32(b[16:]) != 0 || b[53] != 0xFF || b[54] != 0xFF || b[55] != 0xFF {
		return false
	}
	if u := binary.LittleEndian.Uint64(b[8:]); u != 0 && !isEntityUIDV4(u) {
		return false
	}
	if binary.LittleEndian.Uint32(b[32:]) != 0x3F800000 { // pos.w = 1
		return false
	}
	for _, o := range []int{20, 24, 28, 56, 60} {
		if !finite32(f32le(b[o:])) {
			return false
		}
	}
	return unitQuatV4(b[36:])
}

// DecodePoseV4 decodes a V4 pose group [u8 L][L x layer] at the start of b
// and returns its layers and length.
func DecodePoseV4(b []byte) ([]PoseLayerV4, int, bool) {
	if len(b) < 1 {
		return nil, -1, false
	}
	nl := int(b[0])
	if nl == 0 {
		return nil, -1, false
	}
	p := 1
	layers := make([]PoseLayerV4, 0, nl)
	for i := 0; i < nl; i++ {
		if p+11 > len(b) {
			return nil, -1, false
		}
		ly := PoseLayerV4{
			Off: p,
			X:   binary.LittleEndian.Uint32(b[p:]),
			Y:   binary.LittleEndian.Uint16(b[p+4:]),
			Z:   binary.LittleEndian.Uint32(b[p+6:]),
		}
		n := int(b[p+10])
		p += 11
		if n == 0 || p+n*PoseNodeLenV4+2 > len(b) {
			return nil, -1, false
		}
		for j := 0; j < n; j++ {
			nd := b[p:]
			if !poseNodeOKV4(nd) {
				return nil, -1, false
			}
			ly.Nodes = append(ly.Nodes, PoseNodeV4{
				Node:   binary.LittleEndian.Uint32(nd),
				Sub:    binary.LittleEndian.Uint32(nd[4:]),
				Entity: binary.LittleEndian.Uint64(nd[8:]),
				Pos:    [4]float32{f32le(nd[20:]), f32le(nd[24:]), f32le(nd[28:]), f32le(nd[32:])},
				Quat:   [4]float32{f32le(nd[36:]), f32le(nd[40:]), f32le(nd[44:]), f32le(nd[48:])},
				Slot:   nd[52],
				A:      f32le(nd[56:]),
				B:      f32le(nd[60:]),
			})
			p += PoseNodeLenV4
		}
		ly.F1, ly.F2 = b[p], b[p+1]
		if ly.F1 > 1 || ly.F2 > 1 {
			return nil, -1, false
		}
		p += 2
		layers = append(layers, ly)
	}
	return layers, p, true
}

// PoseLenV4 returns the length of the V4 pose group at the start of b, or -1.
func PoseLenV4(b []byte) int {
	_, n, ok := DecodePoseV4(b)
	if !ok {
		return -1
	}
	return n
}

// Head forms of the player 0x40 group.
const (
	PlayerHeadA    = 'A' // [a][b]...[quaternion][f32][f32][u16]...[trailer]
	PlayerHeadList = 'L' // [u8 n][n x item]
	PlayerHeadUID  = 'U' // [u32 0xFFFFFFFF / 0xFFFFFFFE][u64 entity uid]
)

// PlayerHeadV4 locates the fields of a decoded player 0x40 group, as offsets
// within the group (-1 when absent).
type PlayerHeadV4 struct {
	Form    byte
	Len     int
	UIDList int   // a&0x08: [u8 cnt][cnt x u64 entity uid]
	Quat    int   // facing quaternion (A form)
	UID     int   // a&0x40: u64 entity uid
	Poses   []int // list form: type-06 items (position + quaternion at +3)
}

// playerHeadAV4 decodes the A form of the player 0x40 group:
//
//	[u8 a][u8 b]
//	[a&0x08: u8 cnt, cnt x u64 entity uid]
//	[quaternion][f32 f1][f32 f2][u16 v]
//	[a&0x40: u64 entity uid]
//	[a&0x80: [u8][u8 FF][u8][u64 (high 3 bytes 0)][f32][f32]]
//	[b&0x02: 12 B]
//	[f32][u32][u8]                                   (trailer)
//	[b&0x40: 8 B]
//
// The quaternion is unit in every observed record and mostly a pure yaw
// (x = y = 0): the character's facing. f1, f2 take discrete values in (0, 1].
// Allowed bits: a in {0x04, 0x08, 0x20, 0x40, 0x80}, b in {0x01, 0x02, 0x40}.
func playerHeadAV4(b []byte) (PlayerHeadV4, bool) {
	h := PlayerHeadV4{Form: PlayerHeadA, UIDList: -1, Quat: -1, UID: -1}
	if len(b) < 2 {
		return h, false
	}
	a, bb := b[0], b[1]
	if a&^0xEC != 0 || bb&^0x43 != 0 {
		return h, false
	}
	p := 2
	if a&0x08 != 0 {
		if p >= len(b) {
			return h, false
		}
		cnt := int(b[p])
		if p+1+cnt*8 > len(b) {
			return h, false
		}
		for i := 0; i < cnt; i++ {
			if !isEntityUIDV4(binary.LittleEndian.Uint64(b[p+1+i*8:])) {
				return h, false
			}
		}
		h.UIDList = p
		p += 1 + cnt*8
	}
	if p+26 > len(b) || !unitQuatV4(b[p:]) {
		return h, false
	}
	h.Quat = p
	f1, f2 := f32le(b[p+16:]), f32le(b[p+20:])
	if !(f1 > 0 && f1 <= 2) || !(f2 > 0 && f2 <= 2) {
		return h, false
	}
	p += 26
	if a&0x40 != 0 {
		if p+8 > len(b) || !isEntityUIDV4(binary.LittleEndian.Uint64(b[p:])) {
			return h, false
		}
		h.UID = p
		p += 8
	}
	if a&0x80 != 0 {
		if p+19 > len(b) || b[p+1] != 0xFF || b[p+8] != 0 || b[p+9] != 0 || b[p+10] != 0 ||
			!finite32(f32le(b[p+11:])) || !finite32(f32le(b[p+15:])) {
			return h, false
		}
		p += 19
	}
	if bb&0x02 != 0 {
		p += 12
	}
	if p+9 > len(b) || !finite32(f32le(b[p:])) {
		return h, false
	}
	p += 9
	if bb&0x40 != 0 {
		p += 8
	}
	if p > len(b) {
		return h, false
	}
	h.Len = p
	return h, true
}

// playerHeadListV4 decodes the item-list form of the player 0x40 group:
// [u8 n][n x item], an item being [u8 type][2 B] plus a type payload:
//
//	02, 03  no payload
//	04      [f32]
//	0A      [u8 k][f32], plus 8 bytes when k&0x08
//	06      [vec4 position (w = 1)][unit quaternion][f32][f32][u32][u32]
//
// The type-06 positions are world coordinates near the character: 0.3 to
// 0.9 m (p10 to p99) from the stream's last transform position over 79,162
// items; type 03 items read [03][10 00] or [03][00 00].
func playerHeadListV4(b []byte) (PlayerHeadV4, bool) {
	h := PlayerHeadV4{Form: PlayerHeadList, UIDList: -1, Quat: -1, UID: -1}
	if len(b) < 1 {
		return h, false
	}
	n := int(b[0])
	if n == 0 || n > 32 {
		return h, false
	}
	p := 1
	for i := 0; i < n; i++ {
		if p+3 > len(b) {
			return h, false
		}
		switch b[p] {
		case 0x02, 0x03:
			p += 3
		case 0x04:
			if p+7 > len(b) || !finite32(f32le(b[p+3:])) {
				return h, false
			}
			p += 7
		case 0x0A:
			// [0A][2 B][u8 k][f32], 8 more bytes when k&0x08.
			l := 8
			if p+l > len(b) {
				return h, false
			}
			if b[p+3]&0x08 != 0 {
				l = 16
			}
			if p+l > len(b) || !finite32(f32le(b[p+4:])) {
				return h, false
			}
			p += l
		case 0x06:
			if p+51 > len(b) || binary.LittleEndian.Uint32(b[p+15:]) != 0x3F800000 ||
				!finite32(f32le(b[p+3:])) || !finite32(f32le(b[p+7:])) || !finite32(f32le(b[p+11:])) ||
				!unitQuatV4(b[p+19:]) {
				return h, false
			}
			h.Poses = append(h.Poses, p)
			p += 51
		default:
			return h, false
		}
	}
	h.Len = p
	return h, true
}

// playerHeadUIDV4 decodes the 12-byte form of the player 0x40 group:
// [u32 0xFFFFFFFF or 0xFFFFFFFE][u64 entity uid].
func playerHeadUIDV4(b []byte) (PlayerHeadV4, bool) {
	h := PlayerHeadV4{Form: PlayerHeadUID, UIDList: -1, Quat: -1, UID: 4, Len: 12}
	if len(b) < 12 || !group12OKV4(b) || binary.LittleEndian.Uint32(b) == 0 {
		return h, false
	}
	return h, true
}

// group12OKV4 checks a 12-byte [u32 0, 0xFFFFFFFF or 0xFFFFFFFE][u64 entity
// uid] group (the 0x10 group and the 12-byte 0x40 head).
func group12OKV4(b []byte) bool {
	if len(b) < 12 {
		return false
	}
	switch binary.LittleEndian.Uint32(b) {
	case 0, 0xFFFFFFFF, 0xFFFFFFFE:
	default:
		return false
	}
	return isEntityUIDV4(binary.LittleEndian.Uint64(b[4:]))
}

// PlayerUpdateV4 locates the groups of a decoded V4 player update, as
// offsets within the record (-1 when absent).
type PlayerUpdateV4 struct {
	Mask      byte
	Transform int
	Head      int
	HeadInfo  PlayerHeadV4
	Event     int
	Group10   int
	Pose      int
	Layers    []PoseLayerV4
	End       int
}

func playerTailV4(m byte, d []byte, p int, u *PlayerUpdateV4) bool {
	if m&0x20 != 0 {
		l := eventLenAnyV4(d[p:])
		if l < 0 {
			return false
		}
		u.Event = p
		p += l
	}
	if m&0x10 != 0 {
		if !group12OKV4(d[p:]) {
			return false
		}
		u.Group10 = p
		p += 12
	}
	if m&0x08 != 0 {
		layers, l, ok := DecodePoseV4(d[p:])
		if !ok {
			return false
		}
		u.Pose = p
		u.Layers = layers
		p += l
	}
	u.End = p
	return p == len(d)
}

// DecodePlayerUpdateV4 decodes a V4 player update record (packet type 0x60)
// with the explicit group grammar above. It reports false for the forms the
// grammar does not cover (masks with bits 0x07, a 0x20 bit with the 0x10
// group but without the 0x40 or 0x08 group, and the other 0x40 head forms);
// FrameUpdateV4 frames those with the older heuristics. A 0x20 bit alone
// (masks 0xA0, 0x20) carries a pose group, read as the 0x08 group.
func DecodePlayerUpdateV4(d []byte) (PlayerUpdateV4, bool) {
	u := PlayerUpdateV4{Transform: -1, Head: -1, Event: -1, Group10: -1, Pose: -1}
	if len(d) < 5 || d[0] != 0x60 {
		return u, false
	}
	m := d[4]
	u.Mask = m
	if m&0x20 != 0 && m&0x58 == 0 {
		// A 0x20 bit without the 0x40, 0x10 and 0x08 groups carries a
		// pose group in the 0x20 slot (masks 0xA0 and 0x20).
		m = m&^0x20 | 0x08
	}
	if m&0x07 != 0 || (m&0x20 != 0 && m&0x48 == 0) {
		return u, false
	}
	p := 5
	if m&0x80 != 0 {
		l := transformLenV4(d[p:])
		if l < 0 {
			return u, false
		}
		u.Transform = p
		p += l
	}
	if m&0x40 == 0 {
		return u, playerTailV4(m, d, p, &u)
	}
	u.Head = p
	for _, head := range []func([]byte) (PlayerHeadV4, bool){playerHeadAV4, playerHeadListV4, playerHeadUIDV4} {
		if h, ok := head(d[p:]); ok {
			v := u
			v.HeadInfo = h
			if playerTailV4(m, d, p+h.Len, &v) {
				return v, true
			}
		}
	}
	return u, false
}

// EventEntryV4 locates one entry of a V4 event list (see eventLenV4), as
// offsets within the list. Patch entries are [f32 dt][FF FF FF][u8 cnt][u8 0]
// [cnt x (u8 index, u8 value)][u8 0]; the other form (eventLenA0V4) is
// [f32 dt][FF][u16 cnt][cnt bytes][u8 0].
//
// dt is the time in seconds since the stream's previous event entry (H-461).
// The (index, value) pairs of a patch entry are byte changes to a state
// buffer of 256-byte pages: indexes rise strictly within a page and an index
// 0xFF ends the page (H-461).
type EventEntryV4 struct {
	Off   int
	Patch bool
	Count int
}

// DecodeEventListV4 decodes the V4 event list at the start of b with the
// same rules as eventLenAnyV4 and returns its entries and length.
func DecodeEventListV4(b []byte) ([]EventEntryV4, int, bool) {
	patch := true
	l := eventLenV4(b)
	if l < 0 {
		patch = false
		if l = eventLenA0V4(b); l < 0 {
			return nil, -1, false
		}
	}
	n := int(b[0])
	es := make([]EventEntryV4, 0, n)
	p := 1
	for i := 0; i < n; i++ {
		e := EventEntryV4{Off: p, Patch: patch}
		if patch {
			e.Count = int(b[p+7])
			p += 9 + 2*e.Count + 1
		} else {
			e.Count = int(binary.LittleEndian.Uint16(b[p+5:]))
			p += 7 + e.Count + 1
		}
		es = append(es, e)
	}
	return es, l, p == l
}
