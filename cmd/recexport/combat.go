package main

import (
	"math"
	"sort"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// damageRow is a row of the damage.csv of all rounds: a loss of health linked to the shot that
// caused it (deduced, H-1506).
type damageRow struct {
	t              float64
	player, target string // shooter, player hit
	damage, health int
	at             vec    // impact on the player, noPlace if the file has none
	weapon         string // object of the shot (objects.csv), not written there
	weaponName     string // of the loadout, or of the gadget under the weapon that fired
}

// tradeRow is a row of the trades.csv of all rounds (deduced, H-1507).
type tradeRow struct {
	t      float64 // the trade kill
	player string  // who trades
	target string  // the killer who is killed back
	traded string  // the teammate killed first
	delay  float64 // seconds between the two kills
}

const (
	damageWindow  = 0.15 // s between the loss of health, the impact and the shot
	damageReach   = 0.5  // m between the impact and the line of fire
	tradeWindowS  = 5.0  // s between a kill and the kill back
	shotLeadAfter = 0.05 // a shot can be logged this long after its impact

	// For a loss with no impact (H-1918): the line of fire passes near the body, from
	// 0.1 m to 1.6 m above the feet, and can stop a little before it.
	bodyReach, lineMore       = 0.7, 1.0 // m
	bodyShotLead, bodyShotLag = 0.2, 0.1 // s, shot before and after the loss
)

// noPlace gives empty cells (vec.place).
var noPlace = vec{0, 0, 2 * reserveZ}

// bulletClass: damage types of HitInfo that are a bullet or a pellet.
func bulletClass(h format.HitInfo) bool { return h.DamageType <= 6 }

// damages links each loss of health with no other cause to an impact on that
// player less than 0.15 s away, and the impact to the line of fire passing less
// than 0.5 m from it, shot by another player 0.15 s before to 0.05 s after. The
// file has no impact for 5 % of the bullet hits: there, the line of fire that
// passes nearest to the body is used, if the hit words of the player say that a
// bullet has just hit him (H-1918).
func (b *builder) damages() {
	type impact struct {
		t  float64
		at vec
	}
	impacts := map[string][]impact{}
	for _, r := range b.worldRows["impacts.csv"] {
		if r[4] != "" {
			impacts[r[4]] = append(impacts[r[4]], impact{fnum(r[0]), rowVec(r, 1)})
		}
	}
	type line struct {
		t    float64
		a, c vec
		by   string
		obj  string
		gun  string
	}
	var lines []line
	for _, r := range b.worldRows["shots.csv"] {
		gun := ""
		if len(r) > shotSlot {
			gun = r[shotWeapon] // the name of the loadout: the object has often none
		}
		lines = append(lines, line{fnum(r[0]), rowVec(r, 3), rowVec(r, 6), r[1], r[2], gun})
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].t < lines[j].t })
	rows := append([]healthRow(nil), b.healths...)
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].label != rows[j].label {
			return rows[i].label < rows[j].label
		}
		return rows[i].t < rows[j].t
	})
	pos := indexPositions(b.positions)
	team := map[string]string{}
	for _, p := range b.players {
		team[p.label] = p.team
	}
	last := map[string]int{}
	for _, h := range rows {
		prev, seen := last[h.label]
		last[h.label] = h.health
		if !seen || h.health < 0 || prev < 0 || h.health >= prev || h.cause != "" {
			continue
		}
		var hit *impact
		for i, x := range impacts[h.label] {
			if d := math.Abs(x.t - h.t); d <= damageWindow && (hit == nil || d < math.Abs(hit.t-h.t)) {
				hit = &impacts[h.label][i]
			}
		}
		var shot *line
		// Several lines can pass near: the killer comes first, then an enemy, then
		// a teammate, and the nearest of them (H-1918).
		killer := ""
		if h.health == 0 {
			if k := b.killOf(h.label, h.t); k != nil {
				killer = k.player
			}
		}
		rank := func(by string) int {
			switch {
			case by == killer:
				return 0
			case team[by] != team[h.label]:
				return 1
			}
			return 2
		}
		nearest := func(from, to, reach float64, dist func(l line) float64) {
			best, near := 3, reach
			for i := sort.Search(len(lines), func(i int) bool { return lines[i].t >= from }); i < len(lines) && lines[i].t <= to; i++ {
				l := lines[i]
				if l.by == h.label || l.by == "" {
					continue
				}
				if d, k := dist(l), rank(l.by); d < reach && (k < best || k == best && d < near) {
					shot, best, near = &lines[i], k, d
				}
			}
		}
		at := noPlace
		if hit != nil {
			at = hit.at
			nearest(hit.t-damageWindow, hit.t+shotLeadAfter, damageReach, func(l line) float64 { return segmentDist(at, l.a, l.c) })
		}
		if shot == nil {
			words, how := b.lossHit(h.label, h.t)
			feet, ok := pos.at(h.label, h.t)
			if how != "new" || !bulletClass(words) || !ok {
				continue
			}
			nearest(h.t-bodyShotLead, h.t+bodyShotLag, bodyReach, func(l line) float64 { return lineToBody(feet, l.a, l.c) })
		}
		if shot == nil {
			continue
		}
		row := damageRow{t: h.t, player: shot.by, target: h.label, damage: prev - h.health, health: h.health, at: at, weapon: shot.obj, weaponName: shot.gun}
		b.damageRows = append(b.damageRows, row)
	}
	sort.SliceStable(b.damageRows, func(i, j int) bool { return b.damageRows[i].t < b.damageRows[j].t })
	if len(b.damageRows) > 0 {
		b.info.Confidence["damage"] = deduced
	}
}

// lineToBody is the distance from a body with its feet at f to the line of fire
// a-c, made 1 m longer.
func lineToBody(f, a, c vec) float64 {
	if l := a.dist(c); l > 0 {
		for k := range c {
			c[k] += (c[k] - a[k]) / l * lineMore
		}
	}
	best := math.Inf(1)
	for up := 0.1; up < 1.65; up += 0.25 {
		best = math.Min(best, segmentDist(vec{f[0], f[1], f[2] + up}, a, c))
	}
	return best
}

// segmentDist is the distance from p to the segment a-c.
func segmentDist(p, a, c vec) float64 {
	var ab, ap vec
	l := 0.0
	for k := 0; k < 3; k++ {
		ab[k], ap[k] = c[k]-a[k], p[k]-a[k]
		l += ab[k] * ab[k]
	}
	u := 0.0
	if l > 0 {
		u = (ab[0]*ap[0] + ab[1]*ap[1] + ab[2]*ap[2]) / l
	}
	u = math.Max(0, math.Min(1, u))
	return p.dist(vec{a[0] + u*ab[0], a[1] + u*ab[1], a[2] + u*ab[2]})
}

// trades finds the kills back: A kills B, then a teammate of B kills A less than
// 5 s later.
func (b *builder) trades() {
	team := map[string]string{}
	for _, p := range b.players {
		team[p.label] = p.team
	}
	var kills []event
	for _, e := range b.events {
		if e.kind == "kill" && e.player != "" && e.target != "" && team[e.player] != "" && team[e.player] != team[e.target] {
			kills = append(kills, e)
		}
	}
	for i, k := range kills {
		for j := i - 1; j >= 0; j-- {
			first := kills[j]
			if k.t-first.t > tradeWindowS {
				break
			}
			if first.player == k.target && team[first.target] == team[k.player] {
				b.tradeRows = append(b.tradeRows, tradeRow{k.t, k.player, k.target, first.target, roundTo(k.t-first.t, 1000)})
				break
			}
		}
	}
	if len(b.tradeRows) > 0 {
		b.info.Confidence["kills.traded"] = deduced
		b.info.Confidence["trades"] = deduced
	}
}
