package main

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// ---- V4 entity streams (kind 0x97324344, Y6S1) ------------------------------

// V4 packet archetype words: 0xFE8573xx with the packet type in the low byte
// (constant on all 12,756,681 timed records of the ten Y6S1 rounds).
const (
	archWordUpdateV4  = 0xFE857360
	archWordDestroyV4 = 0xFE857363
)

// gEntityV4 reads one V4 entity payload: a registry baseline (SPAWN, read by
// format.DecodeSpawnV4) or a timed record of a stream whose class is cls
// (format.EntityClassV4 of the stream's baseline). An update is accepted only
// when format.FrameUpdateV4 consumes it exactly; the archetype word, group mask
// and transform position / orientation are then probable (the V4 layout
// follows the modern readTransform, H-201/H-202, with no V4 ground truth). The
// group bodies after the transform are framing only.
func (s *scanner) gEntityV4(c *cur, cls uint32) {
	d := c.b[c.p:c.e]
	if len(d) < 4 {
		c.bad = true
		return
	}
	start := c.p
	key := ""
	switch w := binary.LittleEndian.Uint32(d); {
	case w == archWordUpdateV4:
		if len(d) < 5 || !format.FrameUpdateV4(cls, d) {
			c.bad = true
			return
		}
		key = fmt.Sprintf("v4 update M=0x%02X", d[4])
		c.take(4, levelProbable) // archetype word: packet type 0x60 update
		m := c.u8()
		c.markBack(c.p-1, levelProbable) // group mask (H-200)
		var sb byte
		if m&0x80 != 0 {
			sb = d[5]
			gTransformV4(c, d[5:])
		}
		rest := true // the bytes after the transform fields are one fixed record
		if cls == format.ClassPlayerV4 {
			if u, ok := format.DecodePlayerUpdateV4(d); ok {
				// Transform fields after the position and quaternion.
				z := u.End
				for _, o := range []int{u.Pose, u.Group10, u.Event, u.Head} {
					if o >= 0 {
						z = o
					}
				}
				scoreFixedConsts(c, v4Key('T', uint32(sb)), c.p, start+z-c.p)
				gPlayerV4(c, start, d, u)
				rest = false
			}
		}
		if rest && c.p < c.e {
			// Groups read by the class framing only: scored from the
			// constant table per (class, mask, transform sub-mask, length).
			scoreFixedConsts(c, v4RestKey(cls, byte(m), sb), c.p, c.e-c.p)
		}
		c.p = c.e // remaining groups: framed by format.FrameUpdateV4
	case w == archWordDestroyV4:
		if len(d) != 4 {
			c.bad = true
			return
		}
		key = "v4 destroy"
		c.take(4, levelProbable) // archetype word: packet type 0x63 destroy
	case w&0xFFFFFF00 == 0xFE857300 && (d[0] == 0x61 || d[0] == 0x62):
		key = fmt.Sprintf("v4 spawn 0x%02X", d[0])
		gSpawnV4(c, d)
	default:
		c.bad = true
		return
	}
	if !c.bad {
		c.o.records = append(c.o.records, recordRef{off: start, end: c.e, key: key, parsed: true})
	}
}

// gTransformV4 marks the position and orientation of a V4 transform group
// whose [S u8] is at the cursor (b starts at S). The layout is the modern one
// (S&1 vec4 position, S&2 quaternion); a field is probable only if its values
// fit (finite position with w = 0, unit quaternion), else framed.
func gTransformV4(c *cur, b []byte) {
	sb := c.u8()
	if c.bad {
		return
	}
	// Sub-mask S: which transform fields follow; checked by the exact read
	// of the record (structLevel, H-452 rule, H-492).
	c.markBack(c.p-1, structLevel)
	q := 1
	if sb&1 != 0 {
		if len(b) < q+16 {
			c.bad = true
			return
		}
		lv := levelFramed
		if finiteF32s(b[q:q+12]) && binary.LittleEndian.Uint32(b[q+12:]) == 0 {
			lv = levelProbable
		}
		c.take(16, lv) // position XYZ + w (always 0)
		q += 16
	}
	if sb&2 != 0 {
		if len(b) < q+16 {
			c.bad = true
			return
		}
		lv := levelFramed
		if isUnitQuatBytes(b[q : q+16]) {
			lv = levelProbable
		}
		c.take(16, lv) // orientation quaternion
	}
}

// gPlayerV4 marks the groups of a V4 player update decoded by
// format.DecodePlayerUpdateV4 (H-460). Probable: the facing quaternion,
// entity uids and list-item positions / quaternions of the 0x40 head, the uid of the 0x10 group, and in the 0x08
// pose group the layer / node counts and per node the two node hashes, the
// entity reference, the position, the quaternion and the two weights A / B;
// the event list is read by gEventListV4. The layer key bytes of X, Y, Z are
// probable (H-613), F1 / F2 and the node slot constant when they hold their
// expected value (H-603); the other head fields stay framed.
func gPlayerV4(c *cur, start int, d []byte, u format.PlayerUpdateV4) {
	put := func(a, n int) {
		c.o.spans = append(c.o.spans, span{start + a, start + a + n, levelProbable})
	}
	if u.Head >= 0 {
		h := u.HeadInfo
		switch h.Form {
		case format.PlayerHeadA:
			scoreFixedConsts(c, v4Key('H', uint32(d[u.Head])<<8|uint32(d[u.Head+1])), start+u.Head, h.Len)
		case format.PlayerHeadUID:
			scoreFixedConsts(c, v4Key('U', 0), start+u.Head, h.Len)
		case format.PlayerHeadList:
			// Items [u8 type][2 B][payload] (format.playerHeadListV4).
			for p, i := u.Head+1, 0; i < int(d[u.Head]) && p+3 <= u.Head+h.Len; i++ {
				l := 3
				switch d[p] {
				case 0x04:
					l = 7
				case 0x0A:
					l = 8
					if d[p+3]&0x08 != 0 {
						l = 16
					}
				case 0x06:
					l = 51
				}
				scoreFixedConsts(c, v4Key('I', uint32(d[p])), start+p, l)
				p += l
			}
		}
		// Presence flags [a][b] of the A form and the item count of the list
		// form: structure checked by the exact read (H-452 rule, H-492).
		switch h.Form {
		case format.PlayerHeadA:
			c.o.spans = append(c.o.spans, span{start + u.Head, start + u.Head + 2, structLevel})
		case format.PlayerHeadList:
			c.o.spans = append(c.o.spans, span{start + u.Head, start + u.Head + 1, structLevel})
		}
		if h.UIDList >= 0 {
			n := int(d[u.Head+h.UIDList])
			put(u.Head+h.UIDList, 1+8*n) // [u8 cnt][cnt x entity uid]
		}
		if h.Quat >= 0 {
			put(u.Head+h.Quat, 16) // facing quaternion
		}
		if h.UID >= 0 {
			put(u.Head+h.UID, 8) // entity uid
		}
		for _, it := range h.Poses {
			put(u.Head+it+3, 32) // list item: world position (w = 1) and quaternion
		}
	}
	if u.Event >= 0 {
		gEventListV4(c, start+u.Event, d[u.Event:])
	}
	if u.Group10 >= 0 {
		put(u.Group10+4, 8) // entity uid
		scoreFixedConsts(c, v4Key('G', 0), start+u.Group10, 12)
	}
	if u.Pose < 0 {
		return
	}
	put(u.Pose, 1) // layer count
	for _, ly := range u.Layers {
		o := u.Pose + ly.Off
		put(o+10, 1) // node count
		// The 10 B layer header and the 64 B nodes are fixed-size records:
		// their never-changing bytes are scored from the constant table as
		// the P-packet blocks are (H-600).
		scoreFixedConsts(c, v4LayerKey, start+o, 10)
		// Layer key (H-613): the low bytes of X, Y and Z name the layer,
		// each key carries one node hash set, as the Lists L key (H-610).
		put(o, 1)
		put(o+4, 1)
		put(o+6, 1)
		for j, nd := range ly.Nodes {
			n := o + 11 + j*format.PoseNodeLenV4
			scoreFixedConsts(c, v4NodeKey, start+n, format.PoseNodeLenV4)
			put(n, 16)    // node hash, second hash, entity reference
			put(n+20, 32) // position (w = 1) and quaternion
			// Unused node bytes: +16 u32 0 and +53..+55 FF FF FF on
			// 14 146 289 / 14 146 289 nodes (H-492, H-600).
			c.constAt(start+n+16, 0, 0, 0, 0)
			c.constAt(start+n+53, 0xFF, 0xFF, 0xFF)
			// Slot byte +52: one value per (node hash, second hash, layer
			// X, layer Z) on 14 146 051 / 14 146 289 nodes of the ten
			// rounds (H-460, H-603); checked against the first node of
			// that class in the round.
			cls := (uint64(nd.Node)<<32|uint64(nd.Sub))*0x9E3779B97F4A7C15 + uint64(ly.X)<<8 + uint64(ly.Z)
			if c.roundConstAt(roundKey{cls, v4NodeKey}, start+n+52, 1) {
				c.o.spans = append(c.o.spans, span{start + n + 52, start + n + 53, levelConstant})
			}
			if isWeightV4(nd.A) {
				put(n+56, 4) // weight A
			}
			if isWeightV4(nd.B) {
				put(n+60, 4) // weight B
			}
		}
		// Layer tail [F1][F2]: F2 repeats F1 on 9 317 190 / 9 317 190
		// layers (H-492). A byte that always repeats another byte of its
		// record has no content of its own: constant when it does (H-600).
		// F1 is 1 exactly on the layers with X = Y = Z = 0 (H-603):
		// it follows from the layer header.
		if e := start + o + 11 + len(ly.Nodes)*format.PoseNodeLenV4; e+2 <= c.e {
			want := byte(0)
			if ly.X == 0 && ly.Y == 0 && ly.Z == 0 {
				want = 1
			}
			if c.b[e] == want {
				c.o.spans = append(c.o.spans, span{e, e + 1, levelConstant})
			}
			if c.b[e+1] == c.b[e] {
				c.o.spans = append(c.o.spans, span{e + 1, e + 2, levelConstant})
			}
		}
	}
}

// Keys of the V4 pose records in the constant table (not block hashes: the
// ASCII tags "V4LY" and "V4ND").
const (
	v4LayerKey = 0x56344C59
	v4NodeKey  = 0x56344E44
)

func init() {
	censusNames[v4LayerKey] = "v4 pose layer header"
	censusNames[v4NodeKey] = "v4 pose node"
}

// v4Key is the constant table key of a V4 group form: "V4" in the high half,
// then the group letter and its variant.
func v4Key(group byte, variant uint32) uint32 {
	h := 0x56000000 | uint32(group)<<16 | variant&0xFFFF
	if censusOn {
		censusNames[h] = fmt.Sprintf("v4 %s 0x%04X", v4GroupNames[group], variant&0xFFFF)
	}
	return h
}

var v4GroupNames = map[byte]string{
	'T': "player transform fields after the quaternion, sub-mask",
	'H': "player head A form, flags a<<8|b",
	'U': "player head uid form",
	'I': "player head list item, type",
	'G': "player 0x10 group",
	'E': "event entry payload of the byte-count form",
}

// v4RestKey is the constant table key of the groups of a V4 update that only
// the class framing reads: a mix of the stream class, the group mask and the
// transform sub-mask (v4RestNames keeps what each key stands for).
func v4RestKey(cls uint32, m, sb byte) uint32 {
	h := (cls^0x9E3779B1)*0x01000193 ^ uint32(m)<<8 ^ uint32(sb)
	h = h*0x01000193 | 0x80000000
	if censusOn {
		censusNames[h] = fmt.Sprintf("v4 class 0x%08X M=0x%02X S=0x%02X", cls, m, sb)
	}
	return h
}

// scoreFixedConsts scores a fixed-size record at [a, a+n) against the
// constant table under key h, and records it for the census.
func scoreFixedConsts(c *cur, h uint32, a, n int) {
	if c.bad || n <= 0 || a < 0 || a+n > c.e {
		return
	}
	if censusOn {
		c.o.cen = append(c.o.cen, censusSpan{a, a + n, censusKey{sub: uint64(h)<<32 | uint64(uint32(n))}, c.cls})
	}
	scoreBlockConsts(c, h, a, n)
}

// isWeightV4 reports a pose node weight: a value in [0, 1], or -1 (unset).
func isWeightV4(v float32) bool { return v == -1 || v >= 0 && v <= 1 }

// gEventListV4 marks a V4 event list at record offset at (H-461): the entry
// count and each entry's byte count probable, dt decoded (it equals the
// container time since the stream's previous event entry), the (index,
// value) byte patches probable; markers and terminators stay framed, and so
// does the payload of the non-patch form.
func gEventListV4(c *cur, at int, b []byte) {
	es, _, ok := format.DecodeEventListV4(b)
	if !ok {
		return
	}
	put := func(a, n int, l level) {
		if n > 0 {
			c.o.spans = append(c.o.spans, span{at + a, at + a + n, l})
		}
	}
	put(0, 1, levelProbable) // entry count
	for _, e := range es {
		put(e.Off, 4, levelDecoded) // dt (s)
		// The field mask (FF FF FF, or FF before a byte count), the zero
		// after the pair count and the zero that ends the entry are fixed:
		// format.DecodeEventListV4 accepts no other value (H-461, H-600).
		if e.Patch {
			c.constAt(at+e.Off+4, 0xFF, 0xFF, 0xFF)
			put(e.Off+7, 1, levelProbable) // pair count
			c.constAt(at+e.Off+8, 0)
			put(e.Off+9, 2*e.Count, levelProbable) // (index, value) patches
			c.constAt(at+e.Off+9+2*e.Count, 0)
		} else {
			c.constAt(at+e.Off+4, 0xFF)
			put(e.Off+5, 2, levelProbable) // byte count
			c.constAt(at+e.Off+7+e.Count, 0)
			scoreFixedConsts(c, v4Key('E', 0), at+e.Off+7, e.Count)
		}
	}
}

// gSpawnV4 reads a V4 registry baseline with format.DecodeSpawnV4:
// [archetype u32][uid u64][u32 0][u32 serial][pos vec4][quat vec4]
// [u32 flags][u64 parent][u32 n1][n1 x u64][u32 n2][n2 x u32 components]
// [k x 24-byte loadout entries].
func gSpawnV4(c *cur, d []byte) {
	sp, ok := format.DecodeSpawnV4(d)
	if !ok {
		c.bad = true
		return
	}
	p := c.p
	put := func(a, z int, l level) {
		if l > levelFramed {
			c.o.spans = append(c.o.spans, span{p + a, p + z, l})
		}
	}
	put(0, 4, levelProbable)  // archetype word: 0x61 spawn / 0x62 spawn-object
	put(4, 12, levelProbable) // entity UID
	if finiteF32s(d[20:32]) {
		put(20, 36, levelProbable) // position (w 0 or 1)
	}
	if isUnitQuatBytes(d[36:52]) {
		put(36, 52, levelProbable) // orientation quaternion
	}
	if sp.Parent == 0 || sp.Parent>>32 == 0 && uint32(sp.Parent)>>16 == 0xF001 {
		put(56, 64, levelProbable) // parent UID (0 or 0xF001xxxx)
	}
	off := len(d) - 24*len(sp.Loadout)
	for i, e := range sp.Loadout {
		if kh, ok := slotHashes[e.Key]; ok && kh.Confidence >= levelProbable {
			put(off+24*i, off+24*i+24, levelProbable) // [item u64][slot hash][category][aux]
		}
	}
	c.p = c.e
}

func finiteF32s(b []byte) bool {
	for i := 0; i+4 <= len(b); i += 4 {
		if !isFiniteF32(math.Float32frombits(binary.LittleEndian.Uint32(b[i:]))) {
			return false
		}
	}
	return true
}
