package format

import (
	"bytes"
	"encoding/binary"
	"math"
)

// Entity records of the V4 container generation (Y6S1, code 6185636,
// header version string "Unofficial_4.4.2"). The layout differs from the
// modern one in three fundamental ways, all measured on the ten public
// Y6S1 rounds (24,795 spawns, 12,755,864 non-empty updates, 817 destroys;
// every entity stream also carries one zero-length container placeholder
// record, which is not a packet):
//
//   - Entities do not share one merged channel. The registry holds one
//     stream per entity (kind 0x97324344); the registry payload of a stream
//     is its SPAWN record, and the timed records of the stream are bare
//     packets: no [ref][size] header, the archetype word comes first.
//   - The packet type is the low byte of the archetype: 0x60 update,
//     0x63 destroy (4 bytes, the archetype alone). Spawns exist only as
//     registry baselines, never as timed records.
//   - An update is [archetype u32][mask M u8] followed by the groups the
//     mask selects, in the modern order 0x80, 0x40, 0x20, 0x10, 0x08, but
//     the group bodies are V4-specific and several are class-dependent.
//
// Class hashes (last component of the spawn, see DecodeSpawnV4) observed in
// Y6S1. The player class is not the modern ClassPlayer: V4 uses its own.
const (
	ClassPlayerV4    uint32 = 0x24A9CE56 // characters (tail-1704 spawns)
	ClassDroneV4     uint32 = 0x6AEF4958 // driven drones (~2 streams a match)
	ClassPolylineV4  uint32 = 0xEB0B476D // trajectory polylines
	ClassMapObjectV4 uint32 = 0x351CA56E // static map entities (0x62 spawns)
	ClassEventV4     uint32 = 0xB2133B51 // event-group streams (see below)
	ClassFixed40V4   uint32 = 0x2959F6D0 // 0x40 group is a fixed 3-byte form
)

// LoadoutEntryV4 is one 24-byte entry of a V4 spawn tail: a slot of the
// entity's loadout. The first entry has Key 0 and carries the entity's own
// asset in Value; its Category is the asset kind (2 gadget-like,
// 10 weapon-like, 18 character-like in the observed corpus).
type LoadoutEntryV4 struct {
	Value    uint64
	Key      uint32 // slot hash (the modern Slot* constants apply), 0 on the first entry
	Category uint32
	Aux      uint64
}

// SpawnV4 is a decoded V4 registry baseline (a spawn or spawn-object).
type SpawnV4 struct {
	Kind       byte // low byte of the archetype: 0x61 spawn, 0x62 spawn-object
	UID        uint64
	Serial     uint32 // +16: 0 on 0x62 spawns; unique per 0x61 spawn in a round
	Pos        [4]float32
	Quat       [4]float32 // unit norm on all 24,795 observed spawns
	Flags      uint32     // +52: 1 on every 0x62 spawn; 0, 1 or 3 on 0x61 spawns
	Parent     uint64     // +56: a 0xF001xxxx UID or 0
	Links      []uint64   // first list (u64 values), usually empty
	Components []uint32   // second list; the last entry is the class
	Class      uint32     // last component, 0 if none
	Loadout    []LoadoutEntryV4
}

// DecodeSpawnV4 decodes a V4 registry baseline payload. The layout is
//
//	[archetype u32][uid u64][u32 0][u32 serial][pos vec4][quat vec4]
//	[u32 flags][u64 parent][u32 n1][n1 x u64][u32 n2][n2 x u32]
//	[tail: k x 24-byte loadout entries, running to the end of the payload]
//
// It framed all 24,795 baselines of the ten Y6S1 rounds exactly, with unit
// quaternions throughout and pos.w always 0 or 1.
func DecodeSpawnV4(p []byte) (SpawnV4, bool) {
	var s SpawnV4
	if len(p) < 68 {
		return s, false
	}
	s.Kind = p[0]
	if s.Kind != 0x61 && s.Kind != 0x62 {
		return s, false
	}
	if binary.LittleEndian.Uint32(p)&0xFFFFFF00 != 0xFE857300 {
		return s, false
	}
	s.UID = binary.LittleEndian.Uint64(p[4:])
	s.Serial = binary.LittleEndian.Uint32(p[16:])
	for i := 0; i < 4; i++ {
		s.Pos[i] = math.Float32frombits(binary.LittleEndian.Uint32(p[20+i*4:]))
		s.Quat[i] = math.Float32frombits(binary.LittleEndian.Uint32(p[36+i*4:]))
	}
	s.Flags = binary.LittleEndian.Uint32(p[52:])
	s.Parent = binary.LittleEndian.Uint64(p[56:])
	off := 64
	n1 := int(binary.LittleEndian.Uint32(p[off:]))
	off += 4
	if off+n1*8+4 > len(p) {
		return s, false
	}
	for i := 0; i < n1; i++ {
		s.Links = append(s.Links, binary.LittleEndian.Uint64(p[off+i*8:]))
	}
	off += n1 * 8
	n2 := int(binary.LittleEndian.Uint32(p[off:]))
	off += 4
	if off+n2*4 > len(p) {
		return s, false
	}
	for i := 0; i < n2; i++ {
		s.Components = append(s.Components, binary.LittleEndian.Uint32(p[off+i*4:]))
	}
	off += n2 * 4
	if n2 > 0 {
		s.Class = s.Components[n2-1]
	}
	tail := p[off:]
	if len(tail)%24 != 0 {
		return s, false
	}
	for i := 0; i+24 <= len(tail); i += 24 {
		s.Loadout = append(s.Loadout, LoadoutEntryV4{
			Value:    binary.LittleEndian.Uint64(tail[i:]),
			Key:      binary.LittleEndian.Uint32(tail[i+8:]),
			Category: binary.LittleEndian.Uint32(tail[i+12:]),
			Aux:      binary.LittleEndian.Uint64(tail[i+16:]),
		})
	}
	return s, true
}

// EntityClassV4 returns the class of a V4 stream from its registry
// baseline: the last component hash of the spawn (0 if there is none).
func EntityClassV4(baseline []byte) uint32 {
	s, ok := DecodeSpawnV4(baseline)
	if !ok {
		return 0
	}
	return s.Class
}

// transformLenV4 returns the length of a V4 transform group (mask bit
// 0x80) starting at b[0] (the S byte), or -1. The field layout follows the
// modern readTransform, except for the attach list and one extra field:
//
//	S&0x01 pos vec4, S&0x02 quat, S&0x04 flag u8, S&0x08 word u16,
//	S&0x10 attach list, S&0x20 parent ref [u8 1][u64 uid] (after the list).
//
// The attach list is [u8 n][items] with n counting an 0xFE item twice:
// a 0xFF item is [0xFF][u64 a] (9 bytes), extended by [u64 b][16 B][u8 0]
// when a != 0 (34 bytes total); a 0xFE item is the 35-byte form
// [0xFE][0xFF][u64 a][u64 b][16 B][u8 0]. With this list the group framed
// 8,146,319 of 8,146,319 transform-only updates of the corpus.
func transformLenV4(b []byte) int {
	if len(b) < 1 {
		return -1
	}
	s := b[0]
	if s&0xC0 != 0 {
		return -1
	}
	p := 1
	need := func(n int) bool {
		if p+n > len(b) {
			return false
		}
		p += n
		return true
	}
	if s&1 != 0 && !need(16) {
		return -1
	}
	if s&2 != 0 && !need(16) {
		return -1
	}
	if s&4 != 0 && !need(1) {
		return -1
	}
	if s&8 != 0 && !need(2) {
		return -1
	}
	if s&0x10 != 0 {
		if p >= len(b) {
			return -1
		}
		n := int(b[p])
		p++
		items, fe := 0, 0
		for items+fe < n {
			if p >= len(b) {
				return -1
			}
			switch b[p] {
			case 0xFE:
				if p+35 > len(b) || b[p+1] != 0xFF || b[p+34] != 0 {
					return -1
				}
				p += 35
				items++
				fe++
			case 0xFF:
				if p+9 > len(b) {
					return -1
				}
				a := binary.LittleEndian.Uint64(b[p+1:])
				p += 9
				if a != 0 {
					if p+25 > len(b) || b[p+24] != 0 {
						return -1
					}
					p += 25
				}
				items++
			default:
				return -1
			}
		}
	}
	if s&0x20 != 0 {
		if p+9 > len(b) || b[p] != 0x01 {
			return -1
		}
		p += 9
	}
	return p
}

// eventLenV4 returns the length of a V4 "event" group, or -1. The group is
// [u8 n][n x entry]; an entry is [f32 dt][u24 field mask][payload]. Only
// the all-ones mask 0xFFFFFF is decoded: its payload is
// [u8 cnt][u8 0][cnt x (u8 index, u8 value)][u8 0]. This group serves as
// the 0x40/0x20/0x10/0x08 group of the event classes (ClassEventV4, the
// drone class's 0x20, CompHeld's 0x40, the player 0x20).
// eventLenA0V4: the event-class 0x20 form whose sub-entries carry a
// non-0xFFFFFF field mask: [u8 n][n x ([f32 dt][u8 0xFF][u16 count]
// [count bytes][u8 0])]. The count bytes are a per-entry payload
// whose sub-structure is not yet modelled; the length rule plus
// the 0xFF marker, the zero terminator and exact consumption are
// the gates. The standard form's [FF FF FF] mask would read as
// count 0xFFFF here, so the two forms never overlap.
func eventLenA0V4(b []byte) int {
	if len(b) < 1 {
		return -1
	}
	n := int(b[0])
	p := 1
	for i := 0; i < n; i++ {
		if p+7 > len(b) || b[p+4] != 0xFF {
			return -1
		}
		if v := math.Float32frombits(binary.LittleEndian.Uint32(b[p:])); math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return -1
		}
		cnt := int(binary.LittleEndian.Uint16(b[p+5:]))
		p += 7 + cnt
		if p+1 > len(b) || b[p] != 0 {
			return -1
		}
		p++
	}
	return p
}

// eventLenAnyV4 tries the standard event form, then the A0 form.
func eventLenAnyV4(b []byte) int {
	if l := eventLenV4(b); l >= 0 {
		return l
	}
	return eventLenA0V4(b)
}

func eventLenV4(b []byte) int {
	if len(b) < 1 {
		return -1
	}
	n := int(b[0])
	p := 1
	for i := 0; i < n; i++ {
		if p+8 > len(b) {
			return -1
		}
		mask := uint32(b[p+4]) | uint32(b[p+5])<<8 | uint32(b[p+6])<<16
		p += 7
		if mask != 0xFFFFFF {
			return -1
		}
		if p+2 > len(b) {
			return -1
		}
		cnt := int(b[p])
		if b[p+1] != 0 {
			return -1
		}
		p += 2 + cnt*2
		if p+1 > len(b) || b[p] != 0 {
			return -1
		}
		p++
	}
	return p
}

// stateTemplateV4 is the fixed 197-byte template of the extended
// player state block (see stateBlockLenV4). It is byte-identical
// across all 99 extended-form records in the ten Y6S1 rounds
// (two matches), so exact equality is the gate. Its first bytes
// carry the anim anchor constants (u32 5, u16 120) and the f32
// values 155.0 and 180.0; its internal structure is not modelled.
var stateTemplateV4 = []byte{
	0x01, 0x01, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x05, 0x00, 0x00, 0x00, 0x78, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1b, 0x43, 0x00,
	0x00, 0x34, 0x43, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x3f, 0x00, 0x00, 0x00, 0x3f, 0x00, 0x00, 0x80, 0x3f, 0x00,
	0x00, 0x80, 0x3f, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x80, 0x3f, 0x00,
	0x00, 0x80, 0x3f, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x01, 0x01, 0x00,
}

// stateBlockMinLenV4 returns the length of the minimal 78-byte state
// block, or -1. Its header is [01 01 00 00 00 00 00 01 00 00 00 01]
// (or, when variant is true, the extended form's header
// [00 00 00 00 00 01 01 01 00 00 00 01]), followed by a per-stream
// constant hash stored twice and a 0xF001xxxx UID. The variant header
// is only accepted through the extended form (see stateBlockLenV4);
// the minimal form keeps its own header.
func stateBlockMinLenV4(b []byte, variant bool) int {
	if len(b) < 78 {
		return -1
	}
	if variant {
		if b[0] != 0x00 || b[1] != 0x00 || b[5] != 0x01 || b[6] != 0x01 || b[7] != 0x01 || b[11] != 0x01 {
			return -1
		}
	} else if b[0] != 0x01 || b[1] != 0x01 || b[7] != 0x01 || b[11] != 0x01 {
		return -1
	}
	h1 := binary.LittleEndian.Uint32(b[12:])
	h2 := binary.LittleEndian.Uint32(b[16:])
	if h1 == 0 || h1 != h2 {
		return -1
	}
	return 78
}

// stateBlockLenV4 returns the length of the player state block, or -1.
// The minimal form is a fixed 78-byte block (see stateBlockMinLenV4).
// The block also has a 275-byte extended form: the fixed 197-byte
// template stateTemplateV4 followed by the minimal block with the
// variant header, seen at round starts (all 99 such records in the
// Y6S1 corpus are player A8). The bone array itself is decoded as the
// animation form of the 0x40 group (see playerAnimLenV4).
func stateBlockLenV4(b []byte) int {
	if len(b) >= 275 && bytes.Equal(b[:197], stateTemplateV4) {
		if stateBlockMinLenV4(b[197:], true) == 78 {
			return 275
		}
	}
	return stateBlockMinLenV4(b, false)
}

// playerAnimLenV4Alt returns the length of the player 0x40 group in
// the animation form of the a&0x01 bodies, or -1. Those bodies
// carry a different header: the [u64 X] comes first, then a u8-count
// UID list, then a zero u64, then the usual [sin][cos][f18][f22][u16],
// then (for a&0x40) a u64 UID and (for a&0x80) the 19-byte hash
// section, then the anchor triple [u32 0][u32 5][u16]. The anchor u16
// is 0x0101 or 0xXX00 with XX in 0..4 (measured across all 50 such
// records in the corpus; XX is a per-record small value, one of
// 0..4 in each file). The a=0xED bodies (player F8, 50 records) are
// this form with the a&0x40 UID and anchor u16 0x0200.
// The sections after the anchor follow the usual form.
func playerAnimLenV4Alt(b []byte, endLimit int) int {
	if len(b) < 2 || endLimit < 0 || endLimit > len(b) {
		return -1
	}
	a := b[0]
	p := 2 + 8 // [u64 X]
	if p >= len(b) {
		return -1
	}
	cnt := int(b[p])
	p++
	if cnt > 64 || p+cnt*8 > len(b) {
		return -1
	}
	for i := 0; i < cnt; i++ {
		u := binary.LittleEndian.Uint64(b[p+i*8:])
		if u>>32 != 0 || uint32(u) < 0xF0000000 || uint32(u) >= 0xF1000000 {
			return -1
		}
	}
	p += cnt * 8
	if p+8 > len(b) || binary.LittleEndian.Uint64(b[p:]) != 0 {
		return -1
	}
	p += 8
	if p+18 > len(b) {
		return -1
	}
	s := math.Float32frombits(binary.LittleEndian.Uint32(b[p:]))
	c := math.Float32frombits(binary.LittleEndian.Uint32(b[p+4:]))
	if math.IsNaN(float64(s)) || math.IsNaN(float64(c)) {
		return -1
	}
	n2 := float64(s)*float64(s) + float64(c)*float64(c)
	if n2 < 0.005 || n2 > 1.30 {
		return -1
	}
	f1 := math.Float32frombits(binary.LittleEndian.Uint32(b[p+8:]))
	f2 := math.Float32frombits(binary.LittleEndian.Uint32(b[p+12:]))
	if math.IsNaN(float64(f1)) || math.IsNaN(float64(f2)) ||
		f1 <= 0 || f1 > 2 || f2 <= 0 || f2 > 2 {
		return -1
	}
	u16v := binary.LittleEndian.Uint16(b[p+16:])
	if u16v != 120 && u16v != 80 {
		return -1
	}
	p += 18
	if a&0x40 != 0 {
		if p+8 > len(b) {
			return -1
		}
		uid := binary.LittleEndian.Uint64(b[p:])
		if uid>>32 != 0 || uint32(uid) < 0xF0000000 || uint32(uid) >= 0xF1000000 {
			return -1
		}
		p += 8
	}
	if a&0x80 != 0 {
		if p+19 > len(b) {
			return -1
		}
		if b[p+8] != 0 || b[p+9] != 0 || b[p+10] != 0 {
			return -1
		}
		g1 := math.Float32frombits(binary.LittleEndian.Uint32(b[p+11:]))
		g2 := math.Float32frombits(binary.LittleEndian.Uint32(b[p+15:]))
		if math.IsNaN(float64(g1)) || math.IsNaN(float64(g2)) ||
			math.IsInf(float64(g1), 0) || math.IsInf(float64(g2), 0) {
			return -1
		}
		p += 19
	}
	if p+10 > endLimit {
		return -1
	}
	if binary.LittleEndian.Uint32(b[p:]) != 0 ||
		binary.LittleEndian.Uint32(b[p+4:]) != 5 {
		return -1
	}
	av := binary.LittleEndian.Uint16(b[p+8:])
	if av != 0x0101 && !(av&0xFF == 0 && av>>8 <= 4) {
		return -1
	}
	if animSectionsOKV4(b, p+10, endLimit) {
		return endLimit
	}
	return -1
}

// playerAnimLenV4 returns the length of the player 0x40 group in its
// animation form, bounded by endLimit (the group's end offset within b),
// or -1. The group is a full-pose (bone array) serialisation:
//
//	[u8 a][u8 b]
//	[if a&0x08: u8 cnt + cnt x u64 UIDs][if a&0x02: u16 cnt + cnt x u64 UIDs]
//	[u64 X][f32 sin][f32 cos][f32 f18][f32 f22][u16 X2]
//	[if a&0x40: u64 UID]
//	[if a&0x80: u64 hash][u24 0][f32][f32]
//	[u32][u32][u16 0x0100]
//	sections..., each ending [u8 N][FF FF FF][f32 A][f32 B], then u16 0
//
// Bit 0x04 of a is set in the common form but not in the bodies
// without it, which parse identically (norm^2 ~1.0, discrete f18/f22,
// anchor, exact section consumption); the bit is therefore not a
// form selector and is not gated. The
// [sin, cos] pair is a facing direction scaled by animation state
// (norm^2 0.005-1.30 measured across the corpus's valid bodies —
// the long-prefix bodies reach ~1.15 and the a=0x24 bodies reach
// down to ~0.010; the
// tolerance admits the scaling while the
// shifted-header garbage reads sit near 0.05). f18/f22 take
// discrete values in (0, 1] (1.0, 0.9, 0.59, 0.49, 0.42 / 1.0, 0.593,
// 0.714, 0.833) whose pairwise product is 0.35, 0.9 or 1.0. The u16 after
// them is usually 120, sometimes 80; the two u32s before the 0x0100 are
// usually 0 and 5, sometimes an f32 ~0.2 and 0 — none of the three is
// validated. A section terminator is [N][FF FF FF][f32 A][f32 B] with at
// least one of A, B equal to -1.0 (usually both; the last section of some
// bodies has A != -1.0, e.g. 0.147, and N = 0xFF). The section count is
// NOT in the header: the u32 before the 0x0100 is a constant 5 and the
// list runs to endLimit (4-14 sections observed). The [u64 X] at the
// header start is 0 in most bodies and a per-stream hash in a&0x80
// bodies. Bit 0x01 of a is not a known list selector (its bodies are a
// different, short form) and is rejected. Bits of the b byte insert
// measured fields between the fixed header and the 0x0100 anchor: 12
// bytes for each of 0x02/0x04 and 8 bytes for 0x40 (zero runs plus a
// small field), so the anchor is searched at the b-implied shift.
func playerAnimLenV4(b []byte, endLimit int, zeroTail bool) int {
	if len(b) < 2 || endLimit < 0 || endLimit > len(b) {
		return -1
	}
	a := b[0]
	if a&0x01 != 0 && a&0x04 != 0 {
		// X-first layout (see playerAnimLenV4Alt): the a&0x01 bit
		// selects it, not the exact a value (0x0d/0x8d/0xED ...).
		return playerAnimLenV4Alt(b, endLimit)
	}
	if a&0x01 != 0 || a&^(0x02|0x04|0x08|0x20|0x40|0x80) != 0 {
		return -1
	}
	p := 2
	if a&0x08 != 0 {
		if p >= len(b) {
			return -1
		}
		cnt := int(b[p])
		p++
		if p+cnt*8 > len(b) {
			return -1
		}
		p += cnt * 8
	}
	if a&0x02 != 0 {
		if p+2 > len(b) {
			return -1
		}
		cnt := int(binary.LittleEndian.Uint16(b[p:]))
		p += 2
		if p+cnt*8 > len(b) {
			return -1
		}
		p += cnt * 8
	}
	// Fixed header: [u64][sin][cos][f18][f22][u16] (26 B), then
	// [UID] (8 B, if a&0x40), [hash][u24 0][f32][f32] (19 B, if a&0x80),
	// then [u32][u32][u16 anchor] (10 B). The anchor is 0x0100 in the
	// common form ([0][5] before it) and 0x0101 in a variant form
	// ([f32 ~0.15][2] before it).
	hdr := p + 26
	if a&0x40 != 0 {
		hdr += 8
	}
	if a&0x80 != 0 {
		hdr += 19
	}
	if hdr+10 > endLimit {
		return -1
	}
	s := math.Float32frombits(binary.LittleEndian.Uint32(b[p+8:]))
	c := math.Float32frombits(binary.LittleEndian.Uint32(b[p+12:]))
	if math.IsNaN(float64(s)) || math.IsNaN(float64(c)) {
		return -1
	}
	n2 := float64(s)*float64(s) + float64(c)*float64(c)
	if n2 < 0.005 || n2 > 1.30 {
		return -1
	}
	f1 := math.Float32frombits(binary.LittleEndian.Uint32(b[p+16:]))
	f2 := math.Float32frombits(binary.LittleEndian.Uint32(b[p+20:]))
	if math.IsNaN(float64(f1)) || math.IsNaN(float64(f2)) ||
		f1 <= 0 || f1 > 2 || f2 <= 0 || f2 > 2 {
		return -1
	}
	q := p + 26
	if a&0x40 != 0 {
		uid := binary.LittleEndian.Uint64(b[q:])
		if uid>>32 != 0 || uint32(uid) < 0xF0000000 || uint32(uid) >= 0xF1000000 {
			return -1
		}
		q += 8
	}
	if a&0x80 != 0 {
		if b[q+8] != 0 || b[q+9] != 0 || b[q+10] != 0 {
			return -1
		}
		g1 := math.Float32frombits(binary.LittleEndian.Uint32(b[q+11:]))
		g2 := math.Float32frombits(binary.LittleEndian.Uint32(b[q+15:]))
		if math.IsNaN(float64(g1)) || math.IsNaN(float64(g2)) ||
			math.IsInf(float64(g1), 0) || math.IsInf(float64(g2), 0) {
			return -1
		}
		q += 19
	}
	// The [u32][u32][u16 anchor] triple normally sits at q. Bodies
	// whose b byte carries bits 0x02/0x04/0x40 insert header fields
	// before it: 12 bytes per 0x02/0x04 bit and 8 bytes for 0x40 in
	// the simple form (zero runs plus a small field), but some bodies
	// carry a longer structured prefix instead (hash/value lists and
	// a uid before the anchor; the a=0x04 bodies carry a count plus
	// 48-byte units, putting the anchor at shift ~300). The
	// anchor is therefore searched at every multiple-of-4 shift up
	// to 512; a shift counts only if the section list then consumes
	// exactly to endLimit.
	bb := b[1]
	ins := 0
	if bb&0x02 != 0 {
		ins += 12
	}
	if bb&0x04 != 0 {
		ins += 12
	}
	if bb&0x40 != 0 {
		ins += 8
	}
	shifts := []int{0, ins}
	for s := 8; s <= 512; s += 4 {
		shifts = append(shifts, s)
	}
	for _, sh := range shifts {
		if q+sh+10 > endLimit {
			continue
		}
		if av := binary.LittleEndian.Uint16(b[q+sh+8:]); av != 0x0100 && av != 0x0101 {
			continue
		}
		ok := animSectionsOKV4(b, q+sh+10, endLimit)
		if zeroTail {
			ok = animSectionsOKV4ZeroTail(b, q+sh+10, endLimit)
		}
		if ok {
			return endLimit
		}
	}
	return -1
}

// animSectionsScanV4 scans the pose section list starting at pos,
// returning the offset just past the last terminator found and the
// number of terminators. Each section ends with a terminator
// [u8 N][FF FF FF][f32 A][f32 B] (at least one of A, B equal to -1.0).
func animSectionsScanV4(b []byte, pos, endLimit int) (int, int) {
	nTerms := 0
	for pos+12 <= endLimit {
		off := pos
		for off+12 <= endLimit {
			if b[off+1] == 0xFF && b[off+2] == 0xFF && b[off+3] == 0xFF &&
				(binary.LittleEndian.Uint32(b[off+4:]) == 0xBF800000 ||
					binary.LittleEndian.Uint32(b[off+8:]) == 0xBF800000) {
				break
			}
			off++
		}
		if off+12 > endLimit {
			break
		}
		pos = off + 12
		nTerms++
	}
	return pos, nTerms
}

// animSectionsOKV4 reports whether the pose section list starting at
// pos consumes exactly to endLimit: the last terminator ends at
// endLimit-2, and the final two bytes are 00 00.
func animSectionsOKV4(b []byte, pos, endLimit int) bool {
	pos, nTerms := animSectionsScanV4(b, pos, endLimit)
	if nTerms < 1 {
		return false
	}
	// The list ends with a u16 that is 0x0000 in the 0x04-bit bodies
	// and 0x0101 in the bodies without it (measured: the only two
	// values in the corpus's player E8 residue).
	if pos+2 != endLimit {
		return false
	}
	tail := binary.LittleEndian.Uint16(b[pos:])
	return tail == 0x0000 || tail == 0x0101
}

// animSectionsOKV4ZeroTail is animSectionsOKV4 with one more accepted
// ending: the section list may also end exactly at endLimit, with no
// trailing u16. That is the ending of the player E0 short forms,
// where the animation group is followed by a bare one-byte [00]
// event group (see framePlayerUpdateV4): the sections end at the
// group end and there is no room for the u16 tail. The terminator
// chain (each ending in a -1.0 float) plus the header gates of
// playerAnimLenV4 are what keep this from accepting arbitrary data.
func animSectionsOKV4ZeroTail(b []byte, pos, endLimit int) bool {
	pos, nTerms := animSectionsScanV4(b, pos, endLimit)
	if nTerms < 1 {
		return false
	}
	if pos == endLimit {
		return true
	}
	if pos+2 != endLimit {
		return false
	}
	tail := binary.LittleEndian.Uint16(b[pos:])
	return tail == 0x0000 || tail == 0x0101
}

// player40LenV4 returns the length of the player 0x40 group in its small
// form, or -1:
//
//	[u8 a][u8 b][if a&0x08: u8 cnt + cnt x u64][if a&0x02: u16 cnt + cnt x u64]
//	[quat 16 B][f32][f32][u16][f32][u32][u8 1][if b&0x40: 8 B]
//
// Bit 0x04 of a selects the animation form of the group (a full pose
// section); see playerAnimLenV4.
// player40FFLenV4: the player 0x40 12-byte form: [u32 0xFFFFFFFF]
// [u16 unmodelled][u8 round 1..16][u8 0xF0][u32 0]. One record
// per player stream per round; the u16 varies across the full
// range and is not modelled. The ten fixed bytes are the gate.
func player40FFLenV4(b []byte) int {
	if len(b) < 12 {
		return -1
	}
	if b[0] != 0xFF || b[1] != 0xFF || b[2] != 0xFF || b[3] != 0xFF {
		return -1
	}
	if b[6] < 1 || b[6] > 16 || b[7] != 0xF0 {
		return -1
	}
	for i := 8; i < 12; i++ {
		if b[i] != 0 {
			return -1
		}
	}
	return 12
}

func player40LenV4(b []byte) int {
	if len(b) < 2 {
		return -1
	}
	a, bb := b[0], b[1]
	if a&^(0x02|0x08|0x20) != 0 {
		return -1
	}
	if bb&^(0x01|0x40) != 0 {
		return -1
	}
	p := 2
	if a&0x08 != 0 {
		if p >= len(b) {
			return -1
		}
		cnt := int(b[p])
		p++
		if p+cnt*8 > len(b) {
			return -1
		}
		p += cnt * 8
	}
	if a&0x02 != 0 {
		if p+2 > len(b) {
			return -1
		}
		cnt := int(binary.LittleEndian.Uint16(b[p:]))
		p += 2
		if p+cnt*8 > len(b) {
			return -1
		}
		p += cnt * 8
	}
	if p+35 > len(b) {
		return -1
	}
	if b[p+34] != 0x01 {
		return -1
	}
	p += 35
	if bb&0x40 != 0 {
		if p+8 > len(b) {
			return -1
		}
		p += 8
	}
	return p
}

// playerAnimSuffixStartV4 returns the offset at which the trailing suffix
// [event?][12 B 0x10 group?][78 B state block] starts in body (a player
// update body starting at the 0x40 group, mask m), or -1 if body does not
// end with that suffix. The animation form of the 0x40 group is not
// length-prefixed; in records that carry a trailing suffix it is delimited
// by the suffix, whose state block carries a rigid signature (see
// stateBlockLenV4). The suffix groups follow the usual mask rule: the
// block is present when m&0x08, the 0x10 group when m&0x10, the event
// when m&0x20.
func playerAnimSuffixStartV4(m byte, body []byte) int {
	if len(body) < 2 || body[0]&0x04 == 0 {
		return -1
	}
	if m&0x08 == 0 && m&0x10 == 0 && m&0x20 == 0 {
		return -1
	}
	end := len(body)
	if m&0x08 != 0 {
		if end < 78 || stateBlockLenV4(body[end-78:]) < 0 {
			return -1
		}
		end -= 78
	}
	if m&0x10 != 0 {
		if end < 12 {
			return -1
		}
		end -= 12
	}
	if m&0x20 != 0 {
		found := false
		for s := end - 11; s >= 0 && s >= end-48; s-- {
			if l := eventLenV4(body[s:end]); l >= 0 && s+l == end {
				end = s
				found = true
				break
			}
		}
		if !found {
			return -1
		}
	}
	if end < 2 {
		return -1
	}
	return end
}

// playerAnimSuffixV4 reports whether body (a player update body starting
// at the 0x40 group, mask m) ends with the fitted suffix
// [event?][12 B 0x10 group?][78 B state block].
func playerAnimSuffixV4(m byte, body []byte) bool {
	return playerAnimSuffixStartV4(m, body) >= 0
}

// playerSuffixStartV4 is playerAnimSuffixStartV4 without the
// animation-form gate: it returns the offset at which the trailing
// suffix [event?][12 B 0x10 group?][78 B state block] starts in body
// (a player update body starting at the 0x40 group, mask m), or -1 if
// body does not end with that suffix. The short forms of the 0x40
// group — the static-pose bodies (a&0x01 set, e.g. the constant 8-byte
// a=0x01 b=0x04 group) and the pose-block bodies of the a&0x08/0x02
// streams — have no modelled length; in masks carrying the state
// section they are delimited by this suffix, whose state block carries
// the rigid twin-hash signature (see stateBlockLenV4). The event
// search window is wider than the animation path's because the event
// groups of these bodies can be longer.
func playerSuffixStartV4(m byte, body []byte) int {
	if len(body) < 2 {
		return -1
	}
	if m&0x08 == 0 && m&0x10 == 0 && m&0x20 == 0 {
		return -1
	}
	end := len(body)
	if m&0x08 != 0 {
		if end < 78 || stateBlockLenV4(body[end-78:]) < 0 {
			return -1
		}
		end -= 78
	}
	if m&0x10 != 0 {
		if end < 12 {
			return -1
		}
		end -= 12
	}
	if m&0x20 != 0 {
		found := false
		for s := end - 11; s >= 0 && s >= end-256; s-- {
			if l := eventLenAnyV4(body[s:end]); l >= 0 && s+l == end {
				end = s
				found = true
				break
			}
		}
		if !found {
			return -1
		}
	}
	if end < 2 {
		return -1
	}
	return end
}

// playerSuffixV4 reports whether body (a player update body starting at
// the 0x40 group, mask m) ends with the fitted suffix
// [event?][12 B 0x10 group?][78 B state block].
func playerSuffixV4(m byte, body []byte) bool {
	return playerSuffixStartV4(m, body) >= 0
}

// framePlayerTailV4 parses the groups after the player 0x40 group
// (the 0x20 event, 0x10 fixed group and 0x08 state block) and reports
// whether they consume exactly to the end of the record.
func framePlayerTailV4(m byte, d []byte, p int) bool {
	// The 0x20/0x08 bits form one state section: the event group is
	// present when 0x20 is set together with 0x40 or 0x08, and the state
	// block is present when 0x08 is set, or when 0x20 is set without 0x40.
	if m&0x20 != 0 && (m&0x40 != 0 || m&0x08 != 0) {
		l := eventLenAnyV4(d[p:])
		if l < 0 {
			return false
		}
		p += l
	}
	if m&0x10 != 0 {
		// The player 0x10 group is a fixed 12 bytes: [u32 0][u64 uid].
		if len(d)-p < 12 {
			return false
		}
		p += 12
	}
	if m&0x08 != 0 || (m&0x20 != 0 && m&0x40 == 0) {
		l := stateBlockLenV4(d[p:])
		if l < 0 {
			return false
		}
		p += l
	}
	if m&0x04 != 0 {
		return false
	}
	return p == len(d)
}

// framePlayerUpdateV4 frames a player-class update record.
func framePlayerUpdateV4(m byte, d []byte) bool {
	p := 5
	if m&0x80 != 0 {
		l := transformLenV4(d[p:])
		if l < 0 {
			return false
		}
		p += l
	}
	bodyStart := p
	if m&0x40 != 0 {
		// The small form is tried first, but its 37-byte tag check
		// can coincide with the animation form's 0x0101 anchor, so a
		// small-form parse that does not complete the record falls
		// through to the animation paths instead of failing outright.
		if l := player40LenV4(d[p:]); l >= 0 && framePlayerTailV4(m, d, p+l) {
			return true
		}
		if l := player40FFLenV4(d[p:]); l >= 0 && framePlayerTailV4(m, d, p+l) {
			return true
		}
		if m&0x04 == 0 && playerAnimLenV4(d[bodyStart:], len(d)-bodyStart, false) >= 0 {
			// Animation form running to the record end: the 0x20/0x10/
			// 0x08 groups are absorbed into the pose sections.
			return true
		}
		if playerAnimSuffixV4(m, d[bodyStart:]) {
			// Animation form followed by a trailing suffix
			// [event?][12 B 0x10 group?][78 B state block]; the suffix
			// delimits the pose sections (see playerAnimSuffixV4).
			return true
		}
		if playerSuffixV4(m, d[bodyStart:]) {
			// Short forms of the 0x40 group (static-pose and
			// pose-block bodies) whose own length is not modelled;
			// they are delimited by the same trailing suffix (see
			// playerSuffixStartV4).
			return true
		}
		if m&0x04 == 0 && m&0x20 != 0 && m&0x08 == 0 && m&0x10 == 0 &&
			len(d)-bodyStart > 1 && d[len(d)-1] == 0 {
			// Bare one-byte [00] event group (n=0): the animation
			// form runs to the record end minus the event byte, and
			// its sections may end exactly at the group end (no
			// room for the u16 tail). This is the player E0 short
			// form (90 records in the corpus); the suffix searches
			// above never try a one-byte event, since they start
			// at end-11.
			if playerAnimLenV4(d[bodyStart:], len(d)-bodyStart-1, true) >= 0 {
				return true
			}
		}
		return false
	}
	return framePlayerTailV4(m, d, p)
}

// eventBlock125Pairs is the fixed 32-byte table of (hash, small-value)
// pairs at +65 of the event D0 block form.
var eventBlock125Pairs = []byte{
	0x4f, 0x49, 0x2e, 0x17, 0x08, 0x00, 0x00, 0x00,
	0x16, 0x21, 0x54, 0x44, 0x01, 0x00, 0x00, 0x00,
	0x92, 0x63, 0x54, 0x44, 0x01, 0x00, 0x00, 0x00,
	0x47, 0x13, 0x36, 0x09, 0x01, 0x00, 0x00, 0x00,
}

// eventBlock125OK reports whether b is the 125-byte block form of the
// event-class 0x40 group: [u8 stream][u8 per-file][u8 per-file]
// [u8 0xF0][u32 0][vec3][u32 0][4 f32 in [-1,1]][3 zeros][82 42 01]
// [u16 0][01][0D][u32 0x08172C44][11 zeros][4 fixed pairs]
// [12 zeros][vec3][u32 0]. The two vec3s are close but not equal
// (same high bytes, drifting low bytes), so only finiteness and the
// +-1000 range are checked for both.
func eventBlock125OK(b []byte) bool {
	if len(b) < 125 {
		return false
	}
	if b[3] != 0xF0 {
		return false
	}
	for _, r := range [][2]int{{4, 8}, {20, 24}, {40, 43}, {46, 48}, {54, 65}, {97, 109}, {121, 125}} {
		for _, c := range b[r[0]:r[1]] {
			if c != 0 {
				return false
			}
		}
	}
	if b[43] != 0x82 || b[44] != 0x42 || b[45] != 0x01 || b[48] != 0x01 || b[49] != 0x0D {
		return false
	}
	if binary.LittleEndian.Uint32(b[50:]) != 0x08172C44 {
		return false
	}
	if !bytes.Equal(b[65:97], eventBlock125Pairs) {
		return false
	}
	for _, off := range []int{8, 109} {
		for i := 0; i < 3; i++ {
			v := math.Float32frombits(binary.LittleEndian.Uint32(b[off+i*4:]))
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1000 {
				return false
			}
		}
	}
	for i := 0; i < 4; i++ {
		v := math.Float32frombits(binary.LittleEndian.Uint32(b[24+i*4:]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1 {
			return false
		}
	}
	return true
}

// eventBlock125LenV4 returns the length of the event-class 0x40 group
// in the 125/141-byte block form, or -1. The 141-byte form inserts
// 16 bytes at offset 40 ([01 01][7 bytes][7 zeros]) before the
// variable section's [3 zeros] run; the insert's middle 7 bytes are
// not modelled. All 81 D0 records in the Y6S1 corpus take one of
// the two lengths (72 x 125, 9 x 141).
func eventBlock125LenV4(b []byte) int {
	if len(b) >= 125 && eventBlock125OK(b) {
		return 125
	}
	if len(b) >= 141 {
		ins := b[40:56]
		if ins[0] == 0x01 && ins[1] == 0x01 {
			ok := true
			for _, c := range ins[9:16] {
				if c != 0 {
					ok = false
				}
			}
			if ok {
				norm := make([]byte, 0, 125)
				norm = append(norm, b[:40]...)
				norm = append(norm, b[56:125+16]...)
				if eventBlock125OK(norm) {
					return 141
				}
			}
		}
	}
	return -1
}

// eventBlockA0125OK reports whether b is the 125-byte block form
// of the event-class 0x20 group (mask 0xA0): [u8 stream][u8
// per-file][u8 per-file][u8 0xF0][u32 0][vec3][u32 0][quat]
// [u32 0x70000000][42 01 01 00 01][u32 hash][u32 33] x2 (the two
// hashes equal; the value 0xDD2BCD25 is only seen in one match, so
// it is not pinned)[u32 0x3B34303C][u32 6][3 x (u32 hash, u32 1)]
// [12 zeros][vec3][u32 0]. The three (hash, 1) pairs are the last
// three of eventBlock125Pairs, and the tail vec3 REPEATS the head
// vec3 exactly (24/24 in the corpus) — unlike the D0 block, whose
// two vec3s drift. The quat is a unit quaternion in the measured
// records ([0,0,0,1.0] when the vec3 is zero); only finiteness and
// the [-1,1] range are checked.
func eventBlockA0125OK(b []byte) bool {
	if len(b) < 125 {
		return false
	}
	if b[3] != 0xF0 {
		return false
	}
	for _, r := range [][2]int{{4, 8}, {20, 24}, {97, 109}, {121, 125}} {
		for _, c := range b[r[0]:r[1]] {
			if c != 0 {
				return false
			}
		}
	}
	if binary.LittleEndian.Uint32(b[40:]) != 0x70000000 {
		return false
	}
	if b[44] != 0x42 || b[45] != 0x01 || b[46] != 0x01 || b[47] != 0x00 || b[48] != 0x01 {
		return false
	}
	if binary.LittleEndian.Uint32(b[53:]) != 33 || binary.LittleEndian.Uint32(b[61:]) != 33 {
		return false
	}
	if binary.LittleEndian.Uint32(b[49:]) != binary.LittleEndian.Uint32(b[57:]) {
		return false
	}
	if binary.LittleEndian.Uint32(b[65:]) != 0x3B34303C {
		return false
	}
	if binary.LittleEndian.Uint32(b[69:]) != 6 {
		return false
	}
	if !bytes.Equal(b[73:97], eventBlock125Pairs[8:]) {
		return false
	}
	if !bytes.Equal(b[109:121], b[8:20]) {
		return false
	}
	for i := 0; i < 3; i++ {
		v := math.Float32frombits(binary.LittleEndian.Uint32(b[8+i*4:]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1000 {
			return false
		}
	}
	for i := 0; i < 4; i++ {
		v := math.Float32frombits(binary.LittleEndian.Uint32(b[24+i*4:]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1 {
			return false
		}
	}
	return true
}

// eventBlockA0125LenV4 returns 125 for the event-class 0x20 group in
// the 125-byte block form, or -1. All 24 such records in the Y6S1
// corpus are mask 0xA0 (the block is the whole 0x20 group).
func eventBlockA0125LenV4(b []byte) int {
	if len(b) >= 125 && eventBlockA0125OK(b) {
		return 125
	}
	return -1
}

// eventTrajConst is the constant 20-byte block at +44 of the event
// trajectory header; bytes +47/+48 (indices 3 and 4) vary per stream
// and are not checked.
var eventTrajConst = []byte{
	0x00, 0x01, 0x00, 0xc9, 0x3f, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x70, 0x42, 0x01, 0x01, 0x00,
}

// eventTrajLenV4 parses the event-class trajectory block at the start
// of b: a 64-byte header, a u8 count, that many 76-byte entries, and
// a trailing event group that must run exactly to the end of b. It
// returns the consumed length (always len(b) on success) or -1.
// Header layout measured on the corpus: [u32 with top byte 0xF0 (the
// low bits are a per-match value)][u32 0][vec3 position][12 B, zero
// in most records][sin f32][cos f32 (unit pair)][u32 1][20 B constant
// block]. An entry is [u64 uid][u64 uid][u32 0x3B34303C][u32 6]
// [3 x (u32 hash, u32 1)][24 B, zero except bytes +56..+58 <= 1]
// [vec3][u32 0].
func eventTrajLenV4(b []byte) int {
	if len(b) < 65 {
		return -1
	}
	if binary.LittleEndian.Uint32(b)>>24 != 0xF0 {
		return -1
	}
	if binary.LittleEndian.Uint32(b[4:]) != 0 {
		return -1
	}
	for i := 0; i < 3; i++ {
		v := math.Float32frombits(binary.LittleEndian.Uint32(b[8+i*4:]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1000 {
			return -1
		}
	}
	s := math.Float32frombits(binary.LittleEndian.Uint32(b[32:]))
	c := math.Float32frombits(binary.LittleEndian.Uint32(b[36:]))
	if n2 := float64(s)*float64(s) + float64(c)*float64(c); n2 < 0.9 || n2 > 1.1 {
		return -1
	}
	if binary.LittleEndian.Uint32(b[40:]) != 1 {
		return -1
	}
	for i := 0; i < 20; i++ {
		if i == 3 || i == 4 {
			continue
		}
		if b[44+i] != eventTrajConst[i] {
			return -1
		}
	}
	n := int(b[64])
	if n > 4 {
		return -1
	}
	trajLen := 65 + 76*n
	if len(b) < trajLen {
		return -1
	}
	for e := 0; e < n; e++ {
		ent := b[65+e*76:]
		if binary.LittleEndian.Uint64(ent) != binary.LittleEndian.Uint64(ent[8:]) {
			return -1
		}
		if binary.LittleEndian.Uint32(ent[16:]) != 0x3B34303C {
			return -1
		}
		if binary.LittleEndian.Uint32(ent[20:]) != 6 {
			return -1
		}
		for j := 0; j < 3; j++ {
			if binary.LittleEndian.Uint32(ent[28+j*8:]) != 1 {
				return -1
			}
		}
		for i := 48; i < 60; i++ {
			if i == 56 || i == 57 || i == 58 {
				if ent[i] > 1 {
					return -1
				}
				continue
			}
			if ent[i] != 0 {
				return -1
			}
		}
		for i := 0; i < 3; i++ {
			v := math.Float32frombits(binary.LittleEndian.Uint32(ent[60+i*4:]))
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1000 {
				return -1
			}
		}
		if binary.LittleEndian.Uint32(ent[72:]) != 0 {
			return -1
		}
	}
	if l := eventLenV4(b[trajLen:]); l < 0 || l != len(b)-trajLen {
		return -1
	}
	return len(b)
}

// frameEventTrajV4 frames the event-class merged form: transform,
// 0x40 group, then a trajectory block with its trailing event group
// in place of the plain 0x20/0x08 tail (masks 0xA8/0xE8). The 0x40
// group's own length is ambiguous between its three forms, so each
// candidate length is tried (backtracking) and the record frames
// only when the trajectory block then consumes exactly to the end.
// Measured on the corpus: 8,145 of the 8,151 records in this form
// frame; the rest fail the trailing event group.
func frameEventTrajV4(m byte, d []byte) bool {
	if m&0x20 == 0 {
		return false
	}
	p := 5
	if m&0x80 != 0 {
		l := transformLenV4(d[p:])
		if l < 0 {
			return false
		}
		p += l
	}
	var cands []int
	if m&0x40 != 0 {
		if l := quat21LenV4(d[p:]); l >= 0 {
			qn := 0.0
			for i := 0; i < 4; i++ {
				v := float64(math.Float32frombits(binary.LittleEndian.Uint32(d[p+i*4:])))
				qn += v * v
			}
			if qn > 0.9 && qn < 1.1 {
				cands = append(cands, l)
			}
		}
		if l := uidListLenV4(d[p:]); l >= 0 {
			cands = append(cands, l)
		}
		if l := eventLenV4(d[p:]); l > 1 {
			cands = append(cands, l)
		}
	} else {
		cands = append(cands, 0)
	}
	for _, l := range cands {
		if eventTrajLenV4(d[p+l:]) >= 0 {
			return true
		}
	}
	return false
}

// heldTrajListLenV4: the CompHeld 0x40 trajectory-list form:
// [u8 count][count x 51 B items]. An item is [06 00 00][u8][u32]
// [f32][f32][f32 1.0][20 B zero][f32][0xFF][7 B zero]; the three
// ungated f32s must be finite (the +11 one is a per-stream constant,
// the others position-like).
func heldTrajListLenV4(b []byte) int {
	if len(b) < 1 {
		return -1
	}
	n := int(b[0])
	if n < 1 || n > 16 || 1+51*n > len(b) {
		return -1
	}
	for i := 0; i < n; i++ {
		it := b[1+i*51:]
		if it[0] != 0x06 || it[1] != 0 || it[2] != 0 {
			return -1
		}
		for _, off := range []int{7, 11, 39} {
			v := math.Float32frombits(binary.LittleEndian.Uint32(it[off:]))
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return -1
			}
		}
		if math.Float32frombits(binary.LittleEndian.Uint32(it[15:])) != 1 {
			return -1
		}
		for j := 19; j < 39; j++ {
			if it[j] != 0 {
				return -1
			}
		}
		if it[43] != 0xFF {
			return -1
		}
		for j := 44; j < 51; j++ {
			if it[j] != 0 {
				return -1
			}
		}
	}
	return 1 + 51*n
}

// heldTrajItemLenV4: one CompHeld 0x40 trajectory item, 51 bytes in
// the long form and 48 in the short form. Long: [06 00 00][u32]
// [f32][f32][f32 1.0][20 B zero][f32][0xFF][7 B zero]. Short: the same
// header with a 17-byte zero run, the f32 at +36 and 0xFF at +40; a
// [03 10 00] element follows it in the element list (parsed
// separately). The three ungated f32s must be finite.
func heldTrajItemLenV4(b []byte) int {
	if len(b) < 48 || b[0] != 0x06 || b[1] != 0 || b[2] != 0 {
		return -1
	}
	for _, off := range []int{7, 11} {
		v := math.Float32frombits(binary.LittleEndian.Uint32(b[off:]))
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return -1
		}
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(b[15:])) != 1 {
		return -1
	}
	// Long form: 20 zero bytes, f32 at +39, 0xFF at +43.
	if len(b) >= 51 {
		ok := true
		for j := 19; j < 39; j++ {
			if b[j] != 0 {
				ok = false
			}
		}
		if ok {
			v := math.Float32frombits(binary.LittleEndian.Uint32(b[39:]))
			if !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) && b[43] == 0xFF {
				z := true
				for j := 44; j < 51; j++ {
					if b[j] != 0 {
						z = false
					}
				}
				if z {
					return 51
				}
			}
		}
	}
	// Short form: 17 zero bytes, f32 at +36, 0xFF at +40.
	ok := true
	for j := 19; j < 36; j++ {
		if b[j] != 0 {
			ok = false
		}
	}
	if ok {
		v := math.Float32frombits(binary.LittleEndian.Uint32(b[36:]))
		if !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) && b[40] == 0xFF {
			z := true
			for j := 41; j < 48; j++ {
				if b[j] != 0 {
					z = false
				}
			}
			if z {
				return 48
			}
		}
	}
	return -1
}

// held40ListLenV4: the CompHeld 0x40 element list: [u8 count][count
// x element]. Elements: 01 = [01 04 00 01][f32] (8 B); 02 = [02][u8
// a][u8 b][b*4 payload bytes] (payload all zeros, or for 32 B a
// repeating [u64 X][u64 0] pair); 03 = [03 NN 00] with NN 0x00 or
// 0x10 (3 B); 04 = [04 00 NN][f32] with NN 0 or 1 (7 B); 06 = a
// trajectory item (48 or 51 B); 07 = [07][u64 A][u16 0][u32 H][u32
// C] (19 B, A only bits 16/48 set, C == 15 iff H != 0); 0a = [0a]
// [a][b][b*4 payload][c][f32] with a 1..3 and c <= 0x0b (8+4b B),
// plus an optional [f32 1.0][f32 w] suffix. All ungated f32s must
// be finite. The count is the cross-check that catches every
// misparse on the corpus.
func held40ListLenV4(b []byte) int {
	if len(b) < 1 {
		return -1
	}
	n := int(b[0])
	if n < 1 || n > 16 {
		return -1
	}
	p := 1
	for i := 0; i < n; i++ {
		if p >= len(b) {
			return -1
		}
		switch b[p] {
		case 0x01:
			if p+8 > len(b) || b[p+1] != 0x04 || b[p+2] != 0 || b[p+3] != 0x01 {
				return -1
			}
			if v := math.Float32frombits(binary.LittleEndian.Uint32(b[p+4:])); math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return -1
			}
			p += 8
		case 0x02:
			// [02][a][b][b*4 payload bytes]; the payload is all
			// zeros or a repeating [u64 X][u64 0] pair.
			if p+3 > len(b) {
				return -1
			}
			pl := 4 * int(b[p+2])
			p += 3 + pl
			if p > len(b) || !payload02okV4(b[p-pl:p]) {
				return -1
			}
		case 0x03:
			if p+3 > len(b) || (b[p+1] != 0x10 && b[p+1] != 0) || b[p+2] != 0 {
				return -1
			}
			p += 3
		case 0x04:
			if p+7 > len(b) || b[p+1] != 0 || (b[p+2] != 0 && b[p+2] != 0x01) {
				return -1
			}
			if v := math.Float32frombits(binary.LittleEndian.Uint32(b[p+3:])); math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return -1
			}
			p += 7
		case 0x06:
			if ln := heldTrajItemLenV4(b[p:]); ln > 0 {
				p += ln
			} else {
				return -1
			}
		case 0x07:
			// [07][u64 A][u16 0][u32 H][u32 C] = 19 B; A only
			// bits 16/48 set; C == 15 iff H != 0, else C == 0.
			if p+19 > len(b) {
				return -1
			}
			a := binary.LittleEndian.Uint64(b[p+1:])
			if a&^((uint64(1)<<16)|(uint64(1)<<48)) != 0 {
				return -1
			}
			if b[p+9] != 0 || b[p+10] != 0 {
				return -1
			}
			h := binary.LittleEndian.Uint32(b[p+11:])
			cc := binary.LittleEndian.Uint32(b[p+15:])
			if (h == 0) != (cc == 0) || (cc != 0 && cc != 15) {
				return -1
			}
			p += 19
		case 0x09:
			// [09][u16 0][u64 uid] = 11 B; the uid is a 0xF0
			// uid (high u32 0). The whole 0x40 group of all 27
			// CompHeld D0 records is [01] + one such item.
			if p+11 > len(b) || b[p+1] != 0 || b[p+2] != 0 {
				return -1
			}
			u := binary.LittleEndian.Uint64(b[p+3:])
			if u>>32 != 0 || uint32(u) < 0xF0000000 || uint32(u) >= 0xF1000000 {
				return -1
			}
			p += 11
		case 0x0a:
			// [0a][a][b][b*4 payload][c][f32] (8+4b B), a in
			// 1..3, c <= 0x0b; optional [f32 1.0][f32 w] suffix.
			if p+3 > len(b) || b[p+1] < 1 || b[p+1] > 3 {
				return -1
			}
			pl := 4 * int(b[p+2])
			if p+8+pl > len(b) || !payload02okV4(b[p+3:p+3+pl]) {
				return -1
			}
			if b[p+3+pl] > 0x0b {
				return -1
			}
			if v := math.Float32frombits(binary.LittleEndian.Uint32(b[p+4+pl:])); math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return -1
			}
			p += 8 + pl
			if p+8 <= len(b) && math.Float32frombits(binary.LittleEndian.Uint32(b[p:])) == 1 {
				if w := math.Float32frombits(binary.LittleEndian.Uint32(b[p+4:])); !math.IsNaN(float64(w)) && !math.IsInf(float64(w), 0) {
					p += 8
				}
			}
		default:
			return -1
		}
	}
	return p
}

// payload02okV4: the 02/0a element payload (b*4 bytes) is all
// zeros, or (for 32-byte payloads) a repeating [u64 X][u64 0]
// pair.
func payload02okV4(pl []byte) bool {
	allzero := true
	for _, c := range pl {
		if c != 0 {
			allzero = false
		}
	}
	if allzero {
		return true
	}
	if len(pl) != 32 {
		return false
	}
	for _, c := range pl[8:16] {
		if c != 0 {
			return false
		}
	}
	for j := 0; j < 8; j++ {
		if pl[16+j] != pl[j] {
			return false
		}
	}
	for _, c := range pl[24:32] {
		if c != 0 {
			return false
		}
	}
	return true
}

// heldFormCLenV4: the CompHeld length-prefixed form:
// [u8 01][f32 in (0, 0.1)][u8 0xFF][u16 L][L bytes][u8 0] = 9+L.
func heldFormCLenV4(b []byte) int {
	if len(b) < 9 || b[0] != 0x01 || b[5] != 0xFF {
		return -1
	}
	if v := math.Float32frombits(binary.LittleEndian.Uint32(b[1:])); math.IsNaN(float64(v)) || v <= 0 || v > 0.1 {
		return -1
	}
	l := 9 + int(binary.LittleEndian.Uint16(b[6:]))
	if l > len(b) || b[l-1] != 0 {
		return -1
	}
	return l
}

// held12LenV4: the CompHeld 12-byte form: [u32 tag][u32 uid][u32 0]
// with tag 0, -1 or -2 and a uid in [0xF0000000, 0xF1000000), or
// all zero. The tag -1 (0xFFFFFFFF) form also occurs with a zero
// middle u32: [FFFFFFFF][0][0] is the whole 0x40 group of all 47
// CompHeld C0 records in the corpus (byte-identical), so a zero
// middle is accepted alongside a 0xF0 uid. The tag -2
// (0xFFFFFFFE) occurs once, as the 0x10 group of a CompHeld D0
// record whose 0x40 group is a 0x09 list item.
func held12LenV4(b []byte) int {
	if len(b) < 12 {
		return -1
	}
	z := true
	for _, c := range b[:12] {
		if c != 0 {
			z = false
		}
	}
	if z {
		return 12
	}
	if t := binary.LittleEndian.Uint32(b); t != 0 && t != 0xFFFFFFFF && t != 0xFFFFFFFE {
		return -1
	}
	if uid := binary.LittleEndian.Uint32(b[4:]); uid != 0 && (uid < 0xF0000000 || uid >= 0xF1000000) {
		return -1
	}
	if binary.LittleEndian.Uint32(b[8:]) != 0 {
		return -1
	}
	return 12
}

// heldBlock49LenV4: the 49-byte shared block form in a non-final
// slot: [u32 0 or 1][u8 1][2 B][f32 1.0][f32 1.0][32 B of packed
// 0x7F/0xFF data][u16 0].
func heldBlock49LenV4(b []byte) int {
	if len(b) < 49 {
		return -1
	}
	if binary.LittleEndian.Uint32(b) > 1 || b[4] != 1 {
		return -1
	}
	if math.Float32frombits(binary.LittleEndian.Uint32(b[7:])) != 1 ||
		math.Float32frombits(binary.LittleEndian.Uint32(b[11:])) != 1 {
		return -1
	}
	if b[47] != 0 || b[48] != 0 {
		return -1
	}
	return 49
}

// heldFormA20LenV4: the CompHeld 0x20 form A, 49 bytes:
// [01 01 00 00 01 01 NN][f32 w in {0,1}][9 f32: A B C D 0 B C D 0]
// [u16 0 or 1], with NN 1 or 2. The (A,B,C,D) semantics are
// unknown; the repeat pattern is the validator.
func heldFormA20LenV4(b []byte) int {
	if len(b) < 49 {
		return -1
	}
	for i, c := range []byte{0x01, 0x01, 0x00, 0x00, 0x01, 0x01} {
		if b[i] != c {
			return -1
		}
	}
	if b[6] != 0x01 && b[6] != 0x02 {
		return -1
	}
	w := math.Float32frombits(binary.LittleEndian.Uint32(b[7:]))
	if w != 0 && w != 1 {
		return -1
	}
	fs := make([]float32, 9)
	for i := 0; i < 9; i++ {
		fs[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[11+i*4:]))
		if math.IsNaN(float64(fs[i])) || math.IsInf(float64(fs[i]), 0) {
			return -1
		}
	}
	if fs[4] != 0 || fs[8] != 0 {
		return -1
	}
	if fs[1] != fs[5] || fs[2] != fs[6] || fs[3] != fs[7] {
		return -1
	}
	if u := int(b[47]) | int(b[48])<<8; u > 1 {
		return -1
	}
	return 49
}

// heldBlock49relaxedV4 reports whether b starts with the relaxed
// 49-byte shared block form: header [01][f1<=1][f2<=1][00][01][00]
// [00][f32 w1 in {0,1}][f32 w2 in {0,1}][32 B packed 0x7F/0xFF
// data][u16 0]. The first u32 is 1, 257 or 65537 for (f1,f2) =
// (0,0), (1,0), (0,1).
func heldBlock49relaxedV4(b []byte) bool {
	if len(b) < 49 {
		return false
	}
	if b[0] != 1 || b[1] > 1 || b[2] > 1 || b[3] != 0 || b[4] != 1 || b[5] != 0 || b[6] != 0 {
		return false
	}
	for _, off := range []int{7, 11} {
		w := math.Float32frombits(binary.LittleEndian.Uint32(b[off:]))
		if w != 0 && w != 1 {
			return false
		}
	}
	return b[47] == 0 && b[48] == 0
}

// heldBlock49xLenV4: the relaxed 49-byte shared block form, plus its
// 57-byte prefixed variant: when the block's f2 flag is 1, an 8-byte
// prefix [f32 1.0][u32 0] precedes it.
func heldBlock49xLenV4(b []byte) int {
	if len(b) >= 57 && math.Float32frombits(binary.LittleEndian.Uint32(b)) == 1 &&
		binary.LittleEndian.Uint32(b[4:]) == 0 && b[10] == 1 && heldBlock49relaxedV4(b[8:]) {
		return 57
	}
	if heldBlock49relaxedV4(b) {
		return 49
	}
	return -1
}

// held10LenV4: the CompHeld 0x10 group event-like form:
// [u8 01][f32 in (0, 0.1)][FF FF FF][u16 n][n x 2 B][u8 0] = 11+2n.
func held10LenV4(b []byte) int {
	if len(b) < 11 || b[0] != 0x01 {
		return -1
	}
	if v := math.Float32frombits(binary.LittleEndian.Uint32(b[1:])); math.IsNaN(float64(v)) || v <= 0 || v > 0.1 {
		return -1
	}
	if b[5] != 0xFF || b[6] != 0xFF || b[7] != 0xFF {
		return -1
	}
	l := 11 + 2*int(binary.LittleEndian.Uint16(b[8:]))
	if l > len(b) || b[l-1] != 0 {
		return -1
	}
	return l
}

// heldShort40LenV4: the 8-byte static-pose constant as a CompHeld
// 0x40 group (the same constant the player class uses).
func heldShort40LenV4(b []byte) int {
	if len(b) < 8 {
		return -1
	}
	for i, c := range []byte{0x01, 0x04, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00} {
		if b[i] != c {
			return -1
		}
	}
	return 8
}

// frameCompHeldV4 frames CompHeld records whose groups use the
// forms the generic walk does not know, trying each slot's candidate
// lengths with backtracking and accepting only exact consumption.
// Measured on the corpus: it frames about three quarters of the
// records the generic walk leaves over; the rest use a merged
// 0x40 form with its own header (E0), and the rare 0x08-bearing
// masks. The F0 long form (0x40 element list + form-A / relaxed
// block49 0x20) is covered here too.
func frameCompHeldV4(m byte, d []byte) bool {
	if m&0x08 != 0 || m&0x04 != 0 {
		return false
	}
	p := 5
	if m&0x80 != 0 {
		l := transformLenV4(d[p:])
		if l < 0 {
			return false
		}
		p += l
	}
	type slot struct {
		cands []func([]byte) int
	}
	var slots []slot
	if m&0x40 != 0 {
		slots = append(slots, slot{[]func([]byte) int{
			eventLenV4, heldTrajListLenV4, held40ListLenV4, heldFormCLenV4, held12LenV4, heldShort40LenV4,
		}})
	}
	if m&0x20 != 0 {
		last := m&0x10 == 0
		slots = append(slots, slot{[]func([]byte) int{
			func(b []byte) int { return compHeld20LenV4(b, last) },
			heldBlock49LenV4, heldFormA20LenV4, heldBlock49xLenV4, heldFormCLenV4, held12LenV4,
		}})
	}
	if m&0x10 != 0 {
		slots = append(slots, slot{[]func([]byte) int{held12LenV4, held10LenV4}})
	}
	var walk func(si, p int) bool
	walk = func(si, p int) bool {
		if si == len(slots) {
			return p == len(d)
		}
		for _, f := range slots[si].cands {
			if l := f(d[p:]); l >= 0 && walk(si+1, p+l) {
				return true
			}
		}
		return false
	}
	return walk(0, p)
}

// compHeld20LenV4: the CompHeld 0x20 group. The dominant form is six zero
// bytes; the event form also occurs, and as the last group of a record the
// 49- and 12-byte block forms occur.
func compHeld20LenV4(b []byte, last bool) int {
	// The shared block forms (49 or 12 bytes) are checked first when
	// this is the record's last group: a leading zero byte otherwise
	// makes eventLenV4 return 1 and shadow them.
	if last && (len(b) == 49 || len(b) == 12) {
		return len(b)
	}
	if len(b) >= 6 {
		z := true
		for _, c := range b[:6] {
			if c != 0 {
				z = false
			}
		}
		if z && (!last || len(b) == 6) {
			return 6
		}
	}
	if l := eventLenV4(b); l >= 0 {
		return l
	}
	return -1
}

// quat21LenV4: the ClassEventV4 0x40 group when combined with 0x08:
// [quat 16 B][u32 0][u8 0].
func quat21LenV4(b []byte) int {
	if len(b) < 21 {
		return -1
	}
	if binary.LittleEndian.Uint32(b[16:]) != 0 || b[20] != 0 {
		return -1
	}
	return 21
}

// uidListLenV4: the ClassEventV4 0x40 group when combined with 0x20:
// [u64 uid][u8 cnt][cnt x (f32, u8 0)].
func uidListLenV4(b []byte) int {
	if len(b) < 9 {
		return -1
	}
	cnt := int(b[8])
	if 9+cnt*5 > len(b) {
		return -1
	}
	for i := 0; i < cnt; i++ {
		if b[9+i*5+4] != 0 {
			return -1
		}
	}
	return 9 + cnt*5
}

// mapPlacedLenV4: the map-object / placed-component 0x40 group:
// [u32 K] then K blocks of 109 + 40*N bytes. A block is
// [u8 flag][vec4 pos][vec4 dir][fixed fields with a 0xFFFF marker at
// +39 or +59][u32 at +101: -1 or <= 2][u32 N at +105], followed by N
// entries of [vec4 pos][vec4 quat][u32][f32 weight]. Measured gates
// (9,538 groups on the corpus, all consumed exactly): the pos w is 1
// for flag 1, 0 or 1 for flag 0, and 0 for flag 0xFE (the empty form,
// always N=0); the dir w is 0 unless the flag is 0xFE; entry quats
// are unit, entry pos w is 0 or 1, and entry weights lie in [0, 1].
func mapPlacedLenV4(b []byte) int {
	if len(b) < 4 {
		return -1
	}
	k := int(binary.LittleEndian.Uint32(b))
	if k < 1 || k > 16 {
		return -1
	}
	p := 4
	for bi := 0; bi < k; bi++ {
		if p+109 > len(b) {
			return -1
		}
		blk := b[p:]
		flag := blk[0]
		if flag != 0 && flag != 1 && flag != 0xFE {
			return -1
		}
		w := math.Float32frombits(binary.LittleEndian.Uint32(blk[1+12:]))
		switch flag {
		case 1:
			if math.Abs(float64(w)-1) > 0.001 {
				return -1
			}
		case 0:
			if w != 0 && math.Abs(float64(w)-1) > 0.001 {
				return -1
			}
		case 0xFE:
			if w != 0 {
				return -1
			}
		}
		if flag != 0xFE &&
			math.Float32frombits(binary.LittleEndian.Uint32(blk[17+12:])) != 0 {
			return -1
		}
		if binary.LittleEndian.Uint16(blk[39:]) != 0xFFFF &&
			binary.LittleEndian.Uint16(blk[59:]) != 0xFFFF {
			return -1
		}
		if mv := binary.LittleEndian.Uint32(blk[101:]); mv != 0xFFFFFFFF && mv > 2 {
			return -1
		}
		n := int(binary.LittleEndian.Uint32(blk[105:]))
		if n > 64 || p+109+40*n > len(b) {
			return -1
		}
		for e := 0; e < n; e++ {
			ent := blk[109+e*40:]
			if ew := math.Float32frombits(binary.LittleEndian.Uint32(ent[12:])); ew != 0 && ew != 1 {
				return -1
			}
			n2 := 0.0
			for i := 0; i < 4; i++ {
				v := float64(math.Float32frombits(binary.LittleEndian.Uint32(ent[16+i*4:])))
				n2 += v * v
			}
			if math.Abs(n2-1) > 0.02 {
				return -1
			}
			if wt := math.Float32frombits(binary.LittleEndian.Uint32(ent[36:])); wt < 0 || wt > 1.02 {
				return -1
			}
		}
		p += 109 + 40*n
	}
	return p
}

// drone10LenV4: the drone class's 0x10 group, in the 0x30 mask
// (0x20 event + 0x10). Two forms, both measured on match-2:
//   - 51 B: [00 01][9 bytes, each 0 or 1][10 u32 slots]. Slots
//     0-3 and 6-9 are finite f32s (1.0, 0.23, 0.13, 0, or the
//     +/-max-f32 packed patterns 0x7F7FFFFF/0xFF7FFFFF); slots
//     4-5 are small ints (0..3).
//   - 107 B: [01][48 B head][00][7 x [u32][u32 <= 255]][00 00].
//     The head has b[29..32] == 0, b[41..44] == f32 1.0 and
//     b[45..47] == 0; its remaining layout varies between
//     records and is only partly understood, and the 7-entry
//     tail is constant across the corpus, so this form is
//     gated on the measured invariants, not a full grammar.
func drone10LenV4(b []byte) int {
	if len(b) == 51 && b[0] == 0 && b[1] == 1 {
		for i := 2; i < 11; i++ {
			if b[i] != 0 && b[i] != 1 {
				return -1
			}
		}
		for i := 0; i < 10; i++ {
			v := binary.LittleEndian.Uint32(b[11+i*4:])
			if i == 4 || i == 5 {
				if v > 3 {
					return -1
				}
			} else {
				f := math.Float32frombits(v)
				if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
					return -1
				}
			}
		}
		return 51
	}
	if len(b) == 107 && b[0] == 1 {
		for i := 29; i < 33; i++ {
			if b[i] != 0 {
				return -1
			}
		}
		if binary.LittleEndian.Uint32(b[41:]) != 0x3F800000 {
			return -1
		}
		for i := 45; i < 48; i++ {
			if b[i] != 0 {
				return -1
			}
		}
		if b[48] != 0 {
			return -1
		}
		for e := 0; e < 7; e++ {
			if binary.LittleEndian.Uint32(b[49+e*8+4:]) > 255 {
				return -1
			}
		}
		if b[105] != 0 || b[106] != 0 {
			return -1
		}
		return 107
	}
	return -1
}

// FrameUpdateV4 reports whether a V4 timed record (an update, packet type
// 0x60) is consumed exactly by the V4 update grammar for the given stream
// class (see EntityClassV4). The grammar is class-dependent; the group
// forms are the ones measured on the Y6S1 corpus. On that corpus it frames
// 12,753,936 of 12,755,864 non-empty updates (99.98%). The unframed
// residue is concentrated in player animation-form variants (mask 0xE8
// and the other player masks), the event class's D0/C0 masks and the
// 125-byte A0 form, and the CompHeld 0xC0/0xD0 forms.
func FrameUpdateV4(class uint32, d []byte) bool {
	if len(d) < 5 || d[0] != 0x60 {
		return false
	}
	m := d[4]
	if class == ClassPlayerV4 {
		return framePlayerUpdateV4(m, d)
	}
	if frameUpdateV4Generic(class, m, d) {
		return true
	}
	switch class {
	case ClassEventV4:
		return frameEventTrajV4(m, d)
	case CompHeld:
		return frameCompHeldV4(m, d)
	}
	return false
}

func frameUpdateV4Generic(class uint32, m byte, d []byte) bool {
	p := 5
	if m&0x80 != 0 {
		l := transformLenV4(d[p:])
		if l < 0 {
			return false
		}
		p += l
	}
	if m&0x40 != 0 {
		l := -1
		switch class {
		case CompHeld:
			l = eventLenV4(d[p:])
		case ClassEventV4:
			// The block form is tried before uidListLenV4: a block
			// whose vec3 x low byte is 0x00 parses as a degenerate
			// empty uidList (cnt=0, 9 bytes) and would shadow it.
			// A genuine uidList never matches the block skeleton
			// (40 fixed bytes), so the order is safe.
			for _, f := range []func([]byte) int{eventLenV4, eventLenA0V4, quat21LenV4, eventBlock125LenV4, uidListLenV4} {
				if v := f(d[p:]); v >= 0 {
					l = v
					break
				}
			}
		case ClassPolylineV4:
			if len(d)-p >= 4 {
				n := int(binary.LittleEndian.Uint32(d[p:]))
				if p+4+n*16 <= len(d) {
					l = 4 + n*16
				}
			}
		case ClassMapObjectV4, CompPlaced:
			l = mapPlacedLenV4(d[p:])
		case CompThrown:
			if len(d)-p >= 21 {
				l = 21
			}
		case CompObservable:
			// The observable 0x40 group is the shared block form: as the
			// last group of the record it is 49 or 125 bytes long.
			if len(d)-p == 49 || len(d)-p == 125 {
				l = len(d) - p
			}
		case ClassFixed40V4:
			if len(d)-p >= 3 {
				l = 3
			}
		}
		if l < 0 {
			return false
		}
		p += l
	}
	if m&0x20 != 0 {
		l := -1
		switch class {
		case ClassEventV4:
			l = eventLenAnyV4(d[p:])
			if l < 0 {
				// The 125-byte block form of the 0x20 group
				// (mask 0xA0); only tried when the event parse
				// fails, so it cannot shadow a genuine event.
				l = eventBlockA0125LenV4(d[p:])
			}
		case ClassDroneV4:
			l = eventLenV4(d[p:])
		case CompHeld:
			l = compHeld20LenV4(d[p:], m&0x10 == 0 && m&0x08 == 0)
		case CompThrown:
			// The thrown 0x20 group is the shared block form (49 or 125
			// bytes); it is the last group in every observed mask.
			if len(d)-p == 49 || len(d)-p == 125 {
				l = len(d) - p
			}
		}
		if l < 0 {
			return false
		}
		p += l
	}
	if m&0x10 != 0 {
		l := -1
		if class == ClassEventV4 {
			l = eventLenAnyV4(d[p:])
		}
		if class == ClassDroneV4 {
			l = drone10LenV4(d[p:])
		}
		if l < 0 {
			return false
		}
		p += l
	}
	if m&0x08 != 0 {
		l := -1
		if class == ClassEventV4 {
			l = eventLenAnyV4(d[p:])
		}
		if l < 0 {
			return false
		}
		p += l
	}
	if m&0x04 != 0 {
		return false
	}
	return p == len(d)
}
