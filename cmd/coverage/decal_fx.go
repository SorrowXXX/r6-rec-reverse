package main

import (
	"encoding/binary"
	"math"
)

// Decal impacts seen by the FXChannel (H-578). The decal system and the FX
// system write the same bullet impact independently: a pre-pass marks a
// DecalChannel record whose impact XYZ (+32) lies within 1 cm of an FX List 4
// position written within 2 ticks, and, when it does, whose surface normal
// (+44) is the Z axis of an FX `0x5EE5E952` surface-normal quaternion (List 5)
// of the same ticks.
const (
	decalXYZ    = 1 << 0
	decalNormal = 1 << 1
)

type fxPoint struct{ v [3]float64 }

func (s *scanner) collectDecalFX() {
	le := binary.LittleEndian
	f32 := func(i int) float64 { return float64(math.Float32frombits(le.Uint32(s.b[i:]))) }
	pos := map[int][]fxPoint{}
	axes := map[int][]fxPoint{}
	haveDecals := false
	for _, sc := range s.secs {
		switch sc.hash {
		case sec6F97:
			haveDecals = true
		case sec3D6A:
			for _, en := range sc.entries {
				if en[2] == 0 {
					continue
				}
				p, e, tick := en[0]+12, en[0]+12+en[2], en[1]
				era := fxEra(s.b, p, e)
				if era < 0 {
					continue
				}
				walkFX(s.b, p, e, era, func(list, a, z int) {
					switch {
					case list == 4:
						pos[tick] = append(pos[tick], fxPoint{[3]float64{f32(a + 8), f32(a + 12), f32(a + 16)}})
					case list == 5 && le.Uint32(s.b[a+4:]) == 0x5EE5E952:
						x, y, z, w := f32(a+8), f32(a+12), f32(a+16), f32(a+20)
						axes[tick] = append(axes[tick], fxPoint{[3]float64{2 * (x*z + w*y), 2 * (y*z - w*x), 1 - 2*(x*x+y*y)}})
					}
				})
			}
		}
	}
	if !haveDecals || len(pos) == 0 {
		return
	}
	ok := map[int]uint8{}
	for _, sc := range s.secs {
		if sc.hash != sec6F97 {
			continue
		}
		for _, en := range sc.entries {
			if en[2] < 4 {
				continue
			}
			p, tick := en[0]+12, en[1]
			n := int(le.Uint32(s.b[p:]))
			if n < 0 || 4+82*n > en[2] {
				continue
			}
			for i := 0; i < n; i++ {
				q := p + 4 + 82*i
				x, y, z := f32(q+32), f32(q+36), f32(q+40)
				var fl uint8
				for d := -2; d <= 2 && fl == 0; d++ {
					for _, c := range pos[tick+d] {
						if math.Abs(c.v[0]-x) < 0.01 && math.Abs(c.v[1]-y) < 0.01 && math.Abs(c.v[2]-z) < 0.01 {
							fl = decalXYZ
							break
						}
					}
				}
				if fl == 0 {
					continue
				}
				nx, ny, nz := f32(q+44), f32(q+48), f32(q+52)
				for d := -2; d <= 2 && fl&decalNormal == 0; d++ {
					for _, c := range axes[tick+d] {
						if c.v[0]*nx+c.v[1]*ny+c.v[2]*nz > 0.9999 {
							fl |= decalNormal
							break
						}
					}
				}
				ok[q] = fl
			}
		}
	}
	s.decalFX = ok
}

// decalLevel is the level of the decal impact XYZ (bit decalXYZ) or normal
// (bit decalNormal) of the record at q.
func (s *scanner) decalLevel(q int, bit uint8) level {
	if s.decalFX[q]&bit != 0 {
		return levelDecoded
	}
	return levelProbable
}
