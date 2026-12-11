package main

import (
	"math"
	"sort"
)

// damageRow is a row of damage.csv: a loss of health linked to the shot that
// caused it (deduced, H-1506).
type damageRow struct {
	t              float64
	player, target string // shooter, player hit
	damage, health int
	at             vec    // impact on the player
	weapon         string // object of the shot (objects.csv), not written in damage.csv
}

// tradeRow is a row of trades.csv (deduced, H-1507).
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
)

// damages links each loss of health with no other cause to an impact on that
// player less than 0.15 s away, and the impact to the line of fire passing less
// than 0.5 m from it, shot by another player 0.15 s before to 0.05 s after.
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
	}
	var lines []line
	for _, r := range b.worldRows["shots.csv"] {
		lines = append(lines, line{fnum(r[0]), rowVec(r, 3), rowVec(r, 6), r[1], r[2]})
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].t < lines[j].t })
	rows := append([]healthRow(nil), b.healths...)
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].label != rows[j].label {
			return rows[i].label < rows[j].label
		}
		return rows[i].t < rows[j].t
	})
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
		if hit == nil {
			continue
		}
		from := sort.Search(len(lines), func(i int) bool { return lines[i].t >= hit.t-damageWindow })
		shooter, obj, best := "", "", damageReach
		for _, l := range lines[from:] {
			if l.t > hit.t+shotLeadAfter {
				break
			}
			if l.by == h.label || l.by == "" {
				continue
			}
			if d := segmentDist(hit.at, l.a, l.c); d < best {
				shooter, obj, best = l.by, l.obj, d
			}
		}
		if shooter == "" {
			continue
		}
		row := damageRow{t: h.t, player: shooter, target: h.label, damage: prev - h.health, health: h.health, at: hit.at, weapon: obj}
		b.damageRows = append(b.damageRows, row)
	}
	sort.SliceStable(b.damageRows, func(i, j int) bool { return b.damageRows[i].t < b.damageRows[j].t })
	if len(b.damageRows) > 0 {
		b.info.Confidence["damage"] = deduced
	}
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
		b.info.Confidence["trades"] = deduced
	}
}
