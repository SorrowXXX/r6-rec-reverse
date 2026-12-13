package main

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// meleeBlob is a Y11S1 player animation blob with the melee word set to v.
func meleeBlob(v uint32) []byte {
	b := make([]byte, 721)
	binary.LittleEndian.PutUint32(b, 0x42D554AB)
	binary.LittleEndian.PutUint32(b[0x11C:], v)
	return b
}

func TestMelee(t *testing.T) {
	b := combatBuilder()
	b.players[0].operator, b.players[1].operator, b.players[2].operator = "SLEDGE", "ARUNI", "ASH"
	// P3 swings three times: a blow on a barricade, a kill, a blow in the air.
	// P1 swings the hammer once. P2 punches with no position.
	swing := func(label string, from, to float64) {
		for t := from; t < to; t += 0.036 {
			b.recordMelee(label, t, meleeBlob(5), vec{0, 0, 0}, true, false)
		}
		b.recordMelee(label, to, meleeBlob(0), vec{}, true, false)
	}
	swing("P3", 10, 10.84)
	swing("P3", 20, 20.84)
	swing("P3", 30, 30.84)
	swing("P1", 40, 41.5)
	b.recordMelee("P2", 50, meleeBlob(7), vec{}, false, false)
	b.recordMelee("P2", 50.8, meleeBlob(0), vec{}, false, false)
	aim := func(t float64) posRow { return posRow{t: t, label: "P3", hasAim: true, yaw: 90, pitch: -10} }
	b.positions = []posRow{aim(9.9), {t: 19, label: "P4", x: 1}, aim(19.9), aim(29.9), {t: 39, label: "P1"}}
	b.events = []event{{t: 20.23, kind: "kill", player: "P3", target: "P4", weapon: "Melee", weaponID: "3099101909"}}
	hit := func(id, t, cause, on string) []string {
		return []string{id, t, "0.5", "0", "1.2", "1", "0", "0", "wall", "true", cause, "1", "0", on, "O7", ""}
	}
	b.worldRows["hits.csv"] = [][]string{
		hit("H1", "10.26", "melee", "barricade"),
		hit("H2", "30.25", "punch", "map"),        // wrong cause for a knife
		hit("H3", "40.56", "sledgehammer", "map"), // the hammer
		hit("H4", "12", "melee", "map"),           // no blow then
		hit("H5", "50.25", "melee", "map"),        // too far from P2 (no position)
	}
	b.melee()
	got := b.worldRows["melee.csv"]
	want := [][]string{
		{"10", "", "P3", "knife", "10.26", "0", "0", "0", "90", "-10", "barricade", "", "O7", "H1", "0.5", "0", "1.2", "1", "true"},
		{"20", "", "P3", "knife", "20.23", "0", "0", "0", "90", "-10", "player", "P4", "", "", "", "", "", "", ""},
		{"30", "", "P3", "knife", "30.25", "0", "0", "0", "90", "-10", "unknown", "", "", "", "", "", "", "", ""},
		{"40", "", "P1", "hammer", "40.56", "0", "0", "0", "", "", "wall", "", "O7", "H3", "0.5", "0", "1.2", "1", "true"},
		{"50", "", "P2", "punch", "50.25", "", "", "", "", "", "unknown", "", "", "", "", "", "", "", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("melee.csv:\n got %q\nwant %q", got, want)
	}
	if b.info.Confidence["melee.target"] != deduced {
		t.Errorf("confidence = %v", b.info.Confidence)
	}
}

func TestMeleeKind(t *testing.T) {
	for _, c := range []struct {
		op     string
		hammer bool
		want   string
	}{{"ASH", false, "knife"}, {"ARUNI", false, "punch"}, {"SKOPÓS", false, "skopos_punch"}, {"AZAMI", false, "kunai"},
		{"BLITZ", false, "shield"}, {"SLEDGE", true, "hammer"}, {"SLEDGE", false, "knife"}} {
		if got := meleeKind(c.op, c.hammer); got != c.want {
			t.Errorf("meleeKind(%q, %v) = %q, want %q", c.op, c.hammer, got, c.want)
		}
	}
}
