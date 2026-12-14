package main

import "testing"

// A time win when the file gives no duration for the action phase: the end is
// the time the timer shown on screen reaches 0.
func TestWinConditionTimeWithoutDuration(t *testing.T) {
	for _, c := range []struct {
		name   string
		timers []timerRow
		end    float64
		want   string
	}{
		{"timer at 0, end phase 1.2 s later", []timerRow{{40, 0}, {45, 180}, {224.04, 0}}, 225.2, winTime},
		{"timer at 0 long before the end phase", []timerRow{{45, 180}, {150, 0}}, 225.2, winUnknown},
		{"no timer", nil, 225.2, winUnknown},
	} {
		b := &builder{round: &round{}, players: []*player{{}, {}}}
		b.players[0].label, b.players[0].team, b.players[0].side = "P1", "0", "attack"
		b.players[1].label, b.players[1].team, b.players[1].side = "P2", "1", "defense"
		w := 1
		b.info.Mode, b.info.WinnerTeam = "Bomb", &w
		b.info.Phases = []phase{{"prep", 0, nil}, {"action", 45, nil}, {"end", c.end, nil}}
		b.info.Confidence = map[string]string{}
		b.timers = c.timers
		b.winCondition()
		if b.info.WinCondition == nil || *b.info.WinCondition != c.want {
			t.Errorf("%s: got %v, want %s", c.name, b.info.WinCondition, c.want)
		}
	}
}

func TestAbsentPlayers(t *testing.T) {
	b := &builder{round: &round{}}
	b.info.Confidence = map[string]string{}
	b.players = []*player{
		{playerRow: playerRow{label: "P1", team: "0", side: "attack", operator: "ASH"}, inHeader: true},
		{playerRow: playerRow{label: "P2", team: "1", side: "defense", operator: "MUTE"}, inHeader: true},
		{playerRow: playerRow{label: "P3", operator: "GRIM"}},
		{playerRow: playerRow{label: "P4", operator: "BANDIT"}},
		{playerRow: playerRow{label: "P5"}},
	}
	b.absentPlayers()
	for i, want := range [][2]string{{"0", "attack"}, {"1", "defense"}, {"0", "attack"}, {"1", "defense"}, {"", ""}} {
		if p := b.players[i]; p.team != want[0] || p.side != want[1] {
			t.Errorf("%s: team %q side %q, want %v", p.label, p.team, p.side, want)
		}
	}
	if b.info.Confidence["players.not_in_header"] != deduced {
		t.Error("no deduced level")
	}
}

func TestObjectTypeHidesCosmetics(t *testing.T) {
	r := &round{cosmeticIDs: map[uint64]bool{123456789012: true}}
	if got := r.objectType(123456789012); got != "" {
		t.Errorf("charm id written: %s", got)
	}
	if got := r.objectType(238373642237); got == "" {
		t.Error("weapon id hidden")
	}
}

// A name from the public UID list is the game's name in every file.
func TestUIDNameUsesGameNames(t *testing.T) {
	for _, c := range []struct {
		uid  uint64
		kind string
		want string
	}{
		{0x0037802D177B, "Gadget", "Breach Charge"},
		{0x003CDA37BACA, "Weapon", "DP27"},
		{0x003CDA37DE46, "Weapon", "Shumikha Launcher"},
	} {
		if got := uidName(c.uid, c.kind); got != c.want {
			t.Errorf("uidName(%#x) = %q, want %q", c.uid, got, c.want)
		}
	}
	for _, n := range gameNames {
		if _, ok := gameNames[n]; ok {
			t.Errorf("game name %q is itself replaced", n)
		}
	}
}

func TestUseGameNames(t *testing.T) {
	sheets := []sheet{
		{"objects", [][]string{{"type_id", "name", "kind"}, {"1", "Volcan Canister", "BARBED WIRE"}}},
		{"players", [][]string{{"name", "primary_gadget"}, {"BEARING 9", "MAG-NET SYSTEM"}}},
	}
	useGameNames(sheets)
	if r := sheets[0].rows[1]; r[1] != "Volcán Canister" || r[2] != "BARBED WIRE" {
		t.Errorf("objects: %q", r)
	}
	if r := sheets[1].rows[1]; r[0] != "BEARING 9" || r[1] != "Mag-NET System" {
		t.Errorf("players: %q", r)
	}
}
