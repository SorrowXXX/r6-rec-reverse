package main

import (
	"encoding/binary"
	"math"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// ---- HUDChannel 0x0BDD8FA9: property operation stream and its prelude block ----
//
//	payload = [u8 K=4] K x channel                       (H-301, validated)
//	channel = [u32 len] lots                               (0: class 0x09E48417, 1: 0x79366538 killfeed,
//	lot     = 18 [ref8 root] [u32 class] [u32 n] n x op     2: always empty, 3: 0x1A2BABC1)
//	op      = 22 hash u8len val | 23 ref8 hash u8len val   (H-302, validated)
//	        | 1A hash ref8 hash2 | 1B ref8 hash ref8 hash2 (hash2 = class of the target, H-305)
//	        | 26 hash u32idx u8len val | 1E hash u32idx ref8 hash2 (arrays, H-304)
//
// The structural words (channel lengths, lot counts, opcodes, value lengths)
// decide how many bytes follow and are structLevel (H-569, as H-452); K (always
// 4) and the lot header byte (always 0x18) are constant and stay framed.
// Receivers, targets, classes and lot roots are decoded when they agree with
// the file's object graph (hud_graph.go, H-569).
func (s *scanner) gOps(c *cur, region string) {
	k := c.u8()
	c.constAt(c.p-1, 4) // K = 4 channels in every payload (H-301, H-569)
	for i := 0; i < k && !c.bad; i++ {
		c.take(4, structLevel)
		if c.bad {
			return
		}
		l := int(binary.LittleEndian.Uint32(c.b[c.p-4:]))
		if !c.need(l) {
			return
		}
		end := c.p + l
		for c.p < end && !c.bad {
			s.gLot(c, end, region)
		}
		if c.p != end {
			c.bad = true
		}
	}
}

func (s *scanner) gLot(c *cur, end int, region string) {
	save := c.e
	c.e = end
	defer func() { c.e = save }()
	hdr := byte(c.u8())
	switch hdr {
	case 0x18:
		c.constAt(c.p-1, 0x18) // lot header byte: required (H-569)
	case 0x19:
		c.take(8, levelProbable) // explicit header receiver ref (H-406, H-561)
	default:
		c.bad = true
		return
	}
	// root ref8 (H-561: the view-model object the lot addresses, one per
	// channel, also the receiver of its 0x23/0x1B ops), class, n.
	c.take(8, levelProbable)
	c.take(8, levelFramed)
	if c.bad {
		return
	}
	root := binary.LittleEndian.Uint64(c.b[c.p-16:])
	cls := binary.LittleEndian.Uint32(c.b[c.p-8:])
	if classNames[cls] != "" {
		lv := levelProbable
		if classConfirmed[cls] {
			lv = levelDecoded // H-407, H-506 Pass B validated
		}
		c.o.spans = append(c.o.spans, span{c.p - 8, c.p - 4, lv})
	}
	if s.hud != nil && s.hud.rootOK(root, cls) {
		c.markAt(c.p-16, c.p-4, levelDecoded) // root and its class (H-569)
	}
	c.markAt(c.p-4, c.p, structLevel)
	n := int(binary.LittleEndian.Uint32(c.b[c.p-4:]))
	for i := 0; i < n && !c.bad; i++ {
		s.gOp(c, region)
	}
}

func (s *scanner) gOp(c *cur, region string) {
	start := c.p
	op := c.u8()
	var h uint32
	vlen := -1
	switch op {
	case 0x22:
		h = c.u32()
		vlen = c.u8()
	case 0x23:
		c.u64()
		h = c.u32()
		vlen = c.u8()
	case 0x26:
		h = c.u32()
		c.u32()
		vlen = c.u8()
	case 0x1A:
		h = c.u32()
		c.u64()
		c.u32()
	case 0x1B:
		c.u64()
		h = c.u32()
		c.u64()
		c.u32()
	case 0x1E:
		h = c.u32()
		c.u32()
		c.u64()
		c.u32()
	default:
		c.bad = true
		return
	}
	valStart := c.p
	if vlen >= 0 {
		c.take(vlen, levelFramed)
	}
	if c.bad {
		return
	}
	s.markOpGraph(c, start, op, vlen >= 0)
	if kh, ok := knownHashes[h]; ok {
		c.markBack(start, kh.Confidence)
		return
	}
	v := c.b[valStart:c.p]
	if vlen < 0 {
		v = c.b[valStart-12 : c.p] // ref8 + hash2
	}
	c.o.tlvs = append(c.o.tlvs, tlvHit{hash: h, length: vlen, value: v, region: region})
}

// ---- SoundChannel 0xD354FE63 (H-307, H-330, H-408, H-504 validated; H-309
// falsified as uninitialized padding) ------------------------------------------
//
//	payload = [u16 mask] ; for each bit i (increasing): [u16 n] n x record_i
func (s *scanner) gD354(c *cur, _ string) {
	c.try(true,
		func() { s.gD354Era(c, 56, 2, 11, 8) }, // Y9S4-Y11S4
		func() { s.gD354Era(c, 53, 2, 8, 4) },  // Y8S2-Y9S1
		func() { s.gD354Era(c, 37, 1, 8, 4) },  // Y8S1
		func() { s.gD354Era(c, 37, -1, 8, 4) }, // Y6S1 (V4): extension list ends with kn 0 (H-491)
	)
}

func (s *scanner) gD354Era(c *cur, l0Prefix, nOpts, l5Size, l6Size int) {
	mask := c.u16()
	if c.bad || mask&0xFF00 != 0 {
		c.bad = true
		return
	}
	c.markAt(c.p-2, c.p, structLevel) // list mask (H-571)
	for i := 0; i < 8 && !c.bad; i++ {
		if mask>>uint(i)&1 == 0 {
			continue
		}
		n := c.u16()
		c.markAt(c.p-2, c.p, structLevel) // record count (H-571)
		for k := 0; k < n && !c.bad; k++ {
			switch i {
			case 0:
				if l0Prefix == 56 {
					// Sound start (Y9S4-Y11S4): +0 emitter ref, +8 u32 0, +12 asset
					// id A, +20 A', +28/+32 u8 0x00 + 7 B uninitialized padding
					// (H-309 falsified, strictly levelFramed), +36 u32 AkPlayingID
					// (a, seq closed by List 7, H-330), +40 carrier ref, +48 category,
					// +52 flag, then 2 optional 38 B Wwise extension slots (kn <= 1).
					c.take(8, s.soundEmitterLevel(c, 36))
					c.takeZero(4) // u32 0 (H-620)
					c.take(16, levelProbable)
					c.takeZero(1)           // u8 0 (H-620)
					c.take(7, levelFramed)  // H-309 falsified: 7 B stale padding
					c.take(4, levelDecoded) // AkPlayingID (a, seq; validated by List 7)
					c.take(16, levelProbable)
					s.markSoundStartY11S4(c, c.p-56)
				} else if l0Prefix == 53 {
					// Sound start (Y8S2-Y9S3, H-560): the Y9S4 layout with a
					// 1-byte flag at +52. AkPlayingID +36 closed by List 7
					// (99.99 % vs 12 % for seq+1).
					c.take(8, s.soundEmitterLevel(c, 36))
					c.takeZero(4) // u32 0 (H-620)
					c.take(16, levelProbable)
					c.takeZero(1)           // u8 0 on 238 904 / 238 904 (H-309, H-600)
					c.take(7, levelFramed)  // stale padding, as in Y9S4+ (H-309)
					c.take(4, levelDecoded) // AkPlayingID (a, seq)
					c.take(13, levelProbable)
				} else {
					// Sound start (Y7S4-Y8S1, H-560): +0 emitter ref, +8 u32,
					// +12 asset id A (no A', no padding), +20 AkPlayingID,
					// +24 carrier ref, +32 category, +36 u8 flag. No List 7
					// in this era to check the id against.
					c.take(8, s.soundEmitterLevel(c, -1))
					c.takeZero(4) // u32 0 (H-620)
					c.take(l0Prefix-12, levelProbable)
				}
				// nOpts < 0 (Y6S1): slots repeat until a kn 0, which is
				// structure (the list end).
				for j := 0; (nOpts < 0 || j < nOpts) && !c.bad; j++ {
					kn := c.u8()
					if kn > 1 { // Fix B7: kn is strictly binary {0, 1} across 2.85M slots
						c.bad = true
						return
					}
					c.markAt(c.p-1, c.p, structLevel) // slot present (H-571); Y6S1 list end when kn = 0 (H-491)
					if nOpts < 0 && kn == 0 {
						break
					}
					if kn == 1 && !c.bad {
						kind := c.u8()
						c.markAt(c.p-1, c.p, structLevel) // 0xFF = empty slot (H-571)
						if kind != 0xFF {
							// 38 B Wwise extension slot (H-408 Pass B validated 99.934%):
							// +0 wwise_event_id, +4 pad, +8 max_dist_sq, +12 pad, +16 duration_sec, +20 rest.
							// Y6S1 has the same shape but no validation: probable.
							lv := levelDecoded
							if nOpts < 0 {
								lv = levelProbable
							}
							c.take(4, lv)          // Wwise HIRC event ID
							c.takeZero(4)          // pad: 0 on 5 725 / 5 725 slots (H-600)
							c.take(4, lv)          // max_dist_sq
							c.take(2, levelFramed) // pad/flags
							c.takeZero(2)          // high half: 0 on every slot (H-600)
							c.take(4, lv)          // authored duration_sec (H-408/H-504)
							c.take(7, levelFramed)
							c.takeZero(11) // 0 on every slot (H-600)
						}
					}
				}
			case 1: // [id8][x y z][u32]: entity emitter XYZ (H-336 validated for player pawns)
				if !c.need(24) {
					return
				}
				id := binary.LittleEndian.Uint64(c.b[c.p:])
				c.take(8, s.soundObjectLevel(id))
				if s.isPlayerRef(id) {
					c.take(12, levelDecoded)
				} else {
					c.take(12, s.soundPlaceLevel(1, c.p-8)) // H-1820..H-1835
				}
				c.take(4, levelFramed)
			case 2: // [id8][fx fy fz 0]: 3D unit forward vector (H-336 validated for player pawns)
				if !c.need(24) {
					return
				}
				id := binary.LittleEndian.Uint64(c.b[c.p:])
				c.take(8, s.soundObjectLevel(id))
				if s.isPlayerRef(id) {
					c.take(12, levelDecoded)
				} else {
					c.take(12, s.soundPlaceLevel(2, c.p-8)) // H-1820..H-1835
				}
				// w of the forward vector: 0.0 on every record, with the sign
				// bit set on 22 of 5 964 432 (a computed zero, H-567, H-600).
				if binary.LittleEndian.Uint32(c.b[c.p:])&0x7FFFFFFF == 0 {
					c.take(4, levelConstant)
				} else {
					c.take(4, levelFramed)
				}
			case 3: // [id8][group u32][val u32]: Wwise SetSwitch (H-341, H-504, H-509)
				if !c.need(16) {
					return
				}
				c.take(8, s.soundObjectLevel(binary.LittleEndian.Uint64(c.b[c.p:])))
				grp := c.u32()
				if lv, ok := soundSwitchGroups[grp]; ok {
					c.markBack(c.p-4, lv)
				}
				val := c.u32()
				if lv, ok := soundSwitchEnums[val]; ok {
					c.markBack(c.p-4, lv)
				}
				if s.codeVer >= format.CodeY11S4 && grp == switchWeaponType && soundWeaponTypesY11S4[val] {
					c.markBack(c.p-8, levelDecoded) // type of the weapon in hand (H-1788)
				}
			case 4: // [id8][param_hash u32][f32 val]: Wwise SetRTPCValue (H-341, H-504, H-509)
				if !c.need(16) {
					return
				}
				id := binary.LittleEndian.Uint64(c.b[c.p:])
				c.take(8, s.soundObjectLevel(id))
				h := c.u32()
				if lv, ok := soundRTPCs[h]; ok {
					// gp_f_mobility (0xDB16A235) is 100% Pass-B validated on direct player pawns.
					if h == rtpcPawnList18 && !s.isPlayerRef(id) {
						lv = levelProbable
					}
					c.markBack(c.p-4, lv)
					c.take(4, lv)
					if !c.bad && s.codeVer >= format.CodeY11S4 && soundRTPCDecodedY11S4(h, binary.LittleEndian.Uint32(c.b[c.p-4:])) {
						c.markBack(c.p-8, levelDecoded)
					}
				} else {
					c.take(4, levelFramed)
				}
			case 5: // [f32 param][u32 AkPlayingID][3B flags] (11 B Y9S4+, 8 B pre-Y9S4)
				if l5Size == 11 {
					c.take(4, levelFramed)
					c.take(4, levelDecoded)
					c.takeZero(3) // +8..+10: 0 on 1 880 / 1 880 (H-577)
				} else {
					// Pre-Y9S4: [f32 fade_time][u32 AkPlayingID] (H-560): the
					// id names an active List 0 sound on 98.8 % (Y8S2-Y9S3),
					// 69 % in Y7S4-Y8S1 (no List 7 era).
					c.take(8, levelProbable)
				}
			case 6: // localized-string id ...65 (8 B Y9S4+, 4 B pre-Y9S4)
				if l6Size == 8 {
					c.take(8, levelProbable)
				} else if l6Size == 4 {
					c.take(2, levelFramed)
					c.takeZero(2) // +2..+3: 0 on every record (H-577)
				} else {
					c.take(l6Size, levelFramed)
				}
			case 7: // [ref8][u32 AkPlayingID]: end of List 0 sound (H-330, 99.9996%)
				c.take(12, levelDecoded)
			default:
				c.take(d354Size[i], levelFramed)
			}
		}
	}
}

// ---- FXChannel 0x3D6AEEF5 (H-311, H-505 validated across all 4 seasonal eras) -
//
//	payload = [u8|u16 mask] ; bits in order 0,2,3,4,5,1,6,7: [u32 n] n x record
//	(plus Y8S1 headerless 7-list era: 7 unconditional u32-counted lists, 24 B L0)
//	list 7 record, by kind:
//	  1 (34) [01][u32 instance][u64 asset][ref8 r1][ref8 r2][u32][u8]        create
//	  2 (6)  [02][u32 instance][u8 code 4/5]                                destroy
//	  3 (41) [03][u32 instance][hash op][u8 type][15 B uninit pad][16 val]  param
func (s *scanner) g3D6A(c *cur, _ string) {
	c.try(true,
		func() { s.g3D6AEra(c, false, 36) }, // Y11S1-Y11S4
		func() { s.g3D6AEra(c, false, 24) }, // Y9S1-Y10S4
		func() { s.g3D6AEra(c, true, 24) },  // Y8S2
		func() { s.g3D6AHeaderless24(c) },   // Y8S1
	)
}

func (s *scanner) g3D6AEra(c *cur, twoByte bool, l0Stride int) {
	var mask uint16
	if twoByte {
		mask = uint16(c.u16())
		if c.bad || mask&^0x00FF != 0 {
			c.bad = true
			return
		}
		c.markAt(c.p-2, c.p, structLevel) // list mask (H-571)
	} else {
		mask = uint16(c.u8())
		c.markAt(c.p-1, c.p, structLevel) // list mask (H-571)
	}
	for _, i := range d3d6aOrder {
		if c.bad {
			return
		}
		if mask>>uint(i)&1 == 0 {
			continue
		}
		s.g3D6AList(c, i, l0Stride)
	}
}

func (s *scanner) g3D6AHeaderless24(c *cur) {
	// Y8S1 headerless era: 7 unconditional lists in order 0, 2, 3, 4, 5, 1, 6.
	for _, i := range [7]int{0, 2, 3, 4, 5, 1, 6} {
		if c.bad {
			return
		}
		s.g3D6AList(c, i, 24)
	}
}

func (s *scanner) g3D6AList(c *cur, i int, l0Stride int) {
	n := int(c.u32())
	if c.bad || n < 0 || n > 65536 {
		c.bad = true
		return
	}
	c.markAt(c.p-4, c.p, structLevel) // record count (H-571)
	for k := 0; k < n && !c.bad; k++ {
		switch i {
		case 0: // 36 B (Y11S1+): [u64 asset][u64 owner][u32 fx_id][4 B][u64 entityB][4 B]; 24 B (Y8S1-Y10S4)
			if !c.need(l0Stride) {
				return
			}
			assetHash := binary.LittleEndian.Uint32(c.b[c.p:])
			c.take(8, levelProbable)
			c.take(8, s.fxEntityLevel(binary.LittleEndian.Uint64(c.b[c.p:]))) // owner (H-576)
			c.take(4, levelProbable)
			if l0Stride == 36 {
				c.take(4, levelFramed)
				if assetHash == format.BloodVFXHash {
					c.take(8, levelDecoded)  // victim pawn EntityB (H-505)
					c.take(4, levelProbable) // role/tag
				} else {
					// H-568: entity B with its tag: none (0, 0) or a ref
					// with tag 1/2 (20 193 + 396 / 20 589 Y11S4 records).
					eb := binary.LittleEndian.Uint64(c.b[c.p:])
					tag := binary.LittleEndian.Uint32(c.b[c.p+8:])
					if (eb == 0 && tag == 0) || (eb != 0 && (tag == 1 || tag == 2)) {
						c.take(8, s.fxEntityLevel(eb)) // spawned entity B (H-576)
						c.take(4, levelProbable)
					} else {
						c.take(12, levelFramed)
					}
				}
			} else {
				c.take(4, levelFramed)
			}
		case 1: // 7 B: [u32 fx_id][3 x u8 flags] — end of FX instance (H-338)
			c.take(4, s.fxIDLevel(c.p))
			c.take(3, levelFramed)
		case 2, 3: // 12 B: [u32 fx_id][u32 param_hash][u32/f32 value] (H-338, H-505)
			c.take(4, s.fxIDLevel(c.p))
			ph := c.u32()
			if lv, ok := fxParamHashes[ph]; ok {
				c.markBack(c.p-4, lv)
				c.take(4, lv)
			} else {
				c.take(4, levelFramed)
			}
		case 4: // 24 B: [u32 fx_id][u32 param_hash][vec3 XYZ][f32 0] (H-338, H-505)
			c.take(4, s.fxIDLevel(c.p))
			ph := c.u32()
			if lv, ok := fxParamHashes[ph]; ok {
				c.markBack(c.p-4, lv)
				c.take(12, lv)
				if ph == 0x66B0F313 || ph == 0x4AB8E3F1 || ph == 0x301274B5 {
					c.take(4, lv) // alpha of an RGBA colour (H-567: 0, 1 or n/255)
					continue
				}
			} else {
				c.take(12, levelProbable)
			}
			c.take(4, levelIf(isWFlag(c), levelProbable)) // w: 0.0 or 1.0 (H-622)
		case 5: // 24 B: [u32 fx_id][u32 param_hash][quaternion] (H-338, H-505: 100% unit + specular law)
			c.take(4, s.fxIDLevel(c.p))
			ph := c.u32()
			if lv, ok := fxParamHashes[ph]; ok {
				c.markBack(c.p-4, lv)
			}
			c.take(16, levelDecoded)
		case 6: // [u32 fx_id][u32 param_hash][u32 k][k x (XYZ, 1.0)] (H-338)
			c.take(4, s.fxIDLevel(c.p))
			c.take(4, levelFramed)
			kk := int(c.u32())
			if c.bad || kk < 0 || kk > (c.e-c.p)/16 {
				c.bad = true
				return
			}
			c.markAt(c.p-4, c.p, structLevel) // point count (H-571)
			for j := 0; j < kk && !c.bad; j++ {
				c.take(12, levelProbable)
				c.takeConstU32(f32One) // w of a point: 1.0 on 2 819 / 2 819 (H-567)
			}
		case 7:
			if !c.need(1) {
				return
			}
			kind := c.b[c.p]
			sz, ok := d3d6aB7Kinds[kind]
			if !ok || !c.need(sz) {
				c.bad = true
				return
			}
			c.markAt(c.p, c.p+1, structLevel) // kind decides the size (H-571)
			switch kind {
			case 1:
				c.take(1, levelProbable)                                          // kind 1 = create (H-327)
				c.take(4, levelProbable)                                          // instance id
				c.take(8, levelProbable)                                          // asset id
				c.take(8, s.fxTargetLevel(binary.LittleEndian.Uint64(c.b[c.p:]))) // carrier r1 (H-576)
				c.take(8, s.fxTargetLevel(binary.LittleEndian.Uint64(c.b[c.p:]))) // carrier r2 (H-576)
				c.take(1, levelFramed)
				c.takeZero(3) // high bytes of the u32: 0 on 724 / 724 (H-600)
				c.take(1, levelFramed)
			case 2:
				c.take(1, levelProbable)      // kind 2 = destroy (H-327)
				c.take(4, s.fxIDLevel(c.p-1)) // instance id (H-573)
				c.take(1, levelFramed)
			case 3:
				// H-505: +9 is a 1-byte u8 value type in {0..3}; +10..+16 is 7 B of
				// alignment padding (H-619). H-562:
				// +17 is the target entity ref (H-327) and the type selects the
				// value: 0 u32 (as list 2), 1 f32 (list 3), 2 vec4 (list 4),
				// 3 quaternion (list 5); a scalar leaves 12 B of stale bytes.
				op := binary.LittleEndian.Uint32(c.b[c.p+5:])
				typ := c.b[c.p+9]
				if typ > 3 {
					c.bad = true
					return
				}
				c.take(1, levelProbable)      // kind 3 = set parameter (H-327)
				c.take(4, s.fxIDLevel(c.p-1)) // instance id (H-573)
				opLv, opKnown := fxParamHashes[op]
				if opKnown {
					c.take(4, opLv)
				} else {
					c.take(4, levelFramed)
				}
				c.take(1, levelDecoded) // u8 type in {0..3} (0/1,398,044 violations)
				// 7 B alignment padding: the first 3 B complete the type to a
				// u32 and are 0 unless the whole padding holds stale bytes
				// (H-619); the last 4 B are stale or 8.
				c.takeZero(3)
				c.take(4, levelFramed)
				c.take(8, s.fxTargetLevel(binary.LittleEndian.Uint64(c.b[c.p:]))) // target object (H-562, H-573)
				switch {
				case typ <= 1:
					if opKnown {
						c.take(4, opLv) // u32 / f32 value of a named parameter
					} else {
						c.take(4, levelFramed)
					}
					c.take(12, levelFramed) // stale bytes after a scalar
				case typ == 2 && (op == 0x66B0F313 || op == 0x77EC438C):
					c.take(16, levelDecoded) // RGBA team colour (H-328, H-505 Pass B validated)
				case typ == 2 && op == 0x89ABADD3:
					c.take(16, levelProbable) // RGBA colour (x intensity) (H-441, PR #6)
				case typ == 2 && (op == format.VFXWorldPosHash || op == 0x60C808E6 || op == 0x17CF3870 || op == 0x06886AFA):
					c.take(12, levelProbable)                     // world XYZ position (H-441, H-446, PR #6)
					c.take(4, levelIf(isWFlag(c), levelProbable)) // w: 0.0 or 1.0 (H-622)
				case typ == 3 && op == 0x5EE5E952:
					c.take(16, levelProbable) // unit orientation quaternion (H-441, PR #6)
				default:
					c.take(16, levelFramed)
				}
			}
		default:
			c.bad = true
		}
	}
}

// ---- ControllerChannel 0x35C4A4AC (H-326 Y11S1 / H-411 Y11S2-Y11S3 / H-333 Y11S4) ----
//
// detectControllerLayout picks one seasonal layout file-wide using player SPAWN
// ref matches and exact-entry counts so entries are never mis-attributed across
// seasons by per-entry fallback.
func (s *scanner) detectControllerLayout() {
	if f, ok := format.Frame(s.b); ok {
		s.ctrlLayout = format.DetectControllerLayout(s.b, f)
	}
}

// detectUpdateEra picks the FC-UPDATE group layout file-wide (H-451), so a
// record is never read with another season's layout by per-record fallback.
func (s *scanner) detectUpdateEra() {
	if f, ok := format.Frame(s.b); ok {
		s.updEra = format.DetectUpdateEra(s.b, f)
	}
}

func (s *scanner) g35C4(c *cur, _ string) {
	switch s.ctrlLayout {
	case format.ControllerLayoutY11S1:
		g35C4Y11S1(c)
	case format.ControllerLayoutY11S3:
		g35C4Y11S3(c)
	case format.ControllerLayoutY11S4:
		g35C4Y11S4(c)
	default:
		c.bad = true
	}
}

func g35C4Y11S1(c *cur) {
	n := c.u8()
	if c.bad || n == 0 || n > 32 {
		c.bad = true
		return
	}
	c.markAt(c.p-1, c.p, structLevel) // account count (H-571)
	for i := 0; i < n && !c.bad; i++ {
		c.take(8, levelDecoded) // account id64
		f := c.u8()
		g := c.u8()
		// g holds presence bits only; f also has 3 low flag bits of open
		// meaning and stays framed (H-571).
		c.markAt(c.p-1, c.p, structLevel)
		if g&0xE1 != 0 {
			c.bad = true
			return
		}
		if f&0x08 != 0 {
			c.take(1, levelDecoded) // seat index 0..4 (H-333)
		}
		if f&0x10 != 0 {
			c.take(1, levelDecoded) // team index 0/1 (H-333)
		}
		if f&0x20 != 0 {
			c.take(1, levelFramed)
		}
		if f&0x40 != 0 {
			c.take(1, levelFramed)
		}
		if f&0x80 != 0 {
			c.take(8, levelProbable) // entity observed by this player
		}
		if g&0x08 != 0 {
			c.take(8, levelProbable) // 2 x f32 (yaw/pitch)
		}
		if g&0x02 != 0 {
			c.take(8, levelDecoded) // pawn entity ref (H-220)
		}
		if g&0x04 != 0 {
			c.take(8, levelDecoded) // spectated player account id64 (H-333)
		}
		if g&0x10 != 0 {
			cnt := int(c.u32())
			if c.bad || cnt < 0 || cnt > (c.e-c.p)/9 {
				c.bad = true
				return
			}
			c.markAt(c.p-4, c.p, structLevel) // target count (H-571)
			for j := 0; j < cnt && !c.bad; j++ {
				c.take(8, levelProbable) // target account id64
				c.take(1, levelFramed)
			}
		}
	}
}

func g35C4Y11S3(c *cur) {
	n := c.u8()
	if c.bad || n == 0 || n > 32 {
		c.bad = true
		return
	}
	c.markAt(c.p-1, c.p, structLevel) // account count (H-571)
	for i := 0; i < n && !c.bad; i++ {
		c.take(8, levelDecoded) // account id64
		f := c.u8()
		g := c.u8()
		// g holds presence bits only; f also has 3 low flag bits of open
		// meaning and stays framed (H-571).
		c.markAt(c.p-1, c.p, structLevel)
		flags := uint16(f) | uint16(g)<<8
		if flags&0xC000 != 0 {
			c.bad = true
			return
		}
		if flags&0x0008 != 0 {
			c.take(1, levelDecoded) // seat index 0..4 (H-333, H-411)
		}
		if flags&0x0010 != 0 {
			c.take(1, levelDecoded) // team index 0/1 (H-333, H-411)
		}
		for _, bit := range []uint16{0x0020, 0x0040, 0x0080} {
			if flags&bit != 0 {
				c.take(1, levelFramed)
			}
		}
		if flags&0x0100 != 0 {
			c.take(8, levelProbable) // observed entity
		}
		if flags&0x1000 != 0 {
			c.take(8, levelProbable) // 2 x f32 (before pawn)
		}
		if flags&0x0200 != 0 {
			c.take(8, levelFramed) // binary E+0x28 (unobserved on wire)
		}
		if flags&0x0400 != 0 {
			c.take(8, levelDecoded) // pawn entity ref (Y11S2-Y11S3 shift, H-411)
		}
		if flags&0x0800 != 0 {
			c.take(8, levelDecoded) // spectated account id64 (Y11S2-Y11S3 shift, H-411)
		}
		if flags&0x2000 != 0 {
			cnt := int(c.u32())
			if c.bad || cnt < 0 || cnt > (c.e-c.p)/9 {
				c.bad = true
				return
			}
			c.markAt(c.p-4, c.p, structLevel) // target count (H-571)
			for j := 0; j < cnt && !c.bad; j++ {
				c.take(8, levelProbable)
				c.take(1, levelFramed)
			}
		}
	}
}

func g35C4Y11S4(c *cur) {
	n := c.u8()
	if c.bad || n == 0 || n > 32 {
		c.bad = true
		return
	}
	c.markAt(c.p-1, c.p, structLevel) // account count (H-571)
	for i := 0; i < n && !c.bad; i++ {
		c.take(8, levelDecoded) // account id64
		f := c.u8()
		g := c.u8()
		// g holds presence bits only (H-571); the 3 low bits of f are the
		// life of the player: 1 alive, 0 or 2 dead (H-1780).
		c.markAt(c.p-1, c.p, structLevel)
		if f&7 <= 2 {
			c.markAt(c.p-2, c.p-1, levelDecoded)
		}
		if f&0x80 != 0 || g&0xF0 != 0 {
			c.bad = true
			return
		}
		if f&0x08 != 0 {
			c.take(1, levelDecoded) // seat index 0..4 (H-333 Pass B validated)
		}
		if f&0x10 != 0 {
			c.take(1, levelDecoded) // team index 0/1 (H-333 Pass B 490/490)
		}
		if f&0x20 != 0 {
			if v := c.u8(); v == 255 {
				c.markBack(c.p-1, levelDecoded) // not the recording player (H-1781)
			} else {
				c.markBack(c.p-1, levelFramed)
			}
		}
		if f&0x40 != 0 {
			c.take(8, levelProbable) // entity observed by this player
		}
		if g&0x04 != 0 {
			c.take(8, levelProbable) // 2 x f32 (yaw/pitch)
		}
		if g&0x01 != 0 {
			c.take(8, levelDecoded) // pawn entity ref (Y11S4 shift, H-333 492/492)
		}
		if g&0x02 != 0 {
			c.take(8, levelDecoded) // spectated player account id64 (H-333 220/220)
		}
		if g&0x08 != 0 {
			cnt := int(c.u32())
			if c.bad || cnt < 0 || cnt > (c.e-c.p)/9 {
				c.bad = true
				return
			}
			c.markAt(c.p-4, c.p, structLevel) // target count (H-571)
			for j := 0; j < cnt && !c.bad; j++ {
				c.take(8, levelProbable) // target account id64
				c.take(1, levelFramed)
			}
		}
	}
}

// detectTimelineLayout picks one seasonal TimelineChannel layout file-wide so
// Y11S1 41-byte compact kills can never be mis-parsed as Y11S3 41-byte suicides.
func (s *scanner) detectTimelineLayout() {
	var entries [][2]int
	for _, sc := range s.secs {
		if sc.hash != sec832D {
			continue
		}
		for _, en := range sc.entries {
			if en[2] > 0 {
				entries = append(entries, [2]int{en[0] + 12, en[0] + 12 + en[2]})
			}
		}
	}
	if len(entries) == 0 {
		return
	}
	checkAll := func(fn func(*cur)) bool {
		var o out
		for _, rng := range entries {
			o.reset()
			c := &cur{b: s.b, p: rng[0], e: rng[1], o: &o}
			fn(c)
			if c.bad || c.p != c.e {
				return false
			}
		}
		return true
	}
	// Prefer order informed by file-wide ControllerChannel era when available.
	order := []int{1, 2, 3}
	if s.ctrlLayout == format.ControllerLayoutY11S1 {
		order = []int{3, 1, 2}
	}
	for _, mode := range order {
		switch mode {
		case 1:
			if checkAll(gTimelineTyped) {
				s.tlLayout = 1
				return
			}
		case 2:
			if checkAll(gTimelineY11S2) {
				s.tlLayout = 2
				return
			}
		case 3:
			if checkAll(gTimelineY11S1) {
				s.tlLayout = 3
				return
			}
		}
	}
	if checkAll(gTimelineY9S2) {
		s.tlLayout = 4 // Y9S2 3-table layout
	}
}

// ---- Small sections (H-314, H-334, H-335, H-337, H-339, H-340, H-412..414) --
func (s *scanner) gSmall(h uint32, c *cur) {
	l := c.e - c.p
	switch h {
	case sec6F97: // DecalChannel: [u32 n][n x 82] + trailing [u32 zcnt] freeze-zone list (H-337, H-412)
		n := int(c.u32())
		if c.bad || n < 0 || n > (c.e-c.p)/82 {
			c.bad = true
			return
		}
		c.markAt(c.p-4, c.p, structLevel) // record count (H-571)
		for i := 0; i < n && !c.bad; i++ {
			rec := c.p
			if c.need(8) && s.codeVer >= format.CodeY11S4 {
				// The thing that was hit, when it is a spawned entity (H-1806).
				c.take(8, s.fxEntityLevel(binary.LittleEndian.Uint64(c.b[c.p:])))
			} else {
				c.take(8, levelProbable) // target/surface id
			}
			c.take(8, levelProbable)                   // decal asset id
			c.takeConstU32(f32One)                     // +16: f32 1.0 on 15 441 / 15 441 (H-567)
			c.takeConstU32(f32One)                     // +20: f32 1.0 on every record (H-567)
			c.take(8, levelFramed)                     // 2 x f32 (stretch / mostly 1.0)
			c.take(12, s.decalLevel(rec, decalXYZ))    // impact XYZ (H-337; seen by FX, H-578)
			c.take(12, s.decalLevel(rec, decalNormal)) // unit surface normal (FX normal, H-578)
			// +56..+67 grazing tangent (H-412 Pass B validated: 1,118/1,118 unit norm, 99.19% perp to normal)
			tx := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p:]))
			ty := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+4:]))
			tz := math.Float32frombits(binary.LittleEndian.Uint32(c.b[c.p+8:]))
			tn := float64(tx)*float64(tx) + float64(ty)*float64(ty) + float64(tz)*float64(tz)
			if !math.IsNaN(tn) && !math.IsInf(tn, 0) && math.Abs(tn-1.0) < 0.01 {
				c.take(12, levelDecoded)
			} else if tn == 0 {
				c.take(12, levelProbable) // no tangent: the axis is unit or exactly zero (H-565)
			} else {
				c.take(12, levelFramed)
			}
			c.take(12, levelProbable) // decal scale (w, h, depth)
			c.take(2, levelFramed)    // flags
		}
		if c.p < c.e {
			zcnt := int(c.u32())
			if c.bad || zcnt < 0 || zcnt > 32 {
				c.bad = true
				return
			}
			c.markAt(c.p-4, c.p, structLevel) // zone count (H-571)
			for j := 0; j < zcnt && !c.bad; j++ {
				tag := c.u8()
				c.markAt(c.p-1, c.p, structLevel) // zone tag decides the size (H-571)
				switch tag {
				case 1: // 29 B freeze zone: [tag 1][12 B][XYZ 12 B][4 B]
					c.take(12, levelFramed)
					c.take(12, levelProbable)
					c.take(4, levelFramed)
				case 0: // 13 B zone removal
					c.take(12, levelFramed)
				default:
					c.bad = true
					return
				}
			}
		}
		if c.p != c.e {
			c.bad = true
		}
	case sec832D: // TimelineChannel: file-wide layout selection (H-334, H-414)
		switch s.tlLayout {
		case 1:
			gTimelineTyped(c)
		case 2:
			gTimelineY11S2(c)
		case 3:
			gTimelineY11S1(c)
		case 4:
			gTimelineY9S2(c)
		default:
			c.try(true,
				func() { gTimelineTyped(c) },
				func() { gTimelineY11S2(c) },
				func() { gTimelineY11S1(c) },
			)
		}
	case secF43A: // CameraEffectChannel: [u32 n_end][n_end x 16][u32 n_start][n_start x 16] (H-339, H-507)
		n1 := int(c.u32())
		if c.bad || n1 < 0 || 8+16*n1 > l {
			c.bad = true
			return
		}
		c.markAt(c.p-4, c.p, structLevel) // record count (H-571)
		for i := 0; i < n1 && !c.bad; i++ {
			c.take(8, levelFramed)
			c.take(8, levelProbable) // account/target id64
		}
		n2 := int(c.u32())
		if c.bad || n2 < 0 || l != 8+16*(n1+n2) {
			c.bad = true
			return
		}
		c.markAt(c.p-4, c.p, structLevel) // record count (H-571)
		for i := 0; i < n2 && !c.bad; i++ {
			c.take(8, levelFramed)
			c.take(8, levelProbable) // account/target id64
		}
	case secC1C2: // MarkerChannel: [u16 n][n x (55|112) B][u16 m][m x 42 B] (H-340, H-413 Pass B)
		n := c.u16()
		if c.bad {
			return
		}
		c.markAt(c.p-2, c.p, structLevel) // record count (H-571)
		stride := 55
		if n > 0 && 4+55*n <= l {
			m55 := int(binary.LittleEndian.Uint16(c.b[c.p+55*n:]))
			if l != 4+55*n+42*m55 && 4+112*n <= l {
				m112 := int(binary.LittleEndian.Uint16(c.b[c.p+112*n:]))
				if l == 4+112*n+42*m112 {
					stride = 112
				}
			}
		}
		if 4+stride*n > l {
			c.bad = true
			return
		}
		for i := 0; i < n && !c.bad; i++ {
			if stride == 55 {
				c.take(12, levelDecoded)                  // XYZ (H-413)
				c.take(4, markerPingLevel(c.b[c.p:], 20)) // f32 1.0 on player pings (flag 0), else 0 (H-566)
				c.take(8, levelDecoded)                   // owner account id64 or pawn ref (721+709 / 1430)
				c.take(8, levelProbable)                  // target object id
				c.take(4, levelProbable)                  // flag (0=player, 1=red_scan, 2=live_track)
				c.take(4, levelDecoded)                   // alliance channel (3/4; 721/721)
				c.take(1, levelFramed)                    // source tag (one byte wide)
				c.takeZero(3)                             // +41..+43: 0 on 637 / 637 (H-577)
				c.take(4, levelDecoded)                   // ping number (1..5)
				c.take(4, levelDecoded)                   // kind code (1/2/3/6)
				c.take(1, levelDecoded)                   // cleared (== (XYZ==0), 1430/1430)
				c.take(2, levelFramed)                    // trailing flags
			} else {
				// Y7S4-Y8S1 (H-566): 48 B prefix of x64 pointers and stale
				// bytes, then the 55 B fields with 11 B of tail. The fields
				// count only when alliance, kind and cleared take their values.
				r := c.b[c.p : c.p+112]
				all := binary.LittleEndian.Uint32(r[84:])
				kind := binary.LittleEndian.Uint32(r[96:])
				xyz0 := binary.LittleEndian.Uint32(r[48:])|binary.LittleEndian.Uint32(r[52:])|binary.LittleEndian.Uint32(r[56:]) == 0
				lv := levelFramed
				if (all == 3 || all == 4) && (kind == 1 || kind == 2 || kind == 3 || kind == 6) && (r[100] == 1) == xyz0 && r[100] <= 1 {
					lv = levelProbable
				}
				c.take(48, levelFramed)
				c.take(12, lv) // XYZ
				if lv == levelProbable {
					c.take(4, markerPingLevel(r[60:], 20)) // f32 1.0 on player pings
				} else {
					c.take(4, levelFramed)
				}
				c.take(8, lv)          // owner id
				c.take(12, lv)         // target object id, flag
				c.take(4, lv)          // alliance channel (3/4: 111/111)
				c.take(4, levelFramed) // source tag
				c.take(8, lv)          // ping number, kind code (1/2/3/6: 111/111)
				c.take(1, lv)          // cleared (== (XYZ==0), 111/111)
				c.take(11, levelFramed)
			}
		}
		m := c.u16()
		if c.bad || (n == 0 && m == 0) || l != 4+stride*n+42*m {
			c.bad = true
			return
		}
		c.markAt(c.p-2, c.p, structLevel) // record count (H-571)
		for i := 0; i < m && !c.bad; i++ {
			// 42 B secondary tracked entity lifecycle (H-413 Pass B validated 45/45):
			// +0 action (1/2/3), +4 markerID, +8 4B, +12 entityID, +20 1B, +21 updated, +22 XYZ, +34 8B.
			c.take(8, levelDecoded)
			c.take(4, levelFramed)
			c.take(8, levelDecoded)
			c.take(1, levelFramed)
			c.take(1, levelDecoded)
			c.take(12, levelDecoded)
			c.take(8, levelFramed)
		}
	case sec6742: // DeferredChannel: empty (or 4-byte zero count in V8 Y9S1)
		if l == 4 && binary.LittleEndian.Uint32(c.b[c.p:]) == 0 {
			c.takeZero(4) // u32 0: the only payload of this channel (required)
		} else if l != 0 {
			c.bad = true
		}
	case sec1C78: // WorldChannel: [u8 mask][u32 duration_ms?][u8 round_index?][u16 phase?] (H-335, validated)
		m := c.u8()
		if c.bad || m == 0 || m&^0x07 != 0 {
			c.bad = true
			return
		}
		c.markAt(c.p-1, c.p, structLevel) // field mask (H-571)
		if m&0x01 != 0 {
			c.take(4, levelDecoded) // phase duration in ms (45000 prep, 180000 action, 3000/12000 end)
		}
		if m&0x02 != 0 {
			c.take(1, levelDecoded) // 0-based round index (79/79 Y11S1, 11/11 Y11S4)
		}
		if m&0x04 != 0 {
			c.take(2, levelDecoded) // phase bitmask (4 prep, 8 action, 16 end, 0 rare)
		}
		if c.p != c.e {
			c.bad = true
		}
	default:
		c.bad = true
	}
}

// markerPingLevel scores the marker f32 at b[0:4] against the flag at
// b[flagOff:]: 1.0 with flag 0 or 0.0 with flag 1 or 2 is probable (H-566).
func markerPingLevel(b []byte, flagOff int) level {
	if len(b) < flagOff+4 {
		return levelFramed
	}
	w := binary.LittleEndian.Uint32(b)
	flag := binary.LittleEndian.Uint32(b[flagOff:])
	if (w == 0x3F800000 && flag == 0) || (w == 0 && (flag == 1 || flag == 2)) {
		return levelProbable
	}
	return levelFramed
}

func gTimelineTyped(c *cur) {
	nU := c.u32()
	if c.bad || nU > 4096 {
		c.bad = true
		return
	}
	c.markAt(c.p-4, c.p, structLevel) // event count (H-571)
	n := int(nU)
	// H-334 / H-414: Y11S3-Y11S4 typed events (Pass B validated 329/329 in Y11S4, 40/40 in Y11S3).
	for i := 0; i < n && !c.bad; i++ {
		kind := byte(c.u8())
		c.markAt(c.p-1, c.p, structLevel) // kind decides the size (H-571)
		if !c.need(4) {
			return
		}
		tk := binary.LittleEndian.Uint32(c.b[c.p:])
		if tk > 2_000_000 { // rejects Y11S1 41-byte kill collisions
			c.bad = true
			return
		}
		c.take(4, levelDecoded) // event tick
		switch kind {
		case 0x01, 0x02: // kill / team-kill (62 B): weapon u64, killer pawn, killer seat, victim seat, headshot u8
			if !c.need(57) {
				return
			}
			kTeam := binary.LittleEndian.Uint32(c.b[c.p+32:])
			vTeam := binary.LittleEndian.Uint32(c.b[c.p+52:])
			hs := c.b[c.p+56]
			if kTeam > 16 || vTeam > 16 || hs > 1 {
				c.bad = true
				return
			}
			c.take(57, levelDecoded)
		case 0x03: // suicide (41 B, Fix B14: NO headshot byte): weapon u64, source u64, actor seat (20 B)
			if !c.need(36) {
				return
			}
			vTeam := binary.LittleEndian.Uint32(c.b[c.p+32:])
			if vTeam > 16 {
				c.bad = true
				return
			}
			c.take(36, levelDecoded)
		case 0x05, 0x07: // DBNO / revive (53 B)
			if !c.need(48) {
				return
			}
			aTeam := binary.LittleEndian.Uint32(c.b[c.p+24:])
			vTeam := binary.LittleEndian.Uint32(c.b[c.p+44:])
			if aTeam > 16 || vTeam > 16 {
				c.bad = true
				return
			}
			c.take(48, levelDecoded)
		case 0x09: // phase marker (9 B)
			if !c.need(4) {
				return
			}
			if binary.LittleEndian.Uint32(c.b[c.p:]) > 64 {
				c.bad = true
				return
			}
			c.take(4, levelDecoded) // phase code (3 = action start)
		case 0x0A: // round / objective event (26 B)
			if !c.need(21) {
				return
			}
			if binary.LittleEndian.Uint32(c.b[c.p+16:]) > 16 || c.b[c.p+20] > 16 {
				c.bad = true
				return
			}
			c.take(20, levelDecoded) // actor seat
			c.take(1, levelFramed)   // action flag
		default:
			c.bad = true
		}
	}
}

// gTimelineY11S2 parses the Y11S2 5-subtable TimelineChannel layout (Fix B3, H-414):
// kills (65 B), downs (52 B), revives (52 B), phases (8 B), defusers (36 B).
// Kept levelProbable because only 12 Y11S2 fixtures (< 20 rounds) were audited.
func gTimelineY11S2(c *cur) {
	strides := [5]int{65, 52, 52, 8, 36}
	for _, sz := range strides {
		nU := c.u32()
		if c.bad || nU > 4096 || int(nU) > (c.e-c.p)/sz {
			c.bad = true
			return
		}
		c.markAt(c.p-4, c.p, structLevel) // record count (H-571)
		if n := int(nU); n > 0 {
			c.take(n*sz, levelProbable)
		}
	}
}

func gTimelineY11S1(c *cur) {
	l := c.e - c.p
	nU := c.u32()
	if c.bad || nU > 4096 {
		c.bad = true
		return
	}
	n := int(nU)
	if l != 4+57*n && l != 4+41*n {
		c.bad = true
		return
	}
	c.markAt(c.p-4, c.p, structLevel) // record count (H-571)
	if l != 4+41*n || n == 0 {
		c.p = c.e
		return
	}
	// 41 B kill (Y10S3, H-564): [u32 tick][u32 kind][u64 killer pawn]
	// [u64 killer id][u64 victim id][u64 weapon][u8 headshot].
	for i := 0; i < n && !c.bad; i++ {
		c.take(40, levelProbable)
		if c.b[c.p] > 1 {
			c.bad = true
			return
		}
		c.take(1, levelProbable)
	}
}

// gTimelineY9S2 parses the Y9S2 3-table TimelineChannel layout (H-564):
// [u32 0] (an always-empty table), [u32 n] n x 21 B kills
// [u32 tick][u32 kind 1][u64 killer pawn][u32 team][u8 killer's kill count],
// [u32 m] m x 8 B phases [u32 tick][u32 phase].
func gTimelineY9S2(c *cur) {
	if c.u32() != 0 || c.bad {
		c.bad = true
		return
	}
	c.markBack(c.p-4, levelConstant) // leading word 0: required (H-564, H-571)
	n := c.u32()
	if c.bad || n > 4096 || int(n) > (c.e-c.p)/21 {
		c.bad = true
		return
	}
	c.markAt(c.p-4, c.p, structLevel) // kill count (H-571)
	for i := 0; i < int(n) && !c.bad; i++ {
		if !c.need(21) {
			return
		}
		if binary.LittleEndian.Uint32(c.b[c.p+4:]) != 1 {
			c.bad = true
			return
		}
		if tm := binary.LittleEndian.Uint32(c.b[c.p+16:]); tm > 16 {
			c.bad = true
			return
		}
		c.take(21, levelProbable)
	}
	m := c.u32()
	if c.bad || m > 64 || int(m)*8 != c.e-c.p {
		c.bad = true
		return
	}
	c.markAt(c.p-4, c.p, structLevel) // phase count (H-571)
	for i := 0; i < int(m) && !c.bad; i++ {
		if binary.LittleEndian.Uint32(c.b[c.p+4:]) > 64 {
			c.bad = true
			return
		}
		c.take(8, levelProbable)
	}
}

// isWFlag reports the f32 at c.p is 0.0, -0.0 or 1.0: the fourth component of
// an FX vector, a flag (H-622).
func isWFlag(c *cur) bool {
	if !c.need(4) {
		return false
	}
	v := binary.LittleEndian.Uint32(c.b[c.p:])
	return v&0x7FFFFFFF == 0 || v == f32One
}
