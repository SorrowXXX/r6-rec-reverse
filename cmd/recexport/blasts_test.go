package main

import (
	"reflect"
	"testing"
)

func TestBlasts(t *testing.T) {
	b := deducedBuilder()
	for _, p := range []struct{ l, op, side string }{{"P1", "HIBANA", "attack"}, {"P6", "SMOKE", "defense"}} {
		pl := &player{}
		pl.label, pl.operator, pl.side = p.l, p.op, p.side
		b.players = append(b.players, pl)
	}
	b.worldRows["effects.csv"] = [][]string{
		{"10", "11", "E1", "44338907834", "", "1", "2", "3", "", ""},   // X-KAIROS
		{"20", "21", "E2", "755139546", "frag", "5", "5", "1", "", ""}, // frag, no object
		{"30", "31", "E3", "27012166679", "smoke", "5", "5", "1", "", ""},
	}
	b.worldRows["hits.csv"] = [][]string{
		{"H1", "10.2", "1", "2.5", "3", "0", "1", "0", "wall", "true", "", "1", "0", "map", "", ""},
		{"H2", "12", "1", "2.5", "3", "0", "1", "0", "wall", "true", "", "1", "0", "map", "", ""},
	}
	b.blasts()
	want := [][]string{
		{"10", "E1", "X-KAIROS", "hard", "P1", "operator", "1", "2", "3", "wall", "H1"},
		{"20", "E2", "Frag Grenade", "soft", "", "", "5", "5", "1", "", ""},
	}
	if got := b.worldRows["blasts.csv"]; !reflect.DeepEqual(got, want) {
		t.Errorf("blasts.csv =\n%v\nwant\n%v", got, want)
	}
}
