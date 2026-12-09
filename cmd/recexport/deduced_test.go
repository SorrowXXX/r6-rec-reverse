package main

import (
	"reflect"
	"strconv"
	"testing"
)

func deducedBuilder() *builder {
	b := &builder{round: &round{worldRows: map[string][][]string{}}}
	b.info.Confidence = map[string]string{}
	return b
}

func TestHitsGroupAndThrough(t *testing.T) {
	b := deducedBuilder()
	bullet := strconv.FormatUint(0x930B0CE39, 10)
	frag := strconv.FormatUint(0x7F1A5C26E, 10)
	b.worldRows["panels.csv"] = [][]string{
		{"MAP1", "0", "0", "1", "0", "1", "0"},    // the two faces of a wall, 0.2 m apart
		{"MAP2", "0", "0.2", "1", "0", "1", "0"},  //
		{"MAP3", "5", "5", "3", "0", "0", "1"},    // the two layers of a floor, 0.36 m apart
		{"MAP4", "5", "5", "3.36", "0", "0", "1"}, //
		{"MAP5", "10", "10", "1", "0", "1", "0"},  // a lone panel
	}
	b.worldRows["holes.csv"] = [][]string{
		// one bullet through the wall: both faces in the same instant
		{"3", "0", "0", "1.2", "0", "1", "0", "map", "", bullet, "MAP1"},
		{"3.01", "0", "0.2", "1.2", "0", "1", "0", "map", "", bullet, "MAP2"},
		// a frag reaching both layers of the floor: one breach through
		{"4", "5", "5", "3.2", "0", "0", "1", "map", "", frag, "MAP3"},
		{"4", "5", "5", "3.2", "0", "0", "1", "map", "", frag, "MAP4"},
		// a bullet that stays in the panel
		{"5", "10", "10", "1", "0", "1", "0", "map", "", bullet, "MAP5"},
		// a hole on a barricade always goes through
		{"6", "1", "1", "1", "1", "0", "0", "barricade", "O7", bullet, ""},
	}
	b.hits()
	want := [][]string{
		{"H1", "3", "0", "0.1", "1.2", "0", "1", "0", "wall", "true", "bullet", "2", "0", "map", ""},
		{"H2", "4", "5", "5", "3.18", "0", "0", "1", "floor", "true", "frag_grenade", "2", "0", "map", ""},
		{"H3", "5", "10", "10", "1", "0", "1", "0", "wall", "false", "bullet", "1", "0", "map", ""},
		{"H4", "6", "1", "1", "1", "1", "0", "0", "wall", "true", "bullet", "1", "0", "barricade", "O7"},
	}
	if got := b.worldRows["hits.csv"]; !reflect.DeepEqual(got, want) {
		t.Errorf("hits:\n got %v\nwant %v", got, want)
	}
	for i, h := range []string{"H1", "H1", "H2", "H2", "H3", "H4"} {
		if got := b.worldRows["holes.csv"][i][11]; got != h {
			t.Errorf("hole %d in hit %q, want %q", i, got, h)
		}
	}
	if b.info.Confidence["hits"] != deduced || b.info.Confidence["holes.hit"] != deduced {
		t.Errorf("confidence %v", b.info.Confidence)
	}
}

func TestEffectSource(t *testing.T) {
	b := deducedBuilder()
	b.objectRows = []objectRow{
		{t: 1, label: "O1", kind: "thrown", owner: "P3"},
		{t: 1, label: "O2", kind: "thrown", owner: "P4"},                         // ends too far away
		{t: 0.5, label: "O3", kind: "thrown", owner: "P8", typeID: 0x37802D1719}, // Mag-NET,
	}
	b.worldRows["object_states.csv"] = [][]string{
		{"1", "O1", "world", "true", "0", "0", "0", "0"},
		{"2", "O1", "world", "true", "4", "0", "1", "0"},
		{"2.1", "O1", "reserve", "false", "", "", "", ""},
		{"1", "O2", "world", "true", "20", "0", "1", "0"},
		{"2.1", "O2", "reserve", "false", "", "", "", ""},
		// a Mag-NET placed before, that pulls O1 and leaves the world with it
		{"0.5", "O3", "world", "true", "4.4", "0", "1", "0"},
		{"2.1", "O3", "reserve", "false", "", "", "", ""},
	}
	b.worldRows["effects.csv"] = [][]string{
		{"2.2", "12", "E1", "1", "gas", "4.5", "0", "1"},
		{"2.2", "", "E2", "2", "", "4.5", "0", "1"}, // unknown kind: no source
	}
	b.effectSources()
	want := [][]string{
		{"2.2", "12", "E1", "1", "gas", "4.5", "0", "1", "O1", "P3"},
		{"2.2", "", "E2", "2", "", "4.5", "0", "1", "", ""},
	}
	if got := b.worldRows["effects.csv"]; !reflect.DeepEqual(got, want) {
		t.Errorf("effects:\n got %v\nwant %v", got, want)
	}
}

func TestDefuserStart(t *testing.T) {
	b := deducedBuilder()
	b.players = []*player{{playerRow: playerRow{label: "P1", side: "attack"}}, {playerRow: playerRow{label: "P2", side: "attack"}}}
	b.objectRows = []objectRow{{t: 0, label: "O1", kind: "defuser"}}
	b.worldRows["object_states.csv"] = [][]string{{"10", "O1", "world", "true", "1", "1", "0", "0"}}
	b.worldRows["equipped.csv"] = [][]string{
		{"3", "P1", "", "0"},                // hand empty 7 s before the plant
		{"4", "P2", "", "0"},                // too far from the defuser
		{"11", "P1", "primary_weapon", "2"}, // after the plant
	}
	b.positions = []posRow{{t: 9.9, label: "P1", x: 1, y: 1.5}, {t: 9.9, label: "P2", x: 8, y: 1}}
	b.events = []event{{t: 10, kind: "defuser", target: "planted", confidence: probable}}
	b.defuserStarts()
	want := event{t: 3, kind: "defuser", player: "P1", target: "plant_started", confidence: deduced}
	if len(b.events) != 2 || b.events[1] != want {
		t.Errorf("events %+v", b.events)
	}
}
