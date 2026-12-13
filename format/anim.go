package format

import "encoding/binary"

// AnimItem is one item of the lists group L of a character update (H-203,
// H-204): a bone pose (types 0x00, 0x04) or a node of the character's
// animation graph (types 0x03, 0x07, 0x0B).
type AnimItem struct {
	Type byte
	Hash uint32
	Idx  uint16 // types 0x03, 0x07, 0x0B: the node in the operator's graph
	Slot byte   // type 0x07 (and 0x04): low byte of the 0xFFFFFFxx word
}

// AnimList is one list of the group L: [X u16][a u8][cnt u8] cnt × item [Y u16].
type AnimList struct {
	X     uint16
	A     byte
	Items []AnimItem
}

// PlayerAnimLists calls fn for each update of the given pawns that has a
// lists group L (M&0x20) read without error, in file order. The lists slice is
// reused between calls.
func PlayerAnimLists(b []byte, f *File, pawns map[uint64]bool, fn func(tick int, pawn uint64, lists []AnimList)) {
	var lists []AnimList
	var items []AnimItem
	WalkEntities(b, f, func(r EntityRecord) {
		if r.Kind != 0x60 || !pawns[r.Ref] || len(r.Payload) < 6 || r.Payload[4]&0x20 == 0 {
			return
		}
		c := &cursor{b: r.Payload, p: 4, e: len(r.Payload)}
		m := c.u8()
		if m&0x03 != 0 {
			return
		}
		if m&0x80 != 0 {
			readTransform(c)
		}
		if m&0x40 != 0 {
			c.bytes(12)
		}
		if c.bad {
			return
		}
		lists, items = lists[:0], items[:0]
		n := c.u8()
		for i := 0; i < n && !c.bad; i++ {
			v := c.bytes(3)
			k := c.u8()
			if c.bad {
				return
			}
			l := AnimList{X: binary.LittleEndian.Uint16(v), A: v[2]}
			start := len(items)
			for j := 0; j < k && !c.bad; j++ {
				t := byte(c.u8())
				h := c.u32()
				size, known := playerListItemSize[int(t)]
				if !known {
					return
				}
				pay := c.bytes(size)
				if pay == nil {
					return
				}
				it := AnimItem{Type: t, Hash: h}
				switch t {
				case 0x03, 0x07, 0x0B:
					it.Idx = binary.LittleEndian.Uint16(pay)
					if t == 0x07 {
						it.Slot = pay[14]
					}
				case 0x04:
					it.Slot = pay[32]
				}
				items = append(items, it)
			}
			c.bytes(2)
			l.Items = items[start:len(items):len(items)]
			lists = append(lists, l)
		}
		if c.bad {
			return
		}
		fn(r.Tick, r.Ref, lists)
	})
}

// meleeWordOffset is the offset of the melee word in the player animation blob
// (counted from the schema hash), per schema. Measured on swings seen in the
// animation graph and on the blows of the destruction data (H-1620).
var meleeWordOffset = map[uint32]int{
	0x42D554AB: 0x11C, // Y10S4-Y11S1
	0x93FD52AC: 0x118, // Y11S2
	0x2405010A: 0x124, // Y11S3
	0x1DA01F18: 0x124, // Y11S4 (H-1701)
}

// MeleeState returns the melee word of a player animation blob (DetectAnimBlob):
// 0 outside a melee blow, 5, 6 or 7 during one (H-1620, probable). A knife,
// punch or shield blow keeps it non-zero for 0.84 s and lands 0.25 s after it
// turns non-zero; Sledge's hammer keeps it for 1.5 s and lands after 0.55 s.
// ok is false for the schemas where the word is not known.
func MeleeState(blob []byte) (state uint32, ok bool) {
	if len(blob) < 4 {
		return 0, false
	}
	off, known := meleeWordOffset[binary.LittleEndian.Uint32(blob)]
	if !known || off+4 > len(blob) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(blob[off:]), true
}
