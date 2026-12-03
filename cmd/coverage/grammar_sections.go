package main

import (
	"encoding/binary"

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
func (s *scanner) gOps(c *cur, region string) {
	k := c.u8()
	for i := 0; i < k && !c.bad; i++ {
		l := int(c.u32())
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
	case 0x19:
		c.take(8, levelFramed) // explicit header receiver (H-406)
	default:
		c.bad = true
		return
	}
	c.take(16, levelFramed) // root ref8, class, n
	if c.bad {
		return
	}
	if _, ok := classNames[binary.LittleEndian.Uint32(c.b[c.p-8:])]; ok {
		c.o.spans = append(c.o.spans, span{c.p - 8, c.p - 4, levelProbable}) // class name (H-111)
	}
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

// ---- SoundChannel 0xD354FE63 (H-307 validated; H-308 / H-309 / H-331 probable,
// H-330 validated) ----------------------------------------------------------------
//
//	payload = [u16 mask] ; for each bit i (increasing): [u16 n] n x record_i
func (s *scanner) gD354(c *cur, _ string) {
	mask := c.u16()
	if mask&0xFF00 != 0 {
		c.bad = true
		return
	}
	for i := 0; i < 8 && !c.bad; i++ {
		if mask>>uint(i)&1 == 0 {
			continue
		}
		n := c.u16()
		for k := 0; k < n && !c.bad; k++ {
			switch i {
			case 0:
				// Sound start (H-331, probable): +0 emitter ref, +8 u32 0, +12 asset
				// id A, +20 A', +28/+32 X/Y of the emitter (H-309), +36 u16 a,
				// +38 u16 seq (key closed by list 7, H-330), +40 carrier ref,
				// +48 u32 category, +52 u32 (3 <=> A != A'), then 2 extension lists.
				c.take(8, levelProbable)
				c.take(4, levelFramed)
				c.take(16, levelProbable)
				c.take(8, levelProbable)
				c.take(4, levelDecoded) // key a, seq (validated by list 7)
				c.take(16, levelProbable)
				for j := 0; j < 2 && !c.bad; j++ {
					kn := c.u8()
					for x := 0; x < kn && !c.bad; x++ {
						if c.u8() != 0xFF {
							// 38 B Wwise extension slot (H-408): wwise_event_id (4 B), pad (4 B), max_dist_sq (4 B), rest (26 B).
							c.take(4, levelProbable) // Wwise v154 HIRC event ID
							c.take(4, levelFramed)   // pad
							c.take(4, levelProbable) // max_dist_sq
							c.take(26, levelFramed)
						}
					}
				}
			case 1: // [id8][x y z][u32]: entity emitter XYZ (H-336 validated for player pawns only; drones/others probable)
				if !c.need(24) {
					return
				}
				id := binary.LittleEndian.Uint64(c.b[c.p:])
				c.take(8, levelProbable)
				if s.isPlayerRef(id) {
					c.take(12, levelDecoded)
				} else {
					c.take(12, levelProbable)
				}
				c.take(4, levelFramed)
			case 2: // [id8][fx fy fz 0]: 3D unit forward vector (H-336 validated for player pawns only; not a quat 7.45M/7.45M)
				if !c.need(24) {
					return
				}
				id := binary.LittleEndian.Uint64(c.b[c.p:])
				c.take(8, levelProbable)
				if s.isPlayerRef(id) {
					c.take(12, levelDecoded)
				} else {
					c.take(12, levelProbable)
				}
				c.take(4, levelFramed)
			case 3: // [id8][group u32][val u32]: audio switch state (H-341, H-421)
				c.take(8, levelProbable)
				grp := c.u32()
				switch grp {
				case 0x1C73C779, // surface / floor material switch (15 vals, 83.0% 2m-voxel pure)
					0xE23C7634, // room / acoustic zone switch (5 vals, 97.1% 2m-voxel pure)
					0xC856C2C9, // acoustic enclosure / reverb switch (4 vals, 75.8% 2m-voxel pure)
					0xAB5DF464, // acoustic sub-zone switch (4 vals, 86.4% 2m-voxel pure)
					0x5AE9D507: // transient sound-emitter binary channel switch (100% 0x1D9/0x1DA emitters)
					c.markBack(c.p-4, levelProbable)
					c.take(4, levelProbable)
				default:
					c.take(4, levelFramed)
				}
			case 4: // [id8][param_hash u32][f32 val]: audio float parameter (H-341, H-421, H-423 probable)
				c.take(8, levelProbable)
				h := c.u32()
				switch h {
				case rtpcPawnSpeed, rtpcSpeed2, rtpcPawnList18,
					0x51E1C244, // spatial acoustic zone RTPC (92.9% 2m-voxel pure)
					0x15EBD459, // spatial acoustic zone binary flag (92.2% 2m-voxel pure, [0,1])
					0x0FAD1811, // spatial acoustic zone binary flag (85.8% 2m-voxel pure, [0,1])
					0xFB13007A, // spatial acoustic zone RTPC (85.2% 2m-voxel pure)
					0x5D454F88, // spatial acoustic param RTPC (82.4% 2m-voxel pure)
					0x9AD37751, // spatial acoustic 3-state RTPC (77.6% 2m-voxel pure, {0,1,2})
					0xB6D72E81, // spatial acoustic height/clearance RTPC (75.5% 2m-voxel pure, 0.10..2.46)
					0x877A8A9E, // spatial acoustic occlusion binary flag (73.3% 2m-voxel pure, [0,1])
					0x4D1BA6F7, // spatial acoustic occlusion binary flag (66.5% 2m-voxel pure, [0,1])
					0x5784273F, // vertical/elevation acoustic RTPC (-3..+3, r=+0.311 vs emitter Z)
					0xF634093A, // transient emitter sequential/burst counter RTPC (1..36, 100% transient)
					0x1F68B577: // transient emitter propagation distance (0.07..42.05m, 100% 0x1D9/0x1DA)
					c.markBack(c.p-4, levelProbable)
					c.take(4, levelProbable)
				default:
					c.take(4, levelFramed)
				}
			case 5: // [f32 fade_time][u16 a][u16 seq][3B flags]: links to active List 0 sound (H-336 validated 18 339/18 339; f32 fade time 0..0.30s H-423)
				c.take(4, levelProbable)
				c.take(4, levelDecoded)
				c.take(3, levelFramed)
			case 6: // localized-string id ...65 (H-108)
				c.take(8, levelProbable)
			case 7: // [ref8][u16 a][u16 seq]: end of the list-0 sound with the same key (H-330, 375 500/375 500)
				c.take(12, levelDecoded)
			default:
				c.take(d354Size[i], levelFramed)
			}
		}
	}
}

// ---- FXChannel 0x3D6AEEF5 (H-311 validated; H-327 / H-328 pass 2) -------------
//
//	payload = [u8 mask] ; bits in order 0,2,3,4,5,1,6,7: [u32 n] n x record
//	list 7 record, by kind (structure validated, meaning probable):
//	  1 (34) [01][u32 instance][u64 asset][ref8 r1][ref8 r2][u32][u8]   create
//	  2 (6)  [02][u32 instance][u8 code 4/5]                           destroy
//	  3 (41) [03][u32 instance][hash op][u32 type][u32 h13][u64 target][16 value]
func (s *scanner) g3D6A(c *cur, _ string) {
	mask := c.u8()
	for _, i := range d3d6aOrder {
		if c.bad {
			return
		}
		if mask>>uint(i)&1 == 0 {
			continue
		}
		n := int(c.u32())
		for k := 0; k < n && !c.bad; k++ {
			switch i {
			case 0: // 36 B: [u64 asset][u64 owner][u32 fx_id][16 B] (H-338)
				c.take(16, levelProbable)
				c.take(4, levelProbable)
				c.take(16, levelFramed)
			case 1: // 7 B: [u32 fx_id][3 x u8 flags] — end of FX instance (H-338: 167 227/167 227 in Y11S1, no params after)
				c.take(4, levelProbable)
				c.take(3, levelFramed)
			case 2: // 12 B: [u32 fx_id][u32 param_hash][u32 value] (H-338, H-423)
				c.take(4, levelProbable)
				h := c.u32()
				switch h {
				case 0x586975EF, 0x4AE6B21F, // 1:1 lockstep boolean enable flags (100% == 1, 10,224 each)
					0x3E3DC88F: // discrete mode enum ({3, 4, 6}, 3,520x)
					c.markBack(c.p-4, levelProbable)
					c.take(4, levelProbable)
				default:
					c.take(4, levelFramed)
				}
			case 3: // 12 B: [u32 fx_id][u32 param_hash][f32 value] (H-338, H-418, H-423)
				c.take(4, levelProbable)
				h := c.u32()
				switch h {
				case 0x77EC438C, // FX intensity/colour scalar (H-328, 76% of list 3)
					0x18A9B2C5, // monotonic FX elapsed-time/age clock (53,681 inc / 0 dec)
					0x87174651, // normalized [0,1] scalar (100% in [0,1], 1:1 lockstep 0xD096B6C7)
					0x3B94D8AE, // normalized [0,1] scalar (100% in [0,1], 1:1 lockstep 0xD096B6C7)
					0xF790E0F5: // normalized [0,1] blend/decay scalar (100% in [0,1])
					c.markBack(c.p-4, levelProbable)
					c.take(4, levelProbable)
				default:
					c.take(4, levelFramed)
				}
			case 4: // 24 B: [u32 fx_id][u32 param_hash][vec3 XYZ][f32 0] (H-338, H-423)
				c.take(4, levelProbable)
				h := c.u32()
				if h == format.VFXWorldPosHash || h == 0x300BCC9A {
					c.markBack(c.p-4, levelProbable)
				}
				c.take(12, levelProbable)
				c.take(4, levelFramed)
			case 5: // 24 B: [u32 fx_id][u32 param_hash][quaternion] (H-338: unit norm 3688/3688; H-423: 100.00% unit across 39,824 Y11S4 recs)
				c.take(4, levelProbable)
				h := c.u32()
				if h == 0x5EE5E952 || h == 0xB20CBA99 || h == 0xD096B6C7 {
					c.markBack(c.p-4, levelProbable)
				}
				c.take(16, levelDecoded)
			case 6: // [u32 fx_id][u32 param_hash][u32 k][k x (XYZ, 1.0)] (H-338)
				c.take(4, levelProbable)
				c.take(4, levelFramed)
				kk := int(c.u32())
				for j := 0; j < kk && !c.bad; j++ {
					c.take(12, levelProbable)
					c.take(4, levelFramed)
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
				switch kind {
				case 1:
					c.take(1, levelFramed)
					c.take(4, levelProbable)  // instance id
					c.take(8, levelProbable)  // asset id
					c.take(16, levelProbable) // carrier refs r1, r2
					c.take(5, levelFramed)
				case 2:
					c.take(1, levelFramed)
					c.take(4, levelProbable) // instance id (alive: 937/937)
					c.take(1, levelFramed)
				case 3:
					op := binary.LittleEndian.Uint32(c.b[c.p+5:])
					typ := c.b[c.p+9] // low byte is value type (2=vec4/pos/RGBA, 3=unit quat); +10..+12 is stack padding (H-423)
					c.take(1, levelFramed)
					c.take(4, levelProbable) // instance id
					knownOp := (typ == 2 && (op == 0x66B0F313 || op == 0x77EC438C || op == 0x89ABADD3 ||
						op == format.VFXWorldPosHash || op == 0x60C808E6 || op == 0x17CF3870 || op == 0x06886AFA)) ||
						(typ == 3 && op == 0x5EE5E952)
					if knownOp {
						c.take(4, levelProbable) // known parameter hash (H-328, H-418, H-423)
						c.take(1, levelProbable) // value type byte
						c.take(3, levelFramed)   // stack padding
					} else {
						c.take(8, levelFramed) // parameter hash, value type
					}
					c.take(4, levelFramed)   // h13 (not a name CRC, H-117)
					c.take(8, levelProbable) // target id
					switch {
					case typ == 2 && (op == 0x66B0F313 || op == 0x77EC438C || op == 0x89ABADD3):
						c.take(16, levelProbable) // RGBA colour (x intensity), H-328 / H-418
					case typ == 2 && (op == format.VFXWorldPosHash || op == 0x60C808E6 || op == 0x17CF3870 || op == 0x06886AFA):
						c.take(12, levelProbable) // world XYZ position (H-418, H-423)
						c.take(4, levelFramed)    // 0.0 / 1.0 homogeneous
					case typ == 3 && op == 0x5EE5E952:
						c.take(16, levelProbable) // unit orientation quaternion (H-418)
					default:
						c.take(16, levelFramed)
					}
				}
			default:
				c.bad = true
			}
		}
	}
}

// ---- ControllerChannel 0x35C4A4AC (H-326 Y11S1 / H-411 Y11S3 / H-333 Y11S4) ----
//
// detectControllerLayout picks one seasonal layout file-wide using player SPAWN
// ref matches and exact-entry counts so entries are never mis-attributed across
// seasons by per-entry fallback.
func (s *scanner) detectControllerLayout() {
	if f, ok := format.Frame(s.b); ok {
		s.ctrlLayout = format.DetectControllerLayout(s.b, f)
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
	for i := 0; i < n && !c.bad; i++ {
		c.take(8, levelDecoded) // account id64
		f := c.u8()
		g := c.u8()
		if g&0xE1 != 0 {
			c.bad = true
			return
		}
		if f&0x08 != 0 {
			c.take(1, levelFramed)
		}
		if f&0x10 != 0 {
			c.take(1, levelFramed)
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
	for i := 0; i < n && !c.bad; i++ {
		c.take(8, levelDecoded) // account id64
		f := c.u8()
		g := c.u8()
		flags := uint16(f) | uint16(g)<<8
		if flags&0xC000 != 0 {
			c.bad = true
			return
		}
		for _, bit := range []uint16{0x0008, 0x0010, 0x0020, 0x0040, 0x0080} {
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
			c.take(8, levelProbable) // pawn entity ref (Y11S3 shift)
		}
		if flags&0x0800 != 0 {
			c.take(8, levelProbable) // spectated account id64 (Y11S3 shift)
		}
		if flags&0x2000 != 0 {
			cnt := int(c.u32())
			if c.bad || cnt < 0 || cnt > (c.e-c.p)/9 {
				c.bad = true
				return
			}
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
	for i := 0; i < n && !c.bad; i++ {
		c.take(8, levelDecoded) // account id64
		f := c.u8()
		g := c.u8()
		if f&0x80 != 0 || g&0xF0 != 0 {
			c.bad = true
			return
		}
		if f&0x08 != 0 {
			c.take(1, levelFramed)
		}
		if f&0x10 != 0 {
			c.take(1, levelFramed)
		}
		if f&0x20 != 0 {
			c.take(1, levelFramed)
		}
		if f&0x40 != 0 {
			c.take(8, levelProbable) // entity observed by this player
		}
		if g&0x04 != 0 {
			c.take(8, levelProbable) // 2 x f32 (yaw/pitch)
		}
		if g&0x01 != 0 {
			c.take(8, levelProbable) // pawn entity ref (Y11S4 shift, Pass B)
		}
		if g&0x02 != 0 {
			c.take(8, levelProbable) // spectated player account id64 (Y11S4 shift, Pass B)
		}
		if g&0x08 != 0 {
			cnt := int(c.u32())
			if c.bad || cnt < 0 || cnt > (c.e-c.p)/9 {
				c.bad = true
				return
			}
			for j := 0; j < cnt && !c.bad; j++ {
				c.take(8, levelProbable) // target account id64
				c.take(1, levelFramed)
			}
		}
	}
}

// ---- Small sections (H-314, H-334, H-335, H-337, H-339, H-340) --------------
func gSmall(h uint32, c *cur) {
	l := c.e - c.p
	switch h {
	case sec6F97: // DecalChannel: [u32 n][n x 82] + trailing [u32 zcnt] freeze-zone list (H-337, H-412)
		n := int(c.u32())
		if c.bad || n < 0 || n > (c.e-c.p)/82 {
			c.bad = true
			return
		}
		for i := 0; i < n && !c.bad; i++ {
			c.take(16, levelProbable) // target/surface id + decal asset id
			c.take(16, levelFramed)   // 4 x f32 (mostly 1.0)
			c.take(12, levelProbable) // impact XYZ (H-337, probable)
			c.take(12, levelProbable) // unit surface normal
			c.take(12, levelProbable) // optional unit tangent / orientation axis (100% unit when non-zero, H-423)
			c.take(12, levelProbable) // decal scale (w, h, depth)
			c.take(2, levelFramed)    // flags
		}
		if c.p < c.e {
			zcnt := int(c.u32())
			if c.bad || zcnt < 0 || zcnt > 32 {
				c.bad = true
				return
			}
			for j := 0; j < zcnt && !c.bad; j++ {
				tag := c.u8()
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
	case sec832D: // TimelineChannel: Y11S3/Y11S4 typed events (H-334, H-414) or Y11S1 [u32 n][n x 57|41]
		c.try(true,
			func() { gTimelineTyped(c) },
			func() {
				n := int(c.u32())
				if c.bad || (l != 4+57*n && l != 4+41*n) {
					c.bad = true
					return
				}
				c.p = c.e
			},
		)
	case secF43A: // CameraEffectChannel: [u32 n_end][n_end x 16][u32 n_start][n_start x 16] (H-339)
		n1 := int(c.u32())
		if c.bad || n1 < 0 || 8+16*n1 > l {
			c.bad = true
			return
		}
		for i := 0; i < n1 && !c.bad; i++ {
			c.take(8, levelFramed)
			c.take(8, levelProbable) // account/target id64
		}
		n2 := int(c.u32())
		if c.bad || n2 < 0 || l != 8+16*(n1+n2) {
			c.bad = true
			return
		}
		for i := 0; i < n2 && !c.bad; i++ {
			c.take(8, levelFramed)
			c.take(8, levelProbable) // account/target id64
		}
	case secC1C2: // MarkerChannel: [u16 n][n x (55|112) B][u16 m][m x 42 B] (H-340, H-413)
		n := c.u16()
		if c.bad {
			return
		}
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
			c.take(12, levelProbable) // XYZ
			c.take(4, levelFramed)    // f32 (0 / 1.0)
			c.take(8, levelProbable)  // entity ref / id64
			c.take(8, levelFramed)
			c.take(4, levelProbable) // ping channel (3=red, 4=smart/yellow, H-413)
			c.take(8, levelFramed)
			c.take(4, levelProbable) // ping kind code (1=smart, 6=red, H-413)
			c.take(stride-48, levelFramed)
		}
		m := c.u16()
		if c.bad || (n == 0 && m == 0) || l != 4+stride*n+42*m {
			c.bad = true
			return
		}
		c.take(42*m, levelFramed)
	case sec6742: // DeferredChannel: always empty
		if l != 0 {
			c.bad = true
		}
	case sec1C78: // WorldChannel: [u8 mask][u32 duration_ms?][u8 round_index?][u16 phase?] (H-335, validated)
		m := c.u8()
		if c.bad || m == 0 || m&^0x07 != 0 {
			c.bad = true
			return
		}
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

func gTimelineTyped(c *cur) {
	n := int(c.u32())
	if c.bad || n < 0 {
		c.bad = true
		return
	}
	// H-334: Y11S4 typed events (probable until Pass B).
	for i := 0; i < n && !c.bad; i++ {
		kind := byte(c.u8())
		c.take(4, levelProbable) // event tick
		switch kind {
		case 0x01, 0x02: // kill / team-kill (62 B): weapon u64, killer pawn, killer seat, victim seat, headshot u8
			c.take(8, levelProbable) // weapon id
			c.take(8, levelProbable) // killer pawn ref
			c.take(8, levelProbable) // killer account id64
			c.take(8, levelProbable) // killer operator id
			c.take(4, levelProbable) // killer team
			c.take(8, levelProbable) // victim account id64
			c.take(8, levelProbable) // victim operator id
			c.take(4, levelProbable) // victim team
			c.take(1, levelProbable) // headshot flag
		case 0x03: // suicide (42 B): weapon u64, source u64, actor seat (20 B), hs u8
			c.take(8, levelProbable)
			c.take(8, levelProbable)
			c.take(20, levelProbable)
			c.take(1, levelProbable)
		case 0x05, 0x07: // DBNO / revive (53 B)
			c.take(8, levelProbable) // attacker pawn ref
			c.take(8, levelProbable) // attacker account id64
			c.take(8, levelProbable) // attacker operator id
			c.take(4, levelProbable) // attacker team
			c.take(8, levelProbable) // victim account id64
			c.take(8, levelProbable) // victim operator id
			c.take(4, levelProbable) // victim team
		case 0x09: // phase marker (9 B)
			c.take(4, levelProbable) // phase code (3 = action start)
		case 0x0A: // round / objective event (26 B)
			c.take(8, levelProbable) // actor account id64
			c.take(8, levelProbable) // actor operator id
			c.take(4, levelProbable) // actor team
			c.take(1, levelFramed)   // flag
		default:
			c.bad = true
		}
	}
}
