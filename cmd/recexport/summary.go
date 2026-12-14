package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// The tables at the top of the output folder: every round of the export in one
// file, one row per round, per player of a round, per kill, per hit and per
// trade. The columns match and round say where a row comes from. They only gather
// the rows of the round folders.

const summaryBook = "all-rounds.xlsx"

type summary struct {
	rounds, players, kills, damage, trades [][]string
}

// merge adds the rows of o, a summary without headers, after those of s.
func (s *summary) merge(o *summary) {
	s.rounds = append(s.rounds, o.rounds...)
	s.players = append(s.players, o.players...)
	s.kills = append(s.kills, o.kills...)
	s.damage = append(s.damage, o.damage...)
	s.trades = append(s.trades, o.trades...)
}

func newSummary() *summary {
	return &summary{
		rounds: [][]string{{"match", "round", "folder", "season", "map", "mode", "match_type", "site",
			"attack_team", "winner_team", "winner_side", "win_condition", "score_team0", "score_team1",
			"action_seconds", "kills", "planted", "plant_t", "plant_clock", "plant_x", "plant_y", "plant_z"}},
		players: [][]string{{"match", "round", "player", "team", "side", "operator", "spawn",
			"kills", "headshots", "deaths", "downs", "bullets_fired", "hits", "damage_dealt", "damage_taken", "trades", "traded",
			"round_score", "round_kills", "round_deaths", "round_assists", "primary_weapon", "secondary_weapon",
			"reinforcements", "blinded", "concussed", "enemies_blinded", "enemies_concussed"}},
		kills: [][]string{{"match", "round", "t", "clock", "player", "player_operator", "target", "target_operator",
			"weapon", "headshot", "confidence", "distance", "player_x", "player_y", "player_z", "target_x", "target_y", "target_z",
			"player_room", "target_room", "credited_to"}},
		damage: [][]string{{"match", "round", "t", "clock", "player", "target", "damage", "health", "x", "y", "z"}},
		trades: [][]string{{"match", "round", "t", "clock", "player", "target", "traded", "delay"}},
	}
}

// add takes the rows of the n-th round of match m, written in folder (with "/").
func (s *summary) add(m, n int, folder string, r *round) {
	match, rnd := strconv.Itoa(m), strconv.Itoa(n)
	in := r.info
	opt := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	team, side, op := map[string]string{}, map[string]string{}, map[string]string{}
	attack := ""
	for _, p := range r.players {
		team[p.label], side[p.label], op[p.label] = p.team, p.side, p.operator
		if p.side == "attack" && p.team != "" {
			attack = p.team
		}
	}
	type stats struct {
		kills, headshots, deaths, downs, hits, dealt, taken, trades, traded  int
		reinforcements, blinded, concussed, enemiesBlinded, enemiesConcussed int
	}
	pos := indexPositions(r.positions)
	st := map[string]*stats{}
	for _, p := range r.players {
		st[p.label] = &stats{}
	}
	get := func(l string) *stats {
		if x := st[l]; x != nil {
			return x
		}
		return &stats{} // a label with no row in players.csv
	}
	// Who the scoreboard credits: the downer when someone else finishes (H-1604).
	credited := map[[2]string]string{}
	for _, k := range r.killRows {
		credited[[2]string{num(k.t), k.target}] = k.credited
	}
	kills, planted := 0, false
	for _, e := range r.events {
		switch e.kind {
		case "kill":
			kills++
			if e.player != "" && e.player != e.target { // a suicide is no kill of the player
				get(e.player).kills++
				if e.headshot == "true" {
					get(e.player).headshots++
				}
			}
			row := []string{match, rnd, num(e.t), clockAt(r.timers, e.t), e.player, op[e.player],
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
			row = append(row, r.rooms.at(e.player, e.t), r.rooms.at(e.target, e.t), credited[[2]string{num(e.t), e.target}])
			s.kills = append(s.kills, row)
		case "death":
			get(e.player).deaths++
		case "dbno":
			if e.player != "" {
				get(e.player).downs++
			}
		case "defuser":
			planted = planted || e.target == "planted"
		}
	}
	for _, d := range r.damageRows {
		s.damage = append(s.damage, append([]string{match, rnd, num(d.t), clockAt(r.timers, d.t), d.player, d.target,
			strconv.Itoa(d.damage), strconv.Itoa(d.health)}, d.at.place()...))
	}
	// The shot that kills is a hit, also on a downed player with no health left.
	shotKill := map[[2]string]bool{}
	for _, k := range r.killRows {
		if (k.slot == "primary" || k.slot == "secondary") && k.player != "" && team[k.player] != team[k.target] {
			shotKill[[2]string{num(k.t), k.target}] = true
			get(k.player).hits++
		}
	}
	for _, l := range r.lossRows {
		if l.cause == "overheal" { // a boost that wears off
			continue
		}
		get(l.target).taken += l.damage
		if l.by == "" || l.by == l.target || team[l.by] == team[l.target] {
			continue // damage to a teammate or to himself is not counted as dealt
		}
		get(l.by).dealt += l.damage
		if l.cause == "bullet" && (l.kill == nil || !shotKill[[2]string{num(l.kill.t), l.target}]) {
			get(l.by).hits++
		}
	}
	for _, x := range r.tradeRows {
		get(x.player).trades++
		get(x.traded).traded++
		s.trades = append(s.trades, []string{match, rnd, num(x.t), clockAt(r.timers, x.t), x.player, x.target, x.traded, num(x.delay)})
	}

	for _, w := range r.worldRows["reinforcements.csv"] {
		if w[5] == "done" {
			get(w[3]).reinforcements++
		}
	}
	for _, e := range r.worldRows["player_effects.csv"] {
		target, by := e[3], e[8]
		enemy := by != "" && by != target && team[by] != team[target]
		switch e[4] {
		case "blinded":
			get(target).blinded++
			if enemy {
				get(by).enemiesBlinded++
			}
		case "concussion":
			get(target).concussed++
			if enemy {
				get(by).enemiesConcussed++
			}
		}
	}

	winner, winnerSide := "", ""
	if in.WinnerTeam != nil {
		winner = strconv.Itoa(*in.WinnerTeam)
		if attack != "" {
			winnerSide = map[bool]string{true: "attack", false: "defense"}[winner == attack]
		}
	}
	s0, s1 := "", ""
	if in.ScoreAfter != nil {
		s0, s1 = strconv.Itoa(in.ScoreAfter.Team0), strconv.Itoa(in.ScoreAfter.Team1)
	}
	action := ""
	for _, ph := range in.Phases {
		if ph.Name == "action" && ph.Duration != nil {
			action = num(*ph.Duration)
		}
	}
	s.rounds = append(s.rounds, []string{match, rnd, folder, in.Season, in.Map, in.Mode,
		in.MatchType, opt(in.Site), attack, winner, winnerSide, opt(in.WinCondition), s0, s1, action,
		strconv.Itoa(kills), strconv.FormatBool(planted)})
	if t, at, ok := r.plantPlace(); ok {
		row := s.rounds[len(s.rounds)-1]
		s.rounds[len(s.rounds)-1] = append(append(row, num(t), plantClock(r.timers, t)), at.cells()...)
	} else {
		row := s.rounds[len(s.rounds)-1]
		s.rounds[len(s.rounds)-1] = append(row, "", "", "", "", "")
	}

	bullets := r.bulletsFired()
	for _, p := range r.players {
		x := st[p.label]
		row := []string{match, rnd, p.label, p.team, p.side, p.operator, p.spawn,
			strconv.Itoa(x.kills), strconv.Itoa(x.headshots), strconv.Itoa(x.deaths), strconv.Itoa(x.downs),
			strconv.Itoa(bullets[p.label]), strconv.Itoa(x.hits),
			strconv.Itoa(x.dealt), strconv.Itoa(x.taken), strconv.Itoa(x.trades), strconv.Itoa(x.traded)}
		row = append(row, p.scoreboard[4:]...)
		s.players = append(s.players, append(row, p.loadoutNames[0], p.loadoutNames[1], strconv.Itoa(x.reinforcements),
			strconv.Itoa(x.blinded), strconv.Itoa(x.concussed), strconv.Itoa(x.enemiesBlinded), strconv.Itoa(x.enemiesConcussed)))
	}
}

func (s *summary) sheets() []sheet {
	return []sheet{{"rounds", s.rounds}, {"players", s.players}, {"kills", s.kills}, {"damage", s.damage}, {"trades", s.trades}}
}

// write puts the tables, their workbook (if xlsx) and README.txt in dir.
func (s *summary) write(dir string, xlsx bool) error {
	useGameNames(s.sheets())
	for _, sh := range s.sheets() {
		if err := writeCSV(filepath.Join(dir, sh.name+".csv"), sh.rows); err != nil {
			return err
		}
	}
	if xlsx {
		if err := writeXLSX(filepath.Join(dir, summaryBook), s.sheets()); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(dir, "README.txt"), []byte(exportReadme), 0o644)
}

// clockAt is the timer on screen at t, "m:ss", empty before the first value.
func clockAt(timers []timerRow, t float64) string {
	s, ok := 0, false
	for _, x := range timers {
		if x.t > t {
			break
		}
		s, ok = x.seconds, true
	}
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// plantClock is the time left in the action phase when the defuser is planted
// at t. The timer on screen goes to the 45 s of the defuser at that moment, so
// it is the last value before this jump.
func plantClock(timers []timerRow, t float64) string {
	for i := 1; i < len(timers); i++ {
		x, prev := timers[i], timers[i-1]
		if x.t < t-1.5 || x.t > t+0.5 {
			continue
		}
		if d := x.seconds - prev.seconds; (x.seconds == 44 || x.seconds == 45) && (d > 0 || d < -2) {
			return clockAt(timers, prev.t)
		}
	}
	return clockAt(timers, t-0.01)
}

// eventClock is the clock of a row of events.csv: the timer on screen, except
// for the plant itself, which keeps the time left in the action phase.
func eventClock(timers []timerRow, e event) string {
	if e.kind == "defuser" && e.target == "planted" {
		return plantClock(timers, e.t)
	}
	return clockAt(timers, e.t)
}

const exportReadme = `Rainbow Six Siege replays exported by recexport
https://github.com/SorrowXXX/r6-rec-reverse
Independent fan project, not affiliated with Ubisoft.

START HERE
  all-rounds.xlsx   the five tables below in one workbook, for Excel or Google Sheets
                    (not written with the option -no-xlsx)
  rounds.csv        one row per round: map, bomb site, winner, how the round was won, score
  players.csv       one row per player and per round: operator, kills, deaths, damage
  kills.csv         every kill: who, whom, weapon, headshot, time on the clock
  damage.csv        every hit linked to a shot: who hit whom, health lost (deduced).
                    The damage totals of players.csv count more: see EXPORT.md
  trades.csv        every kill back less than 5 s after a teammate's death (deduced)

  The columns "match" and "round" say where a row comes from. "folder" in
  rounds.csv is the folder of the round.

PLAYERS
  Players are P1, P2... with no name. A label is the same player for a whole
  match, but P1 of match 1 is not P1 of match 2.

FORMAT
  Export format ` + formatVersion + ` ("format_version" in round.json).

TIME
  "t" is in seconds from the start of the recording of the round.
  "clock" is the timer shown on screen at that moment. When the defuser is
  planted the timer jumps to 45 s: the plant itself keeps the time before.

KILLS AND SCOREBOARD
  "kills" in players.csv follows the kill feed. "round_kills" is the game's
  scoreboard: since Y6S3 the game gives the kill of a downed player to the one
  who downed him, so the two can differ. In kills.csv, "player" is the one who
  finishes and "credited_to" the one the scoreboard gives the kill to.

EVERY DETAIL
  Each folder match-XX-<map>/round-YY has the full detail of the round:
  events, positions, shots, health, pings... and round.xlsx with one sheet per
  table. Its sub-folder "technique" has the raw tables of the map and of the
  objects (gadgets, holes, sounds...).
  round.json says how sure each field is ("confirmed", "probable",
  "deduced") and lists the warnings of the round.
  In every table, "player" is the player who acts and "target" a player the
  row is about (the victim, the player hit, the player who dies).

  Description of every column:
  https://github.com/SorrowXXX/r6-rec-reverse#export-your-replays
`
