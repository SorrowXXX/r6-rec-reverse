package main

import (
	"reflect"
	"testing"
)

func combatBuilder() *builder {
	b := &builder{round: &round{}, players: []*player{{}, {}, {}, {}}}
	for i, p := range b.players {
		p.label = []string{"P1", "P2", "P3", "P4"}[i]
		p.team = []string{"0", "0", "1", "1"}[i]
	}
	b.info.Confidence = map[string]string{}
	b.worldRows = map[string][][]string{}
	return b
}

func TestDamages(t *testing.T) {
	b := combatBuilder()
	b.healths = []healthRow{
		{t: 1, label: "P3", health: 100, max: 100, state: "alive"},
		{t: 10, label: "P3", health: 70, max: 100, state: "wounded"},
		{t: 12, label: "P3", health: 55, max: 100, state: "wounded", cause: "gas"}, // another cause
		{t: 14, label: "P3", health: 40, max: 100, state: "wounded"},               // no impact
		{t: 20, label: "P3", health: 0, max: 100, state: "dead"},
	}
	b.worldRows["impacts.csv"] = [][]string{{"10.02", "5", "0", "1", "P3"}, {"20.1", "5", "3", "1", "P3"}}
	b.worldRows["shots.csv"] = [][]string{
		{"9.98", "P3", "O1", "0", "0", "1", "10", "0", "1"}, // the player hit himself: not the shooter
		{"9.99", "P1", "O2", "0", "0.2", "1", "10", "0.2", "1"},
		{"20.0", "P2", "O3", "0", "9", "1", "10", "9", "1"}, // 6 m from the impact
	}
	b.damages()
	want := []damageRow{{t: 10, player: "P1", target: "P3", damage: 30, health: 70, at: vec{5, 0, 1}}}
	if !reflect.DeepEqual(b.damageRows, want) {
		t.Errorf("damage = %+v", b.damageRows)
	}
	if b.info.Confidence["damage"] != deduced {
		t.Error("damage must be deduced")
	}
}

func TestTrades(t *testing.T) {
	b := combatBuilder()
	b.events = []event{
		{t: 10, kind: "kill", player: "P3", target: "P1"},
		{t: 13, kind: "kill", player: "P2", target: "P3"}, // trade for P1, 3 s later
		{t: 20, kind: "kill", player: "P4", target: "P2"},
		{t: 26, kind: "kill", player: "P1", target: "P4"}, // 6 s later: not a trade
		{t: 27, kind: "kill", player: "P4", target: "P3"}, // team kill: left out
	}
	b.trades()
	if want := []tradeRow{{13, "P2", "P3", "P1", 3}}; !reflect.DeepEqual(b.tradeRows, want) {
		t.Errorf("trades = %+v", b.tradeRows)
	}
}
