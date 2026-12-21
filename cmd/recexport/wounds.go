package main

import (
	"encoding/binary"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Combat details: where each hit lands (wounds.csv), the kills (kills.csv),
// the downs (downs.csv), the scoreboard in time (score_changes.csv) and the
// clutches (clutches.csv).

// hitSample is the last hit latched in a player's animation table, at each change.
type hitSample struct {
	t     float64
	hit   format.HitInfo
	has   bool
	dead  bool                 // the death marker is set
	death format.DeathReaction // the hit that killed, when dead
}

const (
	// A change of the hit words comes within 0.15 s of the loss of health
	// (1 344 of 1 427 Y11S1 losses that have a change within 1 s).
	hitWindow = 0.15
	// The death marker is set on the update of the kill tick (1 295 of 1 299
	// kills, Y11S1 to Y11S3); the window allows a late update.
	deathBefore, deathAfter = 1.0, 3.0
	// The kills counter of the scoreboard rises at the kill tick.
	creditWindow = 0.5
	// The game shows a bleed out as a kill with this weapon id.
	bleedOutWeapon = 561213591
	// DBNOProgress (0xF9995E72, H-325) of a down that ends by bleeding out.
	bledOutProgress  = 0.99
	propDBNOProgress = 0xF9995E72
	// ~MatchPlants (0xD2D4A331): rises by 1 for the attacker who plants.
	propMatchPlants uint32 = 0xD2D4A331
)

// recordHit keeps the hit words of a player's animation table when they change.
func (b *builder) recordHit(label string, t float64, blob []byte) {
	s := hitSample{t: t}
	s.hit, s.has = format.DecodeLastHit(blob)
	s.death, s.dead = format.DecodeDeathReaction(blob)
	if b.hitWords == nil {
		b.hitWords = map[string][]hitSample{}
	}
	l := b.hitWords[label]
	if n := len(l); n > 0 && l[n-1].hit == s.hit && l[n-1].has == s.has && l[n-1].dead == s.dead && l[n-1].death == s.death {
		return
	}
	b.hitWords[label] = append(l, s)
}

// hitCells are zone, region, side and damage class of a hit, "" if none.
func hitCells(h format.HitInfo, ok bool) []string {
	if !ok {
		return []string{"", "", "", ""}
	}
	return []string{strconv.FormatUint(uint64(h.HitZone), 10), h.HitZoneRegion(), h.HitSideName(), h.DamageTypeName()}
}

// deathHit is the hit that killed label at time t: the first update with the
// death marker from 1 s before to 3 s after ("death"). In 26 of 569 Y11S1 kills
// that update has no hit; the words latched just before the kill are used then
// ("latched").
func (b *builder) deathHit(label string, t float64) (format.HitInfo, string) {
	l := b.hitWords[label]
	for _, s := range l {
		if s.t < t-deathBefore {
			continue
		}
		if s.t > t+deathAfter {
			break
		}
		if s.dead {
			d := s.death
			if d.HitZone != 0 || d.HitSide != 0 {
				return format.HitInfo{DamageType: d.DamageType, HitSide: d.HitSide, HitZone: d.HitZone}, "death"
			}
			break
		}
	}
	k := sort.Search(len(l), func(i int) bool { return l[i].t > t+hitWindow }) - 1
	for ; k >= 0 && l[k].t >= t-deathBefore; k-- {
		if !l[k].dead {
			if l[k].has {
				return l[k].hit, "latched"
			}
			break
		}
	}
	return format.HitInfo{}, ""
}

// lossHit is the hit of a loss of health at t: the change of the words nearest
// in time, less than 0.15 s away ("new"), else the words latched at t ("same").
func (b *builder) lossHit(label string, t float64) (format.HitInfo, string) {
	l := b.hitWords[label]
	i := sort.Search(len(l), func(i int) bool { return l[i].t >= t-hitWindow })
	best, bestD := -1, hitWindow+1e-9
	for j := i; j < len(l) && l[j].t <= t+hitWindow; j++ {
		if !l[j].has || l[j].dead || j > 0 && l[j-1].has && l[j-1].hit == l[j].hit {
			continue
		}
		if d := math.Abs(l[j].t - t); d < bestD {
			best, bestD = j, d
		}
	}
	if best >= 0 {
		return l[best].hit, "new"
	}
	k := sort.Search(len(l), func(i int) bool { return l[i].t > t }) - 1
	if k >= 0 && l[k].has && !l[k].dead {
		return l[k].hit, "same"
	}
	return format.HitInfo{}, ""
}

type woundRow struct {
	t                  float64
	player, by, weapon string
	damage, health     int
	lethal             bool
	hit                []string
	words              string // new, same, death
	cause              string // lossRow.cause
	at                 vec    // impact of a bullet, noPlace if none
}

// lossRow is a loss of health and who caused it. The wounds and the damage
// totals of players.csv are made from it.
type lossRow struct {
	t              float64
	target, by     string // by: the killer, the shooter of damageRow, or health.by
	damage, health int
	cause          string // health.csv, or "bullet" for a damageRow
	weapon         string
	lethal         bool   // the loss that kills
	kill           *event // its kill, if any
	at             vec    // impact of a bullet, noPlace if none
	otherShot      bool   // the shot linked to the loss is not one of the killer
}

// losses lists every loss of health. The author is, in this order: the killer of
// the kill feed for the loss that kills, the shooter of damage.csv, then the
// author health.csv deduces from the cause. What the file writes for a player who
// left (his health goes to 0, H-1715) and Skopós' change of body (H-1714) are not
// losses. The game often writes the state dead with the health before the last hit
// (H-323): what was left is then lost at that time (H-1718).
func (b *builder) losses() {
	objName := map[string]string{}
	for _, o := range b.objectRows {
		objName[o.label] = o.name
	}
	type key struct {
		t     float64
		label string
	}
	shot := map[key]damageRow{}
	for _, d := range b.damageRows {
		shot[key{d.t, d.target}] = d
	}
	out, swaps := b.outAt(), b.bodySwaps()
	rows := append([]healthRow(nil), b.healths...)
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].label != rows[j].label {
			return rows[i].label < rows[j].label
		}
		return rows[i].t < rows[j].t
	})
	last, dead := map[string]int{}, map[string]bool{}
	for i, h := range rows {
		prev, seen := last[h.label]
		if dead[h.label] && h.state == "dead" && prev == 0 {
			continue // already counted
		}
		dies := h.state == "dead" && !dead[h.label]
		dead[h.label] = h.state == "dead"
		// The 0 can also come in the next row, just after.
		if dies && h.health > 0 && !(i+1 < len(rows) && rows[i+1].label == h.label && rows[i+1].health == 0 && rows[i+1].t-h.t <= sameEvent) {
			h.health = 0
		}
		last[h.label] = h.health
		if !seen || h.health < 0 || prev < 0 || h.health >= prev {
			continue
		}
		if t, ok := out[h.label]; ok && h.t > t+sameEvent || near(swaps[h.label], h.t, 0.2) {
			continue
		}
		l := lossRow{t: h.t, target: h.label, by: h.by, damage: prev - h.health, health: h.health, cause: h.cause, at: noPlace}
		d, linked := shot[key{h.t, h.label}]
		if linked {
			l.by, l.cause, l.weapon, l.at = d.player, "bullet", objName[d.weapon], d.at
			if d.weaponName != "" {
				l.weapon = d.weaponName
			}
		}
		if l.cause == "bullet" && l.weapon == "" {
			l.weapon = b.weaponFired(l.by, l.t)
		}
		// A kill sets the health to 0, then the state to dead 0.03 to 0.05 s later.
		k := b.killOf(h.label, h.t)
		if l.lethal = h.health == 0 && (k != nil || dies); l.lethal && k != nil {
			l.kill, l.weapon = k, k.weapon
			if k.player != "" {
				l.by = k.player
			}
			l.otherShot = linked && l.by != d.player
		}
		b.lossRows = append(b.lossRows, l)
	}
	sort.SliceStable(b.lossRows, func(i, j int) bool { return b.lossRows[i].t < b.lossRows[j].t })
	if len(b.lossRows) > 0 {
		b.info.Confidence["players.damage"] = deduced
	}
}

// weaponFired is the weapon of the last shot of a player before a loss of health
// at t, within the time health.csv allows between the two (causes in deduced.go).
func (b *builder) weaponFired(by string, t float64) string {
	name, last := "", t-0.3
	for _, r := range b.worldRows["shots.csv"] {
		if s := fnum(r[0]); r[1] == by && len(r) > shotSlot && s >= last && s <= t+0.05 {
			name, last = r[shotWeapon], s
		}
	}
	return name
}

// wounds adds a row for each loss of health: where the hit landed, who caused it
// and with what.
func (b *builder) wounds() {
	for _, l := range b.lossRows {
		w := woundRow{t: l.t, player: l.target, by: l.by, weapon: l.weapon, damage: l.damage, health: l.health, lethal: l.lethal, cause: l.cause, at: l.at}
		if l.otherShot { // the kill feed is right: nothing is known of this shot
			w.cause, w.at = "", noPlace
		}
		hi, how := b.lossHit(l.target, l.t)
		if w.lethal {
			hi, how = b.deathHit(l.target, l.t)
		}
		w.hit, w.words = hitCells(hi, how != ""), how
		if l.kill != nil {
			meleeClass(w.hit, *l.kill)
		}
		b.woundRows = append(b.woundRows, w)
	}
	sort.SliceStable(b.woundRows, func(i, j int) bool { return b.woundRows[i].t < b.woundRows[j].t })
	if len(b.woundRows) > 0 {
		c := b.info.Confidence
		if len(b.hitWords) > 0 {
			c["wounds.hit"] = probable
		}
		c["wounds.by"] = deduced
		c["wounds.cause"] = deduced
		c["wounds.xyz"] = deduced // H-1506
	}
}

// killOf is the kill of target closest to t, less than 0.5 s away.
func (b *builder) killOf(target string, t float64) *event {
	var best *event
	for i := range b.events {
		e := &b.events[i]
		if e.kind == "kill" && e.target == target && math.Abs(e.t-t) <= sameEvent && (best == nil || math.Abs(e.t-t) < math.Abs(best.t-t)) {
			best = e
		}
	}
	return best
}

// scoreRow is a row of score_changes.csv.
type scoreRow struct {
	t             float64
	player, stat  string
	value, change int64
}

// scoreChanges reads each change of the scoreboard during the round.
func (b *builder) scoreChanges() {
	stats := b.statsOwners()
	names := map[uint32]string{propMatchScore: "score", propMatchKills: "kills", format.PropMatchDeaths: "deaths", propMatchAssists: "assists", propMatchPlants: "plants"}
	type key struct {
		p    *player
		stat string
	}
	type objStat struct {
		obj  uint64
		stat string
	}
	last, begun := map[key]int64{}, map[objStat]bool{}
	for i := range b.ops {
		op := &b.ops[i]
		name := names[op.Hash]
		p := stats[op.Obj]
		if name == "" || p == nil || !op.IsSet() || len(op.Val) != 4 {
			continue
		}
		v := int64(int32(binary.LittleEndian.Uint32(op.Val))) // signed: the score can fall below 0
		k := key{p, name}
		prev, seen := last[k]
		if o := (objStat{op.Obj, name}); !begun[o] {
			begun[o] = true
			if seen && v == 0 {
				continue // the player is back in the match: his new object starts at 0 (H-1916)
			}
		}
		last[k] = v
		if op.Tick < 0 || !seen || v == prev {
			continue
		}
		if t, ok := b.seconds(op.Tick); ok {
			b.scoreRows = append(b.scoreRows, scoreRow{t, p.label, name, v, v - prev})
		}
	}
	sort.SliceStable(b.scoreRows, func(i, j int) bool { return b.scoreRows[i].t < b.scoreRows[j].t })
	if len(b.scoreRows) > 0 {
		b.info.Confidence["score_changes"] = probable
	}
}

// killDetail is what kills.csv says of a kill besides the row of events.csv.
type killDetail struct {
	t              float64
	player, target string
	slot, credited string
	killerRappel   string
	victimRappel   string
	hit            []string
	words          string // death, latched
}

// killDetails adds, for each kill, where the killing hit landed, the slot of the
// weapon, who the scoreboard credits and whether killer or victim was on a rope.
func (b *builder) killDetails() {
	loadout := map[string][4]string{}
	for _, p := range b.players {
		loadout[p.label] = p.loadoutNames
	}
	// A change of 2 is two kills at once (H-1915).
	used := make([]int64, len(b.scoreRows))
	credit := func(t float64, killer string) string {
		best := -1
		for i, s := range b.scoreRows {
			if s.stat != "kills" || used[i] >= s.change || math.Abs(s.t-t) > creditWindow {
				continue
			}
			if best >= 0 {
				d, old := math.Abs(s.t-t), math.Abs(b.scoreRows[best].t-t)
				if d > old || (d == old && s.player != killer) {
					continue
				}
			}
			best = i
		}
		if best < 0 {
			return ""
		}
		used[best]++
		return b.scoreRows[best].player
	}
	moves := b.movements()
	rappel := func(label string, t float64) string {
		m := moves[label]
		i := sort.Search(len(m), func(i int) bool { return m[i].t > t }) - 1
		if i < 0 {
			return ""
		}
		return strconv.FormatBool(m[i].movement == "rappel")
	}
	for _, e := range b.events {
		if e.kind != "kill" {
			continue
		}
		d := killDetail{t: e.t, player: e.player, target: e.target}
		if e.weapon != "" && e.player != "" {
			for i, name := range loadout[e.player] {
				if sameName(name, e.weapon) {
					d.slot = [4]string{"primary", "secondary", "gadget", "gadget"}[i]
					break
				}
			}
		}
		if w, ok := format.Weapons[parseID(e.weaponID)]; ok && d.slot == "" && w.Category == "melee" {
			d.slot = "melee"
		}
		d.credited = credit(e.t, e.player)
		hi, how := b.deathHit(e.target, e.t)
		d.hit, d.words = hitCells(hi, how != ""), how
		meleeClass(d.hit, e)
		if e.player != "" {
			d.killerRappel = rappel(e.player, e.t)
		}
		d.victimRappel = rappel(e.target, e.t)
		b.killRows = append(b.killRows, d)
	}
	if len(b.killRows) > 0 {
		c := b.info.Confidence
		c["kills.hit"] = probable
		c["kills.weapon_slot"] = probable
		c["kills.credited_to"] = probable
		c["kills.rappel"] = probable
	}
}

// meleeClass names the damage class of a melee kill: the game writes 9, the
// class of the explosions, and zone 17 (6 of 7 melee kills; no other kill has
// class 9 with zone 17).
func meleeClass(hit []string, k event) {
	if w, ok := format.Weapons[parseID(k.weaponID)]; ok && w.Category == "melee" && hit[3] == "explosive" {
		hit[3] = "melee"
	}
}

// sameName compares two weapon names, letters and digits only, any case.
func sameName(a, b string) bool {
	norm := func(s string) string {
		var r []rune
		for _, c := range strings.ToLower(s) {
			if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
				r = append(r, c)
			}
		}
		return string(r)
	}
	n := norm(a)
	return n != "" && n == norm(b)
}

func parseID(s string) uint64 {
	v, _ := strconv.ParseUint(s, 10, 64)
	return v
}

type movement struct {
	t        float64
	movement string
}

// movements is the movement column of posture.csv, per player.
func (b *builder) movements() map[string][]movement {
	m := map[string][]movement{}
	for _, r := range b.worldRows["posture.csv"] {
		m[r[1]] = append(m[r[1]], movement{fnum(r[0]), r[6]})
	}
	return m
}

// downRow is a row of downs.csv.
type downRow struct {
	t              float64
	player, target string
	source         string // where the downer comes from: timeline, scoreboard, damage
	end            string // revived, finished, bled_out, left, round_end
	tEnd           float64
	hasEnd         bool
	finishedBy     string
	revivedBy      string
	progress       float64
	hasProgress    bool
	credited       string
}

// downEnds follows each down to its end: a revive, a death (finished, or bled
// out), his leaving the match, or the end of the recording.
func (b *builder) downEnds() {
	progress, out := b.dbnoProgress(), b.outAt()
	credited := map[float64]string{}
	for _, k := range b.killRows {
		credited[k.t] = k.credited
	}
	for i, e := range b.events {
		if e.kind != "dbno" {
			continue
		}
		d := downRow{t: e.t, player: e.player, target: e.target, end: "round_end"}
		if d.player != "" {
			d.source = "timeline"
		}
		for _, n := range b.events[i+1:] {
			if n.kind == "revive" && n.target == e.target {
				d.end, d.tEnd, d.hasEnd, d.revivedBy = "revived", n.t, true, n.player
				break
			}
			if n.kind == "death" && n.player == e.target { // player: who dies
				d.end, d.tEnd, d.hasEnd = "finished", n.t, true
				break
			}
			if t, ok := out[e.target]; ok && n.kind == "player_left" && n.player == e.target && n.t == t {
				d.end, d.tEnd, d.hasEnd = "left", n.t, true
				break
			}
			if n.kind == "dbno" && n.target == e.target {
				break
			}
		}
		end := math.Inf(1)
		if d.hasEnd {
			end = d.tEnd
		}
		for _, s := range progress[e.target] {
			if s.t < e.t-sameEvent || s.t > end+sameEvent {
				continue
			}
			d.progress, d.hasProgress = s.v, true
		}
		if d.end == "finished" {
			if k := b.killOf(e.target, d.tEnd); k != nil {
				d.finishedBy = k.player
				d.credited = credited[k.t]
				if parseID(k.weaponID) == bleedOutWeapon {
					d.end = "bled_out"
				}
			}
			if d.hasProgress && d.progress >= bledOutProgress {
				d.end = "bled_out"
			}
			if d.end == "bled_out" {
				d.finishedBy = "" // the kill feed names the downer
			}
			// The scoreboard credits the kill to the downer (game rule, H-1501).
			if d.player == "" && d.credited != "" {
				d.player, d.source = d.credited, "scoreboard"
			}
		}
		if d.player == "" {
			for _, w := range b.damageRows {
				if w.target == e.target && w.t <= e.t+sameEvent && w.t >= e.t-sameEvent {
					d.player, d.source = w.player, "damage"
				}
			}
		}
		b.downRows = append(b.downRows, d)
	}
	if len(b.downRows) > 0 {
		c := b.info.Confidence
		c["downs.end"] = probable
		c["downs.player"] = probable // deduced when source is "damage"
		c["downs.bleed_progress"] = probable
	}
}

type progressSample struct {
	t, v float64
}

// dbnoProgress reads DBNOProgress of each player's life object.
func (b *builder) dbnoProgress() map[string][]progressSample {
	account := map[uint64]uint64{}
	vm := map[uint64]uint64{} // PlayerLifeViewModel -> PlayerViewModel
	for i := range b.ops {
		op := &b.ops[i]
		switch {
		case op.IsSet() && op.Hash == format.PropAccountID && account[op.Obj] == 0:
			account[op.Obj], _ = op.U64()
		case op.IsRef() && op.Hash == format.PropPlayerLifeVM && op.Ref2 != 0:
			vm[op.Ref2] = op.Obj
		}
	}
	owner := map[uint64]string{}
	for life, o := range vm {
		if l := b.labelOf(account[o]); l != "" {
			owner[life] = l
		}
	}
	out := map[string][]progressSample{}
	for i := range b.ops {
		op := &b.ops[i]
		if op.Hash != propDBNOProgress || !op.IsSet() || op.Tick < 0 {
			continue
		}
		l := owner[op.Obj]
		v, ok := op.F32()
		if l == "" || !ok {
			continue
		}
		if t, ok := b.seconds(op.Tick); ok {
			out[l] = append(out[l], progressSample{t, float64(v)})
		}
	}
	return out
}

// clutchRow is a row of clutches.csv (deduced).
type clutchRow struct {
	t         float64
	player    string
	opponents int
	won       string
}

// clutches finds the last player alive of a team while opponents are still
// alive (1vX), from the deaths.
func (b *builder) clutches() {
	team := map[string]string{}
	alive := map[string]map[string]bool{}
	for _, p := range b.players {
		if p.team == "" {
			continue
		}
		team[p.label] = p.team
		if alive[p.team] == nil {
			alive[p.team] = map[string]bool{}
		}
		alive[p.team][p.label] = true
	}
	if alive["0"] == nil || alive["1"] == nil {
		return
	}
	done, out := map[string]bool{}, b.outAt()
	for _, e := range b.events {
		// player: who dies, or leaves
		if t, ok := out[e.player]; !ok || t != e.t || e.kind != "death" && e.kind != "player_left" || team[e.player] == "" {
			continue
		}
		delete(alive[team[e.player]], e.player)
		for _, tm := range []string{"0", "1"} {
			left, other := alive[tm], "1"
			if tm == "1" {
				other = "0"
			}
			n := len(alive[other])
			if len(left) != 1 || n == 0 || done[tm] {
				continue
			}
			done[tm] = true
			var last string
			for l := range left {
				last = l
			}
			won := ""
			if w := b.info.WinnerTeam; w != nil {
				won = strconv.FormatBool(strconv.Itoa(*w) == tm)
			}
			b.clutchRows = append(b.clutchRows, clutchRow{e.t, last, n, won})
		}
	}
	if len(b.clutchRows) > 0 {
		b.info.Confidence["clutches"] = deduced
	}
}

// killHeader is the header of kills.csv, after the columns match and round in the
// one of all rounds.
var killHeader = []string{"t", "clock", "player", "player_operator", "target", "target_operator",
	"weapon", "headshot", "confidence", "distance", "player_x", "player_y", "player_z", "target_x", "target_y", "target_z",
	"player_room", "target_room", "credited_to", "weapon_slot", "zone", "region", "side", "damage_class", "hit_words",
	"killer_rappel", "victim_rappel", "traded", "delay"}

// killTable gives one row per kill of events.csv, in the same order.
func (r *round) killTable() [][]string {
	op := map[string]string{}
	for _, p := range r.players {
		op[p.label] = p.operator
	}
	pos := indexPositions(r.positions)
	details, trades := map[[2]string]killDetail{}, map[[2]string]tradeRow{}
	for _, k := range r.killRows {
		details[[2]string{num(k.t), k.target}] = k
	}
	for _, x := range r.tradeRows {
		trades[[2]string{num(x.t), x.target}] = x
	}
	var out [][]string
	for _, e := range r.events {
		if e.kind != "kill" {
			continue
		}
		row := []string{num(e.t), clockAt(r.timers, e.t), e.player, op[e.player],
			e.target, op[e.target], e.weapon, e.headshot, e.confidence}
		a, okA := pos.at(e.player, e.t)
		v, okV := pos.at(e.target, e.t)
		dist, pa, pv := "", []string{"", "", ""}, []string{"", "", ""}
		if okA {
			pa = a.cells()
		}
		if okV {
			pv = v.cells()
		}
		if okA && okV {
			dist = num(roundTo(a.dist(v), 100))
		}
		row = append(append(append(row, dist), pa...), pv...)
		k, ok := details[[2]string{num(e.t), e.target}]
		if !ok {
			k.hit = hitCells(format.HitInfo{}, false)
		}
		row = append(row, r.rooms.at(e.player, e.t), r.rooms.at(e.target, e.t), k.credited, k.slot)
		row = append(append(row, k.hit...), k.words, k.killerRappel, k.victimRappel)
		if x, ok := trades[[2]string{num(e.t), e.target}]; ok {
			row = append(row, x.traded, num(x.delay))
		} else {
			row = append(row, "", "")
		}
		out = append(out, row)
	}
	return out
}

// combatTables are the tables of this file.
var combatTables = []string{"kills.csv", "wounds.csv", "downs.csv", "score_changes.csv", "clutches.csv", "heals.csv"}

// writeCombatTables adds the tables of this file to out.
func (r *round) writeCombatTables(out map[string][][]string) {
	out["heals.csv"] = r.healTable()
	cell := func(v bool, s string) string {
		if v {
			return s
		}
		return ""
	}
	{
		rows := [][]string{{"t", "clock", "player", "by", "weapon", "damage", "health", "lethal", "zone", "region", "side", "damage_class", "hit_words", "cause", "x", "y", "z"}}
		for _, w := range r.woundRows {
			rows = append(rows, append(append([]string{num(w.t), clockAt(r.timers, w.t), w.player, w.by, w.weapon, strconv.Itoa(w.damage), strconv.Itoa(w.health), strconv.FormatBool(w.lethal)}, w.hit...), append([]string{w.words, w.cause}, w.at.place()...)...))
		}
		out["wounds.csv"] = rows
	}
	out["kills.csv"] = append([][]string{killHeader}, r.killTable()...)
	{
		rows := [][]string{{"t", "clock", "player", "target", "player_source", "end", "t_end", "finished_by", "revived_by", "credited_to", "bleed_progress", "revive_tries"}}
		for _, d := range r.downRows {
			tries := 0 // revive_try of events.csv on this down (H-1929)
			for _, v := range r.reviveRows {
				if t := fnum(v[0]); v[4] == d.target && t >= d.t-0.5 && (!d.hasEnd || t <= d.tEnd+0.5) {
					tries++
				}
			}
			rows = append(rows, []string{num(d.t), clockAt(r.timers, d.t), d.player, d.target, d.source, d.end, cell(d.hasEnd, num(d.tEnd)),
				d.finishedBy, d.revivedBy, d.credited, cell(d.hasProgress, num(roundTo(d.progress, 1000))), strconv.Itoa(tries)})
		}
		out["downs.csv"] = rows
	}
	{
		rows := [][]string{{"t", "clock", "player", "stat", "value", "change"}}
		for _, s := range r.scoreRows {
			clock := clockAt(r.timers, s.t)
			if s.stat == "plants" {
				clock = plantClock(r.timers, s.t)
			}
			rows = append(rows, []string{num(s.t), clock, s.player, s.stat, strconv.FormatInt(s.value, 10), strconv.FormatInt(s.change, 10)})
		}
		out["score_changes.csv"] = rows
	}
	{
		rows := [][]string{{"t", "clock", "player", "opponents", "won"}}
		for _, c := range r.clutchRows {
			rows = append(rows, []string{num(c.t), clockAt(r.timers, c.t), c.player, strconv.Itoa(c.opponents), c.won})
		}
		out["clutches.csv"] = rows
	}
}
