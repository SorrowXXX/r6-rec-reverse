package main

import (
	"fmt"
	"math"
	"strconv"
)

// Body sizes used for the classes, in metres above the floor or the sill.
const (
	cell        = 0.05
	bodyHalf    = 0.15 // half width of the body column
	bodyFoot    = 0.15 // the column starts this far above the feet
	standTop    = 1.5
	crouchTop   = 1.0
	sillLow     = 0.3
	sillHigh    = 1.4
	headLow     = 0.6 // sight band of a crouched or standing player
	headHigh    = 1.75
	bodyCovered = 0.9
)

// openingShapes writes openings.csv: opening (W1...), hit (its first),
// t, t_end (first and last hole), x, y, z (centre of its hits), holes, floor
// (feet height beside it, empty when no player came near), the union of the
// discs on a 5 cm grid: width and height of its extent, area, bottom and top
// above the floor, then class and crossed (rows of crossings.csv).
// class: stand (a column 0.3 m wide from the floor + 0.15 m to + 1.5 m fits,
// 90 % of it open), crouch (to + 1 m), vault (the same column above a sill 0.3
// to 1.4 m high), head (open between 0.6 and 1.75 m), foot (open lower only),
// none.
func (b *builder) openingShapes(ops []*opening) {
	n := 0
	for _, o := range ops {
		if len(o.holes) == 0 {
			continue
		}
		n++
		type disc struct{ u, z, r float64 }
		var ds []disc
		tEnd := o.t
		for _, r := range o.holes {
			tEnd = math.Max(tEnd, fnum(r[0]))
			fam := holeFamily(r[12])
			rad := holeRadius[fam]
			if scaled[fam] && len(r) > 16 && r[16] != "" {
				rad *= fnum(r[16])
			}
			if rad > 0 {
				p := rowVec(r, 1)
				ds = append(ds, disc{o.u(p), p[2], rad})
			}
		}
		// raster: cells by (iu, iz)
		open := map[[2]int]bool{}
		for _, d := range ds {
			for iu := int(math.Floor((d.u - d.r) / cell)); float64(iu)*cell <= d.u+d.r; iu++ {
				for iz := int(math.Floor((d.z - d.r) / cell)); float64(iz)*cell <= d.z+d.r; iz++ {
					cu, cz := (float64(iu)+0.5)*cell, (float64(iz)+0.5)*cell
					if math.Hypot(cu-d.u, cz-d.z) < d.r {
						open[[2]int{iu, iz}] = true
					}
				}
			}
		}
		row := []string{fmt.Sprintf("W%d", n), o.hit, num(o.t), num(tEnd)}
		row = append(row, o.c.cells()...)
		row = append(row, strconv.Itoa(len(o.holes)))
		floor := ""
		if o.hasFloor {
			floor = num(o.floor)
		}
		row = append(row, floor)
		if len(open) == 0 {
			row = append(row, "0", "0", "0", "", "", "none", strconv.Itoa(o.crossed))
			b.table("openings.csv", row)
			continue
		}
		u0, u1, z0, z1 := math.MaxInt, math.MinInt, math.MaxInt, math.MinInt
		for k := range open {
			u0, u1 = min(u0, k[0]), max(u1, k[0])
			z0, z1 = min(z0, k[1]), max(z1, k[1])
		}
		width, height := float64(u1-u0+1)*cell, float64(z1-z0+1)*cell
		area := float64(len(open)) * cell * cell
		row = append(row, num(roundTo(width, 100)), num(roundTo(height, 100)), num(roundTo(area, 100)))
		if !o.hasFloor {
			row = append(row, "", "", "", strconv.Itoa(o.crossed))
			b.table("openings.csv", row)
			continue
		}
		bottom, top := float64(z0)*cell-o.floor, float64(z1+1)*cell-o.floor
		// column reports whether a body column from lo to hi (heights above
		// the floor) fits somewhere along the opening.
		column := func(lo, hi float64) bool {
			zlo, zhi := int(math.Floor((o.floor+lo)/cell)), int(math.Floor((o.floor+hi)/cell))
			w := int(math.Round(2 * bodyHalf / cell))
			total := (zhi - zlo + 1) * w
			for iu := u0; iu+w-1 <= u1; iu++ {
				c := 0
				for a := iu; a < iu+w; a++ {
					for z := zlo; z <= zhi; z++ {
						if open[[2]int{a, z}] {
							c++
						}
					}
				}
				if float64(c) >= bodyCovered*float64(total) {
					return true
				}
			}
			return false
		}
		band := func(lo, hi float64) bool {
			for k := range open {
				if h := (float64(k[1])+0.5)*cell - o.floor; h >= lo && h <= hi {
					return true
				}
			}
			return false
		}
		class := "none"
		switch {
		case column(bodyFoot, standTop):
			class = "stand"
		case column(bodyFoot, crouchTop):
			class = "crouch"
		default:
			for s := sillLow; s <= sillHigh+1e-9; s += cell {
				if column(s+bodyFoot, s+crouchTop) {
					class = "vault"
					break
				}
			}
			if class != "none" {
				break
			}
			if band(headLow, headHigh) {
				class = "head"
			} else if band(0, headLow) {
				class = "foot"
			}
		}
		row = append(row, num(roundTo(bottom, 100)), num(roundTo(top, 100)), class, strconv.Itoa(o.crossed))
		b.table("openings.csv", row)
	}
	if n > 0 {
		b.info.Confidence["openings"] = deduced
	}
}
