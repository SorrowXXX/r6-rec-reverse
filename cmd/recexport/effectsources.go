package main

import (
	"math"
	"strconv"
)

// Where an effect on a player comes from, and the parts of the map that explode
// when they are shot (map_hazards.csv). Everything here is deduced from what
// happens near the player when the effect starts (H-1907, H-1908).

// mapHazards are the effects that always start at the same few places of a map:
// 80 and 93 places on 12 maps, in 663 rounds (H-1907).
var mapHazards = map[string]string{
	"401787054484": "fire_extinguisher",
	"407368224089": "gas_pipe",
}

// The objects whose end is the start of an effect on the players around, by type
// or by name (objects.csv).
const (
	candelaCharge = 378015312553
	yokaiBurst    = 369569673517
)

// Dokkaebi's phones and Noor's fire have no object at the place of the fire: the
// effect is known by its id, and the player is the only one with the operator.
var operatorFires = map[string][2]string{
	"440770340286": {"Logic Bomb", "DOKKAEBI"},
	"444111249702": {"Logic Bomb", "DOKKAEBI"},
}

const (
	flashReach   = 20.0 // m; the farthest blinded player was 14.4 m from the grenade, 19.4 m from a Candela
	shieldReach  = 8.0  // m; the farthest was 4.6 m from Blitz
	burstReach   = 15.0 // m
	hazardReach  = 4.0  // m; 73 concussions of 5 s, 2.8 m at most
	cloudReach   = 9.0  // m, to the point where the gas or the fire starts
	shotNear     = 0.5  // m between the line of a shot and the hazard
	shotLead     = 0.25 // s between the shot and the effect
	sameMoment   = 0.3  // s
	candelaDelay = 0.5  // s
)

type hazard struct {
	t    float64
	end  string
	kind string
	at   vec
	by   string
}

// hazards reads the extinguishers and gas pipes that explode, and who shot them.
func (b *builder) hazards() (out []hazard) {
	shots := b.worldRows["shots.csv"]
	for _, r := range b.worldRows["effects.csv"] {
		kind := mapHazards[r[3]]
		if kind == "" || r[5] == "" || fnum(r[0]) <= originalDamage {
			continue
		}
		r[4] = kind
		h := hazard{t: fnum(r[0]), end: r[1], kind: kind, at: rowVec(r, 5)}
		best := shotNear
		for _, s := range shots {
			if dt := h.t - fnum(s[0]); dt < -0.05 || dt > shotLead || s[1] == "" {
				continue
			}
			if d := segmentDist(h.at, rowVec(s, 3), rowVec(s, 6)); d < best {
				best, h.by = d, s[1]
			}
		}
		out = append(out, h)
	}
	return out
}

// playerEffectSources fills source, object and by of the effects on the players.
func (b *builder) playerEffectSources(hazards []hazard) {
	objects := map[string]*objectRow{}
	for i := range b.objectRows {
		objects[b.objectRows[i].label] = &b.objectRows[i]
	}
	tracks := b.objectTracks()
	op := map[string][]string{} // operator -> players
	side := map[string]string{}
	for _, p := range b.players {
		op[p.operator] = append(op[p.operator], p.label)
		side[p.label] = p.side
	}
	only := func(operator string) string {
		if l := op[operator]; len(l) == 1 {
			return l[0]
		}
		return ""
	}
	// ended is the nearest object that leaves the world at the start of the effect.
	ended := func(e *effectRow, delay float64, match func(*objectRow) bool) *objectRow {
		var found *objectRow
		best := burstReach
		for i := range b.objectRows {
			o := &b.objectRows[i]
			if o.end == "" || !match(o) || math.Abs(fnum(o.end)-e.t) > delay {
				continue
			}
			tr := tracks[o.label]
			if tr == nil {
				continue
			}
			if p, ok := tr.at(fnum(o.end)); ok && p.dist(e.at) < best {
				found, best = o, p.dist(e.at)
			}
		}
		return found
	}
	fx := b.worldRows["effects.csv"]
	// nearFX is the nearest effect of the list that match accepts.
	nearFX := func(e *effectRow, reach float64, match func(r []string) bool) []string {
		var found []string
		best := reach
		for _, r := range fx {
			if r[5] == "" || !match(r) {
				continue
			}
			if d := rowVec(r, 5).dist(e.at); d < best {
				found, best = r, d
			}
		}
		return found
	}
	// burning accepts an effect that is there when e starts.
	burning := func(e *effectRow, r []string) bool {
		return fnum(r[0]) <= e.t+0.2 && (r[1] == "" || fnum(r[1]) >= e.t-0.5)
	}

	for _, e := range b.moveTrack.effects {
		switch effectNames[e.code] {
		case "blinded":
			if r := nearFX(e, flashReach, func(r []string) bool {
				if r[4] != "stun" || math.Abs(fnum(r[0])-e.t) > sameMoment {
					return false
				}
				o := objects[r[8]]
				return o == nil || !concussionObject(o)
			}); r != nil {
				e.source, e.object, e.by = "Stun Grenade", r[8], r[9]
				continue
			}
			if o := ended(e, candelaDelay, func(o *objectRow) bool { return o.typeID == candelaCharge }); o != nil {
				e.source, e.object, e.by = "Candela", o.label, o.owner
				continue
			}
			if l := only("BLITZ"); l != "" && side[l] != side[e.player] {
				if p, ok := b.placeAt(l, e.t); ok && p.dist(e.at) < shieldReach {
					e.source, e.by = "Flash Shield", l
				}
			}
		case "concussion":
			if o := ended(e, sameMoment, concussionObject); o != nil {
				e.source, e.object, e.by = o.name, o.label, o.owner
				if o.typeID == yokaiBurst {
					e.source = "Yokai"
				}
				continue
			}
			for _, h := range hazards {
				if h.kind == "fire_extinguisher" && math.Abs(h.t-e.t) < sameMoment && h.at.dist(e.at) < hazardReach {
					e.source, e.by = h.kind, h.by
				}
			}
		case "gas":
			if r := nearFX(e, cloudReach, func(r []string) bool { return r[4] == "gas" && burning(e, r) }); r != nil {
				e.source, e.object, e.by = "Remote Gas Grenade", r[8], r[9]
			}
		case "fire":
			r := nearFX(e, cloudReach, func(r []string) bool {
				return (r[4] == "fire" || r[4] == "gas_pipe" || operatorFires[r[3]][0] != "") && burning(e, r)
			})
			switch {
			case r == nil:
			case r[4] == "gas_pipe":
				e.source = r[4]
				for _, h := range hazards {
					if h.kind == r[4] && num(h.t) == r[0] && h.at == rowVec(r, 5) {
						e.by = h.by
					}
				}
			case r[4] == "fire":
				e.object, e.by = r[8], r[9]
				if o := objects[r[8]]; o != nil {
					e.source = o.name
				}
				for _, p := range b.players {
					if n := fireGadgets[p.operator]; n != "" && p.label == e.by {
						e.source = n
					}
				}
			default:
				e.source, e.by = operatorFires[r[3]][0], only(operatorFires[r[3]][1])
			}
		}
	}
}

var fireGadgets = map[string]string{"GOYO": "Volcán Canister", "TACHANKA": "Shumikha Launcher", "CAPITÃO": "Tactical Crossbow"}

// concussionObject: the mine of Ela, the grenades of Zofia and the burst of Echo's
// Yokai leave the world when the concussion starts.
func concussionObject(o *objectRow) bool {
	return o.name == "Grzmot Mine" || o.name == "KS79 LIFELINE" || o.typeID == yokaiBurst
}

// placeAt is the last position of a player in positions.csv at t.
func (b *builder) placeAt(label string, t float64) (vec, bool) {
	var at vec
	ok := false
	for _, r := range b.positions {
		if r.t > t {
			break
		}
		if r.label == label {
			at, ok = vec{r.x, r.y, r.z}, true
		}
	}
	return at, ok
}

func (b *builder) hazardTable(hazards []hazard) {
	rooms := roomMaps()[b.info.Map]
	for _, h := range hazards {
		room := ""
		if rooms != nil {
			room = rooms.at(h.at[0], h.at[1], h.at[2])
		}
		n := 0
		for _, e := range b.moveTrack.effects {
			if e.source == h.kind && e.t >= h.t-sameMoment && (h.end == "" || e.t <= fnum(h.end)+0.5) && h.at.dist(e.at) < cloudReach {
				n++
			}
		}
		row := append([]string{num(h.t), h.end, clockAt(b.timers, h.t), h.kind, h.by}, h.at.cells()...)
		b.table("map_hazards.csv", append(row, room, strconv.Itoa(n)))
	}
}
