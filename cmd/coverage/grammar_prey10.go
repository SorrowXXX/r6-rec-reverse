package main

import (
	"encoding/binary"
	"math"
	"strconv"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Pre-Y9S2 FC-UPDATE records (Y7S4-Y9S1, H-520..H-525).
//
// format.WalkUpdatePreY10 frames the record body exactly from the entity's
// SPAWN chain (format.SpawnChainPreY10); this file gives each field its level.
// A field is probable when its meaning carries over from a validated Y11
// hypothesis and its value fits (finite position, unit quaternion, known
// bone hash...); everything else stays framed.

// setCode records the header code of the file and the pre-Y10 layouts to try.
func (s *scanner) setCode(code string) {
	s.codeVer, _ = strconv.Atoi(code)
	s.preY10 = format.PreY10ErasForCode(s.codeVer)
}

// gUpdatePreY10 reads one pre-Y10 update body [c.p, c.e) of an entity with
// SPAWN chain chain and entity ref ref.
func (s *scanner) gUpdatePreY10(c *cur, ref uint64, chain []uint32) {
	body := c.b[c.p:c.e]
	var fields []format.UpdateField
	ok := false
	for _, era := range s.preY10 {
		if fields, ok = format.WalkUpdatePreY10(era, chain, body); ok {
			break
		}
	}
	if !ok {
		c.bad = true
		return
	}
	defer func() { c.cenSub = 0 }()
	base := c.p
	var itemType byte
	var itemHash, animHash, tagVal uint32
	var pos, quat []byte // this record's transform position and orientation
	for _, f := range fields {
		if c.bad {
			return
		}
		if c.p != base+f.Off {
			c.bad = true
			return
		}
		b := c.b[c.p : c.p+f.Len]
		c.cenSub = uint32(f.Kind)<<16 | uint32(f.Bit)&0xFFFF
		switch f.Kind {
		case format.FMask:
			c.take(1, levelProbable) // group mask over the pre-Y10 chain order (H-520)
		case format.FPosition:
			pos = b
			c.take(12, levelIf(finiteF32s(b), levelProbable)) // position (H-202)
		case format.FPositionW:
			c.take(4, levelIf(binary.LittleEndian.Uint32(b) == 0, levelProbable)) // 4th word, always 0 (H-201)
		case format.FQuat:
			quat = b
			c.take(16, levelIf(isUnitQuatBytes(b), levelProbable)) // orientation (H-202)
		case format.FAttachRefs:
			if f.Len == 8 {
				c.takeZero(8) // zero parent ref on 1 565 / 1 565 (H-537, H-600)
			} else {
				c.take(16, levelProbable) // parent, child refs (H-232, H-523)
			}
		case format.FAttachHash:
			h := binary.LittleEndian.Uint32(b)
			lv := levelFramed
			if _, ok := boneHashes[h]; ok {
				lv = levelDecoded // verified IEEE CRC-32 bone/socket hash
			} else if _, ok := holsterHashes[h]; ok {
				lv = levelProbable
			}
			c.take(4, lv)
		case format.FPacketTagValue:
			tagVal = binary.LittleEndian.Uint32(b)
			c.take(4, p2Level(p2ValueConfirmed[binary.LittleEndian.Uint32(b)])) // CRC-32 tag value (H-233)
		case format.FPacketTagCat:
			if binary.LittleEndian.Uint32(b) == opTagCategory {
				c.setPawnOp(tagVal)
			}
			c.take(4, p2Level(p2CategoryConfirmed[binary.LittleEndian.Uint32(b)])) // tag category
		case format.FAnimHash:
			animHash = binary.LittleEndian.Uint32(b)
			lv := levelFramed
			if _, ok := format.AnimSchemaVars(animHash); ok {
				lv = levelDecoded // schema hash = CRC-32 of 16 x N zero bytes (H-455)
			}
			c.take(4, lv)
		case format.FAnimBody:
			scorePBlock(c, animHash, f.Len+4)
		case format.FItemType:
			itemType = b[0]
			c.take(1, structLevel) // item type: payload layout (H-204, H-452)
		case format.FItemHash:
			itemHash = binary.LittleEndian.Uint32(b)
			c.take(4, levelFramed)
		case format.FItemPayload:
			// The bone index of items 0x03 / 0x07 / 0x0B follows the Y9S2+
			// relations on these seasons too (H-470, H-601).
			scoreListItem(c, itemType, itemHash, f.Len, levelProbable)
			c.listItem++
		case format.FListTrailer:
			// Y: frame flag, 0x0101 = items in the pawn's local frame, 0 =
			// world / parent frame (H-470, measured on Y7S4-Y9S1 in H-601).
			y := binary.LittleEndian.Uint16(b)
			c.take(f.Len, levelIf(f.Len == 2 && (y == 0 || y == 0x0101), levelProbable))
		case format.FPlayerDRef:
			c.take(8, levelProbable) // associated entity ref (bit 0, H-208)
		case format.FPlayerDField:
			switch {
			case f.Bit == 1:
				c.take(16, levelIf(isUnitQuatBytes(b), levelProbable)) // aim quaternion (H-521)
			case f.Len == 1 && f.Bit >= 14 && f.Bit <= 16 && b[0] <= 2:
				// Era A bits 14 / 15, era B bits 15 / 16: stance {0, 1, 2}
				// and lean {0, 1 left, 2 right}, equal to the player
				// block stance and lean target in the same record (H-529).
				c.take(1, levelProbable)
			default:
				c.take(f.Len, levelFramed)
			}
		case format.FPlayerDHistCount, format.FPlayerDHistType:
			c.take(f.Len, structLevel) // history item count / type: payload length (H-451, H-532)
		case format.FDroneQuat:
			c.take(16, levelIf(isUnitQuatBytes(b), levelProbable)) // drone camera orientation (H-533)
		case format.FCamRef:
			c.take(8, levelIf(binary.LittleEndian.Uint64(b) == ref, levelDecoded)) // own entity ref (H-533)
		case format.FCamXYZ:
			c.take(12, levelIf(pos != nil && string(b) == string(pos), levelDecoded)) // = transform XYZ (H-533)
		case format.FCamQuat:
			lv := levelIf(isUnitQuatBytes(b), levelProbable) // = transform quaternion when both are sent (H-533)
			if quat != nil && string(b) == string(quat) {
				lv = levelDecoded
			}
			c.take(16, lv)
		case format.FCamOther:
			// The Y9S2 layout of H-456 (H-617): the u32 after the XYZ and
			// the u8 after the quaternion are 0 (required by the walker),
			// [u16 <= 1], the 8 B of a selector 0 are 0; the tail of a
			// selector 1 is camera slots, then fixed zero bytes.
			switch f.Len {
			case 4, 1, 8, 12:
				c.takeZero(f.Len)
			case 2:
				c.take(2, levelProbable)
			case 60: // era A: 6 slots, [8 x 0][3 B][u8 0]
				gCameraSlots(c, 6)
				c.takeZero(8)
				c.take(3, levelFramed)
				c.takeZero(1)
			case 79: // era B: 9 slots, [2 x 0][u8][u8 0][u8][2 x 0]
				gCameraSlots(c, 9)
				c.takeZero(2)
				c.take(1, levelFramed)
				c.takeZero(1)
				c.take(1, levelFramed)
				c.takeZero(2)
			case 13:
				c.takeZero(5)
				c.takeZero(4)
				c.takeZero(4)
			default:
				c.take(f.Len, levelFramed)
			}
		case format.FCamFOV:
			c.take(4, levelDecoded) // camera FOV deg (60, H-230, H-533)
		case format.FCamSel:
			c.take(1, structLevel) // tail selector (H-456, H-533)
		case format.FCamWorldXYZ:
			c.take(12, levelIf(pos != nil && near3(b, pos, 0.5), levelDecoded)) // world XYZ within 0.5 m of the transform (H-533)
		case format.FRBGroupCount, format.FRBHoleCount:
			c.take(4, structLevel) // RealBlast counts (H-402, H-536)
		case format.FRBOp:
			c.take(1, levelIf(b[0] == 0xFE, levelDecoded)) // full-destruction collapse op
		case format.FRBHeader:
			c.take(48, levelFramed)
			c.take(8, levelDecoded) // srcUID (H-402)
			c.take(8, levelFramed)
			c.take(36, levelDecoded) // 3x3 cut rotation matrix
			c.take(4, levelFramed)
		case format.FRBHole:
			if rbHoleOK(b) {
				c.take(28, levelDecoded) // XYZ, flag, unit direction (H-402)
				c.take(4, levelFramed)
				c.take(8, levelDecoded) // hole type, scale
			} else {
				c.take(40, levelFramed)
			}
		case format.FPolyVertex:
			scorePolyVertex(c, b)
		case format.FWeaponDValue:
			scoreWeaponDValuePreY10(c, byte(f.Bit), b)
		case format.FLink:
			c.take(4, levelFramed)
			c.take(8, levelProbable) // parent / attachment entity ref
		case format.FTransformFlags, format.FAttachCount, format.FAttachKind, format.FPacketTagCount,
			format.FAnimLen, format.FPacketTailCount, format.FListCount, format.FPlayerDMask,
			format.FPlayerDRefCount, format.FPlayerDTailLen, format.FWeaponDCount, format.FWeaponDTag,
			format.FPolyCount:
			// Masks, counts, lengths and tags that decide how many bytes
			// follow: checked by the exact read of the record (H-452, as the
			// same words of the Y9S2+ groups).
			c.take(f.Len, structLevel)
		case format.FListHeader:
			c.listKey, c.listItem = listKeyOf(c.cls, b[:f.Len]), 0
			if f.Len != 5 {
				c.take(f.Len, levelFramed)
				break
			}
			c.take(2, levelProbable) // list key X, b (H-610)
			c.take(1, structLevel)   // 1: a 195 B block follows (H-532)
			c.take(1, levelFramed)   // a: open (H-610)
			c.take(1, structLevel)   // item count (H-203, H-452)
		case format.FListBlockCount:
			if f.Len != 2 {
				c.take(f.Len, levelFramed)
				break
			}
			c.take(1, levelFramed) // a: open
			c.take(1, structLevel) // item count (H-532, H-452)
		case format.FPacketFlag:
			c.takeConst(1) // u8 1 on 1 194 176 / 1 194 176 packets (H-600)
		case format.FAttachFlag:
			c.takeZero(f.Len) // u8 0 on 5 890 / 5 890 attachments (H-600)
		case format.FDroneRest:
			if f.Len < 5 {
				c.take(f.Len, levelFramed)
				break
			}
			c.takeZero(5) // 5 x u8 0 on 58 880 / 58 880 (H-533, H-600)
			c.take(f.Len-5, levelFramed)
		default:
			c.take(f.Len, levelFramed)
		}
	}
}

// rbHoleOK checks a 40 B RealBlast hole record as gRealBlastComp does.
func rbHoleOK(b []byte) bool {
	f := func(o int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[o:])) }
	n2 := float64(f(16))*float64(f(16)) + float64(f(20))*float64(f(20)) + float64(f(24))*float64(f(24))
	return finiteF32s(b[:12]) && (f(12) == 0 || f(12) == 1) && n2 >= 0.99 && n2 <= 1.01 &&
		binary.LittleEndian.Uint32(b[28:]) == 0 && isFiniteF32(f(36)) && f(36) >= 0
}

// scorePolyVertex marks one polyline vertex as gPolyline does (H-404).
func scorePolyVertex(c *cur, b []byte) {
	if !finiteF32s(b[:16]) {
		c.take(16, levelFramed)
		return
	}
	switch w := math.Float32frombits(binary.LittleEndian.Uint32(b[12:])); w {
	case 3:
		c.take(16, levelDecoded) // operator harness vertex
	case 0, 1, 2, 4:
		c.take(16, levelProbable)
	default:
		c.take(12, levelProbable)
		c.take(4, levelFramed)
	}
}

// near3 reports whether the f32 vectors a and b (12 B each) are within d.
func near3(a, b []byte, d float64) bool {
	s := 0.0
	for i := 0; i < 3; i++ {
		x := float64(math.Float32frombits(binary.LittleEndian.Uint32(a[4*i:])))
		y := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])))
		if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
			return false
		}
		s += (x - y) * (x - y)
	}
	return s <= d*d
}

// scoreWeaponDValuePreY10 marks one weapon D tag value b (cursor at its start).
func scoreWeaponDValuePreY10(c *cur, tag byte, b []byte) {
	switch {
	case tag == 0x06 && len(b) == 46 && isUnitVec3(b[18:30]) && finiteF32s(b[2:14]):
		c.takeZero(2)             // u16 0 on 40 683 / 40 683 values (H-600)
		c.take(12, levelProbable) // shot origin XYZ (H-229)
		c.takeConstU32(f32One)    // w of the origin: f32 1.0 on every value (H-600)
		c.take(12, levelProbable) // unit shot direction
		c.takeZero(4)             // w of the direction: f32 0.0 on every value (H-600)
		c.take(4, levelProbable)  // range (m)
		c.take(4, levelProbable)  // impact distance (m)
		c.take(1, levelFramed)    // one byte, open
		c.takeZero(3)             // zero on every value (H-600)
	case tag == 0x09 && len(b) == 10:
		c.takeZero(2)            // u16 0 on every value (H-600)
		c.take(8, levelProbable) // target / carrier entity ref (H-441)
	case tag == 0x04 && len(b) == 6 && b[0] == 0 && b[1] <= 1:
		fv := math.Float32frombits(binary.LittleEndian.Uint32(b[2:]))
		if !math.IsNaN(float64(fv)) && fv >= 0 && fv <= 1 {
			c.takeZero(1)            // u8 0: required above (H-441)
			c.take(5, levelProbable) // active flag + blend 0..1 (H-441)
			return
		}
		c.take(6, levelFramed)
	case tag == 0x08 && len(b) == 6:
		c.takeConst(0x00, 0x02) // u16 0x0200 on 30 249 / 30 249 values (H-600)
		c.take(4, levelFramed)
	case tag == 0x03 && len(b) == 2:
		// [u16]: the high byte is 0 on 554 080 / 554 080 values (H-600);
		// the low byte 0x10 / 0 = weapon active, as the tag 0x04 active
		// flag of the same record (H-611).
		c.take(1, levelIf(b[0] == 0 || b[0] == 0x10, levelProbable))
		c.takeZero(1)
	default:
		c.take(len(b), levelFramed)
	}
}

func levelIf(ok bool, l level) level {
	if ok {
		return l
	}
	return levelFramed
}

func p2Level(confirmed bool) level {
	if confirmed {
		return levelDecoded
	}
	return levelProbable
}

func isUnitVec3(b []byte) bool {
	if len(b) < 12 || !finiteF32s(b[:12]) {
		return false
	}
	var n2 float64
	for i := 0; i < 3; i++ {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])))
		n2 += v * v
	}
	return n2 >= 0.98 && n2 <= 1.02
}

// Pre-Y9S2 SPAWN layouts (H-520, H-535): Y7S4 writes the flag as a u32 and
// has the [u32 k][k x u64] list, Y8S1-Y8S2 have the list, Y8S4-Y9S1 neither.
const (
	spawnPreY10Plain = iota
	spawnPreY10List
	spawnPreY10FlagU32
)

// trySpawnPreY10 reads a pre-Y9S2 SPAWN / 0x62 body exactly or restores c.
func (s *scanner) trySpawnPreY10(c *cur, ref uint64) bool {
	if len(s.preY10) == 0 {
		return false
	}
	sp := c.save()
	s.gSpawnPreY10(c, ref)
	if c.bad || c.p != c.e {
		c.restore(sp)
		return false
	}
	return true
}

// gSpawnPreY10 reads a pre-Y9S2 SPAWN (0x61) or 0x62 body of entity ref
// (H-535): [ref u64][u32 0][u32][XYZ][quaternion][flag u8 | u32][parent u64]
// ([u32 k][k x u64]) [u32 n][n x component hash][asset u64][u32 0][u32 m]
// m x item [8 B][item id u64][slot hash u32][u32 c] (c child items follow
// each item), then 8 B.
func (s *scanner) gSpawnPreY10(c *cur, ref uint64) {
	order := []int{spawnPreY10Plain, spawnPreY10List, spawnPreY10FlagU32}
	switch {
	case s.codeVer <= 7338571: // Y7S4
		order = []int{spawnPreY10FlagU32, spawnPreY10List, spawnPreY10Plain}
	case s.codeVer < 7958800: // Y8S1, Y8S2
		order = []int{spawnPreY10List, spawnPreY10Plain, spawnPreY10FlagU32}
	}
	fns := make([]func(), len(order))
	for i, l := range order {
		l := l
		fns[i] = func() { gSpawnPreY10Layout(c, ref, l) }
	}
	c.try(true, fns...)
}

func gSpawnPreY10Layout(c *cur, ref uint64, layout int) {
	if !c.need(8) {
		return
	}
	c.take(8, levelIf(binary.LittleEndian.Uint64(c.b[c.p:]) == ref, levelDecoded)) // echo of the entity ref
	c.take(4, levelFramed)
	c.take(4, levelFramed)
	if !c.need(28) {
		return
	}
	c.take(12, levelIf(finiteF32s(c.b[c.p:c.p+12]), levelProbable))      // position (= first transform, H-535)
	c.take(16, levelIf(isUnitQuatBytes(c.b[c.p:c.p+16]), levelProbable)) // orientation
	if layout == spawnPreY10FlagU32 {
		c.take(4, levelFramed)
	} else {
		c.take(1, levelFramed)
	}
	c.take(8, levelFramed) // parent ref
	if layout != spawnPreY10Plain {
		k := int(c.u32())
		c.markBack(c.p-4, structLevel) // list length
		if c.bad || k < 0 || k > 32 {
			c.bad = true
			return
		}
		c.take(8*k, levelFramed)
	}
	n := int(c.u32())
	c.markBack(c.p-4, structLevel) // component count
	if c.bad || n < 0 || n > 16 {
		c.bad = true
		return
	}
	for i := 0; i < n && !c.bad; i++ {
		h := c.u32()
		if format.IsKnownComponentPreY10(h) {
			c.markBack(c.p-4, levelProbable) // component of the update chain (H-520)
		}
	}
	c.take(8, levelFramed) // asset id
	c.take(4, levelFramed)
	m := int(c.u32())
	c.markBack(c.p-4, structLevel) // item count
	if c.bad || m < 0 || m > 256 {
		c.bad = true
		return
	}
	gSpawnItemsPreY10(c, m, 0)
	c.take(8, levelFramed)
}

// gSpawnItemsPreY10 reads m loadout items of 24 B, each followed by its
// child items (one level deep in the sample).
func gSpawnItemsPreY10(c *cur, m, depth int) {
	for i := 0; i < m && !c.bad; i++ {
		if !c.need(24) {
			return
		}
		c.take(8, levelFramed)
		h := binary.LittleEndian.Uint32(c.b[c.p+8:])
		lv := levelFramed
		if kh, ok := slotHashes[h]; ok {
			lv = kh.Confidence
		}
		c.take(12, lv) // [item id u64][slot hash]
		k := int(c.u32())
		c.markBack(c.p-4, structLevel) // child item count
		if k == 0 {
			continue
		}
		if depth > 2 || k > 64 {
			c.bad = true
			return
		}
		gSpawnItemsPreY10(c, k, depth+1)
	}
}
