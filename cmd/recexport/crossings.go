package main

import (
	"math"
	"sort"
)

// Crossings (H-1667): the players who pass through an opening made in a wall
// of the map, and how. An opening is a set of wall hits (hits.csv, on the map
// or a reinforcement) chained less than openingLink apart on the same plane. A
// player crosses it when two of his positions less than 0.6 s apart lie on
// both sides of the plane, after its first hit, at a place where the holes
// meet his body: holes less than their reach along the wall, from at most
// feet + 0.3 m + reach up to at least feet + 1 m - reach. The reach of a hole
// is openingReach, or blastReach for a blast, a charge or a blow, whose one
// hole is the centre of a large cut. The floor is the most common feet height
// of the players near the opening; rise is the feet above it at the crossing.
// A crossing at a place where someone crossed before the opening existed is
// dropped (a door or a window). way: vault when posture.csv shows a vault less
// than 0.6 s away, else prone, crouch or walk from the stance at the crossing.
const (
	openingLink  = 0.8
	openingReach = 0.4
	blastReach   = 0.9
	// openingLag: the hits of a wall come in batches and can be written up to
	// 3 s late; a crossing at the same place (0.45 m along the wall) more than
	// this before the first hit is through a door or a window: dropped.
	openingLag = 3.0
)

// bigCuts are the hit causes whose hole is the centre of a large cut.
var bigCuts = map[string]bool{"selma": true, "blast": true, "": true, "sledgehammer": true, "melee": true, "punch": true}

type cutPoint struct {
	p     dvec
	reach float64
}

type opening struct {
	hit        string // the first hit
	t          float64
	n          [2]float64 // horizontal normal
	off        float64    // plane offset along n
	pts        []cutPoint // hole points
	zmin, zmax float64
	umin, umax float64
	c          dvec
	floor      float64
	hasFloor   bool
	holes      [][]string // its rows of holes.csv
	crossed    int
}

func (b *builder) openings() []*opening {
	hits := b.worldRows["hits.csv"]
	var idx []int
	for i, h := range hits {
		if (h[13] == "map" || h[13] == "reinforcement") && h[8] == "wall" {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return nil
	}
	holesOf := map[string][][]string{}
	for _, r := range b.worldRows["holes.csv"] {
		if len(r) > 11 && r[11] != "" {
			holesOf[r[11]] = append(holesOf[r[11]], r)
		}
	}
	par := make([]int, len(idx))
	for i := range par {
		par[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for par[i] != i {
			par[i] = par[par[i]]
			i = par[i]
		}
		return i
	}
	P := make([]dvec, len(idx))
	D := make([]dvec, len(idx))
	for k, i := range idx {
		P[k], D[k] = rowVec(hits[i], 2), rowVec(hits[i], 5)
	}
	for i := range idx {
		for j := i + 1; j < len(idx); j++ {
			d := sub3(P[j], P[i])
			if math.Abs(d[0]) > openingLink || math.Abs(d[1]) > openingLink || math.Abs(d[2]) > openingLink {
				continue
			}
			if math.Abs(D[i][0]*D[j][0]+D[i][1]*D[j][1]) < 0.9 || math.Abs(D[i][0]*d[0]+D[i][1]*d[1]) > 0.5 {
				continue
			}
			if P[i].dist(P[j]) < openingLink {
				par[find(i)] = find(j)
			}
		}
	}
	groups := map[int][]int{}
	var roots []int
	for k := range idx {
		r := find(k)
		if groups[r] == nil {
			roots = append(roots, r)
		}
		groups[r] = append(groups[r], k)
	}
	var out []*opening
	for _, r := range roots {
		g := groups[r]
		o := &opening{t: math.Inf(1)}
		for _, k := range g {
			h := hits[idx[k]]
			o.n[0] += D[k][0]
			o.n[1] += D[k][1]
			if t := fnum(h[1]); t < o.t {
				o.t, o.hit = t, h[0]
			}
			reach := openingReach
			if blastCauses[h[10]] || bigCuts[h[10]] {
				reach = blastReach
			}
			o.pts = append(o.pts, cutPoint{P[k], reach})
			for _, r := range holesOf[h[0]] {
				o.pts = append(o.pts, cutPoint{rowVec(r, 1), reach})
				o.holes = append(o.holes, r)
			}
			for i := range o.c {
				o.c[i] += P[k][i] / float64(len(g))
			}
		}
		l := math.Hypot(o.n[0], o.n[1])
		if l == 0 {
			continue
		}
		o.n[0], o.n[1] = o.n[0]/l, o.n[1]/l
		o.off = o.c[0]*o.n[0] + o.c[1]*o.n[1]
		o.zmin, o.zmax, o.umin, o.umax = math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, c := range o.pts {
			u := o.u(c.p)
			o.zmin, o.zmax = math.Min(o.zmin, c.p[2]-c.reach), math.Max(o.zmax, c.p[2]+c.reach)
			o.umin, o.umax = math.Min(o.umin, u-c.reach), math.Max(o.umax, u+c.reach)
		}
		out = append(out, o)
	}
	return out
}

// u is the position of p along the wall.
func (o *opening) u(p dvec) float64 { return -p[0]*o.n[1] + p[1]*o.n[0] }

// fits reports whether the holes meet a body whose feet cross at u, z.
func (o *opening) fits(u, z float64) bool {
	lo, hi, any := math.Inf(1), math.Inf(-1), false
	for _, c := range o.pts {
		if math.Abs(o.u(c.p)-u) < c.reach {
			lo, hi, any = math.Min(lo, c.p[2]-c.reach), math.Max(hi, c.p[2]+c.reach), true
		}
	}
	return any && lo <= z+0.3 && hi >= z+1
}

// crossings writes crossings.csv: t, player, hit (the first hit of the
// opening), x, y, z, rise, stance, way. It returns the openings, with their
// floor and number of crossings.
func (b *builder) crossings() []*opening {
	ops := b.openings()
	if len(ops) == 0 || len(b.positions) == 0 {
		return ops
	}
	pos := map[string][]posRow{}
	var players []string
	for _, p := range b.positions {
		if pos[p.label] == nil {
			players = append(players, p.label)
		}
		pos[p.label] = append(pos[p.label], p)
	}
	sort.Strings(players)
	type pose struct {
		t              float64
		stance, motion string
	}
	poses := map[string][]pose{}
	for _, r := range b.worldRows["posture.csv"] {
		poses[r[1]] = append(poses[r[1]], pose{fnum(r[0]), r[2], r[6]})
	}
	type row struct {
		t   float64
		r   []string
		key string
	}
	var rows []row
	for _, o := range ops {
		// the floor: the most common feet height (to 0.1 m) near the opening
		count := map[int]int{}
		best, bn := 0, 0
		for _, l := range players {
			for _, p := range pos[l] {
				if math.Abs(p.x-o.c[0]) < 2.5 && math.Abs(p.y-o.c[1]) < 2.5 && p.z > o.zmin-1.8 && p.z < o.zmax-0.4 {
					k := int(math.Round(p.z * 10))
					count[k]++
					if c := count[k]; c > bn || c == bn && k < best {
						best, bn = k, c
					}
				}
			}
		}
		if bn == 0 {
			continue
		}
		floor := float64(best) / 10
		o.floor, o.hasFloor = floor, true
		var found []row
		var us, natural []float64 // where each crossing passes, and the crossings before the opening
		for _, l := range players {
			ps := pos[l]
			for i := 1; i < len(ps); i++ {
				a, c := ps[i-1], ps[i]
				if c.t-a.t >= 0.6 {
					continue
				}
				sa := a.x*o.n[0] + a.y*o.n[1] - o.off
				sc := c.x*o.n[0] + c.y*o.n[1] - o.off
				if sa*sc >= 0 || math.Abs(sa) <= 0.05 || math.Abs(sc) <= 0.05 {
					continue
				}
				k := sa / (sa - sc)
				x := dvec{a.x + k*(c.x-a.x), a.y + k*(c.y-a.y), a.z + k*(c.z-a.z)}
				t := a.t + k*(c.t-a.t)
				u := o.u(x)
				if u < o.umin || u > o.umax || x[2] < o.zmin-1.6 || x[2] > o.zmax || !o.fits(u, x[2]) {
					continue
				}
				if t < o.t-openingLag {
					natural = append(natural, u)
					continue
				}
				if t < o.t {
					continue
				}
				stance, vault := "", false
				for _, q := range poses[l] {
					if q.t <= t {
						stance = q.stance
					}
					if q.t >= t-0.6 && q.t <= t+0.6 && q.motion == "vault" {
						vault = true
					}
					if q.t > t+0.6 {
						break
					}
				}
				way := "walk"
				switch {
				case vault:
					way = "vault"
				case stance == "prone":
					way = "prone"
				case stance == "crouching":
					way = "crouch"
				}
				r := append([]string{num(roundTo(t, 1000)), l, o.hit}, x.cells()...)
				r = append(r, num(roundTo(x[2]-floor, 100)), stance, way)
				found = append(found, row{t, r, l + o.hit})
				us = append(us, u)
			}
		}
	next:
		for i, f := range found {
			for _, u := range natural {
				if math.Abs(us[i]-u) < 0.45 {
					continue next
				}
			}
			rows = append(rows, f)
			o.crossed++
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].t != rows[j].t {
			return rows[i].t < rows[j].t
		}
		return rows[i].key < rows[j].key
	})
	for _, r := range rows {
		b.table("crossings.csv", r.r)
	}
	if len(rows) > 0 {
		b.info.Confidence["crossings"] = deduced
	}
	return ops
}
