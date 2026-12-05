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
	base := c.p
	var itemType byte
	var itemHash, animHash uint32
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
			c.take(16, levelProbable) // parent, child refs (H-232, H-523)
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
			c.take(4, p2Level(p2ValueConfirmed[binary.LittleEndian.Uint32(b)])) // CRC-32 tag value (H-233)
		case format.FPacketTagCat:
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
			scoreListItem(c, itemType, itemHash, f.Len)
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
		case format.FCamFOV:
			c.take(4, levelDecoded) // camera FOV deg (60, H-230, H-533)
		case format.FCamSel:
			c.take(1, structLevel) // tail selector (H-456, H-533)
		case format.FCamWorldXYZ:
			c.take(12, levelIf(pos != nil && near3(b, pos, 0.5), levelDecoded)) // world XYZ within 0.5 m of the transform (H-533)
		case format.FWeaponDValue:
			scoreWeaponDValuePreY10(c, byte(f.Bit), b)
		case format.FLink:
			c.take(4, levelFramed)
			c.take(8, levelProbable) // parent / attachment entity ref
		default:
			c.take(f.Len, levelFramed)
		}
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
		c.take(2, levelFramed)
		c.take(12, levelProbable) // shot origin XYZ (H-229)
		c.take(4, levelFramed)    // f32 1.0
		c.take(12, levelProbable) // unit shot direction
		c.take(4, levelFramed)    // f32 0.0
		c.take(4, levelProbable)  // range (m)
		c.take(4, levelProbable)  // impact distance (m)
		c.take(4, levelFramed)
	case tag == 0x09 && len(b) == 10:
		c.take(2, levelFramed)
		c.take(8, levelProbable) // target / carrier entity ref (H-441)
	case tag == 0x04 && len(b) == 6 && b[0] == 0 && b[1] <= 1:
		fv := math.Float32frombits(binary.LittleEndian.Uint32(b[2:]))
		if !math.IsNaN(float64(fv)) && fv >= 0 && fv <= 1 {
			c.take(1, levelFramed)
			c.take(5, levelProbable) // active flag + blend 0..1 (H-441)
			return
		}
		c.take(6, levelFramed)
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
