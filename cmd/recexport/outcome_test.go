package main

import (
	"strings"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

func TestWinCondition(t *testing.T) {
	dur := 180.0
	phases := func(end float64) []phase {
		ps := []phase{{"prep", 0, nil}, {"action", 45, &dur}}
		if end >= 0 {
			ps = append(ps, phase{"end", end, nil})
		}
		return ps
	}
	death := func(t float64, p string) event { return event{t: t, kind: "death", player: p} }
	defuser := func(t float64, what string) event { return event{t: t, kind: "defuser", target: what} }
	attackDead := []event{death(60, "P1"), death(70, "P2")}
	defenseDead := []event{death(60, "P3"), death(80, "P4")}
	for _, c := range []struct {
		name   string
		mode   string
		winner int
		events []event
		end    float64
		want   string
	}{
		{"attackers eliminated", "Bomb", 1, attackDead, 71, winEliminated},
		{"defenders eliminated", "Bomb", 0, defenseDead, 81.5, winEliminated},
		{"defenders eliminated after a plant", "Bomb", 0, append([]event{defuser(50, "planted")}, defenseDead...), 81, winEliminated},
		{"defuser disabled", "Bomb", 1, []event{defuser(100, "planted"), defuser(130, "disabled")}, 131, winDisabled},
		{"disabled after the attackers died", "Bomb", 1, append([]event{defuser(50, "planted"), defuser(90, "disabled")}, attackDead...), 90.5, winDisabled},
		{"defuser detonated", "Bomb", 0, []event{defuser(100, "planted"), death(110, "P3")}, 145.2, winDetonated},
		{"time", "Bomb", 1, []event{death(60, "P1")}, 225, winTime},
		{"time, but the round ended early", "Bomb", 1, []event{death(60, "P1")}, 175, winUnknown},
		{"elimination, but the round ended late", "Bomb", 1, attackDead, 100, winUnknown},
		{"defense won after a plant, no disable", "Bomb", 1, []event{defuser(100, "planted")}, 150, winUnknown},
		{"attack won with nobody dead and no plant", "Bomb", 0, nil, 225, winUnknown},
		{"no end phase: not checked", "Bomb", 1, attackDead, -1, winEliminated},
		{"not a Bomb round", "Secure Area", 1, attackDead, 71, ""},
	} {
		b := &builder{round: &round{}, players: []*player{{}, {}, {}, {}}}
		for i, p := range b.players {
			p.label = []string{"P1", "P2", "P3", "P4"}[i]
			p.team, p.side = []string{"0", "0", "1", "1"}[i], []string{"attack", "attack", "defense", "defense"}[i]
		}
		w := c.winner
		b.info.Mode, b.info.WinnerTeam, b.info.Phases = c.mode, &w, phases(c.end)
		b.info.Confidence = map[string]string{}
		b.events = c.events
		b.winCondition()
		got := ""
		if b.info.WinCondition != nil {
			got = *b.info.WinCondition
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	b := &builder{round: &round{}}
	b.info.Mode = "Bomb"
	b.winCondition()
	if b.info.WinCondition != nil {
		t.Error("no winner: the condition must stay null")
	}
}

func TestSite(t *testing.T) {
	site := func(obj uint64, name string, vote uint32) []format.Op {
		return []format.Op{{Tick: -1, Obj: obj, Code: format.OpSetObj, Hash: propLocationName, Val: []byte(name)},
			{Tick: -1, Obj: obj, Code: format.OpSetObj, Hash: propVotingType, Val: u32s(nil, vote)}}
	}
	for _, c := range []struct {
		name string
		ops  []format.Op
		want string
		warn bool
	}{
		{"type 1 wins", append(site(1, "B Tank<br/>B Assembly", 2), site(2, "1F Bar<br/>1F Gaming Room", 1)...), "1F Bar, 1F Gaming Room", false},
		{"no vote of type 1", site(1, "B Tank<br/>B Assembly", 2), "", false},
		{"a spawn, not a site", site(1, "EXT Park", 1), "", false},
		{"two different sites of type 1", append(site(1, "B Tank<br/>B Assembly", 1), site(2, "1F Bar<br/>1F Gaming Room", 1)...), "", true},
		{"the same site twice", append(site(1, "B Tank<br/>B Assembly", 1), site(2, "B Tank<br/>B Assembly", 1)...), "B Tank, B Assembly", false},
	} {
		b := &builder{round: &round{}, ops: c.ops}
		b.info.Confidence = map[string]string{}
		b.site()
		got := ""
		if b.info.Site != nil {
			got = *b.info.Site
		}
		warned := strings.Contains(strings.Join(b.info.Warnings, "\n"), "two different bomb sites")
		if got != c.want || warned != c.warn {
			t.Errorf("%s: site %q warned %v, want %q %v", c.name, got, warned, c.want, c.warn)
		}
	}
}
