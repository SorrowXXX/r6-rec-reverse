package main

import (
	"math"
	"sort"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Rappels (H-1664, H-1921): the time on a rope comes from the movement of the
// player (posture.csv "rappel") and from his rope phase, the rope from the rope entities, whose updates give
// the anchor on the roof, the top of the rope at the edge and its bottom at the
// harness of the player.

// ropeSample is an update of a rope with its polyline.
type ropeSample struct {
	t       float64
	rope    string
	anchor  vec // roof anchor (W = 0)
	lip     vec // top of the rope at the edge (W = 1)
	harness vec // bottom of the rope, at the player (W = 3)
	ok      [3]bool
}

// bodyFrame is the orientation of a character: 0 upright, 1 on a wall (its up
// axis horizontal), 2 on a wall head down (its forward axis pointing down).
type bodyFrame struct {
	t     float64
	frame int
}

func frameOf(q [4]float32) int {
	up := rotate(q, [3]float32{0, 0, 1})
	if math.Abs(up[2]) > 0.5 {
		return 0
	}
	if fwd := rotate(q, [3]float32{0, 1, 0}); fwd[2] < -0.5 {
		return 2
	}
	return 1
}

// headDown is the time spent head down from t to end (end < 0: not known, only
// the stretches that stop are counted). The frames are the changes only: the one
// before t tells how the player takes the rope.
func headDown(frames []bodyFrame, t, end float64) float64 {
	last := end
	if end < 0 {
		last = math.Inf(1)
	}
	down, from := 0.0, -1.0
	for _, f := range frames {
		if f.t > last {
			break
		}
		if from >= 0 {
			down += math.Max(f.t, t) - from
			from = -1
		}
		if f.frame == 2 {
			from = math.Max(f.t, t)
		}
	}
	if from >= 0 && end >= 0 {
		down += end - from
	}
	return down
}

// readRope keeps the polyline of a rope update.
func (b *builder) readRope(t float64, label string, pay []byte) {
	isAnchor, anchor, pts, ok := format.DecodeRopeUpdate(pay)
	if !ok {
		return
	}
	if b.ropeAnchor == nil {
		b.ropeAnchor = map[string]vec{}
	}
	if isAnchor {
		b.ropeAnchor[label] = toVec(anchor)
		return
	}
	s := ropeSample{t: t, rope: label}
	for _, p := range pts {
		k := -1
		switch math.Round(float64(p.W)) {
		case 0:
			k = 0
		case 1:
			k = 1
		case 3:
			k = 2
		}
		if k < 0 || s.ok[k] {
			continue
		}
		v := toVec(p.Pos)
		switch k {
		case 0:
			s.anchor = v
		case 1:
			s.lip = v
		case 2:
			s.harness = v
		}
		s.ok[k] = true
	}
	if a, known := b.ropeAnchor[label]; !s.ok[0] && known {
		s.anchor, s.ok[0] = a, true
	}
	if s.ok[0] {
		b.ropeAnchor[label] = s.anchor
	}
	if s.ok[1] && s.ok[2] {
		b.ropeLog = append(b.ropeLog, s)
	}
}

// ropeStay is a stay of a player on a rope. end < 0: not over.
type ropeStay struct {
	player string
	t, end float64
	phased bool // the rope phase is known in this season
	window bool // he swings in by a window or onto a balcony
}

// recordRappel follows the stays on a rope, one update of a player at a time.
// A player who takes his phone on the rope (drone, camera) has the movement
// "phone" and no longer "rappel", but he keeps his rope phase: he is still there.
func (b *builder) recordRappel(label string, t float64, movement string, blob []byte) {
	m, phased := format.DecodePlayerMoves(blob)
	s := b.ropeOpen[label]
	on := movement == "rappel" || movement == "phone" && s != nil && phased && m.RopePhase != format.RopeNone
	if !on {
		if s != nil {
			s.end = t
			delete(b.ropeOpen, label)
		}
		return
	}
	if s == nil {
		if b.ropeOpen == nil {
			b.ropeOpen = map[string]*ropeStay{}
		}
		s = &ropeStay{player: label, t: t, end: -1, phased: phased}
		b.ropeOpen[label] = s
		b.ropeStays = append(b.ropeStays, s)
	}
	if phased && m.RopePhase == format.RopeWindow {
		s.window = true
	}
}

// rappels writes rappels.csv: one row per stay on a rope. The rope is the one
// whose bottom is nearest to the player while he is on it (median distance).
// "outward" is the horizontal direction from the anchor to the top of the rope:
// out of the building. "end" says how it ended: death, window (the rope phase
// of a swing in, by a window or onto a balcony), top (1 s after, more than 0.3 m behind the plane of the
// wall and less than 1.5 m below the top of the rope: over the edge), released
// (let go), or empty when the round ends first. Without the rope phase, window
// is behind the wall and lower than top.
func (b *builder) rappels() {
	spans := b.ropeStays
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].t != spans[j].t {
			return spans[i].t < spans[j].t
		}
		return spans[i].player < spans[j].player
	})
	if len(spans) == 0 {
		return
	}
	pos := map[string][]posRow{}
	for _, p := range b.positions {
		pos[p.label] = append(pos[p.label], p)
	}
	at := func(l string, t float64) (vec, bool) {
		ps := pos[l]
		i := sort.Search(len(ps), func(i int) bool { return ps[i].t > t }) - 1
		if i < 0 {
			return vec{}, false
		}
		return vec{ps[i].x, ps[i].y, ps[i].z}, true
	}
	death := map[string]float64{}
	for _, e := range b.events {
		if e.kind == "death" {
			death[e.player] = e.t
		}
	}
	for _, s := range spans {
		last := s.end
		if last < 0 {
			last = math.Inf(1)
		}
		// The rope of the player: the one whose bottom is nearest to him.
		dist := map[string][]float64{}
		for _, r := range b.ropeLog {
			if r.t < s.t || r.t > last {
				continue
			}
			if p, ok := at(s.player, r.t); ok {
				dist[r.rope] = append(dist[r.rope], math.Hypot(p[0]-r.harness[0], p[1]-r.harness[1]))
			}
		}
		rope, best := "", 2.0
		for k, d := range dist {
			sort.Float64s(d)
			if m := d[len(d)/2]; m < best || m == best && k < rope {
				rope, best = k, m
			}
		}
		row := []string{num(s.t), "", s.player, rope, "", "", "", "", "", "", "", "", "", ""}
		if s.end >= 0 {
			row[1] = num(s.end)
		}
		// Anchor and outward direction: the first sample of the rope in the span.
		var lip, out vec
		hasRope := false
		for _, r := range b.ropeLog {
			if r.rope == rope && r.t >= s.t && r.t <= last && r.ok[0] {
				d := vec{r.lip[0] - r.anchor[0], r.lip[1] - r.anchor[1], 0}
				if n := math.Hypot(d[0], d[1]); n > 0.05 {
					lip, out, hasRope = r.lip, vec{d[0] / n, d[1] / n, 0}, true
					copy(row[4:7], r.anchor.cells())
					row[7], row[8] = num(roundTo(out[0], 100)), num(roundTo(out[1], 100))
					break
				}
			}
		}
		// Heights and time head down.
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range pos[s.player] {
			if p.t >= s.t && p.t <= last {
				lo, hi = math.Min(lo, p.z), math.Max(hi, p.z)
			}
		}
		if lo <= hi {
			row[9], row[10] = num(roundTo(lo, 100)), num(roundTo(hi, 100))
		}
		row[11] = num(roundTo(headDown(b.bodyFrames[s.player], s.t, s.end), 100))
		// How it ends.
		switch d, dead := death[s.player]; {
		case s.end < 0:
		case dead && d <= s.end+0.5:
			row[12] = "death"
		case s.window:
			row[12] = "window"
		case hasRope:
			if p, ok := at(s.player, s.end+1); ok {
				behind := dot3(sub3(p, lip), out)
				switch {
				case behind < -0.3 && p[2] > lip[2]-1.5:
					row[12] = "top"
				case behind < -0.3 && !s.phased:
					row[12] = "window"
				default:
					row[12] = "released"
				}
			}
		}
		if rope != "" {
			row[13] = num(roundTo(best, 100))
		}
		b.table("rappels.csv", row)
	}
	b.info.Confidence["rappels"] = probable
}
