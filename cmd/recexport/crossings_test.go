package main

import (
	"reflect"
	"testing"
)

func TestCrossings(t *testing.T) {
	b := deducedBuilder()
	// a shotgun opening in a wall along x (normal along y), 0.2 to 1.6 m high
	b.worldRows["hits.csv"] = [][]string{
		{"H1", "4", "0", "0", "0.9", "0", "1", "0", "wall", "true", "shotgun", "4", "0.6", "map", "", "", "P3"},
	}
	for _, x := range []string{"0", "1"} {
		for _, z := range []string{"0.2", "0.6", "1.1", "1.6"} {
			b.worldRows["holes.csv"] = append(b.worldRows["holes.csv"], []string{"4", x, "0", z, "0", "1", "0", "map", "", "1", "MAP1", "H1"})
		}
	}
	b.positions = []posRow{
		{t: 0.5, label: "P2", x: 1, y: -0.5}, {t: 0.7, label: "P2", x: 1, y: 0.5}, // before the hole: a door
		{t: 6, label: "P2", x: 1.1, y: 0.5}, {t: 6.2, label: "P2", x: 1.1, y: -0.5},
		{t: 5, label: "P1", x: 0.2, y: -0.5}, {t: 5.2, label: "P1", x: 0.2, y: 0.5},
		{t: 8, label: "P1", x: 3, y: 0.5}, {t: 8.2, label: "P1", x: 3, y: -0.5}, // beside the opening
	}
	b.worldRows["posture.csv"] = [][]string{
		{"0", "P1", "crouching", "0", "false", "", "ground"},
	}
	b.crossings()
	want := [][]string{{"5.1", "P1", "H1", "0.2", "0", "0", "0", "crouching", "crouch"}}
	if got := b.worldRows["crossings.csv"]; !reflect.DeepEqual(got, want) {
		t.Errorf("crossings.csv = %v, want %v", got, want)
	}
}
