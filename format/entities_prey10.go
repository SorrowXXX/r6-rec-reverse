package format

import (
	"encoding/binary"
	"math"
)

// FC-UPDATE (0x60) records before Y9S2: the component chain and group layouts.
//
// The modern walker (H-200, H-500) reads an update as [M u8] then one group
// per set bit: 0x80 = transform, bit 1<<(6-i) = component i of the entity's
// SPAWN component chain. Replays up to Y9S1 keep that rule, but their SPAWN
// chains are written in another order (player = [DDA8C5A6 player D,
// 8FC28A7A pawn, B2133B51 packet, F7D56BD9 link, 24A9CE56 lists] instead of
// [F7D5, lists, packet, player D, pawn]) and several groups have an older
// layout. Measured on Y7S4 (7338571), Y8S1 (7422506, 7441957), Y8S2
// (7601998), Y8S4 (7958800) and Y9S1 (8119619, 8211379): see H-520..H-525.
// Y9S2 (8365666) already writes the modern chain order.

// PreY10Era is one of the measured pre-Y9S2 update layouts.
type PreY10Era int

const (
	PreY10None PreY10Era = iota
	// PreY10EraA: Y7S4-Y8S4. Player D group with a u16 mask and no tail,
	// weapon D tag 0x0A of 7 bytes (10 in Y8S4, H-534).
	PreY10EraA
	// PreY10EraB: Y9S1. Player D group with a u32 mask and a [u8 n][n B]
	// tail, weapon D tag 0x0A of 10 bytes.
	PreY10EraB
)

// Measured era bounds, by header code.
const (
	codeLastEraA  = 7958800 // Y8S4
	codeFirstEraB = 8119619 // Y9S1
	codeLastEraB  = 8211379 // Y9S1
	codeModernY92 = 8365666 // Y9S2: modern chain order
)

// PreY10ErasForCode returns the layouts to try for a header code, most likely
// first: one era inside a measured range, both inside the unmeasured windows
// (exactness decides), none from Y9S2 on or for an unknown code (0).
func PreY10ErasForCode(code int) []PreY10Era {
	switch {
	case code <= 0 || code >= codeModernY92:
		return nil
	case code <= codeLastEraA:
		return []PreY10Era{PreY10EraA}
	case code >= codeFirstEraB && code <= codeLastEraB:
		return []PreY10Era{PreY10EraB}
	case code < codeFirstEraB:
		return []PreY10Era{PreY10EraA, PreY10EraB}
	default:
		return []PreY10Era{PreY10EraB, PreY10EraA}
	}
}

// Component hashes of the SPAWN chains (H-500 names where known).
const (
	CompPacket    uint32 = 0xB2133B51 // P packet (H-206)
	CompLists     uint32 = 0x24A9CE56 // lists L (H-203)
	CompPlayerD   uint32 = 0xDDA8C5A6 // player D properties (H-208)
	CompWeaponD   uint32 = 0xF8017953 // weapon D properties (H-229)
	CompLink      uint32 = 0xF7D56BD9 // 12 B attachment / parent link
	CompPawn      uint32 = 0x8FC28A7A // pawn identity (H-231)
	CompCamera    uint32 = 0x725A7F58 // camera config (H-230)
	CompDrone     uint32 = 0x00F6E547 // drone state (H-236)
	CompRealBlast uint32 = 0x351CA56E // destruction (H-211)
	CompPolyline  uint32 = 0xEB0B476D // rope / trajectory polyline (H-404)
)

// knownComponents are the component hashes the modern ECS walker reads; a
// pre-Y10 SPAWN chain is accepted only when every hash is one of them.
var knownComponents = map[uint32]bool{
	0xB2133B51: true, 0x24A9CE56: true, 0xDDA8C5A6: true, 0xF8017953: true,
	0x725A7F58: true, 0x00F6E547: true, 0xEB0B476D: true, 0xF7D56BD9: true,
	0x351CA56E: true, 0x8FC28A7A: true, 0x9A86604C: true, 0x16F69084: true,
	0xAF749C59: true, 0x85637E76: true, 0x296924D7: true, 0x23A2C6C1: true,
	0x2ED4A9C9: true, 0x4C3413CE: true, 0xAB88D908: true, 0xB05392D0: true,
	0x2744CADD: true, 0x2959F6D0: true, 0xC76B6FA3: true,
}

// IsKnownComponentPreY10 reports whether h is a component hash of the
// measured pre-Y9S2 SPAWN chains.
func IsKnownComponentPreY10(h uint32) bool { return knownComponents[h] }

// SpawnChainPreY10 returns the component chain of a pre-Y9S2 SPAWN body (the
// bytes after the archetype word) and the body offset of its [u32 n] count.
// Three layouts are measured (H-520): Y8S4/Y9S1 put [u32 n][n x hash] at
// +53; Y8S1/Y8S2 put a [u32 k][k x u64] list at +53 before it; Y7S4 writes
// the flag byte as a u32, which moves that list to +56. The chain must be
// 1..16 known component hashes.
func SpawnChainPreY10(body []byte) (chain []uint32, countOff int, ok bool) {
	for _, l := range [3]struct {
		off  int
		list bool
	}{{53, false}, {53, true}, {56, true}} {
		off := l.off
		if l.list {
			if off+4 > len(body) {
				continue
			}
			k := int(binary.LittleEndian.Uint32(body[off:]))
			if k < 0 || k > 32 {
				continue
			}
			off += 4 + 8*k
		}
		if off+4 > len(body) {
			continue
		}
		n := int(binary.LittleEndian.Uint32(body[off:]))
		if n < 1 || n > 16 || off+4+4*n > len(body) {
			continue
		}
		ch := make([]uint32, n)
		good := true
		for i := range ch {
			ch[i] = binary.LittleEndian.Uint32(body[off+4+4*i:])
			if !knownComponents[ch[i]] {
				good = false
				break
			}
		}
		if good {
			return ch, off, true
		}
	}
	return nil, 0, false
}

// UpdateFieldKind names one field of a pre-Y10 update.
type UpdateFieldKind uint8

const (
	FMask             UpdateFieldKind = iota + 1 // [M u8] group mask
	FTransformFlags                              // transform [S u8]
	FPosition                                    // transform XYZ f32 x3
	FPositionW                                   // 4th word of the position vector (0)
	FQuat                                        // transform orientation quaternion
	FTransformU8                                 // transform S&4 u8
	FTransformU16                                // transform S&8 u16
	FAttachCount                                 // transform S&0x10 [u8 n]
	FAttachKind                                  // attachment [u8 kind] (0xFF socket, 0xFE detach)
	FAttachRefs                                  // attachment parent + child refs (2 x u64)
	FAttachHash                                  // attachment bone / socket hash (u32)
	FAttachFlag                                  // attachment trailing u8
	FPacketFlag                                  // packet [u8 1]
	FPacketTagCount                              // packet [u8 n] (0xFF: no list)
	FPacketTagValue                              // packet tag u32 value (CRC-32)
	FPacketTagCat                                // packet tag u32 category
	FAnimLen                                     // packet [u16 len]
	FAnimHash                                    // packet block schema hash
	FAnimBody                                    // packet block body (len-4 B)
	FPacketTailCount                             // packet [u8 n] trailing items
	FPacketTailItem                              // packet trailing item (15 B)
	FListCount                                   // lists [u8 nL]
	FListHeader                                  // list header (5 B: X, ?, ?, a, cnt)
	FItemType                                    // list item type
	FItemHash                                    // list item bone / socket hash
	FItemPayload                                 // list item payload
	FListTrailer                                 // list [Y u16]
	FPlayerDMask                                 // player D mask (u16 era A, u32 era B)
	FPlayerDRefCount                             // player D bit 0 [u16 n]
	FPlayerDRef                                  // player D bit 0 entity ref (u64)
	FPlayerDField                                // player D fixed field (Bit says which)
	FPlayerDTailLen                              // player D era B tail [u8 n]
	FPlayerDTail                                 // player D era B tail bytes
	FWeaponDCount                                // weapon D [u8 n]
	FWeaponDTag                                  // weapon D tag u8
	FWeaponDValue                                // weapon D tag value
	FLink                                        // F7D56BD9 12 B link
	FPlayerDHistCount                            // player D era B bit 7 [u32 n]
	FPlayerDHistType                             // history item type (1, 2: 24 B; 3: 64 B)
	FPlayerDHistItem                             // history item payload (Bit = type)
	FListBlock                                   // list header flag 1: 195 B block
	FListBlockCount                              // list after the block: [a u8][cnt u8]
	FDroneQuat                                   // drone camera orientation (unit quaternion)
	FDroneRest                                   // drone 5 zero bytes (+ [u8 flag] in the 22 B form)
	FCamRef                                      // camera own entity ref (u64)
	FCamXYZ                                      // camera XYZ (= transform XYZ)
	FCamQuat                                     // camera orientation (= transform quaternion)
	FCamFOV                                      // camera FOV f32 (deg)
	FCamSel                                      // camera tail selector [u8 0 | 1]
	FCamWorldXYZ                                 // camera tail world XYZ
	FCamOther                                    // other camera bytes
	FRBGroupCount                                // RealBlast [u32 groups]
	FRBOp                                        // RealBlast group op u8 (0xFE collapse, 0..3 header)
	FRBHeader                                    // RealBlast 104 B group header
	FRBHoleCount                                 // RealBlast [u32 n] hole records
	FRBHole                                      // RealBlast 40 B hole record
	FPolyCount                                   // polyline [u32 n]
	FPolyVertex                                  // polyline vertex (x, y, z, w f32)
)

// UpdateField is one field of a pre-Y10 update body: [Off, Off+Len) of the
// record body, written by component Comp (0 for the mask and transform).
// Bit is the player D bit of FPlayerDField and the item / tag type of
// FItemPayload and FWeaponDValue.
type UpdateField struct {
	Comp uint32
	Kind UpdateFieldKind
	Off  int
	Len  int
	Bit  int
}

// Sizes of the fixed player D fields, by mask bit (H-521 era A, H-522 era B).
var (
	playerDSizeEraA = map[int]int{1: 16, 2: 4, 3: 4, 4: 8, 5: 19, 7: 4, 8: 1, 9: 24, 10: 9, 12: 1, 14: 1, 15: 1}
	playerDSizeEraB = map[int]int{1: 16, 2: 16, 3: 4, 4: 4, 5: 8, 6: 19, 7: 4, 8: 4, 9: 1, 10: 24, 11: 9, 12: 1, 13: 4, 15: 1, 16: 1}
)

// listItemSizePreY10: list item payload size by type (same as Y11, H-204).
var listItemSizePreY10 = map[byte]int{0x00: 36, 0x04: 36, 0x08: 40, 0x03: 18, 0x07: 18, 0x0B: 22}

// weaponDTagSize: fixed weapon D value sizes (0x02 and 0x0A are variable).
var weaponDTagSize = map[byte]int{0x03: 2, 0x04: 6, 0x06: 46, 0x08: 6, 0x09: 10}

// weaponD02Long: tag 0x02 / 0x0A flag bits that add 32 bytes.
var weaponD02Long = uint16(0x1800)

type preY10Walker struct {
	b      []byte
	p      int
	bad    bool
	era    PreY10Era
	fields []UpdateField
	comp   uint32
	// alt selects the alternative layout of the era A player D bit 6
	// (see readPlayerDBit6); hit6 records that the record used it.
	alt  int
	hit6 bool
	// late selects the Y8S4 / Y9S1 forms of the drone component (22 B,
	// not 21) and of the weapon D tag 0x0A ([sub u32], not u8) over the
	// Y7S4-Y8S2 forms; hitLate records that the record had either.
	late    bool
	hitLate bool
}

func (w *preY10Walker) need(n int) bool {
	if w.bad || n < 0 || w.p+n > len(w.b) {
		w.bad = true
		return false
	}
	return true
}

func (w *preY10Walker) field(k UpdateFieldKind, n, bit int) {
	if !w.need(n) {
		return
	}
	w.fields = append(w.fields, UpdateField{Comp: w.comp, Kind: k, Off: w.p, Len: n, Bit: bit})
	w.p += n
}

func (w *preY10Walker) u8(k UpdateFieldKind) int {
	if !w.need(1) {
		return 0
	}
	v := int(w.b[w.p])
	w.field(k, 1, 0)
	return v
}

func (w *preY10Walker) u16(k UpdateFieldKind) int {
	if !w.need(2) {
		return 0
	}
	v := int(binary.LittleEndian.Uint16(w.b[w.p:]))
	w.field(k, 2, 0)
	return v
}

func (w *preY10Walker) u32(k UpdateFieldKind) uint32 {
	if !w.need(4) {
		return 0
	}
	v := binary.LittleEndian.Uint32(w.b[w.p:])
	w.field(k, 4, 0)
	return v
}

// WalkUpdatePreY10 frames a pre-Y9S2 FC-UPDATE body (the bytes after the
// archetype word) of an entity whose SPAWN chain is chain, in the layout of
// era. It returns the fields in wire order, covering the body exactly, or
// ok = false when the body does not read to its last byte.
func WalkUpdatePreY10(era PreY10Era, chain []uint32, body []byte) ([]UpdateField, bool) {
	if era == PreY10None || len(chain) == 0 || len(chain) > 7 || len(body) == 0 {
		return nil, false
	}
	for _, late := range [2]bool{era == PreY10EraB, era != PreY10EraB} {
		hitLate := false
		for alt := 0; alt < 3; alt++ {
			w := &preY10Walker{b: body, era: era, alt: alt, late: late}
			w.walk(chain)
			if !w.bad && w.p == len(body) {
				return w.fields, true
			}
			hitLate = hitLate || w.hitLate
			if !w.hit6 {
				break
			}
		}
		if !hitLate {
			break
		}
	}
	return nil, false
}

func (w *preY10Walker) walk(chain []uint32) {
	m := w.u8(FMask)
	valid := 0x80 | (((1 << uint(len(chain))) - 1) << uint(7-len(chain)))
	if w.bad || m&^valid != 0 {
		w.bad = true
		return
	}
	if m&0x80 != 0 {
		w.transform()
	}
	for i := 0; i < len(chain) && !w.bad; i++ {
		if m&(1<<uint(6-i)) == 0 {
			continue
		}
		w.comp = chain[i]
		switch chain[i] {
		case CompPacket:
			w.packet()
		case CompLists:
			w.lists()
		case CompPlayerD:
			w.playerD()
		case CompWeaponD:
			w.weaponD()
		case CompLink:
			w.field(FLink, 12, 0)
		case CompRealBlast:
			w.realBlast()
		case CompPolyline:
			w.polyline()
		case CompDrone:
			w.drone()
		case CompCamera:
			w.camera()
		default:
			w.bad = true
		}
	}
}

// transform: the modern group (H-202) with the pre-Y10 attachment list
// (H-523): [u8 n] n x ([u8 kind] kind 0xFF: [ref8 parent][ref8 child]
// [4 x u32 hash][u8 0], or only a zero parent ref (H-537); kind 0xFE: no
// payload). S&0x20 adds one byte after the list; S = 0xFF (Y7S4, Y8S1, for
// S = 0x3F later) adds nothing more (H-534).
func (w *preY10Walker) transform() {
	s := w.u8(FTransformFlags)
	if hi := s & 0xE0; w.bad || hi != 0 && hi != 0x20 && hi != 0xE0 {
		w.bad = true
		return
	}
	if s&1 != 0 {
		w.field(FPosition, 12, 0)
		w.field(FPositionW, 4, 0)
	}
	if s&2 != 0 {
		w.field(FQuat, 16, 0)
	}
	if s&4 != 0 {
		w.field(FTransformU8, 1, 0)
	}
	if s&8 != 0 {
		w.field(FTransformU16, 2, 0)
	}
	if s&0x10 != 0 {
		n := w.u8(FAttachCount)
		for i := 0; i < n && !w.bad; i++ {
			switch w.u8(FAttachKind) {
			case 0xFF:
				if w.need(8) && binary.LittleEndian.Uint64(w.b[w.p:]) == 0 {
					w.field(FAttachRefs, 8, 0) // no parent: nothing more (H-537)
					continue
				}
				w.field(FAttachRefs, 16, 0)
				for j := 0; j < 4; j++ {
					w.field(FAttachHash, 4, 0)
				}
				if w.u8(FAttachFlag) != 0 {
					w.bad = true
				}
			case 0xFE:
			default:
				w.bad = true
			}
		}
	}
	if s&0x20 != 0 {
		w.field(FTransformU8, 1, 0x20)
	}
}

// realBlast reads component 0x351CA56E (H-536), the Y8S1-Y11S3 layout of
// H-402: [u32 groups] groups x ([op u8] op 0xFE: nothing; op 0..3: a 104 B
// header whose u32 at +100 is 0xFFFFFFFF or <= 1024, [u32 n] n x 40 B).
func (w *preY10Walker) realBlast() {
	g := int(w.u32(FRBGroupCount))
	if w.bad || g < 0 || g >= 512 {
		w.bad = true
		return
	}
	for i := 0; i < g && !w.bad; i++ {
		op := w.u8(FRBOp)
		if w.bad || op == 0xFE {
			continue
		}
		if op > 3 || !w.need(108) {
			w.bad = true
			return
		}
		if sent := binary.LittleEndian.Uint32(w.b[w.p+100:]); sent != 0xFFFFFFFF && sent > 1024 {
			w.bad = true
			return
		}
		w.field(FRBHeader, 104, 0)
		n := int(w.u32(FRBHoleCount))
		if w.bad || n < 0 || n > 1024 || n > (len(w.b)-w.p)/40 {
			w.bad = true
			return
		}
		for k := 0; k < n; k++ {
			w.field(FRBHole, 40, 0)
		}
	}
}

// polyline reads component 0xEB0B476D (H-404, H-536): [u32 n] (1..128)
// n x (x, y, z, w f32).
func (w *preY10Walker) polyline() {
	n := int(w.u32(FPolyCount))
	if w.bad || n < 1 || n > 128 {
		w.bad = true
		return
	}
	for i := 0; i < n; i++ {
		w.field(FPolyVertex, 16, 0)
	}
}

// drone reads the pre-Y9S2 component 0x00F6E547 (H-533): [unit quaternion]
// [5 x u8 0], and [u8 flag <= 1] in the 22-byte form of Y8S4 and Y9S1 (the
// Y9S2 layout, H-456).
func (w *preY10Walker) drone() {
	w.hitLate = true
	n := 21
	if w.late {
		n = 22
	}
	if !w.need(n) {
		return
	}
	b := w.b[w.p:]
	if !unitQuatV4(b[:16]) || b[16]|b[17]|b[18]|b[19]|b[20] != 0 || n == 22 && b[21] > 1 {
		w.bad = true
		return
	}
	w.field(FDroneQuat, 16, 0)
	w.field(FDroneRest, n-16, 0)
}

// camera reads the pre-Y9S2 component 0x725A7F58 (H-533), the Y9S2 layout
// of H-456: [ref u64][XYZ f32 x 3][u32 0][unit quaternion][u8 0][FOV f32]
// [u16 <= 1][f2 u8], then 8 B (f2 = 0) or, for f2 = 1, 60 B + world XYZ +
// 12 B (era A) / 79 B + world XYZ + 13 B (era B, as Y9S2).
func (w *preY10Walker) camera() {
	if !w.need(48) {
		return
	}
	b := w.b[w.p:]
	fov := math.Float32frombits(binary.LittleEndian.Uint32(b[41:]))
	if binary.LittleEndian.Uint32(b[20:]) != 0 || !unitQuatV4(b[24:40]) || b[40] != 0 ||
		!(fov >= 10 && fov <= 150) || binary.LittleEndian.Uint16(b[45:]) > 1 || b[47] > 1 {
		w.bad = true
		return
	}
	w.field(FCamRef, 8, 0)
	w.field(FCamXYZ, 12, 0)
	w.field(FCamOther, 4, 0)
	w.field(FCamQuat, 16, 0)
	w.field(FCamOther, 1, 0)
	w.field(FCamFOV, 4, 0)
	w.field(FCamOther, 2, 0)
	if w.u8(FCamSel) == 0 {
		w.field(FCamOther, 8, 0)
		return
	}
	pre, post := 60, 12
	if w.era == PreY10EraB {
		pre, post = 79, 13
	}
	w.field(FCamOther, pre, 0)
	w.field(FCamWorldXYZ, 12, 0)
	w.field(FCamOther, post, 0)
}

// packet (H-524): [u8 1][u8 n | 0xFF] n x (u32 value, u32 category)
// [u16 len] (len > 0: [hash u32][len-4 B]) [u8 m] m x 15 B.
func (w *preY10Walker) packet() {
	if w.u8(FPacketFlag) != 1 {
		w.bad = true
		return
	}
	if n := w.u8(FPacketTagCount); n != 0xFF {
		for i := 0; i < n && !w.bad; i++ {
			w.field(FPacketTagValue, 4, 0)
			w.field(FPacketTagCat, 4, 0)
		}
	}
	l := w.u16(FAnimLen)
	if l != 0 {
		if l < 4 {
			w.bad = true
			return
		}
		w.field(FAnimHash, 4, 0)
		w.field(FAnimBody, l-4, 0)
	}
	m := w.u8(FPacketTailCount)
	for i := 0; i < m && !w.bad; i++ {
		w.field(FPacketTailItem, 15, 0)
	}
}

// lists (H-525): [u8 nL] nL x ([X u8][u8][u8 0][a u8][cnt u8] cnt x item
// [Y u16]), item = [type u8][hash u32][payload] as in Y11 (H-204). A header
// whose third byte is 1 has cnt 0 and is followed by a 195-byte block and
// [a u8][cnt u8], then the items (H-532).
func (w *preY10Walker) lists() {
	nl := w.u8(FListCount)
	for i := 0; i < nl && !w.bad; i++ {
		if !w.need(5) {
			return
		}
		flag := w.b[w.p+2]
		if flag > 1 || flag == 1 && w.b[w.p+4] != 0 {
			w.bad = true
			return
		}
		cnt := int(w.b[w.p+4])
		w.field(FListHeader, 5, 0)
		if flag == 1 {
			w.field(FListBlock, 195, 0)
			if !w.need(2) {
				return
			}
			cnt = int(w.b[w.p+1])
			w.field(FListBlockCount, 2, 0)
		}
		for k := 0; k < cnt && !w.bad; k++ {
			t := byte(w.u8(FItemType))
			n, ok := listItemSizePreY10[t]
			if !ok {
				w.bad = true
				return
			}
			w.field(FItemHash, 4, 0)
			w.field(FItemPayload, n, int(t))
		}
		w.field(FListTrailer, 2, 0)
	}
}

// playerD reads the player D group: era A [u16 mask] (H-521), era B
// [u32 mask] + [u8 n][n B] tail (H-522); fields in increasing bit order,
// bit 0 = [u16 n] n x entity ref.
func (w *preY10Walker) playerD() {
	var mask uint32
	sizes := playerDSizeEraA
	if w.era == PreY10EraB {
		mask = w.u32(FPlayerDMask)
		sizes = playerDSizeEraB
	} else {
		mask = uint32(w.u16(FPlayerDMask))
	}
	for bit := 0; bit < 32 && !w.bad; bit++ {
		if mask>>uint(bit)&1 == 0 {
			continue
		}
		switch {
		case bit == 0:
			n := w.u16(FPlayerDRefCount)
			if n > (len(w.b)-w.p)/8 {
				w.bad = true
				return
			}
			for i := 0; i < n; i++ {
				w.field(FPlayerDRef, 8, 0)
			}
		case bit == 6 && w.era == PreY10EraA:
			w.playerDBit6()
		case bit == 7 && w.era == PreY10EraB:
			w.playerDHistory()
		default:
			sz, ok := sizes[bit]
			if !ok {
				w.bad = true
				return
			}
			w.field(FPlayerDField, sz, bit)
		}
	}
	if w.era == PreY10EraB {
		n := w.u8(FPlayerDTailLen)
		if n > 0 {
			w.field(FPlayerDTail, n, 0)
		}
	}
}

// playerDHistory reads the era B player D bit 7: the Y9S2 history list
// (H-451) [u32 n] n x ([type u8][HistoryItemLen(type) B]); empty, it is the
// 4-byte field H-522 measured.
func (w *preY10Walker) playerDHistory() {
	n := int(w.u32(FPlayerDHistCount))
	if w.bad || n < 0 || n > (len(w.b)-w.p)/25 {
		w.bad = true
		return
	}
	for i := 0; i < n && !w.bad; i++ {
		t := w.u8(FPlayerDHistType)
		sz, ok := HistoryItemLen(byte(t))
		if w.bad || !ok {
			w.bad = true
			return
		}
		w.field(FPlayerDHistItem, sz, t)
	}
}

// playerDBit6 reads the variable era A player D bit 6. Two shapes are
// measured: three counted lists [u32 n1][n1 x 16 B][u32 n2][n2 x 16 B]
// [u32 n3][n3 x 48 B] (12 B when empty), and [u32 n][n x 65 B]; the walker
// tries them in that order (alt 0, 1).
func (w *preY10Walker) playerDBit6() {
	w.hit6 = true
	start := w.p
	readList := func(sz int) {
		if !w.need(4) {
			return
		}
		n := int(binary.LittleEndian.Uint32(w.b[w.p:]))
		if n < 0 || n > (len(w.b)-w.p-4)/sz {
			w.bad = true
			return
		}
		w.p += 4 + n*sz
	}
	switch w.alt {
	case 0:
		readList(16)
		readList(16)
		readList(48)
	case 1:
		readList(65)
	default:
		w.bad = true
	}
	if w.bad {
		return
	}
	n := w.p - start
	w.p = start
	w.field(FPlayerDField, n, 6)
}

// weaponD reads the weapon D group (H-229 tags): [u8 n] n x [tag u8][value].
// Tags 0x02 and 0x0A start with [u16 fl] and carry 32 more bytes when
// fl&0x1000 (as in Y11); 0x0A then has [sub] (u8 in Y7S4-Y8S2, u32 from
// Y8S4 on: H-534), an f32, and 8 more bytes when sub == 8.
func (w *preY10Walker) weaponD() {
	n := w.u8(FWeaponDCount)
	for i := 0; i < n && !w.bad; i++ {
		t := byte(w.u8(FWeaponDTag))
		if t != 0x02 && t != 0x0A {
			sz, ok := weaponDTagSize[t]
			if !ok {
				w.bad = true
				return
			}
			w.field(FWeaponDValue, sz, int(t))
			continue
		}
		if !w.need(2) {
			return
		}
		sz := 2
		if binary.LittleEndian.Uint16(w.b[w.p:])&weaponD02Long != 0 {
			sz += 32
		}
		if t == 0x0A {
			w.hitLate = true
			subW := 1
			if w.late {
				subW = 4
			}
			if !w.need(sz + subW) {
				return
			}
			sub := uint32(w.b[w.p+sz])
			if subW == 4 {
				sub = binary.LittleEndian.Uint32(w.b[w.p+sz:])
			}
			sz += subW + 4
			if sub == 8 {
				sz += 8
			}
		}
		w.field(FWeaponDValue, sz, int(t))
	}
}
