package main

import (
	"reflect"
	"testing"
)

// The layers of one step are one row. Another kind, surface, player or place is
// another row, and so is each sound with no position.
func TestNoises(t *testing.T) {
	here, none := []string{"1", "2", "3"}, []string{"", "", ""}
	row := func(end, id, who, kind, material string, xyz []string) soundRow {
		return soundRow{t: 5, category: 4, end: end, id: id, player: who, kind: kind, material: material, xyz: xyz}
	}
	got := noises([]soundRow{
		row("5.2", "11", "P1", "", "brick", here),
		row("10", "12", "P1", "step_sprint", "brick", here),
		row("", "", "P1", "", "", here),
		row("5.4", "12", "P1", "step_sprint", "brick", here),
		row("5.1", "13", "P1", "lean", "brick", here),
		row("5.1", "11", "P1", "", "carpet", here),
		row("5.1", "11", "P2", "", "brick", here),
		row("5.1", "11", "P1", "", "brick", []string{"1", "2", "3.5"}),
		row("", "14", "", "", "", none),
		row("", "14", "", "", "", none),
	})
	type short struct {
		end, player, kind, material string
		ids                         []string
		layers                      int
	}
	var out []short
	for _, n := range got {
		out = append(out, short{n.end, n.player, n.kind, n.material, n.ids, n.layers})
	}
	want := []short{
		{"10", "P1", "step_sprint", "brick", []string{"11", "12"}, 4},
		{"5.1", "P1", "lean", "brick", []string{"13"}, 1},
		{"5.1", "P1", "", "carpet", []string{"11"}, 1},
		{"5.1", "P2", "", "brick", []string{"11"}, 1},
		{"5.1", "P1", "", "brick", []string{"11"}, 1},
		{"", "", "", "", []string{"14"}, 1},
		{"", "", "", "", []string{"14"}, 1},
	}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("noises:\n got %+v\nwant %+v", out, want)
	}
}

// A row of kills.csv joins the kill feed, the hit, the credit and the trade.
func TestKillTable(t *testing.T) {
	r := &round{
		players: []playerRow{{label: "P1", operator: "ASH"}, {label: "P2", operator: "JAGER"}},
		events: []event{{t: 8, kind: "death", player: "P3"},
			{t: 10, kind: "kill", player: "P1", target: "P2", weapon: "R4-C", headshot: "true", confidence: probable},
			{t: 12, kind: "kill", target: "P1", confidence: probable}},
		killRows: []killDetail{{t: 10, player: "P1", target: "P2", slot: "primary", credited: "P3",
			hit: []string{"1", "head", "front", "ar"}, words: "death", killerRappel: "true", victimRappel: "false"}},
		tradeRows: []tradeRow{{10, "P1", "P2", "P3", 2}},
	}
	rows := r.killTable()
	if len(rows) != 2 {
		t.Fatalf("%d kills: %v", len(rows), rows)
	}
	for i, row := range rows {
		if len(row) != len(killHeader) {
			t.Fatalf("kill %d has %d cells for %d columns", i+1, len(row), len(killHeader))
		}
	}
	cells := map[string]string{}
	for i, h := range killHeader {
		cells[h] = rows[0][i]
	}
	for h, want := range map[string]string{"t": "10", "player_operator": "ASH", "target_operator": "JAGER", "weapon": "R4-C",
		"credited_to": "P3", "weapon_slot": "primary", "region": "head", "hit_words": "death", "killer_rappel": "true", "traded": "P3", "delay": "2"} {
		if cells[h] != want {
			t.Errorf("%s = %q, want %q", h, cells[h], want)
		}
	}
}

// wounds.csv holds the hits linked to a shot: the shooter, the cause and the
// impact, also when the file has no hit words.
func TestWoundsHaveTheImpact(t *testing.T) {
	b := &builder{round: &round{info: roundInfo{Confidence: map[string]string{}}}}
	b.healths = []healthRow{{t: 0, label: "P3", health: 100, max: 100, state: "alive"}, {t: 10, label: "P3", health: 70, max: 100, state: "alive"},
		{t: 20, label: "P3", health: 50, max: 100, state: "alive", cause: "fire"}, {t: 30, label: "P3", health: 0, max: 100, state: "dead"}}
	b.damageRows = []damageRow{{t: 10, player: "P1", target: "P3", damage: 30, health: 70, at: vec{5, 0, 1}},
		{t: 30, player: "P1", target: "P3", damage: 50, at: vec{5, 0, 1}}}
	b.events = []event{{t: 30, kind: "kill", player: "P2", target: "P3", weapon: "Nitro Cell"}} // not by the shot of P1
	b.losses()
	b.wounds()
	if len(b.woundRows) != 3 {
		t.Fatalf("wounds = %+v", b.woundRows)
	}
	out := map[string][][]string{}
	b.writeCombatTables(out)
	for i, want := range [][]string{{"bullet", "5", "0", "1"}, {"fire", "", "", ""}, {"", "", "", ""}} {
		row := out["wounds.csv"][i+1]
		if got := row[len(row)-4:]; !reflect.DeepEqual(got, want) {
			t.Errorf("wound %d: cause and impact %v, want %v", i+1, got, want)
		}
	}
}
