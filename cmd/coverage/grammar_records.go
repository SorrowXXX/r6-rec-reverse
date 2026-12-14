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
//	record (Y9S4+)= [ref u64][size u32][archetype u32 0xFE8573xx][body: size-4 bytes]  (H-001)
//	record (Y8-Y9S1) = [ref u64][size u16][archetype u32 0xFE8573xx][body: size-4 bytes]

// recordsFrameSized checks that [p, e) is exactly [u16 n] + n records (probing
// modern u32 record sizes first, then Y8S1-Y9S1 u16 record sizes) and returns
// the record offsets and header size (12 for u32, 10 for u16). No side effects.
func (s *scanner) recordsFrameSized(p, e int) ([]int, int, bool) {
	if p+2 > e {
		return nil, 0, false
	}
	n := int(binary.LittleEndian.Uint16(s.b[p:]))
	for _, hdrLen := range [2]int{12, 10} {
		q := p + 2
		offs := make([]int, 0, n)
		ok := true
		for q+hdrLen+4 <= e {
			var size int
			if hdrLen == 12 {
				szU := s.u32(q + 8)
				if szU < 4 || szU > uint32(e-q-hdrLen) {
					ok = false
					break
				}
				size = int(szU)
			} else {
				size = int(binary.LittleEndian.Uint16(s.b[q+8:]))
				if size < 4 || size > e-q-hdrLen {
					ok = false
					break
				}
			}
			arch := s.u32(q + hdrLen)
			if arch&0xFFFFFF00 != 0xFE857300 {
				ok = false
				break
			}
			offs = append(offs, q)
			q += hdrLen + size
		}
		if ok && q == e && len(offs) == n {
			return offs, hdrLen, true
		}
	}
	return nil, 0, false
}

// recordsFrame checks that [p, e) is exactly [u16 n] + n records and returns
// the record offsets. It has no side effects.
func (s *scanner) recordsFrame(p, e int) ([]int, bool) {
	offs, _, ok := s.recordsFrameSized(p, e)
	return offs, ok
}

func (s *scanner) gRecords(c *cur, _ string) {
	offs, hdrLen, ok := s.recordsFrameSized(c.p, c.e)
	if !ok {
		c.bad = true
		return
	}
	for _, q := range offs {
		ref := binary.LittleEndian.Uint64(s.b[q:])
		var size int
		if hdrLen == 12 {
			size = int(s.u32(q + 8))
		} else {
			size = int(binary.LittleEndian.Uint16(s.b[q+8:]))
		}
		arch := s.b[q+hdrLen]
		end := q + hdrLen + size
		body := q + hdrLen + 4
		c.o.spans = append(c.o.spans, span{q, body, levelDecoded}) // ref8 + size + archetype (H-001)
		var key string
		parsed := false
		rc := &cur{b: s.b, p: body, e: end, o: c.o, era: s.updEra, cls: s.classOf(ref), ref: ref, listsChecked: listsCheckedCode(s.codeVer), code: s.codeVer}
		sp := rc.save()
		switch arch {
		case archUpdate:
			if body < end {
				key = fmt.Sprintf("update M=0x%02X", s.b[body])
			} else {
				key = "update (empty)"
			}
			chain := s.spawnChain[ref]
			if len(chain) > 0 && len(s.preY10) > 0 {
				s.gUpdatePreY10(rc, ref, chain)
				if rc.bad || rc.p != end {
					rc.restore(sp)
				}
			}
			if rc.p == end && !rc.bad {
				// read by the pre-Y10 walker
			} else if len(chain) > 0 {
				s.gUpdateECS(rc, ref, chain)
				if rc.bad || rc.p != end {
					rc.restore(sp)
					s.gUpdate(rc, s.classes[ref], s.classHash[ref])
				}
			} else {
				s.gUpdate(rc, s.classes[ref], s.classHash[ref])
			}
			if rc.bad || rc.p != end {
				rc.restore(sp)
				if markRealBlast(rc, q+hdrLen, end) {
					key = "update (RealBlast)"
				}
			}
		case archSpawn:
			key = fmt.Sprintf("spawn size %d", size)
			s.classes[ref] = size
			if !s.trySpawnPreY10(rc, ref) {
				s.gSpawn(rc, false)
			}
			s.recordSpawnMeta(ref, body, end)
		case archObj62:
			key = "archetype 0x62"
			if !s.trySpawnPreY10(rc, ref) {
				s.gSpawn(rc, true)
			}
			s.recordSpawnMeta(ref, body, end)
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

// classOf is the entity class of ref: its SPAWN asset id, or its class hash
// when the SPAWN carried none (0 before the SPAWN is read).
func (s *scanner) classOf(ref uint64) uint64 {
	if a := s.spawnAsset[ref]; a != 0 {
		return a
	}
	return uint64(s.classHash[ref])
}

func (s *scanner) recordSpawnMeta(ref uint64, body, end int) {
	if len(s.preY10) > 0 {
		if chain, off, ok := format.SpawnChainPreY10(s.b[body:end]); ok {
			s.spawnChain[ref] = chain
			s.classHash[ref] = chain[len(chain)-1]
			if q := body + off + 4 + 4*len(chain); q+8 <= end {
				s.spawnAsset[ref] = binary.LittleEndian.Uint64(s.b[q:])
			}
			return
		}
	}
	// Modern Y10S4+ SPAWN: parentRef at body+41, component count at body+49.
	// Y9S4-Y10S3 SPAWN: 4 extra zero bytes before quat -> parentRef at body+45, count at body+53.
	for _, off := range [2]int{49, 53} {
		q := body + off
		if q+4 > end {
			continue
		}
		n := int(binary.LittleEndian.Uint32(s.b[q:]))
		if n <= 0 || n > 16 || q+4+4*n+8 > end {
			continue
		}
		chain := make([]uint32, n)
		for i := 0; i < n; i++ {
			chain[i] = binary.LittleEndian.Uint32(s.b[q+4+4*i:])
		}
		s.spawnChain[ref] = chain
		s.classHash[ref] = chain[n-1]
		s.spawnAsset[ref] = binary.LittleEndian.Uint64(s.b[q+4+4*n:])
		if body+off-8 >= body {
			s.spawnParent[ref] = binary.LittleEndian.Uint64(s.b[body+off-8:])
		}
		return
	}
}

// gUpdateECS dispatches FC-UPDATE (0x60) groups strictly by the entity's
// ordered SPAWN component chain (H-500): bit 0x80 = Transform, then bit
// 1<<(6-i) = chain[i] across all 23 active ECS component hashes.
func (s *scanner) gUpdateECS(c *cur, ref uint64, chain []uint32) {
	if len(chain) > 7 {
		c.bad = true
		return
	}
	c.chain = chain
	m := byte(c.u8())
	c.markBack(c.p-1, levelDecoded) // ECS component mask (H-500, 7,517,131/7,517,131 chain-exact)
	if c.bad {
		return
	}
	validMask := byte(0x80 | (((1 << uint(len(chain))) - 1) << uint(7-len(chain))))
	if m&^validMask != 0 {
		c.bad = true
		return
	}
	if m&0x80 != 0 {
		gTransform(c, false)
	}
	for i := 0; i < len(chain) && !c.bad; i++ {
		if m&(1<<uint(6-i)) == 0 {
			continue
		}
		exactLast := m&((1<<uint(6-i))-1) == 0
		switch chain[i] {
		case 0xB2133B51:
			gPacket(c)
		case 0x24A9CE56:
			gLists(c)
		case 0xDDA8C5A6:
			// Order player D modes by file-wide seasonal layout so Y11S1 bit 15
			// (stance) is never misread as Y11S4 bit 15 (lean) (Finding #1).
			switch {
			case s.updEra == format.UpdateEraY9S2:
				gPlayerD(c, playerModeY9S2)
			case s.updEra == format.UpdateEraY10S3:
				gPlayerD(c, playerModeY10S3)
			case s.ctrlLayout == format.ControllerLayoutY11S1:
				c.try(exactLast,
					func() { gPlayerD(c, playerModeY11S1) },
					func() { gPlayerD(c, playerModeY11S4) },
					func() { gPlayerD(c, playerModeY11S2) },
				)
			default:
				c.try(exactLast,
					func() { gPlayerD(c, playerModeY11S4) },
					func() { gPlayerD(c, playerModeY11S2) },
					func() { gPlayerD(c, playerModeY11S1) },
				)
			}
		case 0xF8017953:
			c.try(exactLast,
				func() { gD266(c, true) },
				func() { gD266(c, false) },
				func() { gD266Tags(c, false, s.updEra == format.UpdateEraY9S2) },
			)
		case 0x725A7F58:
			if s.updEra == format.UpdateEraY9S2 {
				c.try(exactLast, func() { gCamera725AY9S2(c) }, func() { gCamera725A(c) })
			} else {
				gCamera725A(c)
			}
		case 0x00F6E547:
			if s.updEra == format.UpdateEraY9S2 {
				c.try(exactLast, func() { gDrone00F6Y9S2(c) }, func() { gDrone00F6(c) })
			} else {
				gDrone00F6(c)
			}
		case 0xEB0B476D:
			gPolyline(c)
		case 0xF7D56BD9:
			gCompF7D5(c)
		case 0x351CA56E:
			c.try(exactLast,
				func() { gRealBlastComp(c, 1) }, // Y11S4 105 B header
				func() { gRealBlastComp(c, 0) }, // Y8S1-Y11S3 104 B header
			)
		case 0x8FC28A7A:
			gPawn8FC2(c)
		case 0x9A86604C:
			gComp9A86(c)
		case 0x16F69084:
			gComp16F6(c)
		case 0xAF749C59:
			gCompAF74(c)
		case 0x85637E76:
			gComp8563(c)
		case 0x296924D7:
			gComp2969(c)
		case 0x23A2C6C1:
			gComp23A2(c)
		case 0x2ED4A9C9:
			gComp2ED4(c)
		case 0x4C3413CE:
			gComp4C34(c)
		case 0xAB88D908:
			gCompAB88(c)
		case 0xB05392D0:
			gCompB053(c)
		case 0x2744CADD:
			gComp2744(c)
		case 0x2959F6D0:
			gComp2959(c)
		case 0xC76B6FA3:
			gCompC76B(c)
		default:
			c.bad = true
		}
	}
}

// gUpdate is the legacy class-heuristic fallback used when no SPAWN chain was
// recorded for ref (e.g. synthetic isolated records or pre-Y10S4 streams).
func (s *scanner) gUpdate(c *cur, cls int, clsHash uint32) {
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
			gCompF7D5(c)
		case isDrone:
			c.try(exact40, func() { gCamera725A(c) }, func() { gPacket(c) }, func() { gPolyline(c) })
		default:
			c.try(exact40, func() { gPolyline(c) }, func() { gPacket(c) })
		}
	}
	if m&0x20 != 0 && !c.bad {
		exact20 := m&0x1C == 0
		switch {
		case isPlayer || isWeapon || isHeld:
			gLists(c)
		case isDrone:
			c.try(exact20, func() { gDrone00F6(c) }, func() { gPacket(c) })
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
			c.try(exact08,
				func() { gPlayerD(c, playerModeY11S4) },
				func() { gPlayerD(c, playerModeY11S2) },
				func() { gPlayerD(c, playerModeY11S1) },
			)
		case isWeapon:
			c.try(exact08, func() { gD266(c, true) }, func() { gD266(c, false) })
		case cls == 0 && clsHash == 0:
			c.try(exact08,
				func() { gPlayerD(c, playerModeY11S4) },
				func() { gPlayerD(c, playerModeY11S1) },
				func() { gD266(c, true) },
				func() { gD266(c, false) },
			)
		default:
			c.bad = true
		}
	}
	if m&0x04 != 0 && !c.bad {
		gPawn8FC2(c)
	}
}

func isFiniteF32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

func isUnitQuatBytes(b []byte) bool {
	q0 := math.Float32frombits(binary.LittleEndian.Uint32(b[0:]))
	q1 := math.Float32frombits(binary.LittleEndian.Uint32(b[4:]))
	q2 := math.Float32frombits(binary.LittleEndian.Uint32(b[8:]))
	q3 := math.Float32frombits(binary.LittleEndian.Uint32(b[12:]))
	if !isFiniteF32(q0) || !isFiniteF32(q1) || !isFiniteF32(q2) || !isFiniteF32(q3) {
		return false
	}
	n2 := float64(q0)*float64(q0) + float64(q1)*float64(q1) + float64(q2)*float64(q2) + float64(q3)*float64(q3)
	return n2 >= 0.96 && n2 <= 1.04
}

// gCamera725A reads component 0x725A7F58 (camera / drone view config, H-230, H-500).
func gCamera725A(c *cur) {
	c.take(8, levelDecoded) // own / linked entity ref (100% selfRef match)
	f1 := c.u8()
	if c.bad || f1 > 1 {
		c.bad = true
		return
	}
	if f1 == 1 {
		c.take(16, levelFramed)
	}
	if !c.need(7) {
		return
	}
	fov := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
	z16 := binary.LittleEndian.Uint16(c.b[c.p+4:])
	if !isFiniteF32(fov) || fov < 10 || fov > 150 || z16 > 1 {
		c.bad = true
		return
	}
	c.take(4, levelDecoded) // camera FOV deg (60 mobile drone, 65 static/Skopos/Valk, 50 BP cam)
	c.take(2, levelProbable)
	f2 := c.u8()
	switch f2 {
	case 0:
		c.take(8, levelFramed)
	case 1:
		if !c.need(104) {
			return
		}
		gCameraTail(c)
	default:
		c.bad = true
	}
}

// gCamera725AY9S2 reads the Y9S2 component 0x725A7F58 (H-456):
// [ref u64][XYZ f32 x 3][u32 0][unit quaternion][u8 0][FOV f32][u16 <= 1]
// [f2 u8] + 8 B (f2 = 0) or 79 B, world XYZ, 13 B (f2 = 1, as gCamera725A).
func gCamera725AY9S2(c *cur) {
	if !c.need(48) {
		return
	}
	b := c.b[c.p:]
	fov := math.Float32frombits(binary.LittleEndian.Uint32(b[41:]))
	if binary.LittleEndian.Uint32(b[20:]) != 0 || !isUnitQuatBytes(b[24:40]) || b[40] != 0 ||
		!isFiniteF32(fov) || fov < 10 || fov > 150 || binary.LittleEndian.Uint16(b[45:]) > 1 || b[47] > 1 {
		c.bad = true
		return
	}
	c.take(8, levelDecoded)  // own entity ref (23 625 / 23 625)
	c.take(12, levelDecoded) // = transform XYZ (22 686 / 22 686)
	c.takeZero(4)            // u32 0: required above (H-456)
	c.take(16, levelDecoded) // = transform quaternion (14 792 / 14 792)
	c.takeZero(1)            // u8 0: required above (H-456)
	c.take(4, levelDecoded)  // camera FOV deg (60)
	c.take(2, levelProbable)
	f2 := c.u8()
	c.markBack(c.p-1, structLevel) // tail selector
	if f2 == 0 {
		c.takeZero(8) // 8 zero bytes on 1 310 / 1 310 (H-600)
		return
	}
	if !c.need(104) {
		return
	}
	gCameraTail(c)
}

// gCameraTail reads the 104 B camera tail (f2 = 1): 79 B, world XYZ, 13 B.
// The 79 B are nine u64 slots and 7 B: the top three bytes of every slot and
// bytes 75, 77, 78 are 0 on every tail of the sample (60 007 tails, H-475);
// the low five bytes of the slots hold one value per camera class (H-475,
// scored by gCameraSlots). Of the last 13 B, bytes 0..4 and 9..12 are 0.
func gCameraTail(c *cur) {
	if c.listsChecked && c.need(72) {
		markCameraSlotNames(c, c.p)
	}
	gCameraSlots(c, 9)
	c.take(3, levelFramed)
	c.takeZero(1)
	c.take(1, levelFramed)
	c.takeZero(2)
	c.take(12, levelDecoded) // world XYZ (within 0.5 m of the transform, H-230, H-456)
	c.takeZero(5)
	c.take(4, levelFramed)
	c.takeZero(4)
}

// gCameraSlots reads n camera tail slots [u40][3 x u8 0]: the u40 holds one
// value per camera class in a round (H-617), constant when it equals the
// first one of the round.
func gCameraSlots(c *cur, n int) {
	for i := 0; i < n && c.need(8); i++ {
		if c.roundConstAt(roundKey{c.cls*0x9E3779B97F4A7C15 ^ camSlotKey, i}, c.p, 5) {
			c.o.spans = append(c.o.spans, span{c.p, c.p + 5, levelConstant})
		}
		c.p += 5
		c.takeZero(3)
	}
}

// Named camera tail slot values (H-1276): view effect asset ids.
const (
	camFXHoneyCombSupport  = 0x35C93BE9E2 // FX_GAD_DroneCatcher_HoneyComb_Support_PE
	camFXHoneyComb         = 0x2B5661C06E // FX_GAD_DroneCatcher_HoneyComb_PE
	camGFXGlitch           = 0x063B34303C // GFX_Glitch_Transition
	camGFXValkyrieDigital  = 0x08172E494F // GFX_Valkyrie_Digital_Transition
	camFXJammerInsideArea  = 0x0144542116 // Jammer InsideArea
	camFXJammerWarningArea = 0x0144546392 // Jammer WarningArea
	camFXDeadScreen        = 0x0109361347 // Camera DeadScreen
)

// markCameraSlotNames marks decoded the camera tail slots 2..8 (u40 at
// a + 8 x i) that hold one of the values checked on held-out rounds
// (H-1276): HoneyComb in 2 and 3 (drone), Glitch or Valkyrie transition in
// 4, Jammer InsideArea, Jammer WarningArea and DeadScreen in 5, 6 and 7
// (or all three 0 in Y11S3: the spectator camera), DeadScreen or 0 in 8.
func markCameraSlotNames(c *cur, a int) {
	slot := func(i int) uint64 {
		b := c.b[a+8*i:]
		return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 | uint64(b[4])<<32
	}
	mark := func(i int) { c.o.spans = append(c.o.spans, span{a + 8*i, a + 8*i + 5, levelDecoded}) }
	if slot(2) == camFXHoneyCombSupport {
		mark(2)
	}
	if slot(3) == camFXHoneyComb {
		mark(3)
	}
	if v := slot(4); v == camGFXGlitch || v == camGFXValkyrieDigital {
		mark(4)
	}
	y11s3 := c.code >= format.CodeY11S3 && c.code < format.CodeY11S4
	if y11s3 && slot(5) == 0 && slot(6) == 0 && slot(7) == 0 {
		mark(5)
		mark(6)
		mark(7)
	} else {
		for i, v := range [3]uint64{camFXJammerInsideArea, camFXJammerWarningArea, camFXDeadScreen} {
			if slot(5+i) == v {
				mark(5 + i)
			}
		}
	}
	if v := slot(8); v == camFXDeadScreen || v == 0 {
		mark(8)
	}
}

// camSlotKey tags the camera tail slots in the round table ("CS").
const camSlotKey = 0x4353

// gDrone00F6Y9S2 reads the Y9S2 component 0x00F6E547 (H-456): no mask byte,
// [unit quaternion][5 x u8 0][u8 flag <= 1].
func gDrone00F6Y9S2(c *cur) {
	if !c.need(22) {
		return
	}
	b := c.b[c.p:]
	if !isUnitQuatBytes(b[:16]) || b[16]|b[17]|b[18]|b[19]|b[20] != 0 || b[21] > 1 {
		c.bad = true
		return
	}
	c.take(16, levelProbable) // drone camera orientation (unit quaternion, not the body's)
	c.takeZero(5)             // 5 x u8 0: required above (H-456)
	c.take(1, levelFramed)    // flag <= 1
}

// gDrone00F6 reads component 0x00F6E547 (Y10S4-Y11S4 masked drone state, H-236, H-500).
func gDrone00F6(c *cur) {
	m := c.u8()
	if c.bad || m == 0 {
		c.bad = true
		return
	}
	c.markBack(c.p-1, levelDecoded)
	if m == 0xFF {
		if !c.need(36) {
			return
		}
		if isUnitQuatBytes(c.b[c.p : c.p+16]) {
			c.take(16, levelDecoded)
		} else {
			if binary.LittleEndian.Uint64(c.b[c.p:]) != 0 || binary.LittleEndian.Uint64(c.b[c.p+8:]) != 0 {
				c.bad = true
				return
			}
			c.take(16, levelFramed)
		}
		c.take(20, levelFramed)
		return
	}
	if m&0x40 != 0 {
		c.bad = true
		return
	}
	if m&0x01 != 0 {
		if !c.need(16) || !isUnitQuatBytes(c.b[c.p:c.p+16]) {
			c.bad = true
			return
		}
		c.take(16, levelDecoded) // drone camera unit orientation quaternion
	}
	if m&0x02 != 0 {
		c.take(8, levelProbable) // driver account id64
		c.take(4, levelFramed)
	} else if m&0x04 != 0 {
		if v := c.u8(); c.bad || v > 1 {
			c.bad = true
			return
		}
	}
	if m&0x08 != 0 {
		if v := c.u8(); c.bad || v > 1 {
			c.bad = true
			return
		}
	}
	if m&0x10 != 0 {
		if v := c.u8(); c.bad || v > 1 {
			c.bad = true
			return
		}
	}
	if m&0x20 != 0 {
		if v := c.u8(); c.bad || v > 1 {
			c.bad = true
			return
		}
	}
	if m&0x80 != 0 {
		if v := c.u32(); c.bad || v > 16 {
			c.bad = true
			return
		}
	}
}

// gPawn8FC2 reads component 0x8FC28A7A (pawn identity/lifecycle, H-231, H-500).
// Wire order: m==0xFF -> [alive u8][slot u8][b0 u8][alliance u32][account u64];
// masked m -> bits in order 0x10 alive, 0x04 slot, 0x01 b0, 0x08 alliance, 0x02 account.
func gPawn8FC2(c *cur) {
	m := c.u8()
	if c.bad {
		return
	}
	if m == 0xFF {
		if !c.need(15) {
			return
		}
		alive := c.b[c.p]
		team := binary.LittleEndian.Uint32(c.b[c.p+3:])
		if alive > 1 || !(team == 0 || team == 3 || team == 4 || team == 6 || team == 0xFFFFFFFF) {
			c.bad = true
			return
		}
		c.markBack(c.p-1, levelDecoded)
		c.take(1, levelDecoded) // alive flag
		c.take(2, levelFramed)  // slot, b0
		c.take(4, levelDecoded) // alliance (3/4/6)
		c.take(8, levelDecoded) // player account id64
		return
	}
	valid := 0x1F
	if c.era == format.UpdateEraY10S3 {
		valid = 0x3F // bit 0x20: history list (H-451)
	}
	if m == 0 || m&^valid != 0 {
		c.bad = true
		return
	}
	c.markBack(c.p-1, levelDecoded)
	if m&0x10 != 0 {
		if v := c.u8(); c.bad || v > 1 {
			c.bad = true
			return
		}
		c.markBack(c.p-1, levelDecoded) // alive flag
	}
	if m&0x04 != 0 {
		c.take(1, levelFramed) // slot
	}
	if m&0x01 != 0 {
		c.take(1, levelFramed) // b0
	}
	if m&0x08 != 0 {
		team := c.u32()
		if c.bad || !(team == 0 || team == 3 || team == 4 || team == 6 || team == 0xFFFFFFFF) {
			c.bad = true
			return
		}
		c.markBack(c.p-4, levelDecoded) // alliance
	}
	if m&0x02 != 0 {
		c.take(8, levelDecoded) // account id64
	}
	if m&0x20 != 0 {
		gHistoryList(c, 2)
	}
}

// gCompF7D5 reads component 0xF7D56BD9 (12 B attachment/parent link).
func gCompF7D5(c *cur) {
	c.take(4, levelFramed)
	c.take(8, levelProbable) // parent / attachment entity ref
}

// gComp9A86 reads component 0x9A86604C (gadget owner/host link).
func gComp9A86(c *cur) {
	m := c.u8()
	if c.bad || m == 0 || m&^0x07 != 0 {
		c.bad = true
		return
	}
	if m&0x01 != 0 {
		c.take(3, levelFramed)
	}
	if m&0x02 != 0 {
		c.take(8, levelDecoded) // owner account id64
	}
	if m&0x04 != 0 {
		c.take(8, levelDecoded) // host entity ref
	}
}

// gComp16F6 reads component 0x16F69084 (drone/throwable ownership/alliance).
func gComp16F6(c *cur) {
	m := c.u8()
	if c.bad || m == 0 || m&^0x0F != 0 {
		c.bad = true
		return
	}
	if m&0x01 != 0 {
		c.take(2, levelFramed)
	}
	if m&0x02 != 0 {
		c.take(8, levelDecoded) // owner account id64
	}
	if m&0x04 != 0 {
		team := c.u32()
		if c.bad || !(team == 0 || team == 3 || team == 4 || team == 6 || team == 0xFFFFFFFF) {
			c.bad = true
			return
		}
		c.markBack(c.p-4, levelDecoded) // alliance
	}
	if m&0x08 != 0 {
		if v := c.u8(); c.bad || v > 1 {
			c.bad = true
			return
		}
	}
}

// gCompAF74 reads component 0xAF749C59 (IQ RED Mk III electronics detector).
func gCompAF74(c *cur) {
	m := c.u8()
	if c.bad || m&^0x3F != 0 {
		c.bad = true
		return
	}
	if m&0x08 != 0 {
		n := c.u8()
		c.take(8*n, levelProbable) // detected electronic entity refs
	}
	if m&0x10 != 0 {
		n := c.u8()
		c.take(8*n, levelProbable) // detected electronic entity refs
	}
	if m&0x20 != 0 {
		c.take(8, levelProbable) // held detector ref
	}
}

// gComp8563 reads component 0x85637E76 (multi-panel shield/barrier/BP visor state).
func gComp8563(c *cur) {
	n := c.u8()
	c.take(2*n, levelFramed)
}

// gComp2969 reads component 0x296924D7 (Solis SPEC-IO electro-sensor).
func gComp2969(c *cur) {
	m := c.u8()
	if c.bad {
		return
	}
	if m == 0xFF {
		c.take(3, levelFramed)
		c.take(8, levelProbable) // held SPEC-IO prop ref
		return
	}
	if m == 0 || m&^0x0F != 0 {
		c.bad = true
		return
	}
	for _, bit := range [3]int{0x01, 0x02, 0x04} {
		if m&bit != 0 {
			if v := c.u8(); c.bad || v > 1 {
				c.bad = true
				return
			}
		}
	}
	if m&0x08 != 0 {
		c.take(8, levelProbable)
	}
}

// gComp23A2 reads component 0x23A2C6C1 (bulletproof glass/shield shatter state, 18 B).
func gComp23A2(c *cur) {
	if !c.need(18) {
		return
	}
	b0 := c.b[c.p]
	b1 := c.b[c.p+1]
	f0 := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+2:]))
	f1 := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+6:]))
	z := binary.LittleEndian.Uint64(c.b[c.p+10:])
	if b0 != 1 || b1 > 1 || !isFiniteF32(f0) || !isFiniteF32(f1) || z != 0 {
		c.bad = true
		return
	}
	c.takeConst(1)           // u8 1: required above
	c.take(1, levelProbable) // shattered flag
	c.take(8, levelProbable) // impact (u, v)
	c.takeZero(8)            // u64 0: required above
}

// gComp4C34 reads component 0x4C3413CE (Vigil ERC-7 charge/visual state, 6 B).
func gComp4C34(c *cur) {
	if !c.need(6) {
		return
	}
	b0 := c.b[c.p]
	f0 := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+1:]))
	b5 := c.b[c.p+5]
	if b0 > 2 || !isFiniteF32(f0) || f0 < 0 || f0 > 1.01 || b5 > 1 {
		c.bad = true
		return
	}
	c.take(6, levelFramed)
}

// gComp2ED4 reads component 0x2ED4A9C9 (Vigil ERC-7 cloak toggle, 1 B).
func gComp2ED4(c *cur) {
	if v := c.u8(); c.bad || v > 1 {
		c.bad = true
	}
}

// gCompAB88 reads component 0xAB88D908 (Thatcher E.G.S. scanner toggle, 1 B).
func gCompAB88(c *cur) {
	if v := c.u8(); c.bad || v > 1 {
		c.bad = true
	}
}

// gCompB053 reads component 0xB05392D0 (Solid Snake Soliton Radar, 5 B).
func gCompB053(c *cur) {
	b0 := c.u8()
	u := c.u32()
	if c.bad || b0 > 2 || u > 16 {
		c.bad = true
	}
}

// gComp2744 reads component 0x2744CADD (Observation Blocker holo projection volume).
func gComp2744(c *cur) {
	n := c.u8()
	if c.bad || n > 16 || !c.need(54*n+1) {
		c.bad = true
		return
	}
	c.take(54*n, levelFramed)
	if fl := c.u8(); c.bad || fl > 1 {
		c.bad = true
	}
}

// gComp2959 reads component 0x2959F6D0 (Bomb & Defuser 4-bit objective state machine, H-508).
func gComp2959(c *cur) {
	m := c.u8()
	if c.bad || m&^0x0F != 0 {
		c.bad = true
		return
	}
	c.markBack(c.p-1, levelDecoded)
	if m&0x01 != 0 {
		if v := c.u8(); c.bad || v > 1 {
			c.bad = true
			return
		}
		c.markBack(c.p-1, levelDecoded) // active bomb site (49 A + 49 B / 49 rounds)
	}
	if m&0x02 != 0 {
		c.take(1, levelProbable) // round-active 0xFF / 0x00 flag
	}
	if m&0x04 != 0 {
		c.take(1, levelProbable) // site label (1=A, 2=B)
	}
	if m&0x08 != 0 {
		c.take(1, levelProbable) // global bitfield (0x01/0x08 validated; 0x02 N=10 & 0x04 N=3 probable)
	}
	if tail := c.u8(); c.bad || tail != 0 {
		c.bad = true
		return
	}
	c.constAt(c.p-1, 0) // tail byte 0: required (H-508)
}

// gCompC76B reads component 0xC76B6FA3 (Maverick Breaching Torch).
func gCompC76B(c *cur) {
	m := c.u16()
	if c.bad {
		return
	}
	if m == 0x00FF {
		c.take(159, levelFramed)
		return
	}
	if m == 0 || m&^0x00A4 != 0 {
		c.bad = true
		return
	}
	if m&0x0020 != 0 {
		if v := c.u8(); c.bad || v > 1 {
			c.bad = true
			return
		}
	}
	if m&0x0004 != 0 {
		if !c.need(43) || c.b[c.p] > 1 || c.b[c.p+42] > 1 {
			c.bad = true
			return
		}
		c.take(43, levelFramed)
	}
	if m&0x0080 != 0 {
		if v := c.u8(); c.bad || v > 1 {
			c.bad = true
			return
		}
	}
}

// gRealBlastComp reads component 0x351CA56E (RealBlast destruction holes, H-402, H-500).
// hdrExtra is 1 for Y11S4 (105 B group header with 0x00 at +104) and 0 for Y8S1-Y11S3 (104 B).
func gRealBlastComp(c *cur, hdrExtra int) {
	groups := int(c.u32())
	if c.bad || groups < 0 || groups >= 512 {
		c.bad = true
		return
	}
	c.markBack(c.p-4, structLevel) // group count (H-452, as the pre-Y9S2 form H-536)
	for g := 0; g < groups && !c.bad; g++ {
		op := c.u8()
		if c.bad {
			return
		}
		if op == 0xFE {
			c.markBack(c.p-1, levelDecoded) // full-destruction collapse op
			continue
		}
		if op > 3 || !c.need(108+hdrExtra) {
			c.bad = true
			return
		}
		hdrStart := c.p
		sent := binary.LittleEndian.Uint32(c.b[hdrStart+100:])
		if (sent != 0xFFFFFFFF && sent > 1024) || (hdrExtra == 1 && c.b[hdrStart+104] != 0) {
			c.bad = true
			return
		}
		c.o.spans = append(c.o.spans,
			span{hdrStart + 48, hdrStart + 56, levelDecoded},  // srcUID (100% in Forge 149 catalog)
			span{hdrStart + 64, hdrStart + 100, levelDecoded}, // 3x3 cut rotation matrix
		)
		if hdrExtra == 1 {
			c.constAt(hdrStart+104, 0) // Y11S4 extra header byte 0: required above (H-441)
		}
		c.p += 104 + hdrExtra
		nU := c.u32()
		if c.bad || nU > 1024 || int(nU) > (c.e-c.p)/40 {
			c.bad = true
			return
		}
		c.markBack(c.p-4, structLevel) // hole count (H-452, as the pre-Y9S2 form H-536)
		n := int(nU)
		for k := 0; k < n; k++ {
			hb := c.p + k*40
			hx := math.Float32frombits(binary.LittleEndian.Uint32(c.b[hb:]))
			hy := math.Float32frombits(binary.LittleEndian.Uint32(c.b[hb+4:]))
			hz := math.Float32frombits(binary.LittleEndian.Uint32(c.b[hb+8:]))
			rbFlag := math.Float32frombits(binary.LittleEndian.Uint32(c.b[hb+12:]))
			rdx := math.Float32frombits(binary.LittleEndian.Uint32(c.b[hb+16:]))
			rdy := math.Float32frombits(binary.LittleEndian.Uint32(c.b[hb+20:]))
			rdz := math.Float32frombits(binary.LittleEndian.Uint32(c.b[hb+24:]))
			normSq := float64(rdx)*float64(rdx) + float64(rdy)*float64(rdy) + float64(rdz)*float64(rdz)
			rsv := binary.LittleEndian.Uint32(c.b[hb+28:])
			hscale := math.Float32frombits(binary.LittleEndian.Uint32(c.b[hb+36:]))
			if !isFiniteF32(hx) || !isFiniteF32(hy) || !isFiniteF32(hz) || (rbFlag != 0 && rbFlag != 1) ||
				!(normSq >= 0.99 && normSq <= 1.01) || rsv != 0 || !isFiniteF32(hscale) || hscale < 0 {
				c.bad = true
				return
			}
			c.o.spans = append(c.o.spans,
				span{hb, hb + 28, levelDecoded},      // XYZ, rbFlag, unit dir
				span{hb + 32, hb + 40, levelDecoded}, // holeType, scale
			)
		}
		c.p += 40 * n
	}
}

// gTransform reads the transform group (H-201, H-202, H-232, H-503):
// [S u8] S&1: XYZ f32 + u32 0 ; S&2: quaternion ; S&4: u8 ; S&8: u16 ;
// S&0x10: attachment list [u8 cnt] cnt x ([u32 kind] + payload: kind 0 = 34 B
// bone-to-bone socket attachment + 64 B SE(3) rigid 4x4 matrix whenever a == 1;
// kind 1 = 80 B parent/child + 4x4 matrix; kind 2/3 = 0 B).
func gTransform(c *cur, in62 bool) {
	lv := levelDecoded
	if in62 {
		lv = levelProbable // H-211 is probable
	}
	sb := c.u8()
	y9s2Bit := c.era == format.UpdateEraY9S2 && sb&0x20 != 0 // Y9S2 one-byte field (H-474)
	if y9s2Bit {
		sb &^= 0x20
	}
	if c.bad || sb&0xE0 != 0 {
		c.bad = true
		return
	}
	c.markBack(c.p-1, structLevel) // transform sub-mask (H-202)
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
		c.markBack(c.p-1, structLevel) // attachment count
		if in62 && cnt != 0 {
			c.bad = true
			return
		}
		for i := 0; i < cnt && !c.bad; i++ {
			kind := c.u32()
			if kind <= 3 {
				c.markBack(c.p-4, structLevel) // attachment kind: payload layout (H-452)
			}
			switch kind {
			case 0: // socket attachment: [ref8 parent][ref8 child][4 x u32 socket hash][u8 a][u8 b] (+ 64 B SE(3) matrix iff a == 1)
				c.take(16, levelProbable) // parent, child refs
				for j := 0; j < 4 && !c.bad; j++ {
					h := c.u32()
					if _, ok := boneHashes[h]; ok {
						c.markBack(c.p-4, levelDecoded) // verified IEEE CRC-32 bone/socket hash
					} else if _, ok := holsterHashes[h]; ok {
						c.markBack(c.p-4, levelProbable)
					}
				}
				a := c.u8()
				b := c.u8()
				if c.bad || a > 1 || b > 1 {
					c.bad = true
					return
				}
				c.markAt(c.p-2, c.p-1, structLevel) // a: 1 adds the 64 B matrix (H-452, H-503)
				if a == 1 {
					c.take(64, levelDecoded) // 4x4 SE(3) rigid attachment matrix (613/613 verified, H-503)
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
	if y9s2Bit {
		// S&0x20 (Y9S2): one byte, 0 in every record measured (H-474, H-600);
		// its place relative to the attachment list is open (the list is
		// empty in every such record).
		c.takeZero(1)
	}
}

// gLists reads component 0x24A9CE56 (Lists L, H-203, H-204, H-502):
// [nL u8] nL x ([X u16][a u8][cnt u8] cnt x item [Y u16]),
// item = [type u8][hash u32][payload].
func gLists(c *cur) {
	nl := c.u8()
	c.markBack(c.p-1, structLevel) // number of lists (H-203)
	for i := 0; i < nl && !c.bad; i++ {
		// List key (H-610): Y10S3+ [X u8][u8 0][a u8], Y9S2 [X u8][b u8][u8 0][a u8].
		// (X, a), and in Y9S2 (X, b), name the list: each key carries one
		// bone / socket set. The Y9S2 a does not change the set: open.
		keyAt := -1
		if c.era == format.UpdateEraY9S2 {
			c.listKey = listKeyOf(c.cls, c.b[c.p:c.p+4])
			c.take(2, levelProbable) // X, b
			c.takeZero(1)
			c.take(1, levelFramed) // a
		} else {
			c.listKey = 0
			if c.need(3) {
				keyAt = c.p
				c.listX, c.listA = int(c.b[c.p]), int(c.b[c.p+2])
			}
			c.take(1, levelProbable) // X
			c.takeZero(1)
			c.take(1, levelProbable) // a
		}
		cnt := c.u8()
		c.markBack(c.p-1, structLevel) // number of items (H-203)
		c.listItems = c.listItems[:0]
		for k := 0; k < cnt && !c.bad; k++ {
			t := byte(c.u8())
			h := c.u32()
			n, ok := listItemSize[t]
			if !ok || c.bad {
				c.bad = true
				return
			}
			c.markAt(c.p-5, c.p-4, structLevel) // item type: payload layout (H-204)
			c.listItem = k
			c.listItems = append(c.listItems, listItemAt{t, h, c.p})
			scoreListItem(c, t, h, n, levelProbable)
		}
		// Y: frame flag, 0x0101 = items in the pawn's local frame, 0 = world /
		// parent frame (H-502, H-470).
		// 0x0101 is checked against the pawn's Transform rotation:
		// q_world = q_pawn * q_local on the feet items (H-760); the origin of
		// the local frame stays probable.
		y := c.u16()
		if !c.bad {
			lv := levelIf(y == 0 || y == 0x0101, levelProbable)
			if c.listsChecked && (y == 0x0101 || (y == 0 && c.listX == 0 && c.listA == 0)) {
				lv = levelDecoded
			}
			if c.y11s4() && keyAt >= 0 {
				// Y11S4: the frame flag was checked on the feet (H-1852), and
				// it is 0 on every other list (H-1865).
				if c.listX == 0 && c.listA == 0 {
					lv = levelIf(y == 0 || y == 0x0101, levelDecoded)
				} else if y == 0 {
					lv = levelConstant
				}
				markFadeWeights(c, c.b[keyAt], c.b[keyAt+2], y)
				markListConstants(c, y)
			}
			c.markBack(c.p-2, lv)
			if c.listsChecked && keyAt >= 0 {
				scoreWholeList(c, keyAt, y)
			}
		}
	}
}

// scoreWholeList marks the words of a Lists L list whose meaning depends on
// the whole list: its key, its items and its trailer Y (pass entity-4,
// validated on Y11S1 and Y11S3). keyAt is the offset of the key byte X; the
// items are in c.listItems.
func scoreWholeList(c *cur, keyAt, y int) {
	x, a := c.b[keyAt], c.b[keyAt+2]
	it := c.listItems
	// H-1000: a of the hand lists and of the world-frame feet list = 3 when the
	// pawn is near the recorded point of view, 0 when it is far.
	if (a == 0 || a == 3) &&
		((x == 2 && listItemsAre(it, 0x07, boneRightHand, boneLeftHand)) ||
			(x == 1 && listItemsAre(it, 0x07, boneLeftHand, boneRightHand)) ||
			(x == 0 && y == 0 && listItemsAre(it, 0x00, boneLeftFoot, boneRightFoot))) {
		c.markAt(keyAt+2, keyAt+3, levelDecoded)
	}
	markFadeWeights(c, x, a, y)
	// H-1006: the 36 bones Bone036..Bone001 of the placed gadget with the
	// Kiba chain: XYZ on a ray at 10 deg * (k - 1) in the plane of the
	// Transform, then u32 0, quaternion = q_Transform * Rz(10 deg * (k - 1) -
	// 90 deg), weight = linear ramp 0 -> 1 in 1.30 s.
	if x == 1 && a == 1 && y == 0 && len(it) == len(kibaBones) && chainIs(c.chain, kibaChain) {
		for k, i := range it {
			if i.t != 0x00 || i.h != kibaBones[k] {
				return
			}
		}
		for _, i := range it {
			c.markAt(i.pay, i.pay+12, levelDecoded)
			c.constAt(i.pay+12, 0, 0, 0, 0)
			c.markAt(i.pay+16, i.pay+32, levelDecoded)
			markUnitWeight(c, i.pay+32)
		}
	}
}

// markFadeWeights marks the weight of the world-frame feet and toes: fade in
// sin(pi/2 t / 0.30 s) on the key (0, 3) and on the toes (0, 1), fade out
// 1 - sin(pi/2 t / 0.20 s) on the key (0, 0) (H-1002, H-1003; Y11S4 H-1856).
func markFadeWeights(c *cur, x, a byte, y int) {
	if x != 0 || y != 0 {
		return
	}
	for _, i := range c.listItems {
		if i.t != 0x00 {
			continue
		}
		feet := (a == 3 || a == 0) && (i.h == boneLeftFoot || i.h == boneRightFoot)
		toes := a == 1 && (i.h == boneLeftToeBase || i.h == boneRightToeBase)
		if feet || toes {
			markUnitWeight(c, i.pay+32)
		}
	}
}

// markListConstants gives the constant level to the words of a Y11S4 list that
// hold one value on every item of the 208 rounds (H-1865). Each one is
// checked: a word that differs stays probable.
func markListConstants(c *cur, y int) {
	if c.bad {
		return
	}
	type key struct {
		t    byte
		h    uint32
		x, a int
	}
	is := func(at int, want ...uint32) bool {
		for k, w := range want {
			if binary.LittleEndian.Uint32(c.b[at+4*k:]) != w {
				return false
			}
		}
		return true
	}
	for _, i := range c.listItems {
		switch (key{i.t, i.h, c.listX, c.listA}) {
		case key{0x0B, socketMGHolster, 0, 1}, key{0x0B, socketMGHolsterSide, 0, 1},
			key{0x0B, boneLeftFoot, 1, 3}, key{0x0B, boneRightFoot, 1, 3}:
			if is(i.pay+14, f32One, f32One) {
				c.relevel(i.pay+14, i.pay+22, levelConstant)
			}
		case key{0x0B, socketShoulderButt, 2, 1}:
			if is(i.pay+14, 0, f32One) {
				c.relevel(i.pay+14, i.pay+22, levelConstant)
			}
		case key{0x00, boneLeftFoot, 0, 0}, key{0x00, boneRightFoot, 0, 0}:
			if y == 0x0101 && is(i.pay+32, f32One) {
				c.relevel(i.pay+32, i.pay+36, levelConstant)
			}
		case key{0x03, socketMuzzle, 1, 1}:
			if binary.LittleEndian.Uint16(c.b[i.pay:]) == 1 {
				c.relevel(i.pay, i.pay+2, levelConstant)
			}
			if is(i.pay+14, f32One) {
				c.relevel(i.pay+14, i.pay+18, levelConstant)
			}
		}
	}
}

// y11s4 reports whether the file is of Y11S4 or later.
func (c *cur) y11s4() bool { return c.code >= format.CodeY11S4 }

// listItemsAre reports whether the list holds exactly the items of type t
// and hashes hs, in that order.
func listItemsAre(it []listItemAt, t byte, hs ...uint32) bool {
	if len(it) != len(hs) {
		return false
	}
	for k, i := range it {
		if i.t != t || i.h != hs[k] {
			return false
		}
	}
	return true
}

// markUnitWeight marks decoded the f32 at a when it is in [0, 1].
func markUnitWeight(c *cur, a int) {
	if c.bad || a < 0 || a+4 > c.e {
		return
	}
	w := math.Float32frombits(binary.LittleEndian.Uint32(c.b[a:]))
	if w >= 0 && w <= 1 {
		c.markAt(a, a+4, levelDecoded)
	}
}

// chainIs reports whether chain equals want.
func chainIs(chain, want []uint32) bool {
	if len(chain) != len(want) {
		return false
	}
	for i := range chain {
		if chain[i] != want[i] {
			return false
		}
	}
	return true
}

// isGun3rdHeldOffset reports whether the XYZ b (12 B) of the Gun3rd item of
// the key (2, 2), rounded to 1e-4, is one of the three offsets set by the
// object held: (0, 0, 0), (0, 0.01, 0), (0, -0.05, 0.03) (H-1004).
func isGun3rdHeldOffset(b []byte) bool {
	var r [3]int
	for i := range r {
		f := math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
		if !isFiniteF32(f) || math.Abs(float64(f)) > 1 {
			return false
		}
		r[i] = int(math.Round(float64(f) * 1e4))
	}
	return r == [3]int{0, 0, 0} || r == [3]int{0, 100, 0} || r == [3]int{0, -500, 300}
}

// scoreListItem marks one list item whose [type u8][hash u32] were just read
// (c.p is at the payload of n bytes): the hash and the payload fields by
// type (H-204, H-205, H-227, H-239, H-441, H-502). idxLevel is the level of
// the u16 bone index of items 0x03 / 0x07 / 0x0B (H-470, measured on Y9S2 and
// later).
func scoreListItem(c *cur, t byte, h uint32, n int, idxLevel level) {
	bone, isBone := boneHashes[h]
	if isBone {
		c.markBack(c.p-4, levelDecoded) // verified IEEE CRC-32 bone/socket hash
	} else if _, isHolster := holsterHashes[h]; isHolster {
		c.markBack(c.p-4, levelProbable)
	}
	if t == 0x08 && n == 40 {
		// Rotation-only 40 B Bone_Turret item (Brava Kludge Drone, H-502):
		// [XYZ 0][f32 1.0][quaternion (0, +-0, z, w)][u32 0][f32 1.0]. The
		// words around the two varying quaternion lanes never change
		// (14 077 / 14 077 items, H-600).
		c.takeZero(12)
		c.takeConstU32(f32One)
		c.takeZero(7)          // quaternion x, and y without its sign byte
		c.take(1, levelFramed) // sign byte of y = +-0.0
		c.take(8, levelFramed) // quaternion z, w
		c.takeZero(4)
		c.takeConstU32(f32One)
		return
	}
	if t == 0x08 {
		c.take(n, levelFramed)
		return
	}
	if isBone && t == 0x00 && (bone == "LeftFoot" || bone == "RightFoot" || bone == "LeftToeBase" || bone == "RightToeBase") {
		c.take(12, levelDecoded) // foot / toe position (H-205, H-115)
		c.takeConstU32(f32One)   // f32 1.0 on every item (H-204, H-475)
		c.take(16, levelDecoded) // foot orientation
		scoreListWeight(c)
		return
	}
	if h == listRootOriginHash && t == 0x04 {
		// SOCKET_ATT_Gun3rd (H-239, H-502). The word after the XYZ is f32
		// 1.0 and bytes 1..3 of the tail word are FF, as in the other type
		// 0x04 items (H-610).
		// On the key (X=2, a=1) the XYZ is the world position of the object
		// the pawn interacts with (H-761); elsewhere it is open.
		// On the key (X=2, a=2) it is a fixed offset set by the object held,
		// decoded for its three values (H-1004).
		gun3rdLevel := levelProbable
		if c.listsChecked && c.listX == 2 && c.listA == 1 {
			gun3rdLevel = levelDecoded
		}
		if c.listsChecked && c.listX == 2 && c.listA == 2 && c.p+12 <= c.e && isGun3rdHeldOffset(c.b[c.p:c.p+12]) {
			gun3rdLevel = levelDecoded
		}
		c.take(12, gun3rdLevel)
		c.takeConstU32(f32One)
		c.take(16, levelDecoded)
		scoreListTail(c, h)
		c.takeConst(0xFF, 0xFF, 0xFF)
		return
	}
	if t == 0x00 || t == 0x04 {
		c.take(12, levelProbable)
		c.takeConstU32(f32One) // f32 1.0 on every item (H-204, H-475)
		c.take(16, levelProbable)
		if t == 0x04 {
			// Tail word 0xFFFFFFxx: bytes 1..3 are FF on every item (H-470,
			// H-475); the low byte is fixed per list key and hash (H-612).
			scoreListTail(c, h)
			c.takeConst(0xFF, 0xFF, 0xFF)
		} else {
			scoreListWeight(c)
		}
		return
	}
	// 0x03 / 0x07 / 0x0B: u16 idx, ref8 = parent field of a SPAWN (H-227,
	// validated 6 619 228/6 619 228), u32 0 (100 %, H-239), then blend
	// weight f32 in [0,1] (0x03) / pair of f32 weights in [0,1] (0x0B) / u32 (0x07).
	c.take(2, idxLevel) // bone index in the target's skeleton (H-470)
	c.take(8, levelDecoded)
	if t == 0x03 && c.need(8) {
		c.takeZero(4) // u32 0 on every item (H-239, H-475)
		w := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
		if !math.IsNaN(float64(w)) && w >= 0 && w <= 1 {
			c.take(4, levelProbable) // attachment blend weight (1.0 in 100%, H-441)
		} else {
			c.take(4, levelFramed)
		}
	} else if t == 0x0B && c.need(12) {
		c.takeZero(4) // u32 0 on every item (H-239, H-475)
		w1 := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
		w2 := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+4:]))
		if !math.IsNaN(float64(w1)) && w1 >= 0 && w1 <= 1 && !math.IsNaN(float64(w2)) && w2 >= 0 && w2 <= 1 {
			c.take(8, levelProbable) // holster/socket blend weight pair (H-441)
		} else {
			c.take(8, levelFramed)
		}
	} else if t == 0x07 && n == 18 {
		c.takeZero(4)       // u32 0 on every item (H-239, H-475)
		scoreListTail(c, h) // low byte of the tail word 0xFFFFFFxx (H-470, H-612)
		c.takeConst(0xFF, 0xFF, 0xFF)
	} else {
		c.take(n-10, levelFramed)
	}
}

// scoreListWeight scores the last f32 of a type 0x00 item: a blend weight in
// [0, 1] (H-612; 1.0 while the list is applied, eased fades at its ends).
func scoreListWeight(c *cur) {
	if !c.need(4) {
		return
	}
	w := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
	c.take(4, levelIf(w >= 0 && w <= 1, levelProbable))
}

// scoreListTail scores the low byte of the 0xFFFFFFxx tail word of items
// 0x04 / 0x07. Where the list key holds b (Y9S2 and before, H-610) the byte is
// one value per (entity class, list key, item hash, item index) (H-612): it
// is constant when it equals the first such item of the round. Without b it
// is open.
func scoreListTail(c *cur, h uint32) {
	if !c.need(1) {
		return
	}
	if c.listKey != 0 {
		k := roundKey{c.listKey ^ (uint64(h)<<32|uint64(uint32(c.listItem)))*0x9E3779B97F4A7C15, listTailKey}
		if c.roundConstAt(k, c.p, 1) {
			c.o.spans = append(c.o.spans, span{c.p, c.p + 1, levelConstant})
		}
	}
	c.p++
}

// listTailKey tags the list tail bytes in the round table ("LT").
const listTailKey = 0x4C54

// listKeyOf mixes an entity class and the bytes of a list header into a key
// that is never 0.
func listKeyOf(cls uint64, hdr []byte) uint64 {
	k := cls*0x100000001B3 + 0xCBF29CE484222325
	for _, x := range hdr {
		k = (k ^ uint64(x)) * 0x100000001B3
	}
	return k | 1
}

// f32One is the bit pattern of f32 1.0.
const f32One = 0x3F800000

// gPacket reads component 0xB2133B51 (P packet, H-206, H-231, H-233, H-501):
//
//	[S u8] (bits 0x1F, or 0xFF setting all 5)
//	S&0x01: u8 flag
//	S&0x02: [u8 n] n x (u32 value, u32 category) (CRC-32 animation tags)
//	S&0x04: [u16 len] (if len > 0: [hash u32][len-4] two-sub-block anim state)
//	S&0x08: [u8 n] n x [hash u32][typ u32][value: typ 0=1 B bool, 1=4 B f32, 2=4 B u32]
//	S&0x10: [u8 n] n x [u16][u64][f32][u8] (15 B each)
func gPacket(c *cur) {
	if c.era == format.UpdateEraY9S2 {
		gPacketY9S2(c)
		return
	}
	sb := c.u8()
	if c.bad || (sb != 0xFF && sb&^0x1F != 0) {
		c.bad = true
		return
	}
	c.markBack(c.p-1, structLevel) // sub-field mask (H-206, H-233)
	if sb&1 != 0 {
		c.take(1, levelFramed)
	}
	if sb&2 != 0 {
		n := c.u8()
		c.markBack(c.p-1, structLevel) // tag count
		gPacketTags(c, n)
	}
	if sb&4 != 0 {
		l := c.u16()
		if c.bad {
			return
		}
		c.markBack(c.p-2, structLevel) // block length
		if l != 0 {
			if l < 4 {
				c.bad = true
				return
			}
			gAnimBlock(c, l)
		}
	}
	if sb&8 != 0 {
		gPacketProps(c)
	}
	if sb&0x10 != 0 {
		n := c.u8()
		c.markBack(c.p-1, structLevel) // record count
		c.take(15*n, levelFramed)
	}
}

// gPacketTags reads n P-packet tags (u32 value, u32 category): CRC-32 hashes
// (H-233, H-502). The value of category Operators names the pawn's operator
// (H-614).
func gPacketTags(c *cur, n int) {
	for i := 0; i < n && !c.bad; i++ {
		val := c.u32()
		if p2ValueConfirmed[val] {
			c.markBack(c.p-4, levelDecoded)
		} else {
			c.markBack(c.p-4, levelProbable)
		}
		cat := c.u32()
		if cat == opTagCategory && !c.bad {
			c.setPawnOp(uint32(val))
		}
		if p2CategoryConfirmed[cat] {
			c.markBack(c.p-4, levelDecoded)
		} else {
			c.markBack(c.p-4, levelProbable)
		}
	}
}

// gPacketY9S2 reads the Y9S2 P packet (H-451, format.ReadLegacyPacket):
// [n u8] n x ([slot u8][len u16][block]) [k u8] k x 15 B.
func gPacketY9S2(c *cur) {
	if c.bad || c.p > c.e {
		c.bad = true
		return
	}
	pk, ok := format.ReadLegacyPacket(c.b[c.p:c.e])
	if !ok {
		c.bad = true
		return
	}
	base := c.p
	c.take(1, structLevel) // block count
	for _, bl := range pk.Blocks {
		if bl.Tags < 0 {
			c.takeConst(0xFF) // slot 0xFF: no tag (H-452, H-475, H-615)
		} else {
			c.take(1, structLevel) // tag count (H-615)
			gPacketTags(c, int(bl.Slot))
		}
		c.take(2, structLevel) // block length
		if c.p != base+bl.Off {
			c.bad = true
			return
		}
		gAnimBlock(c, bl.Len)
	}
	k := c.u8()
	c.markBack(c.p-1, structLevel) // record count
	c.take(15*k, levelFramed)
	if !c.bad && c.p != base+pk.Len {
		c.bad = true
	}
}

// gAnimBlock reads one P-packet anim-state block of l bytes: [hash u32][l-4 B]
// (H-206, H-238, H-442) and marks the schema hash (H-455).
func gAnimBlock(c *cur, l int) {
	h := c.u32()
	if _, ok := format.AnimSchemaVars(h); ok && !c.bad {
		c.markBack(c.p-4, levelDecoded) // schema hash = CRC-32 of 16 x N zero bytes (H-455)
	}
	scorePBlock(c, h, l)
}

// scorePBlock marks the body of a P-packet anim block (len l, block hash h
// just read; c.p is at the l-4 byte body): two-sub-block framing (H-238,
// H-501) and the known fields of the player / weapon / anim-graph schemas.
func scorePBlock(c *cur, h uint32, l int) {
	start := c.p
	sz := l - 4
	if _, ok := blockConsts[blockKey{h, sz}]; ok && !c.bad && start >= 4 {
		// Block hash: the id of the block layout, one (size, first
		// sub-block length) per hash on 453 276 / 453 276 pre-Y10 blocks
		// (H-616); checked against the size of the sampled layout.
		c.o.spans = append(c.o.spans, span{start - 4, start, levelProbable})
	}
	if censusOn {
		c.siteBlock(h, sz)
	}
	if c.need(sz) {
		c.p += sz
	}
	var n1, n2 int
	hasTwoSub := false
	if !c.bad && knownPBlockHashes[h] && sz >= 8 {
		n1U := binary.LittleEndian.Uint32(c.b[start:])
		if n1U <= uint32(sz-8) {
			n1 = int(n1U)
			n2U := binary.LittleEndian.Uint32(c.b[start+4+n1:])
			if n2U <= uint32(sz-8-n1) && n1+int(n2U)+8 == sz && n2U%8 == 0 {
				n2 = int(n2U)
				hasTwoSub = true
				// Only emit generic n1/n2 spans when they match the schema's
				// known split (preventing malformed n1 from marking inside
				// the protected [0x2C2, 0x2D2) tail of player blocks).
				if h != playerBlockHashY11S4 || (sz == 722 && n1 == 698 && n2 == 16) {
					c.o.spans = append(c.o.spans,
						span{start, start + 4, levelDecoded},               // n1 sub-block length (H-238/H-501)
						span{start + 4 + n1, start + 8 + n1, levelDecoded}, // n2 sub-block length (H-238/H-501)
					)
				}
			}
		}
	}
	if !c.bad && h == playerBlockHash && sz == 717 && hasTwoSub && n1 == 693 && n2 == 16 {
		for _, f := range playerBlockFields {
			c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + 4, f.Level})
		}
		markValueFields(c, start, 0x064, playerBlockValueFields)
		// Bytes 1..3 of the H-1252 words never change in Y11S1 (79 rounds).
		c.constAt(start+0x1ED, 0x9D, 0x3A, 0xAF)
		c.constAt(start+0x211, 0xFF, 0xFF, 0xFF)
		if loco := binary.LittleEndian.Uint32(c.b[start+0x064:]); loco != 6 && loco != 12 {
			c.o.spans = append(c.o.spans, span{start + 0x0D4, start + 0x0D8, levelDecoded}) // aim pitch, except dead / rappel (H-720)
		}
	}
	if !c.bad && h == playerBlockHashY11S4 && sz == 722 && hasTwoSub && n1 == 698 && n2 == 16 {
		for _, f := range playerBlockFieldsY11S4 {
			w := f.Width
			if w == 0 {
				w = 4
			}
			c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + w, f.Level})
		}
		// Note: +0x2C2..+0x2D2 (16 B) is all-zero in every sampled season -> stays levelFramed.
		markValueFields(c, start, 0x060, playerBlockValueFieldsY11S4)
		markValueFields(c, start, 0x060, playerBlockBytesY11S4)
		// The other bytes of three of these words never change (208 rounds).
		c.constAt(start+0x1F1, 0, 0, 0)
		c.constAt(start+0x235, 0, 0, 0)
		c.constAt(start+0x1E0, 0)
		c.constAt(start+0x1E2, 0, 0)
	} else if !c.bad && h == playerBlockHashY11S3 && sz == 718 && hasTwoSub && n1 == 694 && n2 == 16 {
		for _, f := range playerBlockFieldsY11S3 {
			c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + 4, f.Level}) // H-401
		}
		c.o.spans = append(c.o.spans,
			span{start + 88, start + 89, levelProbable},   // shield in hand (H-435)
			span{start + 520, start + 521, levelProbable}, // has been on rappel (H-429)
			span{start + 532, start + 533, levelProbable}) // same
		markValueFields(c, start, 60, playerBlockValueFieldsY11S3)
		markY11S3Pass6(c, start)
		if loco := binary.LittleEndian.Uint32(c.b[start+60:]); loco != 6 && loco != 12 {
			c.o.spans = append(c.o.spans, span{start + 220, start + 224, levelDecoded}) // aim pitch, except dead / rappel (H-401, H-720)
		}
	} else if !c.bad && h == format.PlayerBlockHashY10S3 && sz == 701 && hasTwoSub && n1 == 677 && n2 == 16 {
		for _, f := range playerBlockFieldsY10S3 {
			c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + 4, f.Level}) // H-453
		}
		if binary.LittleEndian.Uint32(c.b[start+92:]) == 0 {
			c.o.spans = append(c.o.spans, span{start + 212, start + 216, levelDecoded}) // aim pitch, only when loco = 0 (H-453)
		}
	} else if !c.bad && h == format.PlayerBlockHashY9S2 && sz == 1001 && hasTwoSub && n1 == 953 && n2 == 40 {
		for _, f := range playerBlockFieldsY9S2 {
			c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + 4, f.Level}) // H-454
		}
		if binary.LittleEndian.Uint32(c.b[start+680:]) == 0 {
			c.o.spans = append(c.o.spans, span{start + 588, start + 592, levelDecoded}) // aim pitch, only when loco = 0 (H-454)
		}
	} else if !c.bad && h != playerBlockHash && h != playerBlockHashY11S3 && h != playerBlockHashY11S4 {
		if sc, ok := format.AnimSchemas[h]; ok && l == int(sc.Len1) && binary.LittleEndian.Uint32(c.b[start:]) == uint32(sc.Len2) {
			c.o.spans = append(c.o.spans,
				span{start, start + 2, levelProbable},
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
	if pb, ok := preY10PlayerBlocks[h]; ok && !c.bad && sz == pb.Size && binary.LittleEndian.Uint32(c.b[start:]) == uint32(pb.N1) {
		for _, f := range pb.Fields {
			c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + 4, f.Level}) // H-527
		}
	}
	if !c.bad && h == weaponBlockHash && sz == 72 && hasTwoSub && n1 == 16 && n2 == 48 {
		c.o.spans = append(c.o.spans,
			span{start + 4, start + 12, levelProbable},  // state + duration (H-741)
			span{start + 24, start + 72, levelProbable}, // 6 x u64 ids, held weapon only (H-747)
		)
		markValueFields(c, start, -1, []valueField{{Off: 4, Vals: weaponStateDecoded, Name: "weapon state (H-740)"}})
		markWeaponTuple(c, start+24) // H-860
		if c.listsChecked {
			if weaponNominalState(binary.LittleEndian.Uint32(c.b[start+4:])) {
				c.o.spans = append(c.o.spans, span{start + 8, start + 12, levelDecoded}) // nominal state duration (H-1201)
			}
			markStowedWeapon(c, start+24, weaponClipless) // H-1200
		}
	}
	if !c.bad && h == weaponBlockHashY11S4 && sz == 88 && hasTwoSub && n1 == 32 && n2 == 48 {
		c.o.spans = append(c.o.spans,
			span{start + 4, start + 8, levelDecoded},    // weapon state (0 idle, 4<->5 fire 99.95%)
			span{start + 40, start + 88, levelProbable}, // 6 x u64 animation clip UIDs (84.99% catalog)
		)
		y11s3 := c.code >= format.CodeY11S3 && c.code < format.CodeY11S4
		if !y11s3 {
			c.o.spans = append(c.o.spans,
				span{start + 24, start + 28, levelDecoded},  // normalized progress (bit-exact w/ Player +0x280 99.98%)
				span{start + 28, start + 32, levelProbable}, // reload cut short with the magazine out (H-1742)
				span{start + 32, start + 36, levelProbable}, // nominal duration of the last reload, s (H-1740)
			)
			if c.code >= format.CodeY11S4 {
				if binary.LittleEndian.Uint32(c.b[start+28:]) == 0 {
					c.o.spans = append(c.o.spans, span{start + 28, start + 32, levelDecoded}) // none (H-1742)
				}
				if binary.LittleEndian.Uint32(c.b[start+32:]) == 0 {
					c.o.spans = append(c.o.spans, span{start + 32, start + 36, levelDecoded}) // not reloaded (H-1740)
				}
				markStowedWeapon(c, start+40, weaponCliplessY11S4) // H-1739
			}
		}
		markWeaponTuple(c, start+40) // H-860
		if y11s3 {
			// +0x018 only copies the player progress word (H-1360), so it
			// has no truth of its own: probable. +0x01C is the retained
			// reload duration, 0 when there is none (H-1340, H-1341);
			// +0x020 is left framed (non-zero on 0.3 to 0.6 % of the blocks).
			c.o.spans = append(c.o.spans, span{start + 24, start + 28, levelProbable})
			if binary.LittleEndian.Uint32(c.b[start+28:]) == 0 {
				c.o.spans = append(c.o.spans, span{start + 28, start + 32, levelDecoded})
			} else {
				c.o.spans = append(c.o.spans, span{start + 28, start + 32, levelProbable})
			}
			// +0x008, +0x00C and +0x010 are 0 on every Y11S3 block; the
			// state duration is at +0x014 (H-1201, H-1202).
			c.constAt(start+8, 0, 0, 0, 0)
			c.constAt(start+12, 0, 0, 0, 0)
			c.constAt(start+16, 0, 0, 0, 0)
			if weaponNominalState(binary.LittleEndian.Uint32(c.b[start+4:])) {
				c.o.spans = append(c.o.spans, span{start + 20, start + 24, levelDecoded}) // nominal state duration (H-1201)
			}
			markStowedWeapon(c, start+40, weaponCliplessY11S3) // H-1200
		} else {
			// Y11S4: nominal duration of the state in progress (H-1857).
			nominal := c.y11s4() && weaponNominalState(binary.LittleEndian.Uint32(c.b[start+4:]))
			lv := levelProbable
			if nominal {
				lv = levelDecoded
			}
			c.o.spans = append(c.o.spans, span{start + 12, start + 16, lv})
		}
	}
	if !c.bad && h == 0xF288B395 && sz == 24 && hasTwoSub && n1 == 8 && n2 == 8 {
		c.o.spans = append(c.o.spans,
			span{start + 8, start + 12, levelProbable}, // normalized progress [0, 1]
			span{start + 16, start + 24, levelDecoded}, // prop animation clip UID (62/62 catalog hits)
		)
	}
	if !c.bad && h != playerBlockHash && h != playerBlockHashY11S3 && h != playerBlockHashY11S4 && h != weaponBlockHash && h != weaponBlockHashY11S4 && sz >= 8 {
		// Universal AnvilNext two-subblock anim-graph framing (H-238, H-442):
		// [u32 sub1_len][sub1 vars][u32 sub2_len][sub2 = (sub2_len/8) x u64 asset slots].
		bodyLen := sz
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
				case 0xADC7574D: // Y10S3 weapon block (H-473)
					if s1 == 20 {
						c.o.spans = append(c.o.spans,
							span{start + 4, start + 8, levelProbable},   // weapon state (reload 2/3/7/9, fire 4/5)
							span{start + 12, start + 16, levelProbable}, // state duration s
						)
					}
				case 0xE43A66D2, 0x65264652, 0x34B5CEA2: // weapon block: Y9S2 (H-473), Y7S4-Y8S2, Y8S4-Y9S1 (H-618)
					if s1 == 24 || (s1 == 32 && h != 0xE43A66D2) {
						c.o.spans = append(c.o.spans,
							span{start + 4, start + 8, levelProbable},  // state duration s
							span{start + 8, start + 12, levelProbable}, // weapon state (reload 2/3/7, fire 4/5)
						)
					}
				case 0x758D6336: // deployable/gadget timer block
					if s1 >= 8 {
						c.o.spans = append(c.o.spans, span{start + 4, start + 12, levelProbable}) // 60 Hz step timer + state/progress
					}
				}
			}
		}
	}
	if !c.bad {
		scoreBlockConsts(c, h, start, sz)
		scoreOpZero(c, h, start, sz)
	}
}

// gPacketProps reads the P-packet S&0x08 property list:
// [u8 n] n x [hash u32][typ u32][value: typ 0 = 1 B bool, 1 = 4 B f32, 2 = 4 B u32].
func gPacketProps(c *cur) {
	n := c.u8()
	c.markBack(c.p-1, structLevel) // property count
	for i := 0; i < n && !c.bad; i++ {
		h := c.u32()
		typ := c.u32()
		if typ <= 2 {
			c.markBack(c.p-4, structLevel) // value type
		}
		// Property id: each known hash carries one value type (H-621).
		if (h == pPacketS8BoolHash && typ == 0) || (h == cameraItemHash && typ == 1) || (h == pPacketS8EnumHash && typ == 2) {
			c.markAt(c.p-8, c.p-4, levelProbable)
		}
		switch typ {
		case 0:
			v := c.u8()
			if c.bad || v > 1 {
				c.bad = true
				return
			}
			if h == pPacketS8BoolHash {
				c.markBack(c.p-1, levelProbable)
			}
		case 1:
			if !c.need(4) {
				return
			}
			fv := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
			if !isFiniteF32(fv) {
				c.bad = true
				return
			}
			if h == cameraItemHash {
				// Aim pitch rate -(pitch(n) - pitch(n-1)) / frame time, deg/s,
				// whole word (-0.0 = aim still): decoded where checked (H-1020).
				if c.listsChecked {
					c.take(4, levelDecoded)
				} else {
					c.take(4, levelProbable)
				}
			} else {
				c.take(4, levelFramed)
			}
		case 2:
			if h == pPacketS8EnumHash {
				c.take(4, levelProbable)
			} else {
				c.take(4, levelFramed)
			}
		default:
			c.bad = true
			return
		}
	}
}

// markRealBlast parses a static-entity multi-group RealBlast destruction update
// starting at archetype offset archOff ([0xFE857360][body]) when no SPAWN chain
// was recorded (supports both 105 B Y11S4 and 104 B Y8S1-Y11S3 headers, H-402).
func markRealBlast(c *cur, archOff, end int) bool {
	pay := c.b[archOff:end]
	rb, ok := format.DecodeRealBlast(pay)
	if !ok {
		return false
	}
	hdrExtra := rb.HeaderSize - 104
	for _, off := range [3]int{5, 42, 8} {
		if off+5 > len(pay) {
			continue
		}
		groups := int(binary.LittleEndian.Uint32(pay[off:]))
		if groups <= 0 || groups >= 512 {
			continue
		}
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
				spans = append(spans, span{archOff + at, archOff + at + 1, levelDecoded})
				at++
				continue
			}
			if op > 3 || at+109+hdrExtra > len(pay) {
				ok = false
				break
			}
			s := at + 101
			if hdrExtra == 1 && pay[s+4] != 0 {
				ok = false
				break
			}
			n := int(binary.LittleEndian.Uint32(pay[s+4+hdrExtra:]))
			base := s + 8 + hdrExtra
			if n < 0 || n > 1024 || base+n*40 > len(pay) {
				ok = false
				break
			}
			spans = append(spans,
				span{archOff + s - 52, archOff + s - 44, levelDecoded},
				span{archOff + s - 36, archOff + s, levelDecoded},
			)
			for k := 0; k < n; k++ {
				hb := archOff + base + k*40
				spans = append(spans,
					span{hb, hb + 28, levelDecoded},
					span{hb + 32, hb + 40, levelDecoded},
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
	return false
}

// gPolyline reads component 0xEB0B476D ([u32 n] n x (XYZ f32, w f32)).
// H-404 (Pass B): w == 3 is verified operator harness (med 0.813 m vs 11.27 m control).
func gPolyline(c *cur) {
	n := int(c.u32())
	if c.bad || n == 0 || n > 128 {
		c.bad = true
		return
	}
	c.markBack(c.p-4, structLevel) // vertex count (H-452)
	for i := 0; i < n && !c.bad; i++ {
		if !c.need(16) {
			return
		}
		x := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
		y := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+4:]))
		z := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+8:]))
		w := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+12:]))
		if !isFiniteF32(x) || !isFiniteF32(y) || !isFiniteF32(z) || !isFiniteF32(w) {
			c.bad = true
			return
		}
		if w == 3 {
			c.take(12, levelDecoded) // operator harness vertex (Pass B validated)
			c.take(4, levelDecoded)
		} else if c.listsChecked && (w == 0 || w == 1) {
			// w = 1: top point of the rope above the pawn (H-1021); w = 0:
			// anchor at the start of the rappel (H-1022).
			c.take(16, levelDecoded)
		} else if c.y11s4() && w == 0 {
			c.take(16, levelDecoded) // anchor at the start of the rappel (H-1864)
		} else if (c.listsChecked || c.y11s4()) && (w == 2 || w == 4) {
			// End of the rappel (H-1022, H-1864): the XYZ is 0 on every such vertex.
			c.takeZero(12)
			c.take(4, levelDecoded)
		} else if w == 0 || w == 1 || w == 2 || w == 4 {
			c.take(12, levelProbable)
			c.take(4, levelProbable)
		} else {
			c.take(12, levelProbable)
			c.take(4, levelFramed)
		}
	}
}

type playerDMode int

const (
	playerModeY11S1 playerDMode = iota
	playerModeY11S2
	playerModeY11S4
	playerModeY10S3 // format.PlayerDY10S3 (H-451)
	playerModeY9S2  // format.PlayerDY9S2 (H-451)
)

// gPlayerD reads component 0xDDA8C5A6 (player D group, H-208, H-235, H-500).
func gPlayerD(c *cur, mode playerDMode) {
	defer func() { c.cenSub = 0 }()
	mask := c.u32()
	c.markBack(c.p-4, structLevel) // field mask (H-208)
	order := playerDOrder
	szMap := playerDBitSize
	listBit, speedBit, historyBit := 19, 20, -1
	stanceBit, leanBit, dmgBit := 15, 16, 10
	aimCopyBit := -1
	// Pass entity-4 (H-1023, H-1024): hit timer and hit amplitude bits.
	timerBit, ampBit := -1, -1
	p4 := pass4DMode(c.code, mode)
	if p4 && mode == playerModeY11S1 {
		timerBit, ampBit = 8, 7
	} else if p4 {
		timerBit, ampBit = 7, 6
	}
	switch mode {
	case playerModeY10S3, playerModeY9S2:
		ly := format.PlayerDY10S3
		if mode == playerModeY9S2 {
			ly = format.PlayerDY9S2
			dmgBit = -1 // health <= 0 not seen on dead Y9S2 blocks
		}
		order, szMap = ly.Order, ly.Size
		listBit, speedBit, historyBit = ly.ListBit, ly.SpeedBit, ly.HistoryBit
		aimCopyBit = 2 // stance, lean (and Y10S3 health): checked on the player block (H-453, H-454)
	case playerModeY11S4:
		order = playerDOrderY11S4
		szMap = playerDBitSizeY11S4
		listBit, speedBit = 18, 19
		stanceBit, leanBit, dmgBit = 14, 15, 9
	case playerModeY11S2:
		order = playerDOrderY11S2
		szMap = playerDBitSizeY11S4
		listBit, speedBit = 18, 19
		stanceBit, leanBit, dmgBit = 14, 15, 9
	}
	for _, bit := range order {
		if mask>>uint(bit)&1 == 0 {
			continue
		}
		mask &^= 1 << uint(bit)
		c.cenSub = uint32(mode)<<8 | uint32(bit)
		switch bit {
		case 0:
			n := c.u16()
			if c.bad || n > (c.e-c.p)/8 {
				c.bad = true
				return
			}
			c.markBack(c.p-2, structLevel) // ref count
			c.take(8*n, levelProbable)     // associated entity refs
		case 1:
			c.take(16, levelDecoded) // aim quaternion (H-209)
		case aimCopyBit:
			c.take(16, levelProbable) // same rotation as the bit 1 aim quaternion (H-454)
		case historyBit:
			gHistoryList(c, 4)
		case 5:
			c.take(8, levelProbable) // observed entity ref (389/396 = 98.23% Controller match)
		case timerBit:
			c.take(4, levelDecoded) // 2.5 - seconds since the last damage taken, floor 0 (H-1023)
		case ampBit:
			c.take(4, levelDecoded) // 0.25 * 0.99^(240 t) since the last damage taken (H-1024)
		case dmgBit:
			c.take(4, levelProbable) // health ratio f32 (exact int(f0*MaxHP) 1,688/1,688)
			c.take(20, levelFramed)
		case stanceBit:
			c.take(1, levelProbable) // discrete stance (98.67% match vs P+01C)
		case leanBit:
			c.take(1, levelProbable) // discrete lean (96.87% match vs P+094)
		case listBit:
			nU := c.u32()
			if c.bad || nU > uint32((c.e-c.p)/8) {
				c.bad = true
				return
			}
			c.markBack(c.p-4, structLevel) // item count
			n := int(nU)
			for j := 0; j < n && !c.bad; j++ {
				h := c.u32()
				if h == rtpcPawnList18 {
					c.markBack(c.p-4, levelDecoded) // gp_f_mobility (armor, 490/490 = 100% HUD MaxHP)
					c.take(4, levelDecoded)
				} else if h == rtpcPawnShield {
					c.markBack(c.p-4, levelProbable) // gp_f_shield (20r/6m)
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
			if p4 {
				c.take(4, levelConstant) // 0xA644FE30 on every value (H-1025)
				c.take(4, levelDecoded)  // 3D pawn speed over one frame, m/s (H-1025)
			} else {
				c.take(4, levelProbable) // 0xA644FE30 gp_f_characterspeed
				c.take(4, levelProbable)
			}
		default:
			c.take(szMap[bit], levelFramed)
		}
		if c.bad {
			return
		}
	}
	if mask != 0 {
		c.bad = true
		return
	}
	n := c.u8()
	c.markBack(c.p-1, structLevel) // tail length
	c.take(n, levelFramed)
}

// gHistoryList reads [n u16 or u32 (width)] n history items [type u8][24 or 64 B] (Y9S2 player D bit
// 7, Y10S3 pawn bit 0x20, H-451; format.HistoryItemLen). Each item starts with
// a native vtable pointer of the game process: the words are memory, not data.
func gHistoryList(c *cur, width int) {
	var n int
	if width == 2 {
		n = c.u16()
	} else {
		n = int(c.u32())
	}
	c.markBack(c.p-width, structLevel) // item count
	if c.bad || n < 0 || n > (c.e-c.p)/25 {
		c.bad = true
		return
	}
	for i := 0; i < n && !c.bad; i++ {
		t := c.u8()
		sz, ok := format.HistoryItemLen(byte(t))
		if c.bad || !ok {
			c.bad = true
			return
		}
		c.markBack(c.p-1, structLevel) // item type: payload length
		c.take(sz, levelFramed)
	}
}

// gD266 reads component 0xF8017953 (weapon D group, H-212, H-229, H-236, H-500).
func gD266(c *cur, y11s3Plus bool) { gD266Tags(c, y11s3Plus, false) }

// gD266Tags reads the weapon D tag list; short0A selects the Y9S2 tag 0x0A
// value [fl u16][sub u32][f32] (+ 8 B when sub = 8), 4 bytes shorter than
// later seasons (H-456).
func gD266Tags(c *cur, y11s3Plus, short0A bool) {
	defer func() { c.cenSub = 0 }()
	n := c.u8()
	c.markBack(c.p-1, structLevel) // tag count (H-212)
	tagMap := class266DTag
	if y11s3Plus {
		tagMap = class266DTagY11S4
	}
	for i := 0; i < n && !c.bad; i++ {
		tag := byte(c.u8())
		if _, ok := tagMap[tag]; ok {
			c.markBack(c.p-1, structLevel) // tag: value layout (H-212)
		}
		c.cenSub = uint32(tag)
		switch tag {
		case 0x02:
			fl := c.u16()
			if !c.bad && fl&0x1000 != 0 {
				c.take(32, levelFramed)
			}
		case 0x06:
			sz := tagMap[tag]
			c.takeZero(2)            // u16 0 on 102 540 / 102 540 values (H-600)
			c.take(12, levelDecoded) // shot origin XYZ (H-337, H-236 Pass B)
			c.takeConstU32(f32One)   // w of the origin: f32 1.0 on every value (H-600)
			c.take(12, levelDecoded) // unit direction (98.76% unit norm, 96.64% FX match)
			c.takeZero(4)            // w of the direction: f32 0.0 on every value (H-600)
			c.take(4, levelDecoded)  // +34 range (m)
			c.take(4, levelDecoded)  // +38 impact distance (m, 0.253 m vs Decal)
			if sz >= 43 {
				c.take(1, levelFramed) // +42 one byte, open
				c.takeZero(sz - 43)    // zero on every value (H-600)
			} else {
				c.take(sz-42, levelFramed)
			}
		case 0x08:
			c.takeConst(0x00, 0x02) // u16 0x0200 on 29 098 / 29 098 values (H-600)
			if !c.need(4) {
				return
			}
			fv := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
			if !isFiniteF32(fv) {
				c.bad = true
				return
			}
			c.take(4, levelFramed)
		case 0x0A:
			fl := c.u16()
			if short0A {
				if c.bad || fl&0x1000 != 0 {
					c.bad = true
					return
				}
				sub := c.u32()
				c.markBack(c.p-4, structLevel) // sub-type: 8 adds 8 bytes
				c.take(4, levelFramed)
				if !c.bad && sub == 8 {
					c.take(8, levelFramed)
				}
				continue
			}
			if !c.bad && fl&0x1000 != 0 {
				c.take(32, levelFramed)
			}
			sub := c.u32()
			c.markBack(c.p-4, structLevel) // sub-type: 8 adds 8 bytes (H-452, as the Y9S2 form)
			c.take(4, levelFramed)
			c.take(4, levelProbable) // shot cycle interval f32 (matches WeaponBlock +0x0C, H-441)
			if !c.bad && sub == 8 {
				c.takeConstU32(f32One) // f32 1.0 on 444 / 444 (H-600)
				c.take(4, levelFramed)
			}
		case 0x04:
			if c.need(6) && c.b[c.p] == 0 && c.b[c.p+1] <= 1 {
				fv := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+2:]))
				if !math.IsNaN(float64(fv)) && fv >= 0 && fv <= 1 {
					c.takeZero(1) // u8 0: required above (H-441)
					if c.listsChecked {
						c.take(1, levelDecoded)  // 1 = the carrier aims (IsAiming, H-1026)
						c.take(4, levelProbable) // aim fraction 0..1 (H-1026)
					} else if c.y11s4() {
						// The aim fraction is checked at its two ends: 0 not
						// aiming, 1 aim established (H-1858).
						c.take(1, levelDecoded)
						if fv == 0 || fv == 1 {
							c.take(4, levelDecoded)
						} else {
							c.take(4, levelProbable)
						}
					} else {
						c.take(5, levelProbable) // active flag + blend 0..1 (H-441)
					}
					continue
				}
			}
			c.take(6, levelFramed)
		case 0x09:
			sz := tagMap[tag]
			c.takeZero(2)            // u16 0 on every value (H-600)
			c.take(8, levelProbable) // target/carrier entity ref8 (H-441)
			c.takeZero(sz - 10)      // zero on every value (H-600)
		default:
			sz, ok := tagMap[tag]
			if !ok {
				c.bad = true
				return
			}
			if sz == 2 {
				// [u16]: the high byte is 0 on 1 375 978 / 1 375 978 values
				// (H-600). Tag 0x03 low byte 0x10 / 0 = weapon active, as
				// the tag 0x04 active flag of the same record (H-611).
				// Where checked, bit 4 = aim established (H-1027): the
				// byte is decoded when its other bits are 0.
				lv := levelIf(tag == 0x03 && (c.b[c.p] == 0 || c.b[c.p] == 0x10), levelProbable)
				if lv != levelFramed && c.listsChecked {
					lv = levelDecoded
				}
				// Y11S4: 0 = does not aim. 0x10 is on 99.7 % of the values,
				// as often as the carrier aims: probable (H-1859).
				if tag == 0x03 && c.y11s4() && c.b[c.p] == 0 {
					lv = levelDecoded
				}
				c.take(1, lv)
				c.takeZero(1)
			} else {
				c.take(sz, levelFramed)
			}
		}
	}
}

// gSpawn reads a SPAWN body (H-210, validated): supports both modern Y10S4+
// layout and Y9S4-Y10S3 (extra 4 zero bytes before quat).
func (s *scanner) gSpawn(c *cur, in62 bool) {
	if s.updEra == format.UpdateEraY9S2 {
		c.try(true,
			func() { gSpawnLayoutY9S2(c, in62) },
			func() { gSpawnLayout(c, in62, false) },
			func() { gSpawnLayout(c, in62, true) },
		)
		return
	}
	c.try(true,
		func() { gSpawnLayout(c, in62, false) },
		func() { gSpawnLayout(c, in62, true) },
	)
}

// gSpawnLayoutY9S2 reads a Y9S2 SPAWN (0x61) or static object (0x62) body
// (H-471): [ref u64][u32 0][u32 id][XYZ][quaternion][u8][parent u64]
// [n u32][n x class hash][asset u64][u32][m u32][m x 16 B][16 B]; the 0x62
// body has no transform group after it and id 0.
func gSpawnLayoutY9S2(c *cur, in62 bool) {
	lv := levelDecoded
	if in62 {
		lv = levelProbable
	}
	c.take(8, lv)          // echo of the entity ref
	c.take(4, lv)          // always 0
	c.take(4, levelFramed) // u32 id: distinct per SPAWN of a round, 0 in 0x62 bodies
	c.take(12, lv)         // position
	if !c.need(16) {
		return
	}
	c.take(16, levelIf(isUnitQuatBytes(c.b[c.p:c.p+16]), lv)) // orientation
	c.take(1, levelFramed)
	c.take(8, levelProbable) // parent ref (0 or F0)
	n := int(c.u32())
	if c.bad || n < 0 || n > 32 {
		c.bad = true
		return
	}
	c.markBack(c.p-4, structLevel) // class hash count
	c.take(4*n, levelFramed)       // class hash chain
	c.take(8, levelProbable)       // asset id
	c.take(4, levelFramed)
	m := int(c.u32())
	if c.bad || m < 0 || m > 256 {
		c.bad = true
		return
	}
	c.markBack(c.p-4, structLevel) // slot count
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
	c.take(16, levelFramed)
}

func gSpawnLayout(c *cur, in62, legacyQuatPad bool) {
	lv := levelDecoded
	if in62 {
		lv = levelProbable
	}
	c.take(8, lv)  // echo of the entity ref
	c.take(4, lv)  // always 0
	c.take(12, lv) // position
	if legacyQuatPad {
		c.take(4, levelFramed)
	}
	c.take(16, lv) // orientation
	c.take(1, levelFramed)
	c.take(8, levelProbable) // parent ref (0 or F0)
	n := int(c.u32())
	if c.bad || n < 0 || n > 32 {
		c.bad = true
		return
	}
	c.take(4*n, levelFramed) // class hash chain
	if c.need(8) {
		if u, ok := format.LookupUID(binary.LittleEndian.Uint64(c.b[c.p:])); ok && (u.Type == "Weapon" || u.Type == "Gadget") {
			c.take(8, levelDecoded) // asset id = UID of a named weapon or gadget (H-1101, H-1103)
		} else {
			c.take(8, levelProbable) // asset id
		}
	}
	c.take(4, levelFramed)
	m := int(c.u32())
	if c.bad || m < 0 || m > 256 {
		c.bad = true
		return
	}
	for i := 0; i < m && !c.bad; i++ {
		if !c.need(16) {
			return
		}
		key := binary.LittleEndian.Uint32(c.b[c.p+8:])
		if want, ok := spawnPairUIDType[key]; ok && binary.LittleEndian.Uint32(c.b[c.p+12:]) == 0 {
			if u, ok := format.LookupUID(binary.LittleEndian.Uint64(c.b[c.p:])); ok && u.Type == want {
				c.take(16, levelDecoded) // [object UID u64][slot hash][category 0] (H-1102)
				continue
			}
		}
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

// markValueFields marks decoded the words of fs whose value is in their set.
// locoOff is the offset of the block's locomotion word, read for the fields
// with a LocoIn / LocoNot condition (-1: the block has none).
func markValueFields(c *cur, start, locoOff int, fs []valueField) {
	for _, f := range fs {
		if len(f.LocoIn) > 0 || len(f.LocoNot) > 0 {
			if locoOff < 0 {
				continue
			}
			loco := binary.LittleEndian.Uint32(c.b[start+locoOff:])
			if len(f.LocoIn) > 0 && !inU32(loco, f.LocoIn) {
				continue
			}
			if inU32(loco, f.LocoNot) {
				continue
			}
		}
		v, w := binary.LittleEndian.Uint32(c.b[start+f.Off:]), 4
		if f.Byte {
			v, w = uint32(c.b[start+f.Off]), 1
		}
		if f.Any || (f.NonZero && v != 0) || inU32(v, f.Vals) ||
			(f.Min > 0 && math.Float32frombits(v) >= f.Min) ||
			(inU32(v, f.ValsIfZero) && c.b[start+f.ZeroAt] == 0 &&
				(!f.ZeroWord || binary.LittleEndian.Uint32(c.b[start+f.ZeroAt:]) == 0)) ||
			(locoOff >= 0 && inU32(v, f.ValsIfLoco) &&
				inU32(binary.LittleEndian.Uint32(c.b[start+locoOff:]), f.LocoOf)) {
			c.o.spans = append(c.o.spans, span{start + f.Off, start + f.Off + w, levelDecoded})
		}
	}
}

// inU32 reports whether v is in vs.
func inU32(v uint32, vs []uint32) bool {
	for _, w := range vs {
		if v == w {
			return true
		}
	}
	return false
}

// pass4DMode reports whether a Player D mode is the one the pass entity-4
// words were checked in for a file of this header code: the Y11S1 mode on
// Y10S4-Y11S1 files, the shifted Y11S2 / Y11S4 modes (same bits 6, 7 and
// 19) on Y11S3 files.
func pass4DMode(code int, mode playerDMode) bool {
	switch mode {
	case playerModeY11S1:
		return code >= format.CodeY10S4 && code < format.CodeY11S2
	case playerModeY11S2, playerModeY11S4:
		return code >= format.CodeY11S3 && code < format.CodeY11S4
	}
	return false
}

// listsCheckedCode reports whether a header code falls in the seasons where
// the Lists L frame flag and the Gun3rd interaction position were checked
// against the Transform (H-760, H-761): Y10S4-Y11S1 (player block 0x42D554AB)
// and Y11S3.
func listsCheckedCode(code int) bool {
	return (code >= format.CodeY10S4 && code < format.CodeY11S2) ||
		(code >= format.CodeY11S3 && code < format.CodeY11S4)
}

// markWeaponTuple marks decoded the 6 x u64 of a weapon block when they are
// not all zero: the tuple is fixed by the weapon (one tuple per killfeed
// weapon name, the same for every operator; H-860, H-861). All zero = the
// weapon is not the one in hand (H-747).
func markWeaponTuple(c *cur, a int) {
	if allZero(c.b[a : a+48]) {
		return
	}
	c.o.spans = append(c.o.spans, span{a, a + 48, levelDecoded})
}

// markStowedWeapon marks decoded the 6 x u64 of a weapon block when they are
// all zero and the weapon model (c.cls, the SPAWN asset id of the weapon
// entity) is not one of the models whose tuple is zero in hand too: the
// weapon is stowed, not the one in hand (H-1200).
func markStowedWeapon(c *cur, a int, clipless map[uint64]bool) {
	if allZero(c.b[a:a+48]) && !clipless[c.cls] {
		c.o.spans = append(c.o.spans, span{a, a + 48, levelDecoded})
	}
}

// weaponNominalState: weapon states whose duration word is the nominal
// duration of the state, never exceeded (H-1201).
func weaponNominalState(v uint32) bool {
	switch v {
	case 4, 5, 6, 12, 13, 33:
		return true
	}
	return false
}

func allZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

// y11s3ProgressOffset returns the offset (after the hash) of the weapon
// action progress word of a Y11S3 player block: +0x280 in the builds up to
// 9918362, +0x284 from 9950954 (H-1360). For a build between the two, or an
// unknown one, it is the one of the two words that holds a normal float in
// this block; ok is false when that does not single out one of them.
func y11s3ProgressOffset(code int, b []byte) (off int, ok bool) {
	switch {
	case code >= format.CodeY11S3 && code <= 9918362:
		return 0x280, true
	case code >= 9950954:
		return 0x284, true
	}
	normal := func(v uint32) bool { e := v >> 23 & 0xFF; return e != 0 && e != 0xFF }
	n0, n1 := normal(binary.LittleEndian.Uint32(b[0x280:])), normal(binary.LittleEndian.Uint32(b[0x284:]))
	switch {
	case n0 && !n1:
		return 0x280, true
	case n1 && !n0:
		return 0x284, true
	}
	return 0, false
}

// markY11S3Pass6 marks the Y11S3 player block words of pass entity-6 that
// the value table cannot express (H-1360, H-1362, H-1363); b is the block
// body at start. H-1361 and H-1364 bytes are left framed on purpose.
func markY11S3Pass6(c *cur, start int) {
	b := c.b[start : start+718]
	loco := binary.LittleEndian.Uint32(b[60:])
	hands := binary.LittleEndian.Uint32(b[112:])
	off, ok := y11s3ProgressOffset(c.code, b)
	switch {
	case !ok:
		// Cannot tell which of the two words is the progress: the former
		// level of +644 stays.
		c.o.spans = append(c.o.spans, span{start + 644, start + 648, levelProbable})
	case loco == 6:
		// The word keeps its last value after the death: framed.
	default:
		v := binary.LittleEndian.Uint32(b[off:])
		lv := levelProbable
		if v == 0 || hands == 4 || hands == 9 {
			lv = levelDecoded
		}
		c.o.spans = append(c.o.spans, span{start + off, start + off + 4, lv})
	}
	if b[0x12C] <= 1 {
		c.o.spans = append(c.o.spans, span{start + 0x12C, start + 0x12D, levelProbable}) // hit received pulse (H-1362)
	}
	c.constAt(start+0x014, 0)
	c.constAt(start+0x0D8, 0)
	c.constAt(start+0x1CC, 0)
	c.constAt(start+0x0E8, 1)
	c.constAt(start+0x1DC, 0, 0)
}
