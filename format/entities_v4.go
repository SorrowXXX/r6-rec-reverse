package format

import (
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

// stateBlockLenV4 returns the length of the player state block, or -1.
// Only the minimal form is decoded: a fixed 78-byte block whose header is
// [01 01 00 00 00 00 00 01 00 00 00 01], followed by a per-stream constant
// hash stored twice and a 0xF001xxxx UID. The block also has a 275-byte
// extended form (a fixed 197-byte template + the minimal block, seen at
// round starts) that is not decoded yet; records carrying it outside the
// animation form do not frame. The bone array itself is decoded as the
// animation form of the 0x40 group (see playerAnimLenV4).
func stateBlockLenV4(b []byte) int {
	if len(b) < 78 {
		return -1
	}
	if b[0] != 0x01 || b[1] != 0x01 || b[7] != 0x01 || b[11] != 0x01 {
		return -1
	}
	h1 := binary.LittleEndian.Uint32(b[12:])
	h2 := binary.LittleEndian.Uint32(b[16:])
	if h1 == 0 || h1 != h2 {
		return -1
	}
	return 78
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
// Bit 0x04 of a selects this form (the small form rejects it). The
// [sin, cos] pair is a facing direction scaled by animation state
// (norm^2 0.60-1.0 measured; the tolerance admits the scaling while the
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
// different, short form) and is rejected.
func playerAnimLenV4(b []byte, endLimit int) int {
	if len(b) < 2 || endLimit < 0 || endLimit > len(b) {
		return -1
	}
	a := b[0]
	if a&0x04 == 0 || a&0x01 != 0 || a&^(0x02|0x04|0x08|0x20|0x40|0x80) != 0 {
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
	// then [u32][u32][u16 0x0100] (10 B).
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
	if n2 < 0.60 || n2 > 1.10 {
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
	if binary.LittleEndian.Uint16(b[q+8:]) != 0x0100 {
		return -1
	}
	// Sections run to endLimit: the last terminator ends at endLimit-2
	// and the final two bytes are 00 00.
	pos := q + 10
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
			return -1
		}
		pos = off + 12
		nTerms++
	}
	if nTerms < 1 {
		return -1
	}
	if pos+2 != endLimit || b[pos] != 0 || b[pos+1] != 0 {
		return -1
	}
	return endLimit
}

// player40LenV4 returns the length of the player 0x40 group in its small
// form, or -1:
//
//	[u8 a][u8 b][if a&0x08: u8 cnt + cnt x u64][if a&0x02: u16 cnt + cnt x u64]
//	[quat 16 B][f32][f32][u16][f32][u32][u8 1][if b&0x40: 8 B]
//
// Bit 0x04 of a selects the animation form of the group (a full pose
// section); see playerAnimLenV4.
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
		if l := player40LenV4(d[p:]); l >= 0 {
			p += l
		} else if m&0x04 == 0 && playerAnimLenV4(d[bodyStart:], len(d)-bodyStart) >= 0 {
			// Animation form running to the record end: the 0x20/0x10/
			// 0x08 groups are absorbed into the pose sections.
			return true
		} else if playerAnimSuffixV4(m, d[bodyStart:]) {
			// Animation form followed by a trailing suffix
			// [event?][12 B 0x10 group?][78 B state block]; the suffix
			// delimits the pose sections (see playerAnimSuffixV4).
			return true
		} else {
			return false
		}
	}
	// The 0x20/0x08 bits form one state section: the event group is
	// present when 0x20 is set together with 0x40 or 0x08, and the state
	// block is present when 0x08 is set, or when 0x20 is set without 0x40.
	if m&0x20 != 0 && (m&0x40 != 0 || m&0x08 != 0) {
		l := eventLenV4(d[p:])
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

// compHeld20LenV4: the CompHeld 0x20 group. The dominant form is six zero
// bytes; the event form also occurs, and as the last group of a record the
// 49- and 12-byte block forms occur.
func compHeld20LenV4(b []byte, last bool) int {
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
	if last && (len(b) == 49 || len(b) == 12) {
		return len(b)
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

// FrameUpdateV4 reports whether a V4 timed record (an update, packet type
// 0x60) is consumed exactly by the V4 update grammar for the given stream
// class (see EntityClassV4). The grammar is class-dependent; the group
// forms are the ones measured on the Y6S1 corpus. On that corpus it frames
// 12,622,998 of 12,755,864 non-empty updates (98.96%): every transform-only
// record, and every record of the held/event/drone/thrown/observable
// classes except a small residue. The unframed residue is concentrated in
// the player class's full-pose updates in variant forms (a&0x01 short
// form, b&0x02+ headers, direction pairs outside the measured norm
// range), the map-object 0x40 group, the event-class merged trajectory
// block, and CompHeld 0x10/0xE0 forms.
func FrameUpdateV4(class uint32, d []byte) bool {
	if len(d) < 5 || d[0] != 0x60 {
		return false
	}
	m := d[4]
	if class == ClassPlayerV4 {
		return framePlayerUpdateV4(m, d)
	}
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
			for _, f := range []func([]byte) int{eventLenV4, quat21LenV4, uidListLenV4} {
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
		case ClassEventV4, ClassDroneV4:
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
			l = eventLenV4(d[p:])
		}
		if l < 0 {
			return false
		}
		p += l
	}
	if m&0x08 != 0 {
		l := -1
		if class == ClassEventV4 {
			l = eventLenV4(d[p:])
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
