package main

import (
	"math"
	"strconv"
)

// Heals (heals.csv): one row per heal, deduced from the gains of health of
// health.csv and their causes (healCauses).

const (
	healGap     = 0.8 // s between two gains of one heal; the slowest, the Kóna Station, gives 1 every 0.3 to 0.5 s
	patchHealth = 100 // health after a revive by Doc's Healing Patch; the other revives give 20 or 30 (H-1711)
)

type healRow struct {
	t, end   float64
	player   string
	source   string // health.cause, "" = unknown
	by       string
	from, to int
	revive   bool
	distance float64
	hasDist  bool
}

// heals groups the gains of one player with the same cause, healGap apart at
// most and with no loss of health between them.
func (b *builder) heals() {
	last := map[string]int{}    // player -> his last row in b.healths
	running := map[string]int{} // player -> his running heal in b.healRows
	for i, h := range b.healths {
		p, seen := last[h.label]
		last[h.label] = i
		if !seen || h.health < 0 || b.healths[p].health < 0 {
			continue
		}
		prev := b.healths[p]
		if h.health < prev.health || h.cause == "body_swap" {
			delete(running, h.label)
			continue
		}
		if h.health == prev.health {
			continue
		}
		revive := h.cause == "revive"
		if k, ok := running[h.label]; ok && !revive {
			if r := &b.healRows[k]; r.source == h.cause && r.by == h.by && h.t-r.end <= healGap {
				r.end, r.to = h.t, h.health
				continue
			}
		}
		r := healRow{t: h.t, end: h.t, player: h.label, source: h.cause, by: h.by, from: prev.health, to: h.health, revive: revive}
		if h.by != "" && h.by != h.label {
			r.distance, r.hasDist = b.playerDistance(h.by, h.label, h.t)
		}
		running[h.label] = len(b.healRows)
		b.healRows = append(b.healRows, r)
	}
	if len(b.healRows) > 0 {
		b.info.Confidence["heals"] = deduced
	}
}

// playerDistance is the distance between two players at t, from their last
// position of positions.csv.
func (b *builder) playerDistance(p, q string, t float64) (float64, bool) {
	var at [2]posRow
	var ok [2]bool
	for _, r := range b.positions {
		if r.t > t {
			continue
		}
		for i, l := range [2]string{p, q} {
			if r.label == l && (!ok[i] || r.t >= at[i].t) {
				at[i], ok[i] = r, true
			}
		}
	}
	if !ok[0] || !ok[1] {
		return 0, false
	}
	return dvec{at[0].x, at[0].y, at[0].z}.dist(dvec{at[1].x, at[1].y, at[1].z}), true
}

// eHeals are the times when Doc's E-HEAL Monitor heals a player: the effect is
// there from the first gain of health to the last one (H-1710).
func (b *builder) eHeals() (spans [][2]float64) {
	for _, r := range b.worldRows["effects.csv"] {
		if r[4] != "e_heal" {
			continue
		}
		end := math.Inf(1)
		if r[1] != "" {
			end = fnum(r[1])
		}
		spans = append(spans, [2]float64{fnum(r[0]), end})
	}
	return spans
}

func (r *round) healTable() [][]string {
	rows := [][]string{{"t", "t_end", "clock", "player", "source", "by", "health_from", "health_to", "revive", "distance"}}
	for _, h := range r.healRows {
		d := ""
		if h.hasDist {
			d = num(roundTo(h.distance, 10))
		}
		rows = append(rows, []string{num(h.t), num(h.end), clockAt(r.timers, h.t), h.player, h.source, h.by,
			strconv.Itoa(h.from), strconv.Itoa(h.to), strconv.FormatBool(h.revive), d})
	}
	return rows
}
