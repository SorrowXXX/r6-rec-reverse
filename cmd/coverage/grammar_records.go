package main

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Entity records of section 0xE3C4A520 (and of its prelude block).
//
//	entry payload = [u16 n] n x record
//	record        = [ref u64][size u32][archetype u32 0xFE8573xx][body: size-4 bytes]  (H-001)

// recordsFrame checks that [p, e) is exactly [u16 n] + n records and returns
// the record offsets. It has no side effects.
func (s *scanner) recordsFrame(p, e int) ([]int, bool) {
	if p+2 > e {
		return nil, false
	}
	n := int(binary.LittleEndian.Uint16(s.b[p:]))
	q := p + 2
	offs := make([]int, 0, n)
	for q+16 <= e {
		arch := s.u32(q + 12)
		size := int(s.u32(q + 8))
		if arch&0xFFFFFF00 != 0xFE857300 || size < 4 || q+12+size > e {
			return nil, false
		}
		offs = append(offs, q)
		q += 12 + size
	}
	return offs, q == e && len(offs) == n
}

func (s *scanner) gRecords(c *cur, _ string) {
	offs, ok := s.recordsFrame(c.p, c.e)
	if !ok {
		c.bad = true
		return
	}
	for _, q := range offs {
		ref := binary.LittleEndian.Uint64(s.b[q:])
		size := int(s.u32(q + 8))
		arch := s.b[q+12]
		end := q + 12 + size
		c.o.spans = append(c.o.spans, span{q, q + 16, levelDecoded}) // ref8 + size + archetype (H-001)
		body := q + 16
		var key string
		parsed := false
		rc := &cur{b: s.b, p: body, e: end, o: c.o}
		sp := rc.save()
		switch arch {
		case archUpdate:
			if body < end {
				key = fmt.Sprintf("update M=0x%02X", s.b[body])
			} else {
				key = "update (empty)"
			}
			s.gUpdate(rc, s.classes[ref], s.classHash[ref])
			if rc.bad || rc.p != end {
				rc.restore(sp)
				if markRealBlast(rc, q+12, end) {
					key = "update (RealBlast)"
				}
			}
		case archSpawn:
			key = fmt.Sprintf("spawn size %d", size)
			s.classes[ref] = size
			s.gSpawn(rc, false)
			if h := spawnClassHash(s.b, body, end); h != 0 {
				s.classHash[ref] = h
			}
		case archObj62:
			key = "archetype 0x62"
			s.gSpawn(rc, true)
		case archDestroy:
			key = "archetype 0x63"
			rc.bad = size != 4
		default:
			key = fmt.Sprintf("archetype 0x%02X", arch)
			rc.bad = true
		}
		if !rc.bad && rc.p == end {
			parsed = true
		} else {
			rc.restore(sp)
		}
		c.o.records = append(c.o.records, recordRef{off: q, end: end, key: key, parsed: parsed})
	}
	c.p = c.e
}

// gUpdate reads an FC-UPDATE body (H-200, probable): [M u8] then one group per
// set bit of M, in the order 0x80, 0x40, 0x20, 0x10, 0x08, 0x04. The group
// form of 0x40 / 0x20 / 0x08 depends on the entity class (dispatched primarily
// by SPAWN class hash so it stays valid across Y11S1 and Y11S4).
func (s *scanner) gUpdate(c *cur, cls int, clsHash uint32) {
	// Deployed objects reuse the player or weapon class hash with few loadout
	// slots (e.g. Flores drones): they are not read as a player or a weapon.
	isDeployed := clsHash == classDeployedHash
	isPlayer := clsHash == classPlayerHash || cls == classPlayer || cls == classPlayerY11S4
	isWeapon := clsHash == classWeaponHash || cls == class266
	isDrone := clsHash == classDroneHash
	isHeld := clsHash == classHeldHash

	m := c.u8()
	c.markBack(c.p-1, levelProbable) // group mask (H-200)
	if c.bad || m&0x03 != 0 || (m&0x04 != 0 && !isPlayer) {
		c.bad = true
		return
	}
	if m&0x80 != 0 {
		gTransform(c, false)
	}
	if m&0x40 != 0 && !c.bad {
		exact40 := m&0x3C == 0
		switch {
		case isPlayer:
			c.take(12, levelFramed) // pawn group 0x40 (3 x u32, usually FFFFFFFF 0 0)
		case isDrone:
			c.try(exact40, func() { gDrone40(c, levelDecoded) }, func() { gPacket(c) }, func() { gPolyline(c) })
		default:
			// The drone form is also used by cameras created with archetype 0x62.
			c.try(exact40, func() { gPolyline(c) }, func() { gDrone40(c, levelProbable) }, func() { gPacket(c) })
		}
	}
	if m&0x20 != 0 && !c.bad {
		exact20 := m&0x1C == 0
		switch {
		case isPlayer || isHeld:
			gLists(c)
		case isWeapon: // lists, or a P packet with the weapon block (seen in Y11S3)
			c.try(exact20, func() { gLists(c) }, func() { gPacket(c) })
		case isDrone:
			c.try(exact20, func() { gDrone20(c) }, func() { gPacket(c) })
		case cls != 0 || clsHash != 0:
			gPacket(c)
		default:
			c.try(exact20, func() { gLists(c) }, func() { gPacket(c) })
		}
	}
	if m&0x10 != 0 && !c.bad {
		gPacket(c)
	}
	if m&0x08 != 0 && !c.bad {
		exact08 := m&0x04 == 0
		switch {
		case isPlayer:
			c.try(exact08, func() { gPlayerD(c, false) }, func() { gPlayerD(c, true) })
		case isWeapon:
			c.try(exact08, func() { gD266(c, true) }, func() { gD266(c, false) })
		case cls == 0 && clsHash == 0 || isDeployed:
			c.try(exact08,
				func() { gPlayerD(c, false) },
				func() { gPlayerD(c, true) },
				func() { gD266(c, true) },
				func() { gD266(c, false) },
			)
		default:
			c.bad = true // D group of other classes: not described
		}
	}
	if m&0x04 != 0 && !c.bad {
		gPawnM04(c)
	}
}

// gDrone20 reads the M&0x20 group of drones (H-236, probable): [u8 mask]
// bit 0x01: 16-byte drone camera aim quaternion; bit 0x02+0x04: [id64 driver][u32 4];
// bit 0x04 (alone): u8; bit 0x08: u8; bit 0x20: u8.
func gDrone20(c *cur) {
	m := c.u8()
	if c.bad || m == 0 || m&^0x2F != 0 {
		c.bad = true
		return
	}
	c.markBack(c.p-1, levelProbable)
	if m&0x01 != 0 {
		c.take(16, levelProbable) // drone camera orientation quaternion
	}
	if m&0x02 != 0 {
		c.take(8, levelProbable) // driver account id64
		c.take(4, levelFramed)   // u32 (= 4)
	} else if m&0x04 != 0 {
		c.take(1, levelFramed)
	}
	if m&0x08 != 0 {
		c.take(1, levelFramed)
	}
	if m&0x20 != 0 {
		c.take(1, levelFramed)
	}
}

// gPawnM04 reads the M&0x04 group of pawns (H-231, probable): [u8 mask] then
// bit0 u8, bit1 u8, bit3 u32, bit2 account id64, bit4 u8, in that order.
func gPawnM04(c *cur) {
	m := c.u8()
	if c.bad || m&^0x1F != 0 {
		c.bad = true
		return
	}
	c.markBack(c.p-1, levelProbable)
	if m&0x01 != 0 {
		c.take(1, levelProbable)
	}
	if m&0x02 != 0 {
		c.take(1, levelProbable)
	}
	if m&0x08 != 0 {
		c.take(4, levelProbable)
	}
	if m&0x04 != 0 {
		c.take(8, levelProbable) // account id64 (= the player's, 234/241)
	}
	if m&0x10 != 0 {
		c.take(1, levelProbable) // written 0-9 ticks after the death marker
	}
}

// gDrone40 reads the long 0x40 group of drones (H-230, validated): 120 bytes
// [ref8 = own entity][u8 0][f32 60.0 or 65.0][01 00 01][8 x id64][15 x 0][XYZ f32][13 x 0].
// The f32 is 60.0 for nearly all drones. It is 65.0 for one object per map in
// spectator recordings, which jumps between players: probably the spectator
// camera, and the f32 its field of view (H-230).
func gDrone40(c *cur, posLevel level) {
	if !c.need(120) {
		return
	}
	if v := binary.LittleEndian.Uint32(c.b[c.p+9:]); v != 0x42700000 && v != 0x42820000 { // f32 60.0, 65.0
		c.bad = true
		return
	}
	c.take(8, levelProbable) // own entity ref
	c.take(16, levelFramed)  // u8 0, f32, 01 00 01 + 8 bytes
	c.take(56, levelFramed)  // rest of the 8 ids (not player accounts, meaning unknown)
	c.take(15, levelFramed)
	c.take(12, posLevel) // position (drones: within 0.5 m of the transform, 27 259/27 271)
	c.take(13, levelFramed)
}

// spawnClassHash returns the last hash of the class chain of a SPAWN body, or
// classDeployedHash when a player or weapon hash comes with few loadout slots.
func spawnClassHash(b []byte, p, e int) uint32 {
	q := p + 8 + 4 + 12 + 16 + 1 + 8
	if q+4 > e {
		return 0
	}
	n := int(binary.LittleEndian.Uint32(b[q:]))
	if n <= 0 || q+4+4*n > e {
		return 0
	}
	h := binary.LittleEndian.Uint32(b[q+4+4*(n-1):])
	if h == classPlayerHash || h == classWeaponHash {
		mOff := q + 4 + 4*n + 12 // asset id u64, u32 0, then [u32 m]
		if mOff+4 <= e && binary.LittleEndian.Uint32(b[mOff:]) <= maxDeployedSlots {
			return classDeployedHash
		}
	}
	return h
}

// gTransform reads the transform group (H-201, H-202, H-232):
// [S u8] S&1: XYZ f32 + u32 0 ; S&2: quaternion ; S&4: u8 ; S&8: u16 ;
// S&0x10: attachment list [u8 cnt] cnt x ([u32 kind] + payload: kind 0 = 34 B
// bone-to-bone socket attachment, kind 1 = 80 B parent/child + 4x4 matrix,
// kind 2 = 0 B detach, kind 3 = 0 B flag).
func gTransform(c *cur, in62 bool) {
	lv := levelDecoded
	if in62 {
		lv = levelProbable // H-211 is probable
	}
	sb := c.u8()
	if c.bad || sb&0xE0 != 0 {
		c.bad = true
		return
	}
	if sb&1 != 0 {
		c.take(12, lv) // position
		c.take(4, lv)  // 4th word of the position vector, always 0 (H-201)
	}
	if sb&2 != 0 {
		c.take(16, lv) // orientation quaternion
	}
	if sb&4 != 0 {
		c.take(1, levelFramed)
	}
	if sb&8 != 0 {
		c.take(2, levelFramed)
	}
	if sb&0x10 != 0 {
		cnt := c.u8()
		if in62 && cnt != 0 {
			c.bad = true
			return
		}
		for i := 0; i < cnt && !c.bad; i++ {
			kind := c.u32()
			switch kind {
			case 0: // socket attachment: [ref8 parent][ref8 child][4 x u32 bone/socket hash][u8 a][u8 b] (+ 64 B if 01 00, H-232)
				c.take(16, levelProbable) // parent, child refs
				for j := 0; j < 4 && !c.bad; j++ {
					h := c.u32()
					if _, ok := boneHashes[h]; ok {
						if h == 0x89B93A80 || h == 0xB6C65665 {
							c.markBack(c.p-4, levelProbable) // H-121 LeftForeArm / Root (probable)
						} else {
							c.markBack(c.p-4, levelDecoded) // H-205 / H-115 validated bones
						}
					}
				}
				a := c.u8()
				b := c.u8()
				if !c.bad && a == 1 && b == 0 {
					c.take(64, levelFramed) // H-232 rare kind-0 extended form (01 00 + 64 B)
				}
			case 1: // matrix attachment: [ref8 parent][ref8 child][16 x f32 4x4 matrix]
				c.take(16, levelProbable) // parent, child refs
				c.take(64, levelProbable) // 4x4 homogeneous transform matrix
			case 2, 3: // detach / flag (no payload)
			default:
				c.bad = true
			}
		}
	}
}

// gLists reads the list group of player / class-266 entities (H-203, validated):
// [nL u8] nL x ([X u16][a u8][cnt u8] cnt x item [Y u16]),
// item = [type u8][hash u32][payload] (payload layout H-204, probable).
func gLists(c *cur) {
	nl := c.u8()
	for i := 0; i < nl && !c.bad; i++ {
		c.take(3, levelFramed)
		cnt := c.u8()
		for k := 0; k < cnt && !c.bad; k++ {
			t := byte(c.u8())
			h := c.u32()
			n, ok := listItemSize[t]
			if !ok || c.bad {
				c.bad = true
				return
			}
			bone, isBone := boneHashes[h]
			if isBone {
				if h == 0x89B93A80 || h == 0xB6C65665 {
					c.markBack(c.p-4, levelProbable) // H-121 LeftForeArm / Root (probable)
				} else {
					c.markBack(c.p-4, levelDecoded) // exact CRC32 name (H-205)
				}
			} else if _, isHolster := holsterHashes[h]; isHolster {
				c.markBack(c.p-4, levelProbable) // weapon holster slot (H-401)
			}
			if isBone && t == 0x00 && (bone == "LeftFoot" || bone == "RightFoot" || bone == "LeftToeBase" || bone == "RightToeBase") {
				c.take(12, levelDecoded) // foot / toe position (H-205, H-115)
				c.take(4, levelFramed)   // f32 1.0 (H-239, value validated, purpose framed)
				c.take(16, levelDecoded) // foot orientation
				c.take(4, levelFramed)   // weight in [0, 1] (H-239, value validated, purpose framed)
				continue
			}
			if h == listRootOriginHash && t == 0x04 {
				// H-239: character root/origin transform (local X=2,a=2: (0,0,0) in 98.04 %, 1-6 cm offset on some pawns; identity quat always).
				c.take(12, levelProbable)
				c.take(4, levelFramed) // f32 1.0
				c.take(16, levelDecoded)
				c.take(4, levelFramed) // u32 0xFFFFFFxx
				continue
			}
			if t == 0x00 || t == 0x04 {
				// H-204 / H-239: XYZ, f32 1.0 (99.99 %), quaternion, then weight [0,1] (100 %) / u32 0xFFFFFFxx.
				c.take(12, levelProbable)
				c.take(4, levelFramed)
				c.take(16, levelProbable)
				c.take(4, levelFramed)
				continue
			}
			// 0x03 / 0x07 / 0x0B: u16 idx, ref8 = parent field of a SPAWN (H-227,
			// validated 6 619 228/6 619 228), u32 0 (100 %, H-239), then blend
			// weight f32 in [0,1] (0x03) / pair of f32 weights in [0,1] (0x0B) / u32 (0x07).
			c.take(2, levelFramed)
			c.take(8, levelDecoded)
			if t == 0x03 && c.need(8) {
				c.take(4, levelFramed) // u32 0
				w := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
				if !math.IsNaN(float64(w)) && w >= 0 && w <= 1 {
					c.take(4, levelProbable) // attachment blend weight (1.0 in 100%, H-441)
				} else {
					c.take(4, levelFramed)
				}
			} else if t == 0x0B && c.need(12) {
				c.take(4, levelFramed) // u32 0
				w1 := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
				w2 := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+4:]))
				if !math.IsNaN(float64(w1)) && w1 >= 0 && w1 <= 1 && !math.IsNaN(float64(w2)) && w2 >= 0 && w2 <= 1 {
					c.take(8, levelProbable) // holster/socket blend weight pair (H-441)
				} else {
					c.take(8, levelFramed)
				}
			} else {
				c.take(n-10, levelFramed)
			}
		}
		c.take(2, levelFramed) // Y
	}
}

// gPacket reads a P packet (H-206, H-231, H-233): [S u8]
//
//	S&0x01: u8 flag
//	S&0x02: [u8 n] n x (u32 value, u32 category) (animation tags)
//	S&0x04: [u16 len] (if len > 0: [hash u32][len-4] fixed-size block)
//	S&0x08: [u8 n] n x [hash u32][u32 1][f32] (0xA5B2F3A5 = aim pitch rate, H-234)
//	S&0x10: [u8 n] n x [u16][u64][f32][u8] (15 B each, H-233)
func gPacket(c *cur) {
	sb := c.u8()
	if c.bad || (sb&^0x1F != 0 && sb != 0xFF) {
		c.bad = true
		return
	}
	if sb&1 != 0 {
		c.take(1, levelFramed)
	}
	if sb&2 != 0 {
		n := c.u8()
		c.take(8*n, levelProbable) // animation tags (category 0x039758B9 at the death)
	}
	if sb&4 != 0 {
		l := c.u16()
		if c.bad {
			return
		}
		if l != 0 {
			if l < 4 {
				c.bad = true
				return
			}
			h := c.u32()
			start := c.p
			c.take(l-4, levelFramed)
			if !c.bad && h == playerBlockHash && l-4 == 717 {
				c.o.spans = append(c.o.spans, span{start + 0, start + 4, levelDecoded})         // sub-block 1 len (0x02B5, H-238 validated)
				c.o.spans = append(c.o.spans, span{start + 0x2B9, start + 0x2BD, levelDecoded}) // sub-block 2 len (0x10, H-238 validated)
				for _, f := range playerBlockFields {
					c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + 4, f.Level}) // H-207, H-221..H-226
				}
			}
			if !c.bad && h == playerBlockHashY11S4 && l-4 == 722 {
				for _, f := range playerBlockFieldsY11S4 {
					c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + 4, f.Level}) // H-237, H-238 (probable until Pass B)
				}
				c.o.spans = append(c.o.spans, span{start + 0x2C2, start + 0x2D2, levelProbable}) // sub-block 2: 2 x u64 asset slots (H-238)
			} else if !c.bad && h == playerBlockHashY11S3 && l-4 == 718 {
				c.o.spans = append(c.o.spans, span{start, start + 2, levelProbable}) // len2
				for _, f := range playerBlockFieldsY11S3 {
					c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + 4, f.Level}) // H-401
				}
				c.o.spans = append(c.o.spans,
					span{start + 88, start + 89, levelProbable},   // shield in hand (H-435)
					span{start + 520, start + 521, levelProbable}, // has been on rappel (H-429)
					span{start + 532, start + 533, levelProbable}) // same
				if binary.LittleEndian.Uint32(c.b[start+60:]) == 0 {
					c.o.spans = append(c.o.spans, span{start + 220, start + 224, levelDecoded}) // aim pitch, only when loco = 0 (H-401)
				}
			} else if !c.bad && h != playerBlockHash {
				// Multi-season player anim blob support (Y8S1-Y11S4 TS, H-401).
				if sc, ok := format.AnimSchemas[h]; ok && l == int(sc.Len1) {
					c.o.spans = append(c.o.spans,
						span{start, start + 2, levelProbable}, // len2
						span{start + sc.Pitch - 4, start + sc.Pitch, levelProbable},
						span{start + sc.StanceU32 - 4, start + sc.StanceU32, levelProbable},
						span{start + sc.StanceF32 - 4, start + sc.StanceF32, levelProbable},
						span{start + sc.Loco - 4, start + sc.Loco, levelProbable},
						span{start + sc.LeanTgt - 4, start + sc.LeanTgt, levelProbable},
						span{start + sc.ADSBlend - 4, start + sc.ADSBlend, levelProbable},
						span{start + sc.Gait - 4, start + sc.Gait, levelProbable},
					)
					if sc.ADSBool >= 4 {
						c.o.spans = append(c.o.spans, span{start + sc.ADSBool - 4, start + sc.ADSBool, levelProbable})
					}
				}
			}
			if !c.bad && h == weaponBlockHash && l-4 == 72 {
				c.o.spans = append(c.o.spans, span{start + 0, start + 4, levelDecoded})    // sub-block 1 len (0x10, H-238 validated)
				c.o.spans = append(c.o.spans, span{start + 4, start + 12, levelProbable})  // H-228: state + duration
				c.o.spans = append(c.o.spans, span{start + 20, start + 24, levelDecoded})  // sub-block 2 len (0x30, H-238 validated)
				c.o.spans = append(c.o.spans, span{start + 24, start + 72, levelProbable}) // 6 x u64 asset ids (H-238)
			}
			if !c.bad && h == weaponBlockHashY11S4 && l-4 == 88 {
				c.o.spans = append(c.o.spans, span{start + 0, start + 4, levelProbable})   // sub-block 1 len (0x20, H-238 probable until Pass B)
				c.o.spans = append(c.o.spans, span{start + 4, start + 8, levelProbable})   // weapon state (0 idle, 4<->5 shot, 3 burst)
				c.o.spans = append(c.o.spans, span{start + 12, start + 16, levelProbable}) // state duration (60/+0x0C = RPM, H-238)
				c.o.spans = append(c.o.spans, span{start + 24, start + 36, levelProbable}) // elapsed time, equip dur, reload dur
				c.o.spans = append(c.o.spans, span{start + 36, start + 40, levelProbable}) // sub-block 2 len (0x30 = 48 B, H-238)
				c.o.spans = append(c.o.spans, span{start + 40, start + 88, levelProbable}) // 6 x u64 40-bit weapon asset ids (H-238)
			} else if !c.bad && h != playerBlockHash && h != playerBlockHashY11S4 && h != weaponBlockHash && l-4 >= 8 {
				// Universal AnvilNext two-subblock anim-graph framing (H-238, H-442):
				// [u32 sub1_len][sub1 vars][u32 sub2_len][sub2 = (sub2_len/8) x u64 asset slots].
				bodyLen := l - 4
				s1 := int(binary.LittleEndian.Uint32(c.b[start:]))
				if s1 >= 0 && 4+s1+4 <= bodyLen {
					s2 := int(binary.LittleEndian.Uint32(c.b[start+4+s1:]))
					if 4+s1+4+s2 == bodyLen && s2%8 == 0 {
						c.o.spans = append(c.o.spans,
							span{start, start + 4, levelProbable},               // sub-block 1 length
							span{start + 4 + s1, start + 8 + s1, levelProbable}, // sub-block 2 length
						)
						if s2 > 0 {
							c.o.spans = append(c.o.spans, span{start + 8 + s1, start + 8 + s1 + s2, levelProbable}) // u64 asset slots
						}
						// Known non-player anim-graph sub1 scalar fields (H-445, probable).
						switch h {
						case 0xF288B395:
							if s1 == 8 {
								c.o.spans = append(c.o.spans, span{start + 4, start + 12, levelProbable}) // weight (1.0 in 90.2%) + monotonic elapsed timer
							}
						case 0x1BBEADBD: // wall reinforcement animation block
							if s1 == 28 {
								c.o.spans = append(c.o.spans, span{start + 20, start + 32, levelProbable}) // state (12) + progress (0..1) + duration (4.5s)
							}
						case 0x8E2318E6: // gadget/prop deployment animation block
							if s1 == 20 {
								c.o.spans = append(c.o.spans,
									span{start + 4, start + 8, levelProbable},   // state enum
									span{start + 12, start + 24, levelProbable}, // timer + progress (0..1) + elapsed
								)
							}
						case 0xECBB4B55: // gadget state block (Jager ADS / unique gadgets)
							if s1 >= 4 {
								c.o.spans = append(c.o.spans, span{start + 4, start + 8, levelProbable}) // state enum (1=idle, 3=triggered, 4=rearm)
							}
						case 0x758D6336: // deployable/gadget timer block
							if s1 >= 8 {
								c.o.spans = append(c.o.spans, span{start + 4, start + 12, levelProbable}) // 60 Hz step timer + state/progress
							}
						}
					}
				}
			}
		}
	}
	if sb&8 != 0 {
		n := c.u8()
		for i := 0; i < n && !c.bad; i++ {
			h := c.u32()
			one := c.u32()
			if one != 1 {
				c.bad = true
				return
			}
			if h == cameraItemHash {
				c.take(4, levelProbable) // aim pitch angular velocity (-d(pitch)/dt, deg/s; H-234)
			} else {
				c.take(4, levelFramed)
			}
		}
	}
	if sb&0x10 != 0 {
		n := c.u8()
		c.take(15*n, levelFramed)
	}
}

// markRealBlast parses a static-entity multi-group RealBlast destruction update
// starting at archetype offset archOff ([0xFE857360][body]) and marks its
// decoded hole records (H-402, probable).
func markRealBlast(c *cur, archOff, end int) bool {
	pay := c.b[archOff:end]
	if _, ok := format.DecodeRealBlastHoles(pay); !ok {
		return false
	}
	for _, off := range [3]int{5, 42, 8} {
		if off+5 > len(pay) {
			continue
		}
		groups := int(binary.LittleEndian.Uint32(pay[off:]))
		if groups <= 0 || groups >= 512 {
			continue
		}
		for _, gap := range [2]int{4, 5} {
			at := off + 4
			ok := true
			var spans []span
			for g := 0; g < groups; g++ {
				if at >= len(pay) {
					ok = false
					break
				}
				op := pay[at]
				if op == 0xFE {
					at++
					continue
				}
				if op > 3 || at+101+gap+4 > len(pay) {
					ok = false
					break
				}
				s := at + 101
				if gap == 5 && pay[s+4] != 0 {
					ok = false
					break
				}
				n := int(binary.LittleEndian.Uint32(pay[s+gap:]))
				base := s + gap + 4
				if n < 0 || n > 1024 || base+n*40 > len(pay) {
					ok = false
					break
				}
				spans = append(spans,
					span{archOff + s - 52, archOff + s - 44, levelProbable},
					span{archOff + s - 36, archOff + s, levelProbable},
				)
				for k := 0; k < n; k++ {
					hb := archOff + base + k*40
					spans = append(spans,
						span{hb, hb + 28, levelProbable},
						span{hb + 32, hb + 40, levelProbable},
					)
				}
				at = base + n*40
			}
			if ok && at == len(pay) {
				c.o.spans = append(c.o.spans, spans...)
				c.p = end
				c.bad = false
				return true
			}
		}
	}
	return false
}

// gPolyline reads the 0x40 rappel-rope polyline form [u32 n] n x (XYZ f32, w f32).
// H-404: w encodes vertex role (0=anchor, 1=roof lip, 3=harness, 2/4=released).
func gPolyline(c *cur) {
	n := int(c.u32())
	if c.bad || n == 0 || n > 64 {
		c.bad = true
		return
	}
	for i := 0; i < n && !c.bad; i++ {
		c.take(12, levelProbable)
		if !c.need(4) {
			return
		}
		w := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
		if !math.IsNaN(float64(w)) && (w == 0 || w == 1 || w == 2 || w == 3 || w == 4) {
			c.take(4, levelProbable) // rope vertex role
		} else {
			c.take(4, levelFramed)
		}
	}
}

// gPlayerD reads the player D group (H-208 for Y11S1; H-235 for Y11S4):
// [u32 mask], the fields of the set bits in wire order (playerDOrder /
// playerDOrderY11S4), then [u8 n][n bytes]. Bit 1 is the aim quaternion
// (validated, H-209); bit 5 is an F0 entity ref.
//
// The two one-byte fields (bits 15 and 16 in Y11S1; bits 14 and 15 in Y11S4)
// come after the list and speed fields (bits 19 and 20 in Y11S1; 18 and 19 in
// Y11S4). The speed hash (0xA644FE30) is checked on both layouts.
func gPlayerD(c *cur, y11s4 bool) {
	mask := c.u32()
	order := playerDOrder
	szMap := playerDBitSize
	listBit, speedBit := 19, 20
	if y11s4 {
		order = playerDOrderY11S4
		szMap = playerDBitSizeY11S4
		listBit, speedBit = 18, 19
	}
	for _, bit := range order {
		if mask>>uint(bit)&1 == 0 {
			continue
		}
		mask &^= 1 << uint(bit)
		switch bit {
		case 1:
			c.take(szMap[bit], levelDecoded) // aim quaternion of the record's entity
		case 5:
			c.take(szMap[bit], levelProbable) // F0 observed/interacted entity ref
		case listBit:
			n := int(c.u32())
			if n < 0 || n > (c.e-c.p)/8 { // 8 bytes per item
				c.bad = true
				return
			}
			for j := 0; j < n && !c.bad; j++ {
				h := c.u32()
				if h == rtpcPawnList18 || h == rtpcPawnList18B {
					c.markBack(c.p-4, levelProbable) // OperatorArmorRTPC (0/50/100) / secondary RTPC (H-441)
					c.take(4, levelProbable)
				} else {
					c.take(4, levelFramed)
				}
			}
		case speedBit:
			if !c.need(4) || binary.LittleEndian.Uint32(c.b[c.p:]) != playerDBit20Hash {
				c.bad = true
				return
			}
			c.take(4, levelProbable) // 0xA644FE30 audio speed parameter hash (H-341)
			c.take(4, levelProbable) // movement speed parameter (H-341, probable)
		default:
			c.take(szMap[bit], levelFramed)
		}
		if c.bad {
			return
		}
	}
	if mask != 0 { // a bit without a known field
		c.bad = true
		return
	}
	n := c.u8()
	c.take(n, levelFramed)
}

// gD266 reads the weapon D group (H-212, H-229, H-236): [u8 n] n x [u8 tag][value].
// Tag 0x06 (46 B Y11S1 / 62 B Y11S4) is a shot trace: u16, origin XYZ, f32 1.0,
// unit direction, f32 0, f32 range, f32, u32 (+16 B pad in Y11S4). Impact point
// (origin + range*dir) matches DecalChannel XYZ (H-337, probable).
func gD266(c *cur, y11s4 bool) {
	n := c.u8()
	tagMap := class266DTag
	if y11s4 {
		tagMap = class266DTagY11S4
	}
	for i := 0; i < n && !c.bad; i++ {
		tag := byte(c.u8())
		sz, ok := tagMap[tag]
		if !ok {
			c.bad = true
			return
		}
		// Longer forms of tags 0x02 and 0x0A (H-229, probable).
		if tag == 0x02 && c.p+2 <= c.e && c.b[c.p+1] == 0x10 {
			sz += 32 // 4 x id64
		} else if tag == 0x0A && c.p+6 <= c.e && binary.LittleEndian.Uint32(c.b[c.p+2:]) == 8 {
			sz += 8
		}
		switch tag {
		case 0x04:
			if sz == 6 && c.need(6) && c.b[c.p] == 0 && c.b[c.p+1] <= 1 {
				fv := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+2:]))
				if !math.IsNaN(float64(fv)) && fv >= 0 && fv <= 1 {
					c.take(1, levelFramed)
					c.take(5, levelProbable) // active flag + blend 0..1 (H-441)
					continue
				}
			}
			c.take(sz, levelFramed)
		case 0x06:
			c.take(2, levelFramed)
			c.take(12, levelProbable) // origin (H-337, probable)
			c.take(4, levelFramed)
			c.take(12, levelProbable) // unit direction
			c.take(4, levelFramed)
			c.take(4, levelFramed)   // longer distance, meaning unknown
			c.take(4, levelProbable) // distance to the impact (H-229, H-337)
			c.take(sz-42, levelFramed)
		case 0x09:
			if sz < 10 {
				c.take(sz, levelFramed)
				continue
			}
			c.take(2, levelFramed)
			c.take(8, levelProbable) // target/carrier entity ref8 (H-441)
			c.take(sz-10, levelFramed)
		case 0x0A:
			if sz < 14 {
				c.take(sz, levelFramed)
				continue
			}
			c.take(10, levelFramed)
			c.take(4, levelProbable) // shot cycle interval f32 (matches WeaponBlock +0x0C, H-441)
			c.take(sz-14, levelFramed)
		default:
			c.take(sz, levelFramed)
		}
	}
}

// gSpawn reads a SPAWN body (H-210, validated): echo ref, u32 0, XYZ, quat,
// u8 flags, parent ref, [u32 n] n x class hash, asset id u64, u32 0,
// [u32 m] m x (value u64, slot hash u32, category u32), 17-byte tail.
// With in62, the body is followed by a full transform (archetype 0x62, H-211).
func (s *scanner) gSpawn(c *cur, in62 bool) {
	lv := levelDecoded
	if in62 {
		lv = levelProbable
	}
	c.take(8, lv)  // echo of the entity ref
	c.take(4, lv)  // always 0
	c.take(12, lv) // position
	c.take(16, lv) // orientation
	c.take(1, levelFramed)
	c.take(8, levelProbable) // parent ref (0 or F0)
	n := int(c.u32())
	c.take(4*n, levelFramed) // class hash chain
	c.take(8, levelProbable) // asset id
	c.take(4, levelFramed)
	m := int(c.u32())
	for i := 0; i < m && !c.bad; i++ {
		if !c.need(16) {
			return
		}
		key := binary.LittleEndian.Uint32(c.b[c.p+8:])
		if kh, ok := slotHashes[key]; ok {
			c.take(16, kh.Confidence) // [item id u64][slot hash][category]
		} else {
			c.take(16, levelFramed)
		}
	}
	c.take(17, levelFramed)
	if in62 {
		gTransform(c, true)
	}
}
