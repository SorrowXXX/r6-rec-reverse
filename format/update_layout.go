package format

import "encoding/binary"

// Seasonal wire layouts of the EntityChannel FC-UPDATE (archetype 0x60) groups
// (H-451). The group mask and the component order (H-200, H-500) are the same
// in every V8 season; what changes is the shape of some components:
//
//   - Y9S2 and before: a Lists L list header has one more byte
//     ([X u16][a u8][b u8][cnt u8]), the P packet is a slot list
//     [n u8] n x ([slot u8][u16 len][hash u32][len-4 B]) + [u8 k] k x 15 B
//     instead of the [S u8] bit mask, and the player D group has a 16-byte
//     bit 2 and a [u32 n] n x history item bit 7.
//   - Y10S3: lists and P packets as in Y10S4+, player D bit 2 is 16 bytes,
//     and the pawn component (0x8FC28A7A) has a bit 0x20 history list.
//   - Y10S4 and later: the layouts the coverage grammar was written for.

// UpdateEra is the file-wide FC-UPDATE layout of a replay.
type UpdateEra uint8

const (
	UpdateEraModern UpdateEra = iota // Y10S4 and later (default)
	UpdateEraY10S3                   // Y10S3: Y10S4 lists / packets, older player D and pawn
	UpdateEraY9S2                    // Y9S2: slot-list P packets, 5-byte list headers
)

func (e UpdateEra) String() string {
	switch e {
	case UpdateEraY10S3:
		return "Y10S3"
	case UpdateEraY9S2:
		return "Y9S2"
	}
	return "modern"
}

// Player animation block hashes of the P packet (H-451), next to the ones of
// AnimSchemas.
const (
	PlayerBlockHashY9S2  uint32 = 0x8B294F62 // 1005-byte block (len field), sub-blocks 953 + 40
	PlayerBlockHashY10S3 uint32 = 0x37D9254C // 705-byte block, sub-blocks 677 + 16
)

// ListHeaderLen is the number of bytes of a Lists L list header before its
// item count byte: [X u16][a u8] (3), or [X u16][a u8][b u8] (4) in Y9S2.
func (e UpdateEra) ListHeaderLen() int {
	if e == UpdateEraY9S2 {
		return 4
	}
	return 3
}

// LegacyAnimBlock is one block of a Y9S2 P packet. Off is the offset of the
// block hash in the packet slice, Len the value of the u16 length field (the
// hash and the block bytes after it). Slot 0xFF: no tag; otherwise Slot tag
// pairs (u32 value, u32 category) start at Tags (H-615).
type LegacyAnimBlock struct {
	Slot byte
	Tags int
	Hash uint32
	Off  int
	Len  int
}

// LegacyPacket is a Y9S2 P packet (component 0xB2133B51):
//
//	[n u8] n x ([slot u8][tags][len u16][hash u32][len-4 B]) [k u8] k x 15 B
//
// slot is 0xFF (no tags) or the number of tag pairs (u32 value, u32
// category) that follow it, the S&0x02 tags of the older packet (H-615).
//
// TailOff is the offset of the k byte, Len the total length read.
type LegacyPacket struct {
	Blocks  []LegacyAnimBlock
	TailOff int
	Tail    int
	Len     int
}

// legacyPacketMaxBlocks bounds n: every Y9S2 packet measured has n <= 1.
const legacyPacketMaxBlocks = 4

// ReadLegacyPacket reads a Y9S2 P packet at the start of b. It reads a prefix
// of b and returns its length in Len; ok is false when b is too short or a
// field is out of range. A block with len > 0 has len >= 4 (it starts with its
// hash).
func ReadLegacyPacket(b []byte) (LegacyPacket, bool) {
	var pk LegacyPacket
	if len(b) < 2 {
		return pk, false
	}
	n := int(b[0])
	if n > legacyPacketMaxBlocks {
		return pk, false
	}
	p := 1
	for i := 0; i < n; i++ {
		if p+3 > len(b) {
			return pk, false
		}
		slot := b[p]
		p++
		tags := -1
		if slot != 0xFF {
			tags = p
			p += 8 * int(slot)
			if p+2 > len(b) {
				return pk, false
			}
		}
		l := int(binary.LittleEndian.Uint16(b[p:]))
		p += 2
		if l < 4 || p+l > len(b) {
			return pk, false
		}
		pk.Blocks = append(pk.Blocks, LegacyAnimBlock{Slot: slot, Tags: tags, Hash: binary.LittleEndian.Uint32(b[p:]), Off: p, Len: l})
		p += l
	}
	if p+1 > len(b) {
		return pk, false
	}
	pk.TailOff = p
	pk.Tail = int(b[p])
	p += 1 + 15*pk.Tail
	if p > len(b) {
		return pk, false
	}
	pk.Len = p
	return pk, true
}

// PlayerDLayout is the field layout of the player D group (component
// 0xDDA8C5A6): [u32 mask], the fields of the set bits in Order, then
// [u8 n][n B]. Size gives the fixed-size fields; the variable ones are bit 0
// ([u16 n] n x ref u64), ListBit ([u32 n] n x (hash u32, f32)), HistoryBit
// ([u32 n] n x history item, see HistoryItemLen; -1 if none) and SpeedBit
// ([0xA644FE30 u32][f32]).
type PlayerDLayout struct {
	Order      []int
	Size       map[int]int
	ListBit    int
	SpeedBit   int
	HistoryBit int
}

// PlayerDY9S2 is the Y9S2 player D group: bit 1 aim quaternion, bit 2 a second
// unit quaternion, bit 7 a history list (H-451).
var PlayerDY9S2 = PlayerDLayout{
	Order: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 17, 18, 19, 20, 14, 15, 16},
	Size: map[int]int{
		1: 16, 2: 16, 3: 4, 4: 4, 5: 8, 6: 19, 8: 4, 9: 1, 10: 24, 11: 9,
		12: 1, 13: 4, 14: 1, 15: 1, 16: 1, 17: 1, 18: 1,
	},
	ListBit:    19,
	SpeedBit:   20,
	HistoryBit: 7,
}

// PlayerDY10S3 is the Y10S3 player D group: the Y11S1 layout with a 16-byte
// bit 2 (H-451).
var PlayerDY10S3 = PlayerDLayout{
	Order: []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 17, 18, 19, 20, 14, 15, 16},
	Size: map[int]int{
		1: 16, 2: 16, 3: 4, 4: 4, 5: 8, 6: 19, 7: 4, 8: 4, 9: 1, 10: 24, 11: 9,
		12: 1, 13: 4, 14: 1, 15: 1, 16: 1, 17: 1, 18: 1,
	},
	ListBit:    19,
	SpeedBit:   20,
	HistoryBit: -1,
}

// HistoryItemLen returns the length after the type byte of one history item of
// the Y9S2 player D bit 7 and of the Y10S3 pawn bit 0x20 list: types 1 and 2
// are three u64 words, type 3 eight. Each item starts with a native pointer
// (0x7FF7xxxxxxxx: the C++ object's vtable in the game process).
func HistoryItemLen(t byte) (int, bool) {
	switch t {
	case 1, 2:
		return 24, true
	case 3:
		return 64, true
	}
	return 0, false
}

// DetectUpdateEra picks the FC-UPDATE layout of a framed replay from its
// EntityChannel records: the Y9S2 slot-list P packet when it explains more
// single-group packet updates than the Y10S4 bit-mask packet, else Y10S3 when
// its player animation block is present, else modern.
func DetectUpdateEra(b []byte, f *File) UpdateEra {
	legacy, modern, y10s3 := 0, 0, 0
	visit := func(payload []byte) {
		recs, ok := EntityRecordsInEntryAuto(payload, 0)
		if !ok {
			return
		}
		for _, r := range recs {
			if r.Kind != 0x60 || len(r.Payload) < 4+12 {
				continue
			}
			body := r.Payload[4:]
			switch {
			case body[1] == 0x01 && body[2] == 0xFF:
				if animBlockOK(body[3:]) {
					legacy++
				}
			case body[1] == 0x04:
				if animBlockOK(body[2:]) {
					modern++
					if binary.LittleEndian.Uint32(body[4:]) == PlayerBlockHashY10S3 {
						y10s3++
					}
				}
			}
			if y10s3 == 0 && len(body) > 700 {
				// Player packets follow the transform and lists: look for the
				// block signature [705 u16][hash].
				for p := 1; p+6 <= len(body); p++ {
					if body[p] == 0xC1 && body[p+1] == 0x02 && binary.LittleEndian.Uint32(body[p+2:]) == PlayerBlockHashY10S3 {
						y10s3++
						break
					}
				}
			}
		}
	}
	for _, bl := range f.Blocks {
		if bl.Len > 0 {
			visit(b[bl.Off : bl.Off+bl.Len])
		}
	}
	if sc := f.Section(EntityChannel); sc != nil {
		for _, en := range sc.Entries {
			if en.Len > 0 {
				visit(b[en.Off : en.Off+en.Len])
			}
		}
	}
	switch {
	case legacy > modern && legacy >= 8:
		return UpdateEraY9S2
	case y10s3 >= 8:
		return UpdateEraY10S3
	}
	return UpdateEraModern
}

// animBlockOK reports whether b starts with [len u16][hash u32][u32 n1][n1 B]
// [u32 n2][n2 B] with n2 a multiple of 8, the two-sub-block anim state (H-442).
func animBlockOK(b []byte) bool {
	if len(b) < 2+12 {
		return false
	}
	l := int(binary.LittleEndian.Uint16(b))
	if l < 12 || 2+l > len(b) {
		return false
	}
	n1 := int(binary.LittleEndian.Uint32(b[6:]))
	if n1 > l-12 {
		return false
	}
	n2 := int(binary.LittleEndian.Uint32(b[10+n1:]))
	return n2%8 == 0 && 4+4+n1+4+n2 == l
}
