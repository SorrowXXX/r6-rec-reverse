package main

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"
)

// movesBlob is a Y11S1 player block with the words of format.PlayerMoves.
func movesBlob(vault uint32, fall float32, effect uint32, seconds float32) []byte {
	b := make([]byte, 721)
	binary.LittleEndian.PutUint32(b, 0x42D554AB)
	binary.LittleEndian.PutUint32(b[4+0x0A0:], vault)
	binary.LittleEndian.PutUint32(b[4+0x188:], math.Float32bits(fall))
	binary.LittleEndian.PutUint32(b[4+0x1D0:], effect)
	binary.LittleEndian.PutUint32(b[4+0x1D4:], math.Float32bits(seconds))
	return b
}

func TestMoves(t *testing.T) {
	b := combatBuilder()
	inf := math.Inf(1)
	at := func(t, z float64, blob []byte) { b.recordMoves("P1", t, blob, vec{1, 2, z}, inf) }
	none := movesBlob(0, 0, 0, 0)
	at(1, 0, none)
	// Over an obstacle, then onto a ledge.
	at(2, 0, movesBlob(1, 0, 0, 0))
	at(2.5, 0.9, movesBlob(1, 0, 0, 0))
	at(3, 0.1, none)
	at(4, 0.1, movesBlob(3, 0, 0, 0))
	at(4.6, 1.1, none)
	// A fall: the word grows, then keeps the height.
	at(5, 1.1, none)
	at(5.2, 0.8, movesBlob(0, 0.3, 0, 0))
	at(5.3, 0.1, movesBlob(0, 1, 0, 0))
	at(6, 0.1, movesBlob(0, 1, 0, 0))
	// The word changes with no way down: a ladder.
	at(7, 0.1, movesBlob(0, 2, 0, 0))
	at(8, 0.1, movesBlob(0, 2, 0, 0))
	// A step of less than 0.5 m.
	at(8.4, 0.5, movesBlob(0, 2, 0, 0))
	at(8.5, 0.1, movesBlob(0, 0.4, 0, 0))
	b.moves()
	want := [][]string{
		{"2", "3", "", "P1", "vault", "0.1", "1", "2", "0", "1", "2", "0.1", ""},
		{"4", "4.6", "", "P1", "climb", "1", "1", "2", "0.1", "1", "2", "1.1", ""},
		{"5", "5.3", "", "P1", "fall", "-1", "1", "2", "1.1", "1", "2", "0.1", ""},
	}
	if got := b.worldRows["moves.csv"]; !reflect.DeepEqual(got, want) {
		t.Errorf("moves.csv:\n got %q\nwant %q", got, want)
	}
}

func TestPlayerEffects(t *testing.T) {
	b := combatBuilder()
	b.players[0].operator, b.players[0].side = "BLITZ", "attack"
	b.players[1].operator, b.players[1].side = "ELA", "defense"
	b.players[2].operator, b.players[2].side = "SMOKE", "defense"
	p := func(label string, t float64, effect uint32, s float32, out float64) {
		b.recordMoves(label, t, movesBlob(0, 0, effect, s), vec{0, 0, 0}, out)
	}
	inf := math.Inf(1)
	p("P1", 1, 0, 0, inf)
	p("P1", 10, 28, 9, inf) // Ela's mine O1
	p("P1", 19, 0, 0, inf)
	p("P1", 20, 28, 5, inf) // an extinguisher shot by P3
	p("P1", 21, 0, 0, inf)  // 0 for one update
	p("P1", 21.05, 28, 5, inf)
	p("P1", 25, 0, 0, inf)
	p("P1", 30, 26, 0, inf) // gas of P3, until the death
	p("P1", 33, 26, 0, 32)
	p("P2", 40, 24, 4.5, inf) // Blitz, 1 m away
	p("P2", 44.5, 24, 5, inf) // blinded again, stun grenade
	p("P2", 49.5, 99, 0, inf) // a code with no name
	p("P3", 60, 28, 10, inf)  // nothing near
	p("P3", 61, 0, 0, inf)
	b.positions = []posRow{{t: 39, label: "P1", x: 1}}
	b.objectRows = []objectRow{{label: "O1", name: "Grzmot Mine", owner: "P2", end: "10.1"}, {label: "O2", name: "Stun Grenade"}}
	b.worldRows["object_states.csv"] = [][]string{{"5", "O1", inWorld, "true", "1", "0", "0", "0"}, {"10.1", "O1", inReserve, "", "", "", "", ""}}
	b.worldRows["effects.csv"] = [][]string{
		{"20.05", "", "E1", "401787054484", "", "2", "0", "1", "", ""},
		{"29", "45", "E2", "1", "gas", "3", "0", "0", "O9", "P3"},
		{"44.4", "45", "E3", "2", "stun", "3", "0", "0", "O2", "P1"},
	}
	shot := make([]string, len(worldHeaders["shots.csv"]))
	copy(shot, []string{"20", "P3", "", "2", "-5", "1", "2", "5", "1"})
	b.worldRows["shots.csv"] = [][]string{shot}
	b.moves()
	want := [][]string{
		{"10", "19", "", "P1", "concussion", "9", "Grzmot Mine", "O1", "P2", "0", "0", "0", "", "", ""},
		{"20", "25", "", "P1", "concussion", "5", "fire_extinguisher", "", "P3", "0", "0", "0", "", "", ""},
		{"30", "32", "", "P1", "gas", "", "Remote Gas Grenade", "O9", "P3", "0", "0", "0", "", "", ""},
		{"40", "44.5", "", "P2", "blinded", "4.5", "Flash Shield", "", "P1", "0", "0", "0", "", "", ""},
		{"44.5", "49.5", "", "P2", "blinded", "5", "Stun Grenade", "O2", "P1", "0", "0", "0", "", "", ""},
		{"49.5", "", "", "P2", "99", "", "", "", "", "0", "0", "0", "", "", ""},
		{"60", "61", "", "P3", "concussion", "10", "", "", "", "0", "0", "0", "", "", ""},
	}
	if got := b.worldRows["player_effects.csv"]; !reflect.DeepEqual(got, want) {
		t.Errorf("player_effects.csv:\n got %q\nwant %q", got, want)
	}
	if got, want := b.worldRows["map_hazards.csv"], [][]string{{"20.05", "", "", "fire_extinguisher", "P3", "2", "0", "1", "", "1"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("map_hazards.csv:\n got %q\nwant %q", got, want)
	}
	if k := b.worldRows["effects.csv"][0][4]; k != "fire_extinguisher" {
		t.Errorf("effects.kind = %q", k)
	}
}

func TestReinforcements(t *testing.T) {
	b := combatBuilder()
	b.objectRows = []objectRow{
		{t: 5, label: "O1", typeID: 417911060940, kind: "reinforcement", owner: "P1"},
		{t: 5, label: "O2", typeID: 417911060940, kind: "reinforcement"}, // the part on the map, with no owner
		{t: 8, label: "O3", typeID: hatchReinforcement, kind: "reinforcement", owner: "P2", end: "9.5"},
		{t: 9, label: "O4", typeID: hatchReinforcement, kind: "reinforcement", owner: "P2"},
	}
	b.worldRows["object_states.csv"] = [][]string{
		{"5", "O1", inWorld, "false", "1", "2", "3", "0"},
		{"9.4", "O1", inWorld, "true", "1", "2", "3", "0"},
		{"8", "O3", inWorld, "false", "4", "5", "6", "0"},
	}
	b.reinforcements()
	want := [][]string{
		{"5", "9.4", "", "P1", "wall", "done", "1", "2", "3", "", "O1"},
		{"8", "9.5", "", "P2", "hatch", "stopped", "4", "5", "6", "", "O3"},
		{"9", "", "", "P2", "hatch", "", "", "", "", "", "O4"},
	}
	if got := b.worldRows["reinforcements.csv"]; !reflect.DeepEqual(got, want) {
		t.Errorf("reinforcements.csv:\n got %q\nwant %q", got, want)
	}
}
