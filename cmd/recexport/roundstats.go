package main

import (
	"math"
	"sort"
	"strconv"
)

// Values computed from the tables of a round for the tables of all rounds
// (summary.go): where the players are at a kill, where the defuser is planted,
// how many bullets each player fires.

// positionIndex holds the rows of positions.csv of each player, in order of time.
type positionIndex map[string][]posRow

func indexPositions(rows []posRow) positionIndex {
	idx := positionIndex{}
	for _, p := range rows {
		idx[p.label] = append(idx[p.label], p)
	}
	for _, ps := range idx {
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].t < ps[j].t })
	}
	return idx
}

// at is the last position of the player at or before t.
func (idx positionIndex) at(label string, t float64) (vec, bool) {
	ps := idx[label]
	i := sort.Search(len(ps), func(i int) bool { return ps[i].t > t })
	if i == 0 {
		return vec{}, false
	}
	p := ps[i-1]
	return vec{p.x, p.y, p.z}, true
}

// plantPlace is the time and place of the plant: the first "planted" event and
// the position of the defuser put down (state world, placed) nearest in time,
// less than 3 s before it or later (H-1509).
func (r *round) plantPlace() (t float64, at vec, ok bool) {
	planted := false
	for _, e := range r.events {
		if e.kind == "defuser" && e.target == "planted" {
			t, planted = e.t, true
			break
		}
	}
	if !planted {
		return 0, vec{}, false
	}
	defusers := map[string]bool{}
	for _, o := range r.objectRows {
		if o.kind == "defuser" {
			defusers[o.label] = true
		}
	}
	best := math.Inf(1)
	for _, s := range r.worldRows["object_states.csv"] { // t, object, state, placed, x, y, z, yaw
		st := fnum(s[0])
		if !defusers[s[1]] || s[2] != "world" || s[3] != "true" || st < t-3 || s[4] == "" {
			continue
		}
		if d := math.Abs(st - t); d < best {
			best, at, ok = d, rowVec(s, 4), true
		}
	}
	return t, at, ok
}

// maxShotDrop is the largest fall of the rounds in the weapon counted as shots
// in one update; a larger fall is a magazine taken out (H-1508).
const maxShotDrop = 10

// shotToCount is the longest time between a shot and the fall of a count of the
// HUD (H-1913, H-1914).
const shotToCount = 0.25

// bulletsFired counts, for each player, the rounds that leave his two weapons:
// the falls of the count of inventory.csv, except falls of more than 10 and,
// during a reload (taking the magazine out also lowers the count), falls with no
// shot (H-1508, H-1913).
func (r *round) bulletsFired() map[string]int {
	out := map[string]int{}
	for _, f := range r.ammoFalls() {
		out[f.player] += f.n
	}
	return out
}

// ammoFall is n rounds that leave a weapon of a player at t.
type ammoFall struct {
	t            float64
	player, slot string
	n            int
}

// ammoFalls lists the falls that bulletsFired counts.
func (r *round) ammoFalls() []ammoFall {
	type key = [2]string // player, slot
	reloads := map[key][][2]float64{}
	for _, x := range r.worldRows["reloads.csv"] { // t, t_end, player, slot
		end := math.Inf(1)
		if x[1] != "" {
			end = fnum(x[1])
		}
		k := key{x[2], x[3]}
		reloads[k] = append(reloads[k], [2]float64{fnum(x[0]), end})
	}
	// A weapon loaded one shell at a time also fires during its reload.
	shots := map[key][]float64{}
	for _, x := range r.worldRows["shots.csv"] { // t, player, ..., slot
		k := key{x[1], x[shotSlot]}
		shots[k] = append(shots[k], fnum(x[0]))
	}
	for _, s := range shots {
		sort.Float64s(s)
	}
	var out []ammoFall
	last := map[key]int{}
	for _, x := range r.worldRows["inventory.csv"] { // t, player, slot, count, reserve, max
		if x[2] != "primary_weapon" && x[2] != "secondary_weapon" {
			continue
		}
		n, err := strconv.Atoi(x[3])
		if err != nil {
			continue
		}
		k := key{x[1], x[2]}
		prev, seen := last[k]
		last[k] = n
		if !seen || n >= prev || prev-n > maxShotDrop || r.newAmmo[[3]string{x[0], x[1], x[2]}] {
			continue
		}
		t := fnum(x[0])
		reloading := false
		for _, w := range reloads[k] {
			if w[0]-0.1 <= t && t <= w[1]+0.1 {
				reloading = true
				break
			}
		}
		if reloading {
			s := shots[k]
			i := sort.SearchFloat64s(s, t-shotToCount)
			if prev-n > 1 || i == len(s) || s[i] > t+shotToCount {
				continue
			}
		}
		out = append(out, ammoFall{t, x[1], x[2], prev - n})
	}
	return out
}
