package main

import (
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
	for i := range b.ops {
		op := &b.ops[i]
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
			b.events = append(b.events, event{t: t, kind: kind, player: p.label, confidence: probable})
		}
	}
	if t, ok := b.objectiveLocated(); ok {
		b.events = append(b.events, event{t: t, kind: "objective_located", confidence: probable})
	}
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
