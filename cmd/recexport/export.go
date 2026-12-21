package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// Privacy: everything below that comes from a replay is written through the
// types roundInfo, playerRow, posRow, event and those of extra.go. They hold labels (P1, P2…),
// never a name, an account id, an entity reference, a team name or a date.
// identity.go is the only exception, for the option -with-identity.
// Warnings are written to round.json too: keep them free of replay strings.

const (
	confirmed = "confirmed" // validated in data/HYPOTHESES.md and measured season
	probable  = "probable"

	// measuredSeason is the only season the registry was validated on.
	measuredSeason = "Y11S1"

	// Two channels can write the same event at slightly different times. The
	// tolerances are in seconds: a replay has 20 to 240 frames per second.
	sameEvent = 0.5

	// The killfeed shows one new message per ~0.4 s. When two kills are closer
	// than that, the second message waits its turn: up to 105 frames (0.45 s) late
	// on 79 Y11S1 rounds. This explains 17 of the 20 kills that a ±25 frame
	// comparison does not match.
	killfeedEarly = 0.15
	killfeedLate  = 1.0
)

type roundInfo struct {
	FormatVersion    string            `json:"format_version"` // see layout.go
	Season           string            `json:"season"`
	GameVersion      string            `json:"game_version"`
	GameBuild        *uint64           `json:"game_build"`
	Map              string            `json:"map"`
	MapID            *uint64           `json:"map_id"`
	Mode             string            `json:"mode"`
	ModeID           *uint64           `json:"mode_id"`
	MatchType        string            `json:"match_type"`
	PlaylistCategory *uint64           `json:"playlist_category"`
	Settings         []uint64          `json:"settings"`
	Round            int               `json:"round"` // 1-based, 0 = unknown
	RoundsPerMatch   *uint64           `json:"rounds_per_match"`
	OvertimeRounds   *uint64           `json:"rounds_per_match_overtime"`
	OvertimeRound    *uint64           `json:"overtime_round"`
	ScoreBefore      *score            `json:"score_before"`
	ScoreAfter       *score            `json:"score_after"`
	WinnerTeam       *int              `json:"winner_team"`
	WinCondition     *string           `json:"win_condition"` // see outcome.go
	Site             *string           `json:"site"`          // bomb site, two rooms
	MatchResult      *uint64           `json:"match_result"`  // raw value, meaning unknown
	Phases           []phase           `json:"phases"`
	Bans             []ban             `json:"bans"`
	Confidence       map[string]string `json:"confidence"`
	Warnings         []string          `json:"warnings"`
}

type score struct {
	Team0 int `json:"team0"`
	Team1 int `json:"team1"`
}

type phase struct {
	Name     string   `json:"name"`
	T        float64  `json:"t"`
	Duration *float64 `json:"duration"` // seconds, null = unknown
}

type ban struct {
	Operator string `json:"operator"`
	Side     string `json:"side"`
}

type playerRow struct {
	label, team, side, operator string
	portrait                    string
	loadout                     [4]string // primary, secondary, primary gadget, secondary gadget
	loadoutNames                [4]string // the same, named from the UID list
	loadoutLevels               [4]string // where each name comes from: list, validated, deduced, probable
	scoreboard                  [8]string // score, kills, deaths, assists of the match, then of the round
	spawn                       string    // attackers: chosen spawn point
	equip                       playerEquip
}

type posRow struct {
	t          float64
	order      int
	label      string
	x, y, z    float64
	hasAim     bool
	yaw, pitch float64
	room       string // see rooms.go
}

type event struct {
	t              float64
	kind           string // kill, dbno, revive, death, phase, defuser
	player, target string
	weapon         string
	weaponID       string
	headshot       string // "true" / "false" for kills, "" otherwise
	confidence     string
}

type round struct {
	info         roundInfo
	players      []playerRow
	positions    []posRow
	rooms        roomLog // room of each player, see rooms.go
	events       []event
	healths      []healthRow
	timers       []timerRow
	spectates    []spectateRow
	objectRows   []objectRow
	soundRows    []soundRow
	damageRows   []damageRow           // deduced, combat.go
	lossRows     []lossRow             // deduced, wounds.go
	tradeRows    []tradeRow            // deduced, combat.go
	woundRows    []woundRow            // wounds.go
	killRows     []killDetail          // wounds.go
	downRows     []downRow             // wounds.go
	scoreRows    []scoreRow            // wounds.go
	clutchRows   []clutchRow           // deduced, wounds.go
	healRows     []healRow             // deduced, heals.go
	worldRows    map[string][][]string // see world.go
	recording    string                // match id and round of the file, never written, see summary
	newAmmo      map[[3]string]bool    // t, player, slot of the rows of inventory.csv where another HUD object starts (H-1935)
	reviveRows   [][]string            // revives tried: t, t_end, clock, player, downed, done, ...; abilities.go
	personal     *identity             // nil without -with-identity
	cosmeticIDs  map[uint64]bool       // skins, finishes and charms of the weapons: never written, see objectType
	rawPositions int                   // position updates read, before the -hz sampling
}

// labeler gives P1, P2… to the players of one match, in order of appearance.
type labeler struct{ byKey map[string]string }

func newLabeler() *labeler { return &labeler{map[string]string{}} }

// labelTurn lets one round after the other use the labeler of a match, while the
// rest of the rounds is read at the same time. A nil turn never waits.
type labelTurn struct {
	prev <-chan struct{} // closed when the round before has its labels, nil for the first one
	done chan struct{}
	once sync.Once
}

func (t *labelTurn) wait() {
	if t != nil && t.prev != nil {
		<-t.prev
	}
}

// end lets the next round go on. A round that cannot be read ends its turn too,
// after the rounds before it.
func (t *labelTurn) end() {
	if t != nil {
		t.once.Do(func() {
			t.wait()
			close(t.done)
		})
	}
}

func (l *labeler) get(key string) string {
	s, ok := l.byKey[key]
	if !ok {
		s = fmt.Sprintf("P%d", len(l.byKey)+1)
		l.byKey[key] = s
	}
	return s
}

// readRound opens one replay. A file that breaks a parser is an error like any
// other: the remaining files are still exported.
func readRound(path string, lb *labeler, turn *labelTurn, hz float64, withIdentity bool) (out *round, err error) {
	defer turn.end()
	defer func() {
		if p := recover(); p != nil {
			out, err = nil, fmt.Errorf("unreadable data (%v)", p)
		}
	}()
	r, err := rec.Open(path)
	if err != nil {
		return nil, err
	}
	return buildRound(r, lb, turn, hz, withIdentity)
}

// player is one participant. Account, pawn and names stay in memory only.
type player struct {
	playerRow
	account  uint64
	pawn     uint64
	shell    uint64     // second body of Skopós, 0 for the others
	bodies   []bodySpan // which of the two he is in, see bodies.go
	name     string     // identity.json only
	profile  string     // identity.json only
	inHeader bool
}

type builder struct {
	*round
	r         *rec.Replay
	f         *format.File
	ops       []format.Op
	season    string
	players   []*player
	byAccount map[uint64]*player
	names     map[string]map[uint64]bool // name -> accounts that use it
	noTime    int
	ctrl      []format.ControllerElem
	refs      map[uint64]bool        // entity references of the round
	weapons   []*weaponTrack         // weapons in hand, equipment.go
	actLog    map[string][]actSample // reload phase and pickup of PlayerActions, abilities.go

	endPhaseTick int // start of the end phase, -1 if unknown

	// TimelineChannel, union of the readable entries.
	killList []kill
	downs    []format.TimelineEventY11S3 // Y11S3+: who downed whom
	revives  []format.TimelineEventY11S3 // Y11S3+: who revived whom
	plants   []format.TimelineEventY11S3 // Y11S3+: defuser actions

	hitWords  map[string][]hitSample // last hit of each player's animation table, see wounds.go
	cosmetics []weaponCosmetic       // identity.json only, see equipment.go

	meleeTrack meleeTrack // melee blows, see melee.go
	moveTrack  moveTrack  // vaults, falls and effects, see moves.go

	defuserLog []defuserUpdate // updates of the defuser in the world, objective.go
	ropeLog    []ropeSample    // rope polylines, rappel.go
	ropeStays  []*ropeStay     // stays of the players on a rope
	ropeOpen   map[string]*ropeStay
	ropeAnchor map[string]vec // last anchor of each rope
	bodyFrames map[string][]bodyFrame
	// holeExtra: for each row of holes.csv, the columns read in world() and
	// written after the deduced ones: player and object that made the hole
	// (H-1666), cut type, scale and flag (H-1668).
	holeExtra [][]string
}

var seasonRe = regexp.MustCompile(`^Y\d{1,2}S\d`)

func buildRound(r *rec.Replay, lb *labeler, turn *labelTurn, hz float64, withIdentity bool) (*round, error) {
	if r.Container == nil || len(r.Container.FrameTimes) == 0 {
		return nil, errors.New("this file has no readable time table (season too old, or damaged file)")
	}
	f, ok := format.Frame(r.Data)
	if !ok {
		return nil, errors.New("the content of this file does not have the known structure (unknown season, or damaged file)")
	}
	b := &builder{
		round:     &round{cosmeticIDs: map[uint64]bool{}},
		r:         r,
		f:         f,
		ops:       format.HUDOps(r.Data, f),
		season:    seasonRe.FindString(r.Header.GameVersion()),
		byAccount: map[uint64]*player{},
		names:     map[string]map[uint64]bool{},
	}
	b.info.Phases, b.info.Bans, b.info.Warnings, b.info.Settings = []phase{}, []ban{}, []string{}, []uint64{}
	if id := r.Header.Get("id"); id != "" {
		b.recording = id + " " + r.Header.Get("roundnumber")
	}
	b.info.Confidence = map[string]string{
		"t":             probable, // exact time, H-400
		"events.weapon": probable, // contributed table
	}
	if b.season != measuredSeason {
		s := b.season
		if s == "" {
			s = "unknown"
		}
		b.warn("season %s is not the measured season (%s): every value is at best probable and some data can be missing", s, measuredSeason)
	}
	b.header()
	b.settings()
	turn.wait()
	b.participants(lb)
	turn.end()
	b.findBodies()
	b.objects()
	b.absentPlayers()
	b.timeline()
	b.phases()
	b.defuser()
	b.bans()
	b.timer()
	b.lives()
	b.scoreboard()
	b.site()
	b.spawns()
	b.statusEvents()
	b.kills()
	b.dropLeaverDeaths()
	b.spectating()
	b.sounds()
	b.world(hz)
	b.effects()
	b.pingsAndImpacts()
	b.inventory()
	b.rifleGadgetShots()
	b.weaponTables()
	b.objective()
	b.worldConfidence()
	b.readRooms()
	b.samples(hz)
	b.rappels()
	b.deduce()
	b.damages()
	if b.noTime > 0 {
		b.warn("%d items have no time in the time table and were left out", b.noTime)
	}
	sort.SliceStable(b.events, func(i, j int) bool { return b.events[i].t < b.events[j].t })
	b.winCondition()
	b.trades()
	b.scoreChanges()
	b.losses()
	b.wounds()
	b.killDetails()
	b.downEnds()
	b.clutches()
	b.heals()
	b.melee()
	b.moves()
	for _, p := range b.players {
		b.round.players = append(b.round.players, p.playerRow)
	}
	if withIdentity {
		b.round.personal = b.identity()
	}
	return b.round, nil
}

func (b *builder) warn(f string, a ...any) {
	b.info.Warnings = append(b.info.Warnings, fmt.Sprintf(f, a...))
}

// conf returns "confirmed" only for what the registry validates, on the season
// it was validated on.
func (b *builder) conf(validated bool) string {
	if validated && b.season == measuredSeason {
		return confirmed
	}
	return probable
}

// seconds returns the time of a tick since the start of the recording. The
// prelude (negative tick) is the state at the start.
func (b *builder) seconds(tick int) (float64, bool) {
	if tick < 0 {
		return 0, true
	}
	s, ok := b.r.Container.FrameSeconds(uint32(tick))
	if !ok {
		b.noTime++
		return 0, false
	}
	return roundTo(s-b.r.Container.FrameTimes[0].Seconds, 1000), true
}

// roundTo rounds to 1/n. Adding 0 turns -0 into 0.
func roundTo(v, n float64) float64 { return math.Round(v*n)/n + 0 }

func (b *builder) headerInt(key string) (int, bool) {
	v, err := strconv.Atoi(b.r.Header.Get(key))
	return v, err == nil && v >= 0
}

// header reads the match fields. The header is plain text but the registry has
// no row for it, except the round number (H-335).
func (b *builder) header() {
	in, c := &b.info, b.info.Confidence
	in.FormatVersion = formatVersion
	if in.Season = b.season; in.Season != "" {
		c["season"] = probable
	}
	world, _ := strconv.ParseUint(b.r.Header.Get("worldid"), 10, 64)
	if in.Map = format.Worlds[world]; in.Map != "" {
		c["map"] = probable
	} else {
		b.warn("unknown map (worldid %d)", world)
	}
	mode, _ := strconv.ParseUint(b.r.Header.Get("gamemodeid"), 10, 64)
	if in.Mode = format.GameModes[mode]; in.Mode != "" {
		c["mode"] = probable
	} else {
		b.warn("unknown game mode (gamemodeid %d)", mode)
	}
	mt, _ := b.headerInt("matchtype")
	if in.MatchType = format.MatchTypes[mt]; in.MatchType != "" {
		c["match_type"] = probable
	} else {
		b.warn("unknown match type (matchtype %d)", mt)
	}
	if n, ok := b.headerInt("roundnumber"); ok {
		in.Round = n + 1
		c["round"] = b.conf(true) // H-335
	} else {
		b.warn("round number not found")
	}
	s0, ok0 := b.headerInt("startingteamscore0")
	s1, ok1 := b.headerInt("startingteamscore1")
	if ok0 && ok1 {
		in.ScoreBefore = &score{s0, s1}
		c["score_before"] = probable
	} else {
		b.warn("score before the round not found")
	}
}

// participants lists the header players, then the accounts that have a pawn
// and a HUD entry but no header entry (2 in 79 rounds).
func (b *builder) participants(lb *labeler) {
	var cur *player
	noID := 0
	for _, p := range b.r.Header.Pairs {
		if p.Key == "playerid" {
			cur = &player{inHeader: true}
			cur.account, _ = strconv.ParseUint(p.Value, 10, 64)
			key := "account " + strconv.FormatUint(cur.account, 10)
			if cur.account == 0 || b.byAccount[cur.account] != nil {
				noID++
				cur.account = 0
				key = fmt.Sprintf("slot %d", len(b.players))
			} else {
				b.byAccount[cur.account] = cur
			}
			cur.label = lb.get(key)
			b.players = append(b.players, cur)
			continue
		}
		if cur == nil {
			continue
		}
		switch p.Key {
		case "playername":
			b.addName(p.Value, cur.account)
			cur.name = p.Value
		case "profileid":
			cur.profile = p.Value
		case "team":
			if p.Value == "0" || p.Value == "1" {
				cur.team = p.Value
			}
		case "alliance":
			cur.side = map[string]string{"3": "attack", "4": "defense"}[p.Value]
		case "rolename":
			cur.operator = p.Value
		case "roleportrait":
			if v, err := strconv.ParseUint(p.Value, 10, 64); err == nil {
				cur.portrait = contentID(v)
			}
		}
	}
	if len(b.players) == 0 {
		b.warn("no player found in the file header")
	}
	if noID > 0 {
		b.warn("%d players have no usable account in the file header (bots?): no position and no event for them", noID)
	}

	// HUD accounts (H-220); names are only used to compare with the killfeed.
	hudAccount := map[uint64]uint64{}
	hudName := map[uint64]string{}
	inHUD := map[uint64]bool{}
	for i := range b.ops {
		op := &b.ops[i]
		if !op.IsSet() {
			continue
		}
		if op.Hash == format.PropAccountID && hudAccount[op.Obj] == 0 {
			if v, ok := op.U64(); ok && v != 0 {
				hudAccount[op.Obj] = v
				inHUD[v] = true
			}
		} else if op.Hash == format.PropReplayUserName && hudName[op.Obj] == "" {
			hudName[op.Obj] = string(op.Val)
		}
	}
	for obj, n := range hudName {
		if n != "" {
			b.addName(n, hudAccount[obj])
		}
	}

	ctrl := format.ControllerElems(b.r.Data, b.f)
	b.ctrl = ctrl
	pawns := format.PawnsByAccount(ctrl)
	extra := 0
	for _, el := range ctrl {
		if _, ok := pawns[el.AccountID]; !ok || el.AccountID == 0 || b.byAccount[el.AccountID] != nil || !inHUD[el.AccountID] {
			continue
		}
		p := &player{account: el.AccountID}
		p.label = lb.get("account " + strconv.FormatUint(el.AccountID, 10))
		b.players = append(b.players, p)
		b.byAccount[p.account] = p
		extra++
	}
	if extra > 0 {
		b.warn("%d players are in the round but not in the file header: team, side and operator unknown", extra)
	}
	noPawn := 0
	for _, p := range b.players {
		if p.account == 0 {
			continue
		}
		if p.pawn = pawns[p.account].Pawn; p.pawn == 0 {
			noPawn++
		}
	}
	if noPawn > 0 {
		b.warn("%d players have no character in the file: no position for them", noPawn)
	}
	ghosts := 0
	for a := range inHUD {
		if b.byAccount[a] == nil {
			ghosts++
		}
	}
	if ghosts > 0 {
		b.warn("%d players of the HUD have no header entry and no character: not exported", ghosts)
	}
	if len(b.players) > 0 {
		c := b.info.Confidence
		c["players.team"], c["players.side"], c["players.operator"] = probable, probable, probable
	}
}

func (b *builder) addName(name string, account uint64) {
	if account == 0 {
		return
	}
	if b.names[name] == nil {
		b.names[name] = map[uint64]bool{}
	}
	b.names[name][account] = true
}

// isName reports that name designates this account and no other one.
func (b *builder) isName(name string, account uint64) bool {
	m := b.names[name]
	return len(m) == 1 && m[account]
}

func (b *builder) phases() {
	names := map[uint16]string{format.PhasePrep: "prep", format.PhaseAction: "action", format.PhaseEnd: "end"}
	last := ""
	b.endPhaseTick = -1
	all := format.WorldEvents(b.r.Data, b.f)
	for _, w := range all {
		n := names[w.Phase]
		if !w.HasPhase || n == "" || n == last {
			continue
		}
		last = n
		if n == "end" {
			b.endPhaseTick = w.Tick
		}
		if t, ok := b.seconds(w.Tick); ok {
			b.info.Phases = append(b.info.Phases, phase{n, t, b.phaseDuration(w, all)})
			b.events = append(b.events, event{t: t, kind: "phase", target: n, confidence: b.conf(true)}) // H-335
		}
	}
	if len(b.info.Phases) > 0 {
		b.info.Confidence["phases"] = b.conf(true)
	} else {
		b.warn("round phases not found")
	}
}

// Defuser actions of the Y11S3+ timeline. Measured on 38 Y11S3 rounds: 2 is at
// the exact tick of the HUD plant (3 / 3) and 7 s after the last 1, which is the
// time a plant takes; the actor is always an attacker (20 / 20).
const (
	plantStarted = 1
	plantDone    = 2
)

// defuser adds the HUD plant (H-113, probable) and, for Y11S3+, who plants.
func (b *builder) defuser() {
	planter := ""
	d := format.DefuserTimeline(b.ops)
	other := 0
	for _, e := range b.plants {
		label := b.labelOf(e.Actor.PlayerID)
		switch e.ActionKind {
		case plantStarted:
			if t, ok := b.seconds(int(e.Tick)); ok {
				b.events = append(b.events, event{t: t, kind: "defuser", player: label, target: "plant_started", confidence: probable})
			}
		case plantDone:
			if d.Planted && math.Abs(b.delay(int(e.Tick), d.PlantTick)) <= sameEvent {
				planter = label
			}
		default:
			other++
		}
	}
	if other > 0 {
		b.warn("%d defuser actions of an unknown kind were left out", other)
	}
	if !d.Planted {
		return
	}
	if t, ok := b.seconds(d.PlantTick); ok {
		b.events = append(b.events, event{t: t, kind: "defuser", player: planter, target: "planted", confidence: probable})
	}
	if tick := d.DisabledTick(b.endPhaseTick); tick >= 0 {
		if t, ok := b.seconds(tick); ok {
			target := "stopped"
			if b.defenseWon() {
				target = "disabled"
			}
			b.events = append(b.events, event{t: t, kind: "defuser", target: target, confidence: probable})
		}
	}
}

// defenseWon reports whether the winner of the round is the defending team. After
// a plant that is only possible if the defuser was disabled, which the game rules
// and the 6 measured cases (6 of 6 won by the defense) agree on.
func (b *builder) defenseWon() bool {
	if b.info.WinnerTeam == nil {
		return false
	}
	for _, p := range b.players {
		if p.side == "defense" && p.team == strconv.Itoa(*b.info.WinnerTeam) {
			return true
		}
	}
	return false
}

// delay returns the seconds from tick a to tick b, NaN (no comparison is true)
// if one of them is not in the time table.
func (b *builder) delay(from, to int) float64 {
	f, ok1 := b.r.Container.FrameSeconds(uint32(from))
	t, ok2 := b.r.Container.FrameSeconds(uint32(to))
	if from < 0 || to < 0 || !ok1 || !ok2 {
		return math.NaN()
	}
	return t - f
}

// labelOf returns the label of an account, "" if it is not a known player.
func (b *builder) labelOf(account uint64) string {
	if p := b.byAccount[account]; p != nil {
		return p.label
	}
	return ""
}

func (b *builder) bans() {
	unknown := 0
	for _, x := range format.OperatorBans(b.ops) {
		if x.BanState != 3 { // 3 = banned (H-342)
			continue
		}
		side := "defense"
		if x.IsAttacker {
			side = "attack"
		}
		op := format.OperatorPortraits[x.PortraitID]
		if op == "" {
			unknown++
		}
		b.info.Bans = append(b.info.Bans, ban{op, side})
	}
	if len(b.info.Bans) > 0 {
		b.info.Confidence["bans.side"] = b.conf(true) // H-342
		b.info.Confidence["bans.operator"] = probable // portrait table
	}
	if unknown > 0 {
		b.warn("%d banned operators are not in the portrait table", unknown)
	}
}

// lives adds the dbno, revive and death events. The account -> PlayerLifeViewModel link
// is read directly: format.Players leaves out the players whose name is empty.
func (b *builder) lives() {
	account := map[uint64]uint64{}
	lifeObjs := map[uint64][]uint64{}
	var order []uint64
	for i := range b.ops {
		op := &b.ops[i]
		switch {
		case op.IsSet() && op.Hash == format.PropAccountID && account[op.Obj] == 0:
			account[op.Obj], _ = op.U64()
		case op.IsRef() && op.Hash == format.PropPlayerLifeVM && op.Ref2 != 0:
			l := lifeObjs[op.Obj]
			if l == nil {
				order = append(order, op.Obj)
			}
			known := false
			for _, o := range l {
				known = known || o == op.Ref2
			}
			if !known {
				lifeObjs[op.Obj] = append(l, op.Ref2)
			}
		}
	}
	start := format.NewClock(b.ops).ActionStart
	dead := map[uint64]bool{}
	linked := map[uint64]bool{}
	replaced, revived := 0, 0
	for _, obj := range order {
		p := b.byAccount[account[obj]]
		if p == nil {
			continue
		}
		for _, life := range lifeObjs[obj] {
			// A second life object appears when a player leaves: it is created in
			// the dead state, with no kill. Its events stay probable.
			first := !linked[p.account]
			linked[p.account] = true
			samples, evs := format.LifeTimeline(b.ops, life, start)
			samples, evs = b.dropReset(samples, evs)
			revived += b.revived(p, samples)
			prep, rest := format.PrepLife(b.ops, life, start), samples
			if n := len(prep); n > 0 && len(rest) > 0 && prep[n-1].Health == rest[0].Health && prep[n-1].MaxHealth == rest[0].MaxHealth && prep[n-1].State == rest[0].State {
				rest = rest[1:] // the sample of the action start says nothing new
			}
			b.health(p, append(prep, rest...))
			for _, e := range evs {
				kind := "dbno"
				if e.State == format.LifeDead {
					if dead[p.account] {
						continue
					}
					dead[p.account] = true
					kind = "death"
				}
				ev := event{kind: kind, player: p.label, confidence: b.conf(first)} // H-320, H-321, H-323
				if kind == "dbno" {
					ev.player, ev.target = "", p.label
					for _, d := range b.downs {
						if d.Target.PlayerID == p.account && math.Abs(b.delay(int(d.Tick), e.Tick)) <= sameEvent {
							ev.player = b.labelOf(d.Actor.PlayerID)
							break
						}
					}
				}
				if t, ok := b.seconds(e.Tick); ok {
					ev.t = t
					b.events = append(b.events, ev)
				}
				if !first {
					replaced++
				}
			}
		}
	}
	if replaced > 0 {
		b.warn("%d life events come from a life state created during the round (the player probably left)", replaced)
	}
	if n := len(b.revives) - revived; n > 0 {
		b.warn("%d revives of the timeline do not match a life state and were left out", n)
	}
	missing := 0
	for _, p := range b.players {
		if p.account != 0 && !linked[p.account] {
			missing++
		}
	}
	if missing > 0 {
		b.warn("%d players have no life state: their dbno, revive and death events are missing", missing)
	}
}

// dropReset removes the death that the game writes for every player when a round is
// cancelled: the state goes to dead with the health unchanged, then back to alive
// at the next update (H-1917).
func (b *builder) dropReset(samples []format.LifeSample, evs []format.LifeEvent) ([]format.LifeSample, []format.LifeEvent) {
	for i := 1; i < len(samples); i++ {
		s, prev := samples[i], samples[i-1]
		if s.State != format.LifeDead || s.Health <= 0 || s.Health != prev.Health {
			continue
		}
		if i+1 < len(samples) && samples[i+1].State == format.LifeAlive && samples[i+1].Health > 0 && b.delay(s.Tick, samples[i+1].Tick) <= sameEvent {
			keep := evs[:0]
			for _, e := range evs {
				if e.State != format.LifeDead || e.Tick != s.Tick {
					keep = append(keep, e)
				}
			}
			return samples[:i], keep
		}
	}
	return samples, evs
}

// revived adds the revives of one player: down, then alive again. A player who
// is finished off also leaves the down state for a few frames, but with no
// health, and dies 0.03 to 0.05 s later. It returns the number of revives that
// the timeline shows too; only the timeline (Y11S3+) tells who revives.
func (b *builder) revived(p *player, samples []format.LifeSample) int {
	inTimeline := 0
	for i := 1; i < len(samples); i++ {
		s := samples[i]
		if samples[i-1].State != format.LifeDBNO || s.State < format.LifeAlive || s.State > format.LifeWounded || s.Health <= 0 {
			continue
		}
		finished := false
		for _, n := range samples[i+1:] {
			finished = finished || n.State == format.LifeDead && b.delay(s.Tick, n.Tick) <= sameEvent
		}
		if finished {
			continue
		}
		ev := event{kind: "revive", target: p.label, confidence: probable}
		for _, r := range b.revives {
			if r.Target.PlayerID == p.account && math.Abs(b.delay(int(r.Tick), s.Tick)) <= sameEvent {
				ev.player = b.labelOf(r.Actor.PlayerID)
				inTimeline++
				break
			}
		}
		if t, ok := b.seconds(s.Tick); ok {
			ev.t = t
			b.events = append(b.events, ev)
		}
	}
	return inTimeline
}

type kill struct {
	tick           int
	killer, victim uint64
	weapon         uint64
	headshot       bool
}

// timeline reads TimelineChannel. The channel sends its whole list again at each
// update and the last entry is empty, so the union of the readable entries is
// taken. The layout is chosen from the season: a payload of one season can have
// a valid length for another.
func (b *builder) timeline() {
	sc := b.f.Section(format.TimelineChannel)
	if sc == nil {
		b.warn("no kill list in this file")
		return
	}
	type key struct {
		kind, tick    uint32
		actor, target uint64
		action        byte
	}
	seen := map[key]bool{}
	isNew := func(k key) bool {
		n := !seen[k]
		seen[k] = true
		return n
	}
	unreadable := 0
	for _, en := range sc.Entries {
		if en.Len == 0 {
			continue
		}
		p := b.r.Data[en.Off : en.Off+en.Len]
		var evs []format.TimelineEventY11S3
		var err error
		switch {
		case b.season == "" || !laterSeason(b.season, measuredSeason):
			var ks []format.TimelineKillY11S1
			ks, err = format.DecodeTimelineY11S1(p)
			for _, k := range ks {
				if isNew(key{k.Kind, k.Tick, k.KillerID, k.VictimID, 0}) {
					b.killList = append(b.killList, kill{int(k.Tick), k.KillerID, k.VictimID, k.WeaponID, k.Headshot})
				}
			}
		case b.season == "Y11S2":
			var fr format.TimelineY11S2Frame
			fr, err = format.DecodeTimelineY11S2(p)
			evs = append(append(fr.Kills, fr.Downs...), fr.Revives...)
		default:
			evs, err = format.DecodeTimelineY11S3(p)
		}
		if err != nil {
			unreadable++
			continue
		}
		for _, e := range evs {
			if !isNew(key{uint32(e.Kind), e.Tick, e.Actor.PlayerID, e.Target.PlayerID, e.ActionKind}) {
				continue
			}
			switch e.Kind {
			case 1, 2:
				b.killList = append(b.killList, kill{int(e.Tick), e.Actor.PlayerID, e.Target.PlayerID, e.WeaponID, e.Headshot})
			case 3: // a suicide has no killer seat: the killer is the victim, as in a Y11S2 kill of oneself
				b.killList = append(b.killList, kill{int(e.Tick), e.Target.PlayerID, e.Target.PlayerID, e.WeaponID, false})
			case 5:
				b.downs = append(b.downs, e)
			case 7:
				b.revives = append(b.revives, e)
			case 10:
				b.plants = append(b.plants, e)
			}
		}
	}
	if unreadable > 0 {
		b.warn("%d parts of the kill list are not readable: kills can be missing", unreadable)
	}
}

// laterSeason reports a > b for "Y11S1"-like names.
func laterSeason(a, b string) bool {
	num := func(s string) int {
		y, q, _ := strings.Cut(strings.TrimPrefix(s, "Y"), "S")
		yi, _ := strconv.Atoi(y)
		qi, _ := strconv.Atoi(q)
		return yi*10 + qi
	}
	return num(a) > num(b)
}

// kills adds the kills of TimelineChannel. The timeline layout is only probable
// in the registry (H-414): a kill is confirmed when the killfeed (H-306) shows
// the same killer, victim and headshot.
func (b *builder) kills() {
	var feed []format.TickerEntry
	for _, t := range format.TickerMessages(b.ops) {
		if t.LogType == 1 {
			feed = append(feed, t)
		}
	}
	stranger, noKiller, noWeapon := 0, 0, 0
	for _, k := range b.killList {
		victim := b.labelOf(k.victim)
		if victim == "" {
			stranger++
			continue
		}
		t, ok := b.seconds(k.tick)
		if !ok {
			continue
		}
		e := event{t: t, kind: "kill", player: b.labelOf(k.killer), target: victim, headshot: strconv.FormatBool(k.headshot)}
		if e.player == "" {
			noKiller++
		}
		// An id without a name is written only if it cannot be an entity
		// reference: those of the created entities are below 2^32.
		e.weapon = format.Weapons[k.weapon].Name
		if e.weapon == "" {
			e.weapon = format.UniqueGadgets[k.weapon] // a kill with an ability
		}
		if e.weapon == "" {
			e.weapon = gadgetKills[k.weapon]
		}
		if e.weapon == "" {
			noWeapon++
		}
		if e.weapon != "" || k.weapon >= 1<<32 && !b.refs[k.weapon] {
			e.weaponID = contentID(k.weapon)
		}
		same := false
		for _, m := range feed {
			d := b.delay(k.tick, m.Tick)
			if d >= -killfeedEarly && d <= killfeedLate && m.IsHeadshot == k.headshot &&
				b.isName(m.VictimName, k.victim) &&
				(b.isName(m.KillerName, k.killer) || k.killer == k.victim && m.KillerName == "") { // the killfeed names no killer for a suicide
				same = true
				break
			}
		}
		e.confidence = b.conf(same)
		b.events = append(b.events, e)
	}
	if stranger > 0 {
		b.warn("%d kills left out: the victim is not a known player of the round", stranger)
	}
	if noKiller > 0 {
		b.warn("%d kills without a known killer", noKiller)
	}
	if noWeapon > 0 {
		b.warn("%d kills with a weapon that is not in the weapon table", noWeapon)
	}
}

// samples adds the positions. With hz > 0, at most one row per player and per
// 1/hz s is kept: the last update of the interval, at its own time.
func (b *builder) samples(hz float64) {
	type state struct {
		row     posRow
		hasPos  bool
		pending bool
		bin     int
	}
	pawns := map[uint64]bool{}
	states := map[uint64]*state{}
	shared := map[uint64]bool{}
	for i, p := range b.players {
		if p.pawn == 0 {
			continue
		}
		if pawns[p.pawn] {
			shared[p.pawn] = true
		}
		pawns[p.pawn] = true
		states[p.pawn] = &state{row: posRow{order: i, label: p.label}}
		if p.shell != 0 { // the same rows go on in the other body
			pawns[p.shell], states[p.shell] = true, states[p.pawn]
		}
	}
	if len(shared) > 0 {
		b.warn("%d characters are used by several players: positions left out for them", len(shared))
		for pawn := range shared {
			delete(pawns, pawn)
			delete(states, pawn)
		}
	}
	bodies := b.byBody()
	for _, s := range format.PlayerSamples(b.r.Data, b.f, pawns) {
		st := states[s.Pawn]
		t, ok := b.seconds(s.Tick)
		if !ok {
			continue
		}
		if p := bodies[s.Pawn]; p.shell != 0 && !p.inBody(s.Pawn, t) {
			continue
		}
		bin := int(t * hz)
		if st.pending && (hz == 0 || bin != st.bin) {
			b.positions = append(b.positions, st.row)
			st.pending = false
		}
		if s.HasPos {
			b.rawPositions++
			st.hasPos = true
			st.row.x, st.row.y, st.row.z = roundTo(float64(s.Pos[0]), 100), roundTo(float64(s.Pos[1]), 100), roundTo(float64(s.Pos[2]), 100)
		}
		if s.HasAim {
			st.row.hasAim = true
			st.row.yaw, st.row.pitch = roundTo(s.Yaw, 10), roundTo(s.Pitch, 10)
		}
		st.row.t, st.bin, st.pending = t, bin, st.hasPos
	}
	for _, st := range states {
		if st.pending {
			st.pending = false // two bodies share one state
			b.positions = append(b.positions, st.row)
		}
	}
	sort.SliceStable(b.positions, func(i, j int) bool {
		if b.positions[i].t != b.positions[j].t {
			return b.positions[i].t < b.positions[j].t
		}
		return b.positions[i].order < b.positions[j].order
	})
	if len(b.positions) == 0 {
		b.warn("no player position found")
		return
	}
	if b.rooms == nil {
		b.deduceRooms()
	}
	for i := range b.positions {
		p := &b.positions[i]
		p.room = b.rooms.at(p.label, p.t)
	}
	b.info.Confidence["positions.xyz"] = b.conf(true)       // H-201, H-202, H-220
	b.info.Confidence["positions.yaw_pitch"] = b.conf(true) // H-209
}

var errRoundExists = errors.New("another file has the same match and round number")

// writeRound writes the files of a round in dir; round.xlsx only if xlsx.
func writeRound(dir string, r *round, xlsx bool) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		if errors.Is(err, os.ErrExist) {
			return errRoundExists
		}
		return err
	}
	// The tables, in the order of the sheets of round.xlsx.
	sheets := []sheet{}
	rows := [][]string{eventHeader}
	for _, e := range r.events {
		rows = append(rows, eventRow(e, eventClock(r.timers, e)))
	}
	if len(r.reviveRows) > 0 {
		done := map[string]string{"true": "done", "false": "stopped"}
		for _, v := range r.reviveRows { // after the events of the same time or earlier
			i := 1
			for i < len(rows) && fnum(rows[i][0]) <= fnum(v[0]) {
				i++
			}
			rows = slices.Insert(rows, i, []string{v[0], v[2], "revive_try", v[3], v[4], done[v[5]], "", "", "", probable})
		}
	}
	sheets = append(sheets, sheet{"events", rows})

	rows = [][]string{{"player", "team", "side", "operator", "portrait_id", "primary_weapon_id", "secondary_weapon_id", "primary_gadget_id", "secondary_gadget_id",
		"primary_weapon", "secondary_weapon", "primary_gadget", "secondary_gadget",
		"score", "kills", "deaths", "assists", "round_score", "round_kills", "round_deaths", "round_assists", "spawn",
		"primary_weapon_level", "secondary_weapon_level", "primary_gadget_level", "secondary_gadget_level"}}
	rows[0] = append(rows[0], startHeader...)
	for _, p := range r.players {
		row := append(append([]string{p.label, p.team, p.side, p.operator, p.portrait}, p.loadout[:]...), p.loadoutNames[:]...)
		row = append(append(row, p.scoreboard[:]...), p.spawn)
		row = append(row, p.loadoutLevels[:]...)
		rows = append(rows, append(row, p.startCells()...))
	}
	sheets = append(sheets, sheet{"players", rows})

	rows = [][]string{{"t", "player", "x", "y", "z", "yaw", "pitch", "room"}}
	for _, p := range r.positions {
		yaw, pitch := "", ""
		if p.hasAim {
			yaw, pitch = num(p.yaw), num(p.pitch)
		}
		rows = append(rows, []string{num(p.t), p.label, num(p.x), num(p.y), num(p.z), yaw, pitch, p.room})
	}
	sheets = append(sheets, sheet{"positions", rows})

	extra := r.extraTables()
	names := make([]string, 0, len(extra))
	for name := range extra {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sheets = append(sheets, sheet{strings.TrimSuffix(name, ".csv"), extra[name]})
	}
	sort.SliceStable(sheets, func(i, j int) bool { return tableRank(sheets[i].name) < tableRank(sheets[j].name) })

	useGameNames(sheets)

	// An Excel sheet has at most 1 048 576 rows: a longer table is cut in
	// round.xlsx only, the CSV file keeps every row.
	var book []sheet
	for _, sh := range sheets {
		if technical[sh.name] {
			continue
		}
		book = append(book, sh)
		if len(sh.rows) > xlsxMaxRows {
			book[len(book)-1].rows = sh.rows[:xlsxMaxRows]
			r.info.Warnings = append(r.info.Warnings, fmt.Sprintf(
				"%s has %d rows, more than an Excel sheet can hold: round.xlsx has the first %d, %s.csv has them all",
				sh.name, len(sh.rows)-1, xlsxMaxRows-1, sh.name))
		}
	}

	var js strings.Builder
	enc := json.NewEncoder(&js)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r.info); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "round.json"), []byte(js.String()), 0o644); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(dir, technicalDir), 0o755); err != nil {
		return err
	}
	for _, sh := range sheets {
		if err := writeCSV(tablePath(dir, sh.name), sh.rows); err != nil {
			return err
		}
	}
	if r.personal != nil {
		if err := writeIdentity(dir, r.personal); err != nil {
			return err
		}
	}
	if !xlsx {
		return nil
	}
	return writeXLSX(filepath.Join(dir, "round.xlsx"), book)
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func writeCSV(path string, rows [][]string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := csv.NewWriter(f).WriteAll(rows); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
