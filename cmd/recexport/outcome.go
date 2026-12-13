package main

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// HUDChannel properties read here (data/hashes.csv).
const (
	propLocationName uint32 = 0xCA9998AF // TeamSpawnLocationVoteViewModel: location, "<br/>" between two rooms for a site
	propVotingType   uint32 = 0xF62AA42C // TeamSpawnLocationVoteViewModel: 1 = the site of this round (H-1500)
	propMatchScore   uint32 = 0x804FDAEC // PlayerStatsViewModel: score of the match so far
	propMatchKills   uint32 = 0x9DB1D21C
	propMatchAssists uint32 = 0x9E7F734D
)

// Win conditions of a Bomb round (H-1502).
const (
	winEliminated = "opponents_eliminated"
	winDisabled   = "defuser_disabled"
	winDetonated  = "defuser_detonated"
	winTime       = "time"
	winUnknown    = "unknown"
)

// defuserSeconds is the time from a completed plant to the end of the defuser
// timer, in Y11S1 and Y11S3.
const defuserSeconds = 45

// endTolerance is how far the start of the end phase may be from the event that
// should end the round.
const endTolerance = 3

// site sets the bomb site of the round: the vote of type 1 of the HUD prelude
// (H-1500). The prelude also holds a vote of type 2 with another site.
func (b *builder) site() {
	voteType := map[uint64]uint32{}
	for i := range b.ops {
		op := &b.ops[i]
		if op.IsSet() && op.Hash == propVotingType {
			if v, ok := op.U32(); ok {
				voteType[op.Obj] = v
			}
		}
	}
	found := ""
	for i := range b.ops {
		op := &b.ops[i]
		if !op.IsSet() || op.Hash != propLocationName || voteType[op.Obj] != 1 {
			continue
		}
		name := string(op.Val)
		if !strings.Contains(name, "<br/>") {
			continue
		}
		name = strings.ReplaceAll(name, "<br/>", ", ")
		if found != "" && found != name {
			b.warn("two different bomb sites in the file: site left empty")
			return
		}
		found = name
	}
	if found != "" {
		b.info.Site = &found
		b.info.Confidence["site"] = probable
	}
}

// scoreboard sets the scoreboard columns of the players: the totals of the match
// at the end of the round, and what the round added. The prelude of the HUD stream
// holds the totals at the start of the round (H-1501). The link
// account -> PlayerStatsViewModel is read directly, like in lives().
func (b *builder) scoreboard() {
	account := map[uint64]uint64{}
	stats := map[uint64]uint64{} // PlayerViewModel -> PlayerStatsViewModel
	for i := range b.ops {
		op := &b.ops[i]
		switch {
		case op.IsSet() && op.Hash == format.PropAccountID && account[op.Obj] == 0:
			account[op.Obj], _ = op.U64()
		case op.IsRef() && op.Hash == format.PropPlayerStatsVM && op.Ref2 != 0 && stats[op.Obj] == 0:
			stats[op.Obj] = op.Ref2
		}
	}
	owner := map[uint64]*player{}
	for vm, s := range stats {
		if p := b.byAccount[account[vm]]; p != nil {
			owner[s] = p
		}
	}
	type value struct {
		start, end   uint32
		hasStart, ok bool
	}
	values := map[*player]*[4]value{}
	slot := map[uint32]int{propMatchScore: 0, propMatchKills: 1, format.PropMatchDeaths: 2, propMatchAssists: 3}
	for i := range b.ops {
		op := &b.ops[i]
		k, ok := slot[op.Hash]
		p := owner[op.Obj]
		if !ok || p == nil || !op.IsSet() || len(op.Val) != 4 {
			continue
		}
		v := binary.LittleEndian.Uint32(op.Val)
		if values[p] == nil {
			values[p] = &[4]value{}
		}
		s := &values[p][k]
		if op.Tick < 0 {
			s.start, s.hasStart = v, true
		}
		s.end, s.ok = v, true
	}
	if len(values) == 0 {
		return
	}
	for p, vs := range values {
		for k, s := range vs {
			if !s.ok {
				continue
			}
			p.scoreboard[k] = strconv.FormatUint(uint64(s.end), 10)
			if s.hasStart {
				p.scoreboard[4+k] = strconv.FormatInt(int64(s.end)-int64(s.start), 10)
			}
		}
	}
	b.info.Confidence["players.scoreboard"] = probable
}

// winCondition sets how a Bomb round was won, from the winner, the deaths, the
// defuser and the phases (H-1502). The start of the end phase must come within 3 s
// of the event that ends the round; when it does not, the condition is "unknown".
func (b *builder) winCondition() {
	if b.info.Mode != "Bomb" || b.info.WinnerTeam == nil {
		return
	}
	winner := strconv.Itoa(*b.info.WinnerTeam)
	winSide := ""
	var losers []string
	for _, p := range b.players {
		if p.team == winner {
			if winSide != "" && winSide != p.side {
				winSide = "?"
			} else if winSide == "" {
				winSide = p.side
			}
		} else if p.team != "" {
			losers = append(losers, p.label)
		}
	}
	dead := map[string]float64{}
	var plant, disabled []float64
	for _, e := range b.events {
		switch {
		case e.kind == "death":
			if _, ok := dead[e.player]; !ok {
				dead[e.player] = e.t
			}
		case e.kind == "defuser" && e.target == "planted":
			plant = append(plant, e.t)
		case e.kind == "defuser" && e.target == "disabled":
			disabled = append(disabled, e.t)
		}
	}
	allDead, lastDeath := len(losers) > 0, 0.0
	for _, l := range losers {
		t, ok := dead[l]
		allDead = allDead && ok
		lastDeath = math.Max(lastDeath, t)
	}
	cond, at := winUnknown, math.NaN()
	switch {
	case winSide == "defense" && len(disabled) > 0:
		cond, at = winDisabled, disabled[len(disabled)-1]
	case allDead:
		cond, at = winEliminated, lastDeath
	case winSide == "attack" && len(plant) > 0:
		cond, at = winDetonated, plant[len(plant)-1]+defuserSeconds
	case winSide == "defense" && len(plant) == 0:
		for _, ph := range b.info.Phases {
			switch {
			case ph.Name != "action":
			case ph.Duration != nil:
				cond, at = winTime, ph.T+*ph.Duration
			default:
				// No duration in the file: the action phase ends when the timer
				// shown on screen reaches 0.
				if t, ok := b.timerZero(ph.T); ok {
					cond, at = winTime, t
				}
			}
		}
	}
	if cond != winUnknown {
		end := math.NaN()
		for _, ph := range b.info.Phases {
			if ph.Name == "end" {
				end = ph.T
			}
		}
		// Without an end phase the time cannot be checked: the condition stays.
		if !math.IsNaN(end) && (math.IsNaN(at) || math.Abs(end-at) > endTolerance) {
			cond = winUnknown
		}
	}
	b.info.WinCondition = &cond
	b.info.Confidence["win_condition"] = deduced
}

// timerZero is the first time from "from" when the timer shown on screen is 0.
func (b *builder) timerZero(from float64) (float64, bool) {
	for _, x := range b.timers {
		if x.t >= from && x.seconds == 0 {
			return x.t, true
		}
	}
	return 0, false
}
