package main

import (
	"math"
	"strconv"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Vaults and falls (moves.csv), effects on the players (player_effects.csv) and
// reinforced walls (reinforcements.csv).

const (
	minFall   = 0.5 // m; below, the word also changes when a player leaves a rope (H-1880)
	fallGap   = 0.1 // s without a change of the word: the player is on the ground
	effectGap = 0.1 // s; the word can go to 0 for one update during an effect
	fallPath  = 1.0 // s of positions kept to find where a fall starts
)

// moveRow is a vault, a climb onto a ledge or a fall.
type moveRow struct {
	t, end   float64
	hasEnd   bool
	player   string
	kind     string
	dz       float64
	from, to vec
}

// effectRow is an effect a player is under (H-1890).
type effectRow struct {
	t, end   float64
	hasEnd   bool
	player   string
	code     uint32
	duration float64 // 0 = none given
	at       vec
	source   string // deduced, see effectSources
	object   string
	by       string
}

// fallWord is the fall word of a player, and the fall in progress.
type fallWord struct {
	last float32
	open *moveRow
}

// moveTrack follows the words of format.PlayerMoves during the entity walk.
type moveTrack struct {
	read    bool
	vault   map[string]*moveRow
	effect  map[string]*effectRow
	fall    map[string]*fallWord
	path    map[string][]bodyAt
	moves   []*moveRow
	effects []*effectRow
}

// changeBody forgets where the player was and what his body did: he goes on in his
// other body, somewhere else (H-1937). This is no fall and no vault.
func (b *builder) changeBody(label string, t float64) {
	m := &b.moveTrack
	delete(m.path, label)
	delete(m.fall, label)
	delete(m.vault, label)
	if e := m.effect[label]; e != nil && !e.hasEnd {
		e.end, e.hasEnd = t, true
	}
	delete(m.effect, label)
	delete(b.meleeTrack.open, label)
}

// recordMoves reads an update of the body of label, at pos. out is the time the
// player died or left, +Inf if he did not.
func (b *builder) recordMoves(label string, t float64, blob []byte, pos vec, out float64) {
	w, ok := format.DecodePlayerMoves(blob)
	if !ok {
		return
	}
	m := &b.moveTrack
	if !m.read {
		*m = moveTrack{read: true, vault: map[string]*moveRow{}, effect: map[string]*effectRow{},
			fall: map[string]*fallWord{}, path: map[string][]bodyAt{}}
	}
	if t > out {
		if v := m.vault[label]; v != nil {
			v.end, v.hasEnd, v.to, v.dz = out, true, pos, pos[2]-v.from[2]
			delete(m.vault, label)
		}
		if e := m.effect[label]; e != nil {
			if !e.hasEnd {
				e.end, e.hasEnd = out, true
			}
			delete(m.effect, label)
		}
		return
	}

	path := append(m.path[label], bodyAt{t, pos})
	for len(path) > 1 && t-path[0].t > fallPath {
		path = path[1:]
	}
	m.path[label] = path

	v := m.vault[label]
	if v != nil && w.Vault == 0 {
		v.end, v.hasEnd, v.to, v.dz = t, true, pos, pos[2]-v.from[2]
		delete(m.vault, label)
	}
	if v == nil && w.Vault != 0 {
		v = &moveRow{t: t, player: label, kind: "vault", from: pos}
		if w.Vault == format.VaultUp {
			v.kind = "climb"
		}
		m.vault[label] = v
		m.moves = append(m.moves, v)
	}

	// The word grows during the fall and keeps the height after it.
	f := m.fall[label]
	if f == nil {
		f = &fallWord{last: w.FallHeight}
		m.fall[label] = f
	}
	if w.FallHeight != f.last {
		if f.open == nil || w.FallHeight < f.last {
			f.open = &moveRow{t: t, player: label, kind: "fall", from: pos}
			for i := len(path) - 2; i >= 0 && path[i].p[2] > f.open.from[2] && t-path[i].t < 0.5; i-- {
				f.open.t, f.open.from = path[i].t, path[i].p
			}
			m.moves = append(m.moves, f.open)
		}
		f.last = w.FallHeight
		f.open.end, f.open.hasEnd, f.open.to, f.open.dz = t, true, pos, -float64(w.FallHeight)
	} else if f.open != nil && t-f.open.end > fallGap {
		f.open = nil
	}

	e := m.effect[label]
	same := e != nil && w.Effect == e.code && float64(w.EffectSeconds) == e.duration
	switch {
	case same && (!e.hasEnd || t-e.end <= effectGap):
		e.hasEnd = false
	case e != nil && !e.hasEnd:
		e.end, e.hasEnd = t, true
	}
	if w.Effect != format.EffectNone && (!same || e.hasEnd) {
		e = &effectRow{t: t, player: label, code: w.Effect, duration: float64(w.EffectSeconds), at: pos}
		m.effect[label] = e
		m.effects = append(m.effects, e)
	}
}

// effectNames names the codes of PlayerMoves.Effect (H-1890).
var effectNames = map[uint32]string{
	format.EffectBlinded: "blinded", format.EffectGas: "gas", format.EffectConcussion: "concussion", format.EffectFire: "fire",
}

func (b *builder) moves() {
	endOf := func(has bool, t float64) string {
		if !has {
			return ""
		}
		return num(t)
	}
	for _, r := range b.moveTrack.moves {
		// The word also changes on a ladder or at the end of a rope, with no fall: the
		// position must go down too.
		if r.kind == "fall" && (r.dz > -minFall || r.from[2]-r.to[2] < -r.dz/2) {
			continue
		}
		row := []string{num(r.t), endOf(r.hasEnd, r.end), clockAt(b.timers, r.t), r.player, r.kind, "", "", "", "", "", "", "", ""}
		copy(row[6:], r.from.cells())
		if r.hasEnd {
			row[5] = num(roundTo(r.dz, 100))
			copy(row[9:], r.to.cells())
		}
		row[12] = b.rooms.at(r.player, r.t)
		b.table("moves.csv", row)
	}
	hazards := b.hazards()
	b.playerEffectSources(hazards)
	b.hazardTable(hazards)
	for _, r := range b.moveTrack.effects {
		name := effectNames[r.code]
		if name == "" {
			name = strconv.Itoa(int(r.code))
		}
		d := ""
		if r.duration > 0 && !math.IsInf(r.duration, 0) {
			d = num(roundTo(r.duration, 100))
		}
		row := append([]string{num(r.t), endOf(r.hasEnd, r.end), clockAt(b.timers, r.t), r.player, name, d, r.source, r.object, r.by}, r.at.cells()...)
		b.table("player_effects.csv", append(row, b.rooms.at(r.player, r.t)))
	}
	b.calls()
	b.statuses()
	b.actionExtras()
	b.gadgetFX()
	b.counters()
	b.reinforcements()
	b.gather()
	c := b.info.Confidence
	for table, levels := range map[string][][2]string{
		"moves":          {{"", probable}},                                         // H-1226, H-1880, H-1905
		"player_effects": {{"", probable}, {".source", deduced}, {".by", deduced}}, // H-1890, H-1907
		"map_hazards":    {{"", deduced}},                                          // H-1908
		"reinforcements": {{"", probable}, {".on", deduced}},                       // H-1906
	} {
		if len(b.worldRows[table+".csv"]) > 0 {
			for _, l := range levels {
				c[table+l[0]] = l[1]
			}
		}
	}
}

// hatchReinforcement is the only type of reinforcement laid on hatches. It takes
// 4.7 s, the nine others 4.4 s (H-1906).
const hatchReinforcement = 0x5E8C09105A

// reinforcements gives one row per wall or hatch a defender reinforces or starts
// to: the object has an owner from its first update, and gets the flag placed
// when the work is done (H-1906).
func (b *builder) reinforcements() {
	done := map[string]string{}
	at := map[string][]string{}
	for _, r := range b.worldRows["object_states.csv"] {
		if r[2] != inWorld {
			continue
		}
		if at[r[1]] == nil && r[4] != "" {
			at[r[1]] = r[4:7]
		}
		if r[3] == "true" && done[r[1]] == "" {
			done[r[1]] = r[0]
		}
	}
	for _, o := range b.objectRows {
		if o.kind != "reinforcement" || o.owner == "" {
			continue
		}
		on, end, result := "wall", done[o.label], "done"
		if o.typeID == hatchReinforcement {
			on = "hatch"
		}
		if end == "" {
			end, result = o.end, "stopped"
			if o.end == "" {
				result = ""
			}
		}
		xyz := at[o.label]
		if xyz == nil {
			xyz = []string{"", "", ""}
		}
		row := append([]string{num(o.t), end, clockAt(b.timers, o.t), o.owner, on, result}, xyz...)
		b.table("reinforcements.csv", append(row, b.rooms.at(o.owner, o.t), o.label))
	}
}
