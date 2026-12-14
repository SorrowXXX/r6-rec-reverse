package main

import (
	"math"
	"unicode/utf8"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// HUDChannel properties of PlayerViewModel read here (data/hashes.csv, H-406).
const (
	propHasLeft           uint32 = 0x6C4335CA // bool: the player left the match
	propHasBeenDiscovered uint32 = 0x8A11F241 // bool: the player was spotted (H-1503)
	propSpawnLocationVM   uint32 = 0x49EC7D97 // PlayerViewModel -> SpawnLocationVoteViewModel
	compBombDefuser       uint32 = 0x2959F6D0 // EntityChannel component of the map bombs (H-508)
)

// statusEvents adds the events that come from a flag of the player or of the
// map: player_left, spotted and objective_located (H-1503, H-1504).
func (b *builder) statusEvents() {
	account := map[uint64]uint64{}
	for i := range b.ops {
		op := &b.ops[i]
		if op.IsSet() && op.Hash == format.PropAccountID && account[op.Obj] == 0 {
			account[op.Obj], _ = op.U64()
		}
	}
	kinds := map[uint32]string{propHasLeft: "player_left", propHasBeenDiscovered: "spotted"}
	type key struct {
		obj  uint64
		hash uint32
	}
	state := map[key]bool{}
	slot := map[uint64]uint64{} // object -> account it shows now
	gone := map[string]bool{}
	for i := range b.ops {
		op := &b.ops[i]
		// When a player leaves, the game gives his place to another account. This
		// shows a replacement who leaves in turn: the flag of the place was already
		// set by the player he replaced (H-1716).
		if op.IsSet() && op.Hash == format.PropAccountID {
			now, _ := op.U64()
			old := slot[op.Obj]
			slot[op.Obj] = now
			if p := b.byAccount[old]; op.Tick >= 0 && old != 0 && now != old && p != nil && !gone[p.label] && state[key{op.Obj, propHasLeft}] {
				if t, ok := b.seconds(op.Tick); ok {
					gone[p.label] = true
					b.events = append(b.events, event{t: t, kind: "player_left", player: p.label, confidence: probable})
				}
			}
			continue
		}
		kind, ok := kinds[op.Hash]
		if !ok || !op.IsSet() || len(op.Val) != 1 {
			continue
		}
		k := key{op.Obj, op.Hash}
		on := op.Val[0] != 0
		was := state[k]
		state[k] = on
		// The prelude is the state at the start: only a change during the round is an event.
		if op.Tick < 0 || !on || was {
			continue
		}
		p := b.byAccount[account[op.Obj]]
		if p == nil {
			continue
		}
		if t, ok := b.seconds(op.Tick); ok {
			gone[p.label] = gone[p.label] || kind == "player_left"
			b.events = append(b.events, event{t: t, kind: kind, player: p.label, confidence: probable})
		}
	}
	if t, ok := b.objectiveLocated(); ok {
		b.events = append(b.events, event{t: t, kind: "objective_located", confidence: probable})
	}
}

// dropLeaverDeaths removes the death the file writes for a player who already
// left: his life state is created again later, dead, with no kill, and the
// scoreboard does not count it (H-1715).
func (b *builder) dropLeaverDeaths() {
	left := map[string]float64{}
	for _, e := range b.events {
		if t, ok := left[e.player]; e.kind == "player_left" && (!ok || e.t < t) {
			left[e.player] = e.t
		}
	}
	keep := b.events[:0]
	for _, e := range b.events {
		if t, ok := left[e.player]; e.kind == "death" && ok && e.t > t && !b.killedAt(e.player, e.t) {
			continue
		}
		keep = append(keep, e)
	}
	b.events = keep
}

// killedAt tells if a kill of the player comes less than 1 s from t.
func (b *builder) killedAt(label string, t float64) bool {
	for _, e := range b.events {
		if e.kind == "kill" && e.target == label && math.Abs(e.t-t) < 1 {
			return true
		}
	}
	return false
}

// outAt gives when each player is out of the round: his death, or the time he
// left, for a player with no death and no kill after that.
func (b *builder) outAt() map[string]float64 {
	out, left := map[string]float64{}, map[string]float64{}
	for _, e := range b.events {
		switch e.kind {
		case "death":
			if _, ok := out[e.player]; !ok {
				out[e.player] = e.t
			}
		case "player_left":
			left[e.player] = e.t
		case "kill":
			if t, ok := left[e.player]; ok && e.t > t {
				delete(left, e.player)
			}
		}
	}
	for l, t := range left {
		if _, ok := out[l]; !ok {
			out[l] = t
		}
	}
	return out
}

// objectiveLocated returns the time the bit "discovered" (0x01 of the global
// mask) of the map bombs is first set during the round.
func (b *builder) objectiveLocated() (float64, bool) {
	bombs := map[uint64]bool{}
	for _, s := range format.EntitySpawns(b.r.Data, b.f) {
		if len(s.Components) == 1 && s.Components[0] == compBombDefuser {
			bombs[s.Ref] = true
		}
	}
	if len(bombs) == 0 {
		return 0, false
	}
	tick := -1
	known := false
	format.WalkEntities(b.r.Data, b.f, func(e format.EntityRecord) {
		// An update with the component group only: [arch u32][0x40][body].
		if tick >= 0 || !bombs[e.Ref] || e.Kind != 0x60 || len(e.Payload) < 6 || e.Payload[4] != 0x40 {
			return
		}
		st, ok := format.DecodeBombDefuserState(e.Payload[5:])
		if !ok || !st.HasGlobal {
			return
		}
		if e.Tick < 0 {
			known = known || st.SiteDiscovered()
			return
		}
		if st.SiteDiscovered() && !known {
			tick = e.Tick
		}
	})
	if tick < 0 {
		return 0, false
	}
	return b.seconds(tick)
}

// spawns sets the spawn point each attacker chose: the last LocationName of the
// player's SpawnLocationVoteViewModel before the action phase (H-1505).
func (b *builder) spawns() {
	account := map[uint64]uint64{}
	vote := map[uint64]uint64{} // SpawnLocationVoteViewModel -> PlayerViewModel
	for i := range b.ops {
		op := &b.ops[i]
		switch {
		case op.IsSet() && op.Hash == format.PropAccountID && account[op.Obj] == 0:
			account[op.Obj], _ = op.U64()
		case op.IsRef() && op.Hash == propSpawnLocationVM && op.Ref2 != 0:
			vote[op.Ref2] = op.Obj
		}
	}
	action := format.NewClock(b.ops).ActionStart
	found := false
	for i := range b.ops {
		op := &b.ops[i]
		vm, ok := vote[op.Obj]
		if !ok || !op.IsSet() || op.Hash != propLocationName {
			continue
		}
		if action > 0 && op.Tick > action {
			continue
		}
		p := b.byAccount[account[vm]]
		if p == nil || p.side == "defense" {
			continue
		}
		if !printable(op.Val) {
			continue // the 0xFF… sentinel
		}
		p.spawn = string(op.Val) // "" when the player has not chosen
		found = found || p.spawn != ""
	}
	if found {
		b.info.Confidence["players.spawn"] = probable
	}
}

// printable reports whether b is valid UTF-8 text with no control character.
func printable(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	for _, r := range string(b) {
		if r < 0x20 || r == 0x7F || r == utf8.RuneError {
			return false
		}
	}
	return true
}
