package main

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// What the abilities of some operators do to the others: the objects that Solis
// marks and the calls of Dokkaebi. Each reader fills a working table that gather
// then puts into the exported tables (pings.csv, player_effects.csv...).

// scans adds the objects marked by the second list of the MarkerChannel
// (H-1923). objectAt gives the label of objects.csv and the kind of an entity
// reference at a time.
func (b *builder) scans(objectAt func(ref uint64, t float64) (label, kind string)) {
	s := b.f.Section(format.MarkerChannel)
	if s == nil {
		return
	}
	solis := ""
	for _, p := range b.players {
		if p.operator == "SOLIS" {
			solis = p.label
		}
	}
	open := map[uint32]int{} // marker id -> row of scans.csv
	for _, en := range s.Entries {
		if en.Len == 0 {
			continue
		}
		m, err := format.DecodeMarkerChannel(b.r.Data[en.Off : en.Off+en.Len])
		t, ok := b.seconds(en.Tick)
		if err != nil || !ok {
			continue // counted with the pings
		}
		for _, x := range m.Secondary {
			i, marked := open[x.MarkerID]
			switch x.Action {
			case 2: // removed
				if marked {
					b.worldRows["scans.csv"][i][1] = num(t)
					delete(open, x.MarkerID)
				}
				continue
			case 1, 3: // made, moved
			default:
				continue
			}
			label, kind := objectAt(x.EntityID, t)
			if marked { // a moved mark: one row per place
				b.worldRows["scans.csv"][i][1] = num(t)
			}
			open[x.MarkerID] = len(b.worldRows["scans.csv"])
			b.table("scans.csv", append([]string{num(t), "", solis, label, kind}, toVec(x.Pos).cells()...))
		}
	}
}

// calls adds the calls of Dokkaebi to player_effects.csv, one row per phone
// that rings (H-507, H-1924).
func (b *builder) calls() {
	var rows [][]string
	open := map[string]int{} // player -> row
	side := map[string]string{}
	for _, p := range b.players {
		side[p.label] = p.side
	}
	if b.f == nil {
		return
	}
	for _, s := range b.f.Sections {
		if format.SectionName(s.Hash) != "CameraEffectChannel" {
			continue
		}
		for _, en := range s.Entries {
			if en.Len == 0 {
				continue
			}
			fr, err := format.DecodeCameraEffectChannel(b.r.Data[en.Off : en.Off+en.Len])
			t, ok := b.seconds(en.Tick)
			if err != nil || !ok {
				continue
			}
			for _, x := range fr.Ended {
				l := b.labelOf(x.TargetAccountID)
				if i, ringing := open[l]; ringing {
					rows[i][1] = num(t)
					delete(open, l)
				}
			}
			for _, x := range fr.Started {
				l := b.labelOf(x.TargetAccountID)
				if l == "" {
					continue
				}
				// The game writes another kind for the older call (H-507).
				source := "Jegeo Payload"
				if x.Kind != 0 {
					source = "Logic Bomb"
				}
				by := ""
				for _, p := range b.players {
					if p.operator == "DOKKAEBI" && p.side != side[l] {
						by = p.label
					}
				}
				at := []string{"", "", ""}
				for i := range b.positions {
					if q := &b.positions[i]; q.label == l && q.t <= t {
						at = vec{q.x, q.y, q.z}.cells()
					}
				}
				open[l] = len(rows)
				row := []string{num(t), "", clockAt(b.timers, t), l, "call", "", source, "", by}
				rows = append(rows, append(append(row, at...), b.rooms.at(l, t)))
			}
		}
	}
	if len(rows) == 0 {
		return
	}
	all := append(b.worldRows["player_effects.csv"], rows...)
	sort.SliceStable(all, func(i, j int) bool { return fnum(all[i][0]) < fnum(all[j][0]) })
	b.worldRows["player_effects.csv"] = all
}

// statusName names a code of the HUD's list of effects (H-1925): what the
// effect is and which operator's ability gives it. side says whose team that
// operator is on: other (the other team), own (the same team, the player
// included), self (the player) or "" (either team, or no operator). A name
// that ends with "?" is not sure: the code goes with that operator or gadget,
// what the effect does is a guess.
type statusName struct{ name, source, side string }

var statusNames = map[uint32]statusName{
	1:  {"gu mine", "LESION", "other"},
	2:  {"adrenal surge", "FINKA", "own"},
	3:  {"logic bomb", "DOKKAEBI", "other"},
	4:  {"armor", "ROOK", "own"},
	6:  {"cce shield", "CLASH", "other"},
	8:  {"jammed", "MUTE", "other"},
	11: {"lion scan", "LION", "other"},
	13: {"proximity alarm", "", ""},
	14: {"banshee", "MELUSI", "other"},
	15: {"outside warning?", "", ""},
	22: {"kawan hive", "GRIM", "other"},
	23: {"kawan hive mark", "GRIM", "other"},
	26: {"dread mine", "FENRIR", "other"},
	27: {"dread mine", "FENRIR", "other"},
	28: {"zoto canister", "TUBARÃO", ""},
	29: {"shield?", "", "self"},
	30: {"deathmark", "DEIMOS", "other"},
	31: {"deathmark tracking", "DEIMOS", "self"},
	34: {"jammer field", "MUTE", "own"},
	35: {"kona station", "THUNDERBIRD", "own"},
	37: {"trip connector", "DENARI", "other"},
	38: {"emp?", "THATCHER", "other"},
	39: {"razorbloom", "THORN", "other"},
	42: {"soliton radar", "SOLID SNAKE", "other"},
	43: {"soliton radar", "SOLID SNAKE", "other"},
	44: {"trax stingers", "GRIDLOCK", "other"},
	45: {"trax stingers", "GRIDLOCK", "other"},
	46: {"", "NOOR", "other"},
	51: {"", "DOKKAEBI", "other"},
	52: {"burning", "", ""},
	54: {"", "DOC", "own"},
	55: {"healing", "DOC", "own"},
	56: {"", "DOC", "own"},
	57: {"", "DOC", "own"},
}

// statuses fills the working table status.csv (see gather): the effects that the HUD listed on each player,
// with what gives them when the code is known (H-1925).
func (b *builder) statuses() {
	account := map[uint64]uint64{}
	for i := range b.ops {
		if op := &b.ops[i]; op.IsSet() && op.Hash == format.PropAccountID && account[op.Obj] == 0 {
			account[op.Obj], _ = op.U64()
		}
	}
	side := map[string]string{}
	for _, p := range b.players {
		side[p.label] = p.side
	}
	// by is the only player of the operator on the side asked, or "".
	by := func(player string, n statusName) string {
		if n.side == "self" {
			return player
		}
		found := ""
		for _, p := range b.players {
			if p.operator != n.source || n.source == "" || n.side == "" || (p.side == side[player]) != (n.side == "own") {
				continue
			}
			if found != "" {
				return ""
			}
			found = p.label
		}
		return found
	}
	for vm, list := range format.StatusEffects(b.ops) {
		l := b.labelOf(account[vm])
		if l == "" {
			continue
		}
		for _, s := range list {
			t, ok := b.seconds(s.Tick)
			if !ok {
				continue
			}
			end := ""
			if e, ok := b.seconds(s.End); ok && s.End >= 0 {
				end = num(e)
			}
			count := ""
			if s.Count >= 0 {
				count = strconv.Itoa(s.Count)
			}
			n := statusNames[s.Code]
			at := []string{"", "", ""}
			if p, ok := b.placeAt(l, t); ok {
				at = p.cells()
			}
			row := []string{num(t), end, clockAt(b.timers, t), l, n.name, strconv.Itoa(int(s.Code)), strconv.Itoa(int(s.State)), count, n.source, by(l, n)}
			b.table("status.csv", append(append(row, at...), b.rooms.at(l, t)))
		}
	}
}

// tools fills the working table tool_states.csv (see gather): when a drone, a camera or another observation
// tool loses its signal, enters the warning zone of a drone catcher or is
// destroyed (H-1927). objectAt gives the label of objects.csv of an entity
// reference at a time.
func (b *builder) tools(objectAt func(ref uint64, t float64) string) {
	rows := map[string]*objectRow{}
	for i := range b.objectRows {
		rows[b.objectRows[i].label] = &b.objectRows[i]
	}
	open := map[[2]string]int{} // object, state -> row
	for _, s := range format.ToolStates(b.ops) {
		t, ok := b.seconds(s.Tick)
		if !ok {
			continue
		}
		l := objectAt(s.Ref, t)
		if l == "" {
			continue
		}
		k := [2]string{l, s.State}
		if !s.On {
			if i, ok := open[k]; ok {
				b.worldRows["tool_states.csv"][i][1] = num(t)
				delete(open, k)
			}
			continue
		}
		name, owner := "", ""
		if o := rows[l]; o != nil {
			name, owner = o.name, o.owner
			if name == "" {
				name = o.kind
			}
		}
		if _, ok := open[k]; ok {
			continue
		}
		if s.State != "destroyed" {
			open[k] = len(b.worldRows["tool_states.csv"])
		}
		b.table("tool_states.csv", []string{num(t), "", l, name, owner, s.State})
	}
	// The cooldown of a tool goes to gauges.csv, on its owner.
	for _, g := range format.ToolCooldowns(b.ops) {
		t, ok := b.seconds(g.Tick)
		if !ok {
			continue
		}
		o := rows[objectAt(g.Ref, t)]
		if o == nil || o.owner == "" {
			continue
		}
		name := o.name
		if name == "" {
			name = o.kind
		}
		b.table("gauges.csv", []string{num(t), o.owner, name + " cooldown", strconv.Itoa(g.Percent)})
	}
}

// actSample is a change of the reload phase or of the pickup of a player, from
// PlayerActions (Y11S3 and Y11S4).
type actSample struct {
	t                          float64
	reload, pickup, loco, role uint32
}

func (b *builder) logAction(label string, t float64, a format.PlayerActions) {
	if b.actLog == nil {
		b.actLog = map[string][]actSample{}
	}
	l := b.actLog[label]
	s := actSample{t, a.ReloadPhase, a.PickupID, a.Locomotion, a.ReviveRole}
	if a.Locomotion != 14 {
		s.role = 0
	}
	if n := len(l); n > 0 && l[n-1].reload == s.reload && l[n-1].pickup == s.pickup && l[n-1].loco == s.loco && l[n-1].role == s.role {
		return
	}
	b.actLog[label] = append(l, s)
}

// reloadTypes names the reload phases of PlayerActions (H-424, H-1929).
var reloadTypes = map[uint32]string{
	format.ReloadEmpty: "empty", format.ReloadPartial: "partial", format.ReloadShell: "shell", format.ReloadShellEnd: "shell",
}

// actionExtras adds the type of each reload to reloads.csv and fills the
// working tables pickups.csv and revives.csv (H-1929, see gather).
func (b *builder) actionExtras() {
	rows := b.worldRows["reloads.csv"]
	for i, r := range rows {
		typ := ""
		t0, t1 := fnum(r[0]), fnum(r[1])
		for _, s := range b.actLog[r[2]] {
			if s.t < t0-0.3 || s.t > t1+0.3 {
				continue
			}
			if n := reloadTypes[s.reload]; n != "" && (typ == "" || n == "shell") {
				typ = n
			}
		}
		rows[i] = append(r, typ)
	}
	for label, log := range b.actLog {
		var open *actSample
		row := -1
		for i := range log {
			s := &log[i]
			if open != nil && s.pickup != open.pickup {
				b.worldRows["pickups.csv"][row][1] = num(s.t)
				open = nil
			}
			if open == nil && s.pickup != 0 {
				open = s
				name := format.ItemNames[s.pickup].Name
				if name == "" {
					name = abilityItems[s.pickup]
				}
				at := []string{"", "", ""}
				if p, ok := b.placeAt(label, s.t); ok {
					at = p.cells()
				}
				row = len(b.worldRows["pickups.csv"])
				r := []string{num(s.t), "", clockAt(b.timers, s.t), label, strconv.Itoa(int(s.pickup)), name}
				b.table("pickups.csv", append(append(r, at...), b.rooms.at(label, s.t)))
			}
		}
	}
	b.reviveAttempts()
}

// span is a time when a player is in the revive state (Locomotion 14).
type span struct {
	label  string
	t0, t1 float64
	after  uint32 // Locomotion after the span; 0 if the file stops
	open   bool
}

// reviveAttempts fills the working table revives.csv (see gather): each time a player starts to revive a
// downed teammate, done or not (H-433, H-1929). Both players are in the revive
// state; the role of PlayerActions tells the reviver (0) from the downed player
// (3 or 4).
func (b *builder) reviveAttempts() {
	var givers, takers []span
	for label, log := range b.actLog {
		for i := 0; i < len(log); i++ {
			if log[i].loco != 14 {
				continue
			}
			j := i
			for j+1 < len(log) && log[j+1].loco == 14 {
				j++
			}
			sp := span{label: label, t0: log[i].t, t1: log[j].t, open: j+1 == len(log)}
			if !sp.open {
				sp.t1, sp.after = log[j+1].t, log[j+1].loco
			}
			if log[i].role == 0 {
				givers = append(givers, sp)
			} else {
				takers = append(takers, sp)
			}
			i = j
		}
	}
	sort.Slice(givers, func(i, j int) bool { return givers[i].t0 < givers[j].t0 })
	side := map[string]string{}
	for _, p := range b.players {
		side[p.label] = p.side
	}
	used := map[int]bool{}
	for _, g := range givers {
		best, gap := -1, 0.5
		for k, d := range takers {
			if x := math.Abs(d.t0 - g.t0); !used[k] && x <= gap && side[d.label] == side[g.label] {
				best, gap = k, x
			}
		}
		downed, done := "", ""
		if best >= 0 {
			used[best] = true
			d := takers[best]
			downed = d.label
			if !d.open {
				done = strconv.FormatBool(d.after != 7 && d.after != 6) // still down or dead: not revived
			}
		}
		end := ""
		if !g.open {
			end = num(g.t1)
		}
		at := []string{"", "", ""}
		if p, ok := b.placeAt(g.label, g.t0); ok {
			at = p.cells()
		}
		row := []string{num(g.t0), end, clockAt(b.timers, g.t0), g.label, downed, done}
		b.table("revives.csv", append(append(row, at...), b.rooms.at(g.label, g.t0)))
	}
}

// fxName is a visual effect of FXChannel named by the catalogs of format, kept
// only when the name holds (H-1930): an object or a blast of that name starts or
// ends within 1.5 s far more often than 30 s earlier, or, for a name that ends
// with "?", the operator is in every round where the effect is seen.
type fxName struct{ name, operator string }

var fxNames = map[uint32]fxName{
	0x0387E12C: {"Kiba Barrier", "AZAMI"}, 0x65E2FF21: {"Kiba Barrier", "AZAMI"},
	0x1057F817: {"Nitro Cell", ""}, 0x54389129: {"Nitro Cell", ""},
	0x11A87A99: {"KS79 LIFELINE", "ZOFIA"}, 0x8F84DCB7: {"KS79 LIFELINE", "ZOFIA"},
	0x2AE233F6: {"Mag-NET", "WAMAI"}, 0x97EE9EE2: {"Mag-NET", "WAMAI"},
	0x2D0283DA: {"Frag Grenade", ""},
	0x38793C95: {"Entry Denial Device", "KAPKAN"}, 0xCCB38668: {"Entry Denial Device", "KAPKAN"},
	0x3DE44DE3: {"Remote Gas Grenade", "SMOKE"}, 0xB92C6E7F: {"Remote Gas Grenade", "SMOKE"},
	0x45C2C14A: {"Barricade", ""}, 0x45FEE654: {"Barricade", ""},
	0x434EDA54: {"Signal Disruptor", "MUTE"},
	0x4A0CF417: {"Smoke Grenade", ""},
	0x4C0C2C86: {"Impact Grenade", ""},
	0x52CE0ABA: {"X-KAIROS", "HIBANA"},
	0x57FE2815: {"T.R.I.P. Connector", "DENARI"},
	0x64360A91: {"Dread Mine", "FENRIR"},
	0x6C0E50AC: {"Candela", "YING"}, 0x9AB60393: {"Candela", "YING"},
	0x751F0339: {"Hard Breach Charge", ""},
	0x83C9D8AE: {"Grzmot Mine or Zoto Canister", ""},
	0x9163F39F: {"Stun Grenade", ""},
	0x953749E8: {"Breaching Round", "ASH"}, 0x9537CB33: {"Breaching Round", "ASH"},
	0xA11FD9D9: {"Active Defense System", "JÄGER"}, 0xA6460AF0: {"Active Defense System", "JÄGER"},
	0xADEDB713: {"Kawan Hive", "GRIM"},
	0xAFF41639: {"S.E.L.M.A. Aqua Breacher", "ACE"}, 0xF23CF90B: {"S.E.L.M.A. Aqua Breacher", "ACE"},
	0xBE17FE2A: {"Pest", "MOZZIE"},
	0xFBF6127A: {"Zoto Canister", "TUBARÃO"},
	// The operator is always there; what the effect shows is not checked.
	0xFB260188: {"Gu Mine?", "LESION"},
	0x58C19058: {"Evil Eye?", "MAESTRO"},
	0xA4B0B8A9: {"Prisma?", "ALIBI"},
	0x751F45AF: {"Hard Breach Charge?", ""}, 0x751F4A01: {"Hard Breach Charge?", ""},
	0x36475432: {"Rtila Electroclaw?", "KAID"}, 0x36A2345E: {"Rtila Electroclaw?", "KAID"}, 0xD03D021F: {"Rtila Electroclaw?", "KAID"},
	0x08FBF45C: {"Shumikha Launcher?", "TACHANKA"},
	0x2A98622D: {"Airjab?", "NOMAD"},
	0x5084B749: {"RCE-RATERO Drone?", "FLORES"},
	0xA4A1A412: {"Black Mirror?", "MIRA"},
	0xA8399847: {"Tactical Breaching Hammer?", "SLEDGE"},
	0xF38A5AAD: {"Surya Laser Gate?", "ARUNI"},
	0x5C82B4E1: {"Volcán Canister?", "GOYO"},
}

// gadgetFX names the rows of effects.csv that are a named visual effect of a
// gadget, a grenade or a breach (H-1930): name, operator and the player of that
// operator. The effect of FXChannel bit 0 and the row of effects.csv are the same
// instance: same moment (0.2 s) and same place (1.5 m) for all of them on 150
// rounds.
func (b *builder) gadgetFX() {
	rows := b.worldRows["effects.csv"]
	for i := range rows {
		rows[i] = append(rows[i], "", "", "")
	}
	if b.f == nil || b.r == nil {
		return
	}
	s := b.f.Section(format.FXChannel)
	if s == nil {
		return
	}
	who := map[string]string{}
	for _, p := range b.players {
		if _, two := who[p.operator]; two {
			who[p.operator] = ""
			continue
		}
		who[p.operator] = p.label
	}
	const name = 10 // first added column
	seen := map[uint32]bool{}
	lost := 0
	for _, en := range s.Entries {
		if en.Len == 0 {
			continue
		}
		t, ok := b.seconds(en.Tick)
		if !ok {
			continue
		}
		spawns, err := format.DecodeFXSpawns(b.r.Data[en.Off : en.Off+en.Len])
		if err != nil {
			continue
		}
		for _, x := range spawns {
			n, ok := fxNames[x.Hash]
			if !ok || seen[x.InstanceID] {
				continue
			}
			seen[x.InstanceID] = true
			placed := x.HasPos && (x.Pos[0] != 0 || x.Pos[1] != 0) // (0, 0, -100) is not a place
			p := toVec(x.Pos)
			best, score := -1, math.Inf(1)
			for k, r := range rows {
				dt := math.Abs(fnum(r[0]) - t)
				if dt > 0.2 || r[name] != "" {
					continue
				}
				d := 0.0
				if placed && r[5] != "" {
					d = math.Hypot(math.Hypot(fnum(r[5])-p[0], fnum(r[6])-p[1]), fnum(r[7])-p[2])
					if d > 1.5 {
						continue
					}
				}
				if v := dt + d; v < score {
					best, score = k, v
				}
			}
			if best < 0 {
				lost++
				continue
			}
			rows[best][name], rows[best][name+1] = n.name, n.operator
			if n.operator != "" {
				rows[best][name+2] = who[n.operator]
			}
		}
	}
	if lost > 0 {
		b.warn("%d named visual effects have no row in effects.csv", lost)
	}
	if len(seen) > 0 {
		b.info.Confidence["effects.name"] = deduced
	}
}

// teamCounters are the counters of a team that the HUD shows (H-1931). The two
// drone counters of the HUD, DroneCount and DroneDeployedCount, are left out:
// their changes do not follow the drones of the world well enough.
var teamCounters = map[uint32]string{
	0xF820DE67: "reinforcements_left",     // WallReinforcementPoolCount, of the defense
	0x547D6404: "attack_drones_destroyed", // EnemyDronesDestroyedCount
}

// counters fills the working table team_counters.csv (see gather): each change of a counter of the HUD. The
// game writes EnemyDronesDestroyedCount on two objects that always change
// together: only the first one is read.
func (b *builder) counters() {
	first := map[uint32]uint64{}
	last := map[uint32]uint32{}
	for i := range b.ops {
		op := &b.ops[i]
		name := teamCounters[op.Hash]
		if !op.IsSet() || name == "" || len(op.Val) == 0 || len(op.Val) > 4 {
			continue
		}
		if o, seen := first[op.Hash]; seen && o != op.Obj {
			continue
		}
		first[op.Hash] = op.Obj
		v := uint32(0)
		for k, x := range op.Val {
			v |= uint32(x) << (8 * k)
		}
		if old, seen := last[op.Hash]; seen && old == v {
			continue
		}
		last[op.Hash] = v
		t, ok := b.seconds(op.Tick)
		if op.Tick < 0 {
			t, ok = 0, true
		}
		if !ok {
			continue
		}
		b.table("team_counters.csv", []string{num(t), clockAt(b.timers, t), name, strconv.Itoa(int(v))})
	}
}

// statusGadgets is the gadget or ability behind a code of the HUD's list of
// effects, with the game's names (UniqueGadgets); "" when it is not known.
var statusGadgets = map[uint32]string{
	1: "Gu Mine", 2: "Adrenal Surge", 3: "Logic Bomb", 4: "Armor Pack", 6: "CCE Shield",
	8: "Signal Disruptor", 11: "EE-ONE-D", 13: "Proximity Alarm", 14: "Banshee Sonic Defense",
	22: "Kawan Hive Launcher", 23: "Kawan Hive Launcher", 26: "Dread Mine", 27: "Dread Mine",
	28: "Zoto Canister", 30: "DeathMark", 31: "DeathMark", 34: "Signal Disruptor",
	35: "Kona Station", 37: "T.R.I.P. Connector", 39: "Razorbloom Shell",
	42: "Soliton Radar Mk. III", 43: "Soliton Radar Mk. III", 44: "Trax Stingers", 45: "Trax Stingers",
}

// sameEffect pairs a status of the HUD with the row of player_effects.csv that
// says the same thing, when both are there (H-1933).
var sameEffect = map[string]string{"logic bomb": "call", "burning": "fire"}

// sortRows sorts rows by time (first cell), then by their other cells, so that
// two exports of the same file are the same.
func sortRows(rows [][]string) {
	slices.SortStableFunc(rows, func(a, b []string) int {
		if c := cmp.Compare(fnum(a[0]), fnum(b[0])); c != 0 {
			return c
		}
		return slices.Compare(a[1:], b[1:])
	})
}

// gather puts the tables read for the abilities into the tables that already
// say the same kind of thing, so that a round folder does not get one more file
// for each (H-1933):
//   - the HUD's effects on a player and what happens to his drones and cameras
//     go to player_effects.csv;
//   - the marks of Solis go to pings.csv (kind scan);
//   - what a player picks up goes to actions.csv (action pickup);
//   - the revives tried go to events.csv (type revive_try) and their number to
//     downs.csv;
//   - the reinforcements left go to reinforcements.csv (left).
func (b *builder) gather() {
	pe := b.worldRows["player_effects.csv"]
	for i := range pe {
		pe[i] = append(pe[i], "", "")
	}
	side := map[string]string{}
	mozzie := map[string]string{} // side -> the Mozzie of the other side
	for _, p := range b.players {
		side[p.label] = p.side
	}
	for _, p := range b.players {
		if p.operator == "MOZZIE" {
			for _, q := range b.players {
				if q.side != p.side {
					mozzie[q.side] = p.label
				}
			}
		}
	}
	// These two are read object by object, in no fixed order.
	sortRows(b.worldRows["status.csv"])
	sortRows(b.worldRows["tool_states.csv"])
	// The HUD's list: t, t_end, clock, player, status, code, state, count, operator, by, x, y, z, room.
	for _, r := range b.worldRows["status.csv"] {
		if other := sameEffect[r[4]]; other != "" {
			found := false
			for _, e := range pe {
				if e[3] == r[3] && e[4] == other && math.Abs(fnum(e[0])-fnum(r[0])) <= 1 && e[13] == "" {
					e[13], e[14], found = r[5], r[7], true
					break
				}
			}
			if found {
				continue
			}
		}
		code, _ := strconv.Atoi(r[5])
		effect := r[4]
		if effect == "" {
			effect = "unknown"
		}
		row := []string{r[0], r[1], r[2], r[3], effect, "", statusGadgets[uint32(code)], "", r[9]}
		pe = append(pe, append(append(row, r[10:14]...), r[5], r[7]))
	}
	// Drones and cameras: t, t_end, object, name, owner, state.
	for _, r := range b.worldRows["tool_states.csv"] {
		if r[4] == "" {
			continue
		}
		t := fnum(r[0])
		source, by := "", ""
		if r[5] == "catcher zone" {
			source, by = "Pest", mozzie[side[r[4]]]
		}
		at := []string{"", "", ""}
		if p, ok := b.placeAt(r[4], t); ok {
			at = p.cells()
		}
		row := []string{r[0], r[1], clockAt(b.timers, t), r[4], r[3] + " " + r[5], "", source, r[2], by}
		pe = append(pe, append(append(row, at...), b.rooms.at(r[4], t), "", ""))
	}
	sortRows(pe)
	b.worldRows["player_effects.csv"] = pe

	// Marks of Solis: t, t_end, player, object, kind, x, y, z.
	pings := b.worldRows["pings.csv"]
	for i := range pings {
		pings[i] = append(pings[i], "")
	}
	for _, r := range b.worldRows["scans.csv"] {
		row := append([]string{r[0], r[2], "scan"}, r[5:8]...)
		pings = append(pings, append(row, "", r[1], side[r[2]], r[4], r[3]))
	}
	sort.SliceStable(pings, func(i, j int) bool { return fnum(pings[i][0]) < fnum(pings[j][0]) })
	b.worldRows["pings.csv"] = pings

	// Pickups: t, t_end, clock, player, item_id, item, ...
	if picks := b.worldRows["pickups.csv"]; len(picks) > 0 {
		acts := b.worldRows["actions.csv"]
		for _, r := range picks {
			acts = append(acts, []string{r[0], r[3], "pickup", "", r[4], r[5], "", "", ""})
		}
		sort.SliceStable(acts, func(i, j int) bool { return fnum(acts[i][0]) < fnum(acts[j][0]) })
		b.worldRows["actions.csv"] = acts
	}

	// Revives tried: t, t_end, clock, player, downed, done, ...
	b.reviveRows = b.worldRows["revives.csv"]

	// Reinforcements left: each reinforcement takes the value of the drop of the
	// counter at its start (1 361 / 1 369 within 1 s, H-1931).
	type drop struct {
		t    float64
		v    string
		used bool
	}
	var drops []*drop
	last := -1
	for _, r := range b.worldRows["team_counters.csv"] {
		if r[2] != "reinforcements_left" {
			continue
		}
		v, _ := strconv.Atoi(r[3])
		if last >= 0 && v < last {
			drops = append(drops, &drop{t: fnum(r[0]), v: r[3]})
		}
		last = v
	}
	reinf := b.worldRows["reinforcements.csv"]
	for i, r := range reinf {
		left := ""
		var best *drop
		for _, d := range drops {
			if dt := math.Abs(d.t - fnum(r[0])); !d.used && dt <= 1 && (best == nil || dt < math.Abs(best.t-fnum(r[0]))) {
				best = d
			}
		}
		if best != nil {
			best.used, left = true, best.v
		}
		reinf[i] = append(r, left)
	}

	c := b.info.Confidence
	if len(b.worldRows["status.csv"])+len(b.worldRows["tool_states.csv"]) > 0 {
		c["player_effects.status_code"] = probable
	}
	if len(b.worldRows["scans.csv"]) > 0 {
		c["pings.object"] = probable
	}
	if len(b.reviveRows) > 0 {
		c["events.revive_try"] = probable
	}
	if len(drops) > 0 {
		c["reinforcements.left"] = probable
	}
	for _, k := range []string{"status.csv", "tool_states.csv", "scans.csv", "pickups.csv", "revives.csv", "team_counters.csv"} {
		delete(b.worldRows, k)
	}
}
