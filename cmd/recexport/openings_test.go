package main

import (
	"reflect"
	"testing"
)

func TestOpeningShapes(t *testing.T) {
	b := deducedBuilder()
	hole := func(t, x, z, src, scale string) []string {
		return []string{t, x, "0", z, "0", "1", "0", "map", "", "1", "MAP1", "H1", src, "", "", "4294967295", scale, "0"}
	}
	ops := []*opening{
		// a charge: one disc of 1.12 m around 0.9 m above the floor
		{hit: "H1", t: 4, n: [2]float64{0, 1}, c: dvec{0, 0, 0.9}, floor: 0, hasFloor: true, crossed: 2,
			holes: [][]string{hole("4", "0", "0.9", "WaterBreacherStick", "1")}},
		// pellets far away (scale 0.36) at head height: a sight hole
		{hit: "H2", t: 5, n: [2]float64{0, 1}, c: dvec{5, 0, 1.4}, floor: 0, hasFloor: true,
			holes: [][]string{hole("5", "5", "1.4", "Shell_MidRadius_2m", "0.36"), hole("6", "5.1", "1.4", "Shell_MidRadius_2m", "0.36")}},
		// bullets only: no opening
		{hit: "H3", t: 7, n: [2]float64{0, 1}, c: dvec{9, 0, 1}, floor: 0, hasFloor: true,
			holes: [][]string{hole("7", "9", "1", "Bullet_MidRadius", "1")}},
		// one blow of Sledge's hammer: a disc of 0.8 m
		{hit: "H4", t: 8, n: [2]float64{0, 1}, c: dvec{12, 0, 0.8}, floor: 0, hasFloor: true,
			holes: [][]string{hole("8", "12", "0.8", "SledgeHammer", "1")}},
	}
	b.openingShapes(ops)
	got := b.worldRows["openings.csv"]
	if len(got) != 4 {
		t.Fatalf("openings.csv has %d rows, want 4: %v", len(got), got)
	}
	if want := []string{"W1", "H1", "4", "4", "0", "0", "0.9", "1", "0", "2.2", "2.2", "3.92", "-0.2", "2", "stand", "2"}; !reflect.DeepEqual(got[0], want) {
		t.Errorf("charge opening %v, want %v", got[0], want)
	}
	if got[1][14] != "head" || got[1][13] == "" {
		t.Errorf("pellet opening %v, want class head", got[1])
	}
	if want := []string{"W3", "H3", "7", "7", "9", "0", "1", "1", "0", "0", "0", "0", "", "", "none", "0"}; !reflect.DeepEqual(got[2], want) {
		t.Errorf("bullet opening %v, want %v", got[2], want)
	}
	if got[3][9] != "1.6" || got[3][10] != "1.6" || got[3][14] != "stand" {
		t.Errorf("hammer opening %v, want 1.6 x 1.6 m, class stand", got[3])
	}
}
