package main

import (
	"math"
	"sort"
	"strings"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Melee blows (melee.csv): every blow with the knife, Aruni's and Skopós's
// punches, Azami's kunai, a shield and Sledge's hammer, whether it hit
// something or not.
//
// A blow is a span of updates where the melee word of the player's animation
// blob is not 0 (format.MeleeState, H-1620). The word is also written for the
// second body of Skopós, an entity of the player class with the same character
// as her own.
//
// What the blow hit is not written with it. It is taken from the data written
// at the contact, at the expected contact time and within reach (H-1622):
// a kill of the player with a melee weapon (kill feed), a hole left by the
// melee cause of the blow (hits.csv), or the end of an object. A loss of health
// without a kill is not used: on 725 rounds, as many of them fall at the contact
// time of a blow as 2 or 5 s away from it (H-1622). Without any of these the target is "unknown": the blow hit nothing,
// or a surface or a body the replay does not mark.

// swing is a span of non-zero melee word of a player.
type swing struct {
	label      string
	start, end float64
	shell      bool // Skopós's second body: the player's own position is not where she is
	track      []bodyAt
}

// bodyAt is a position of the body that swings.
type bodyAt struct {
	t float64
	p vec
}

// posAt is the position of the body nearest to t during the blow.
func (s *swing) posAt(t float64) (vec, bool) {
	best, ok := bodyAt{}, false
	for _, a := range s.track {
		if !ok || math.Abs(a.t-t) < math.Abs(best.t-t) {
			best, ok = a, true
		}
	}
	return best.p, ok
}

// Contact delays after the start of a blow, measured on the blows that left a
// hole (H-1621): median 0.254 s for the knife, punches and shields (p10 to p90:
// 0.218 to 0.259 s, 1 update), 0.546 s for the hammer (0.477 to 0.592 s).
const (
	meleeHitDelay  = 0.25
	hammerHitDelay = 0.55
	hammerMinSpan  = 1.2 // s; a knife blow lasts 0.84 s, a hammer blow 1.5 s
	meleeReach     = 2.7 // m from the eyes (1.5 m above the position) to the contact point: p99 2.2 m, max 2.66 m (H-1622)
)

// meleeTrack follows the melee word of each player during the entity walk.
type meleeTrack struct {
	open   map[string]*swing
	swings []*swing
}

// recordMelee reads the melee word of an update of the body of label. pos is
// the position of that body (the pawn, or Skopós's second body).
func (b *builder) recordMelee(label string, t float64, blob []byte, pos vec, hasPos, shell bool) {
	st, ok := format.MeleeState(blob)
	if !ok {
		return
	}
	m := &b.meleeTrack
	if m.open == nil {
		m.open = map[string]*swing{}
	}
	key := label
	if shell {
		key += "+"
	}
	s := m.open[key]
	if st == 0 {
		if s != nil {
			s.end = t
			delete(m.open, key)
		}
		return
	}
	if s == nil {
		s = &swing{label: label, start: t, shell: shell}
		m.open[key] = s
		m.swings = append(m.swings, s)
	}
	s.end = t
	if hasPos && s.shell {
		s.track = append(s.track, bodyAt{t, pos})
	}
}

// meleeCandidate is a contact that can be the target of a blow.
type meleeCandidate struct {
	t      float64
	target string // player, wall, floor, barricade, reinforcement, or the kind of an object
	player string // the player hit
	object string // O#
	hit    []string
	p      vec
	hasP   bool
	kill   bool   // from the kill feed
	by     string // the killer
	cause  string // hits.csv cause: melee, punch or sledgehammer
}

func (b *builder) melee() {
	m := &b.meleeTrack
	if len(m.swings) == 0 {
		return
	}
	op := map[string]string{}
	for _, p := range b.players {
		op[p.label] = p.operator
	}
	// Positions and aim of the players (positions.csv), by player.
	type aimAt struct {
		t          float64
		p          vec
		yaw, pitch float64
		hasAim     bool
	}
	track := map[string][]aimAt{}
	for _, r := range b.positions {
		track[r.label] = append(track[r.label], aimAt{r.t, vec{r.x, r.y, r.z}, r.yaw, r.pitch, r.hasAim})
	}
	// at is the last position and aim written before t (a row is written only
	// when the player moves or turns), else the first one after, if close.
	at := func(label string, t float64) (aimAt, bool) {
		rs := track[label]
		i := sort.Search(len(rs), func(i int) bool { return rs[i].t > t })
		if i > 0 && t-rs[i-1].t <= 3 {
			return rs[i-1], true
		}
		if i < len(rs) && rs[i].t-t <= 0.3 {
			return rs[i], true
		}
		return aimAt{}, false
	}

	// body is the position of the body that swings at t: the player's
	// position, or Skopós's second body.
	body := func(s *swing, t float64) (vec, bool) {
		if s.shell {
			return s.posAt(t)
		}
		a, ok := at(s.label, t)
		return a.p, ok
	}

	// Contacts.
	var cands []meleeCandidate
	for _, e := range b.events {
		if e.kind != "kill" || e.player == "" {
			continue
		}
		if w, ok := format.Weapons[parseID(e.weaponID)]; ok && w.Category == "melee" || strings.Contains(strings.ToLower(e.weapon), "hammer") {
			c := meleeCandidate{t: e.t, target: "player", player: e.target, kill: true, by: e.player}
			if a, ok := at(e.target, e.t); ok {
				c.p, c.hasP = vec{a.p[0], a.p[1], a.p[2] + 1.2}, true
			}
			cands = append(cands, c)
		}
	}
	for _, r := range b.worldRows["hits.csv"] {
		switch r[10] {
		case "melee", "punch", "sledgehammer":
		default:
			continue
		}
		target := r[13]
		if target == "map" {
			target = r[8] // wall or floor
		}
		c := meleeCandidate{t: fnum(r[1]), target: target, object: r[14], hit: r, p: rowVec(r, 2), hasP: true, cause: r[10]}
		cands = append(cands, c)
	}
	objPos := map[string]vec{}
	for _, r := range b.worldRows["object_states.csv"] {
		if r[4] != "" {
			objPos[r[1]] = rowVec(r, 4)
		}
	}
	for _, o := range b.objectRows {
		if o.end == "" || !meleeBreaks[o.kind] {
			continue
		}
		p, ok := objPos[o.label]
		if !ok {
			continue
		}
		cands = append(cands, meleeCandidate{t: fnum(o.end), target: o.kind, object: o.label, p: p, hasP: true})
	}

	// Pairs blow - contact, the best first: kill feed, then the closest in time.
	type pair struct {
		s, c  int
		score float64
	}
	var pairs []pair
	kinds := make([]string, len(m.swings))
	for i, s := range m.swings {
		delay, hammer := meleeHitDelay, s.end-s.start >= hammerMinSpan
		if hammer {
			delay = hammerHitDelay
		}
		kinds[i] = meleeKind(op[s.label], hammer)
		for j, c := range cands {
			if c.cause != "" && c.cause != meleeCause[kinds[i]] {
				continue
			}
			dt := c.t - (s.start + delay)
			if dt < -0.12 || dt > 0.2 {
				continue
			}
			if c.kill {
				if c.by != s.label {
					continue
				}
				pairs = append(pairs, pair{i, j, math.Abs(dt) - 10})
				continue
			}
			if c.player == s.label || !c.hasP {
				continue
			}
			p, ok := body(s, c.t)
			if !ok {
				continue
			}
			eye := vec{p[0], p[1], p[2] + 1.5}
			d := eye.dist(c.p)
			if d > meleeReach {
				continue
			}
			pairs = append(pairs, pair{i, j, math.Abs(dt) + d/20})
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].score < pairs[j].score })
	swingOf := map[int]int{}
	used := map[int]bool{}
	for _, p := range pairs {
		if _, ok := swingOf[p.s]; ok || used[p.c] {
			continue
		}
		swingOf[p.s], used[p.c] = p.c, true
	}

	for i, s := range m.swings {
		kind := kinds[i]
		tHit := s.start + meleeHitDelay
		if kind == "hammer" {
			tHit = s.start + hammerHitDelay
		}
		row := make([]string, len(worldHeaders["melee.csv"]))
		row[0], row[1], row[2], row[3] = num(roundTo(s.start, 1000)), clockAt(b.timers, s.start), s.label, kind
		target := "unknown"
		if j, ok := swingOf[i]; ok {
			c := cands[j]
			tHit, target = c.t, c.target
			row[11], row[12] = c.player, c.object
			if c.hit != nil {
				row[13] = c.hit[0]
				copy(row[14:17], c.hit[2:5])
				row[17], row[18] = c.hit[11], c.hit[9]
			} else if c.hasP && c.object != "" {
				copy(row[14:17], c.p.cells())
			}
		}
		row[4] = num(roundTo(tHit, 1000))
		if s.shell {
			if p, ok := s.posAt(tHit); ok {
				copy(row[5:8], p.cells())
			}
		} else if a, ok := at(s.label, tHit); ok {
			copy(row[5:8], a.p.cells())
			if a.hasAim {
				row[8], row[9] = num(a.yaw), num(a.pitch)
			}
		}
		row[10] = target
		b.table("melee.csv", row)
	}
	c := b.info.Confidence
	c["melee"] = probable               // H-1620
	c["melee.kind"] = deduced           // operator and length of the blow
	c["melee.t_hit"] = deduced          // H-1621
	c["melee.target"] = deduced         // H-1622
	c["melee.xyz_yaw_pitch"] = probable // positions.csv at t_hit
}

// meleeCause is the cause of hits.csv that each kind of blow leaves.
var meleeCause = map[string]string{"knife": "melee", "kunai": "melee", "shield": "melee",
	"punch": "punch", "skopos_punch": "punch", "hammer": "sledgehammer"}

// meleeBreaks are the kinds of objects (objects.kind) a blow can break.
var meleeBreaks = map[string]bool{"gadget": true, "drone": true, "camera": true, "map_camera": true, "barricade": true}

// meleeKind names the blow from the operator (players.operator) and its
// length.
func meleeKind(operator string, hammer bool) string {
	switch {
	case hammer:
		return "hammer"
	case operator == "ARUNI":
		return "punch"
	case strings.HasPrefix(operator, "SKOP"):
		return "skopos_punch"
	case operator == "AZAMI":
		return "kunai"
	case operator == "MONTAGNE" || operator == "BLITZ" || operator == "CLASH":
		return "shield"
	}
	return "knife"
}
