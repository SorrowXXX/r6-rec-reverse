package main

import (
	"math"
	"strconv"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Objective tables: who carries the defuser (defuser_carriers.csv) and each
// attempt to plant or disable it (defuser_actions.csv).

// HUDChannel properties of the defuser interaction (data/hashes.csv). Each
// PlayerViewModel points (GameModeInteractionVM) to an interaction object that
// gives the kind of the action and the seconds left as text while its player
// plants or disables.
const (
	propInteractionVM   uint32 = 0xCA8DC027 // PlayerViewModel -> interaction object
	propInteractionKind uint32 = 0xE9068CE5 // 0 plant, 1 disable, 2 nothing
	propInteractionLeft uint32 = 0xD958C8A9 // seconds left, text ("6.979"), "" when idle
)

// defuserUpdate is an update of the defuser that lies in the world.
type defuserUpdate struct {
	t       float64
	object  string
	carrier string // a player account written in the update: the player who takes it
	detach  bool
	hasPos  bool
	pos     vec
	flag    bool // placed
}

// inHand reports the position of an object that is carried: (0, 0, 0) or the
// reserve point (0, 0, -100).
func inHand(p vec) bool {
	return math.Abs(p[0]) < 0.01 && math.Abs(p[1]) < 0.01 && (math.Abs(p[2]) < 0.01 || p[2] < reserveZ)
}

// carry is a row of defuser_carriers.csv.
type carry struct {
	t, end   float64
	player   string
	how      string // dropped, dbno, death, passed, planted, "" (still carried)
	at, rest vec
	hasAt    bool
	hasRest  bool
}

// defuserCarriers reads who carries the defuser (H-1660). The update that gives
// the defuser to a player carries the account of that player. The defuser
// leaves its carrier when an update detaches it: with a position, it is dropped
// there (by choice, or because the carrier dies); without one, after a plant,
// it is planted where it stands. While a plant goes on, the defuser is on the
// site (a world position) and goes back to the hand (0, 0, -100) when the plant
// stops. A player who takes the defuser again after dropping it is not always
// written again: a carried position with no account after a drop is the last
// carrier, if alive.
func (b *builder) defuserCarriers() []carry {
	death := map[string]float64{}
	downs := map[string][]float64{}
	for _, e := range b.events {
		switch e.kind {
		case "death":
			if _, ok := death[e.player]; !ok {
				death[e.player] = e.t
			}
		case "dbno":
			downs[e.target] = append(downs[e.target], e.t)
		}
	}
	near := func(l string, t float64) string {
		if d, ok := death[l]; ok && t >= d-1 && t <= d+0.5 {
			return "death"
		}
		for _, d := range downs[l] {
			if t >= d-1 && t <= d+0.5 {
				return "dbno"
			}
		}
		return "dropped"
	}
	alive := func(l string, t float64) bool {
		d, ok := death[l]
		return !ok || t < d-0.5
	}
	var out []carry
	var open *carry
	last := ""
	object := ""
	for _, u := range b.defuserLog {
		if object == "" && u.carrier != "" {
			object = u.object
		}
		if u.object != object {
			continue
		}
		switch {
		case u.carrier != "":
			if open != nil && open.player == u.carrier {
				continue
			}
			if open != nil {
				open.end, open.how = u.t, "passed"
			}
			out = append(out, carry{t: u.t, end: -1, player: u.carrier})
			open, last = &out[len(out)-1], u.carrier
		case u.detach && u.hasPos && !inHand(u.pos):
			if open != nil {
				open.end, open.at, open.hasAt, open.how = u.t, u.pos, true, near(open.player, u.t)
				open.rest, open.hasRest = u.pos, true
				open = nil
			} else if n := len(out); n > 0 {
				out[n-1].rest, out[n-1].hasRest = u.pos, true
			}
		case u.detach && u.flag && !u.hasPos:
			if open != nil {
				open.end, open.how = u.t, "planted"
				open = nil
			}
		case u.hasPos && inHand(u.pos):
			if open == nil && last != "" && len(out) > 0 && out[len(out)-1].how != "planted" && alive(last, u.t) {
				out = append(out, carry{t: u.t, end: -1, player: last})
				open = &out[len(out)-1]
			}
		case u.hasPos:
			if open != nil {
				open.at, open.hasAt = u.pos, true // on the site, while a plant goes on
			} else if n := len(out); n > 0 {
				out[n-1].rest, out[n-1].hasRest = u.pos, true // falling
			}
		}
	}
	for _, c := range out {
		row := []string{num(c.t), "", c.player, c.how, "", "", "", "", "", ""}
		if c.end >= 0 {
			row[1] = num(c.end)
		}
		if c.hasAt && c.how != "" {
			copy(row[4:7], c.at.cells())
		}
		if c.hasRest && c.how != "planted" && c.how != "passed" {
			copy(row[7:10], c.rest.cells())
		}
		b.table("defuser_carriers.csv", row)
	}
	return out
}

// attempt is a row of defuser_actions.csv.
type attempt struct {
	t, last float64
	stop    float64 // the kind goes back to nothing, -1 if never
	player  string
	kind    uint32
	left    float64
}

// defuserActions reads each attempt to plant or disable the defuser from the
// interaction object of the player (H-1661): it starts with the first time left
// written while the kind is 0 (plant) or 1 (disable), and stops when the kind
// goes back to 2 or nothing more is written. Whether it ends the action is not
// in the interaction object: a plant is done when the defuser is planted
// (defuser_carriers.csv, end planted) and a disabling when events.csv has
// "disabled", less than the time left plus 0.5 s after the last value.
func (b *builder) defuserActions(carries []carry) {
	account := map[uint64]uint64{}
	for i := range b.ops {
		if op := &b.ops[i]; op.IsSet() && op.Hash == format.PropAccountID && account[op.Obj] == 0 {
			account[op.Obj], _ = op.U64()
		}
	}
	owner := map[uint64]string{} // interaction object -> player
	kind := map[uint64]uint32{}
	open := map[uint64]*attempt{}
	closed := map[uint64]*attempt{} // the attempt the record of this tick ends
	closedTick := map[uint64]int{}
	var all []*attempt
	for i := range b.ops {
		op := &b.ops[i]
		if op.Tick < 0 {
			continue
		}
		switch {
		case op.IsRef() && op.Hash == propInteractionVM:
			if l := b.labelOf(account[op.Obj]); l != "" && op.Ref2 != 0 {
				owner[op.Ref2] = l
			}
		case !op.IsSet() || owner[op.Obj] == "":
		case op.Hash == propInteractionKind:
			k, ok := op.U32()
			if !ok {
				continue
			}
			if a := open[op.Obj]; a != nil && k != a.kind {
				delete(open, op.Obj)
				if t, ok := b.seconds(op.Tick); ok {
					a.stop = t
				}
				closed[op.Obj], closedTick[op.Obj] = a, op.Tick
			}
			kind[op.Obj] = k
		case op.Hash == propInteractionLeft:
			v, err := strconv.ParseFloat(string(op.Val), 64)
			if err != nil || v < 0 || v > 20 {
				continue
			}
			t, ok := b.seconds(op.Tick)
			if !ok {
				continue
			}
			a := open[op.Obj]
			if a == nil {
				k := kind[op.Obj]
				if k != 0 && k != 1 {
					// The last value can come in the record that ends the attempt.
					if c := closed[op.Obj]; c != nil && closedTick[op.Obj] == op.Tick {
						c.left = v
					}
					continue
				}
				a = &attempt{t: t, stop: -1, player: owner[op.Obj], kind: k}
				open[op.Obj] = a
				all = append(all, a)
			}
			a.last, a.left = t, v
		}
	}
	end := math.Inf(1)
	for _, p := range b.info.Phases {
		if p.Name == "end" {
			end = p.T
		}
	}
	if t, ok := b.missedDisable(all, end); ok {
		b.events = append(b.events, event{t: t, kind: "defuser", target: "disabled", confidence: deduced})
	}
	var disabled []float64
	for _, e := range b.events {
		if e.kind == "defuser" && e.target == "disabled" {
			disabled = append(disabled, e.t)
		}
	}
	for _, a := range all {
		done := -1.0
		limit := a.last + a.left + 0.5
		if a.kind == 0 {
			for _, c := range carries {
				if c.how == "planted" && c.player == a.player && c.end >= a.last-0.1 && c.end <= limit {
					done = c.end
				}
			}
		} else {
			// The time of "disabled" can be up to 0.2 s before the last value.
			for _, t := range disabled {
				if t >= a.t && t <= limit {
					done = math.Max(t, a.last)
					if a.stop >= 0 {
						done = a.stop
					}
				}
			}
		}
		result, tEnd := "stopped", a.last
		if a.stop >= 0 {
			tEnd = a.stop
		}
		switch {
		case done >= end:
			result, tEnd = "done_after_end", done
		case done >= 0:
			result, tEnd = "done", done
		}
		action := map[uint32]string{0: "plant", 1: "disable"}[a.kind]
		row := []string{num(a.t), num(tEnd), a.player, action, result, num(a.left), "", "", ""}
		if p, ok := b.defuserAt(a.t + 0.2); ok {
			copy(row[6:], p.cells())
		}
		b.table("defuser_actions.csv", row)
		if result == "done" {
			b.nameDefuser(map[uint32]string{0: "planted", 1: "disabled"}[a.kind], a.player, tEnd)
		}
	}
}

// nameDefuser gives its player to the event of a plant or of a disabling at t, when
// the timeline does not name him (H-1920).
func (b *builder) nameDefuser(what, label string, t float64) {
	for i := range b.events {
		if e := &b.events[i]; e.kind == "defuser" && e.target == what && e.player == "" && math.Abs(e.t-t) <= sameEvent {
			e.player = label
		}
	}
}

// missedDisable finds a disabling that the HUD does not show because the round
// ends at once: the defuser is planted, no end is written for it, the defense wins,
// which after a plant needs a disabling, and an attempt stops less than 0.2 s from
// its end and less than 0.5 s before the end phase (H-1717). The time is the last
// one the HUD shows for the attempt.
func (b *builder) missedDisable(all []*attempt, end float64) (float64, bool) {
	planted := false
	for _, e := range b.events {
		if e.kind == "defuser" && (e.target == "disabled" || e.target == "stopped") {
			return 0, false
		}
		planted = planted || e.kind == "defuser" && e.target == "planted"
	}
	if !planted || !b.defenseWon() {
		return 0, false
	}
	for _, a := range all {
		if a.kind == 1 && a.left < 0.2 && a.last <= end && end-a.last < 0.5 {
			return a.last, true
		}
	}
	return 0, false
}

// defuserAt is the last position of the defuser in the world at or before t.
func (b *builder) defuserAt(t float64) (vec, bool) {
	var p vec
	found := false
	for _, u := range b.defuserLog {
		if u.t > t {
			break
		}
		if u.hasPos && !inHand(u.pos) {
			p, found = u.pos, true
		}
	}
	return p, found
}

// objective writes the defuser tables.
func (b *builder) objective() {
	b.defuserActions(b.defuserCarriers())
}
