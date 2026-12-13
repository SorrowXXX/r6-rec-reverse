package main

import (
	"reflect"
	"testing"
)

func TestBulletsFired(t *testing.T) {
	r := &round{worldRows: map[string][][]string{
		"inventory.csv": {
			{"1", "P1", "primary_weapon", "30", "90", "30"},
			{"2", "P1", "primary_weapon", "29", "90", "30"},   // 1 shot
			{"2.1", "P1", "primary_weapon", "27", "90", "30"}, // 2 shots in one update
			{"3", "P1", "primary_weapon", "0", "90", "30"},    // magazine out, during the reload
			{"4", "P1", "primary_weapon", "31", "63", "30"},
			{"5", "P1", "primary_weapon", "15", "63", "30"}, // fall of 16: not shots
			{"6", "P1", "primary_weapon", "14", "63", "30"}, // 1 shot
			{"6", "P1", "primary_gadget", "1", "", ""},      // not a weapon
			{"7", "P1", "secondary_weapon", "12", "24", "12"},
			{"8", "P1", "secondary_weapon", "10", "24", "12"}, // 2 shots
		},
		"reloads.csv": {{"2.9", "3.5", "P1", "primary_weapon"}},
	}}
	if got, want := r.bulletsFired(), map[string]int{"P1": 6}; !reflect.DeepEqual(got, want) {
		t.Errorf("bullets = %v, want %v", got, want)
	}
}

func TestPlantPlace(t *testing.T) {
	r := &round{
		events:     []event{{t: 50, kind: "defuser", target: "plant_started"}, {t: 57, kind: "defuser", target: "planted"}},
		objectRows: []objectRow{{label: "O9", kind: "defuser"}, {label: "O2", kind: "gadget"}},
		worldRows: map[string][][]string{"object_states.csv": {
			{"40", "O9", "attached", "false", "", "", "", ""},
			{"53", "O9", "world", "true", "9", "9", "9", "0"}, // more than 3 s before
			{"57.2", "O9", "world", "true", "1.5", "2", "3", "0"},
			{"57.1", "O2", "world", "true", "7", "7", "7", "0"}, // not the defuser
		}},
	}
	if tm, at, ok := r.plantPlace(); !ok || tm != 57 || at != (vec{1.5, 2, 3}) {
		t.Errorf("plant = %v %v %v", tm, at, ok)
	}
	r.events = r.events[:1]
	if _, _, ok := r.plantPlace(); ok {
		t.Error("no plant, but a place")
	}
}

func TestPositionAt(t *testing.T) {
	idx := indexPositions([]posRow{{t: 2, label: "P1", x: 2}, {t: 1, label: "P1", x: 1}, {t: 1.5, label: "P2", x: 9}})
	if _, ok := idx.at("P1", 0.5); ok {
		t.Error("a position before the first row")
	}
	if p, ok := idx.at("P1", 1.9); !ok || p[0] != 1 {
		t.Errorf("P1 at 1.9 = %v", p)
	}
	if p, ok := idx.at("P1", 2); !ok || p[0] != 2 {
		t.Errorf("P1 at 2 = %v", p)
	}
}
