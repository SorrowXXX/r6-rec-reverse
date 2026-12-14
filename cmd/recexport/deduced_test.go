package main

import (
	"encoding/binary"
	"fmt"
	"reflect"
	"strconv"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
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
	// the player read in each hole: the second face of the wall, the frag's thrower
	b.holeExtra = [][]string{{"", ""}, {"P2", ""}, {"P6", "O9"}, {"P6", "O9"}, {"", ""}, {"", ""}}
	b.hits()
	want := [][]string{
		{"H1", "3", "0", "0.1", "1.2", "0", "1", "0", "wall", "true", "bullet", "2", "0", "map", "", "Bullet_LowRadius", "P2"},
		{"H2", "4", "5", "5", "3.18", "0", "0", "1", "floor", "true", "frag_grenade", "2", "0", "map", "", "FragGrenade_Near", "P6"},
		{"H3", "5", "10", "10", "1", "0", "1", "0", "wall", "false", "bullet", "1", "0", "map", "", "Bullet_LowRadius", ""},
		{"H4", "6", "1", "1", "1", "1", "0", "0", "wall", "true", "bullet", "1", "0", "barricade", "O7", "Bullet_LowRadius", ""},
	}
	if got := b.worldRows["hits.csv"]; !reflect.DeepEqual(got, want) {
		t.Errorf("hits:\n got %v\nwant %v", got, want)
	}
	if got := b.worldRows["holes.csv"][2][13:]; !reflect.DeepEqual(got, []string{"P6", "O9"}) {
		t.Errorf("holes player and object %v, want [P6 O9]", got)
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

func TestGasDamage(t *testing.T) {
	b := deducedBuilder()
	b.worldRows["effects.csv"] = [][]string{{"10", "20", "E1", "1", "gas", "0", "0", "0", "O1", "P5"}}
	b.worldRows["impacts.csv"] = [][]string{{"12.1", "1", "0", "1", "P1"}}
	b.positions = []posRow{{t: 9, label: "P1", x: 1, z: 1}, {t: 9, label: "P2", x: 6}}
	b.healths = []healthRow{
		{t: 9, label: "P1", health: 100}, {t: 11, label: "P1", health: 85}, // gas
		{t: 12.1, label: "P1", health: 70},                                 // a shot at the same moment
		{t: 12.7, label: "P1", health: 50},                                 // not 15
		{t: 9, label: "P2", health: 100}, {t: 11, label: "P2", health: 85}, // 6 m away
		{t: 20.4, label: "P1", health: 35}, // just after the end
	}
	b.damageCauses()
	var got []string
	for _, h := range b.healths {
		got = append(got, h.cause+"/"+h.by)
	}
	if want := []string{"/", "gas/P5", "/", "/", "/", "/", "gas/P5"}; !reflect.DeepEqual(got, want) {
		t.Errorf("health causes %v, want %v", got, want)
	}
	if b.info.Confidence["health.cause"] != deduced {
		t.Errorf("confidence %v", b.info.Confidence)
	}
}

func TestFireAndOverheal(t *testing.T) {
	b := deducedBuilder()
	b.worldRows["effects.csv"] = [][]string{{"10", "17", "E1", "1", "fire", "0", "0", "0", "O1", "P8"}}
	b.positions = []posRow{{t: 9, label: "P1", x: 4}, {t: 9, label: "P2", x: 7}}
	b.healths = []healthRow{
		{t: 9, label: "P1", health: 100}, {t: 11, label: "P1", health: 88}, // fire, 4 m
		{t: 9, label: "P2", health: 100}, {t: 11, label: "P2", health: 88}, // 7 m away
		{t: 9, label: "P3", health: 120, state: "overheal"}, {t: 10, label: "P3", health: 119, state: "overheal"},
	}
	b.damageCauses()
	var got []string
	for _, h := range b.healths {
		got = append(got, h.cause+"/"+h.by)
	}
	if want := []string{"/", "fire/P8", "/", "/", "/", "overheal/"}; !reflect.DeepEqual(got, want) {
		t.Errorf("health causes %v, want %v", got, want)
	}
}

func TestBarbedWireAndFrag(t *testing.T) {
	b := deducedBuilder()
	b.objectRows = []objectRow{{label: "O1", typeID: 0x37802D1FFA, owner: "P9"}}
	b.worldRows["object_states.csv"] = [][]string{{"5", "O1", inWorld, "true", "0", "0", "0"}}
	b.worldRows["effects.csv"] = [][]string{{"30", "", "E1", "1", "frag", "20", "0", "0", "", "P8"}}
	b.positions = []posRow{{t: 9, label: "P1", x: 1}, {t: 9, label: "P2", x: 23}}
	b.healths = []healthRow{
		{t: 9, label: "P1", health: 100}, {t: 10, label: "P1", health: 95}, // in the wire
		{t: 11, label: "P1", health: 93},                                     // not 5
		{t: 9, label: "P2", health: 100}, {t: 30.1, label: "P2", health: 60}, // frag, 3 m
		{t: 31, label: "P2", health: 50}, // too late
	}
	b.damageCauses()
	var got []string
	for _, h := range b.healths {
		got = append(got, h.cause+"/"+h.by)
	}
	if want := []string{"/", "barbed_wire/P9", "/", "/", "frag/P8", "/"}; !reflect.DeepEqual(got, want) {
		t.Errorf("health causes %v, want %v", got, want)
	}
}

func TestPhoneAndLaser(t *testing.T) {
	b := deducedBuilder()
	trip := uint64(0x62BFAA483F)
	for _, p := range []playerRow{{label: "P1", side: "defense"}, {label: "P6", side: "attack", operator: "DOKKAEBI"}, {label: "P7", side: "defense", operator: "DENARI"}, {label: "P8", side: "attack"}} {
		b.players = append(b.players, &player{playerRow: p})
	}
	b.objectRows = []objectRow{{label: "O1", kind: "phone", end: "20.3"}, {label: "O2", typeID: trip, owner: "P7"}, {label: "O3", typeID: trip, owner: "P7"}}
	b.worldRows["object_states.csv"] = [][]string{
		{"10", "O1", inWorld, "", "0", "0", "1"}, {"20.3", "O1", "reserve", "", "", "", ""},
		{"5", "O2", inWorld, "true", "30", "0", "1"}, {"5", "O3", inWorld, "true", "30", "6", "1"},
	}
	b.positions = []posRow{{t: 9, label: "P1", x: 0.5}, {t: 9, label: "P8", x: 30.2, y: 3}}
	b.healths = []healthRow{
		{t: 9, label: "P1", health: 100}, {t: 20.1, label: "P1", health: 60}, // the phone bursts
		{t: 21, label: "P1", health: 48},                                   // its fire
		{t: 9, label: "P8", health: 100}, {t: 12, label: "P8", health: 80}, // the laser
	}
	b.damageCauses()
	var got []string
	for _, h := range b.healths {
		got = append(got, h.cause+"/"+h.by)
	}
	if want := []string{"/", "phone/P6", "fire/P6", "/", "laser/P7"}; !reflect.DeepEqual(got, want) {
		t.Errorf("health causes %v, want %v", got, want)
	}
}

func TestChargesAndGadgetDamage(t *testing.T) {
	b := deducedBuilder()
	for _, p := range []playerRow{{label: "P1", side: "attack"}, {label: "P2", side: "attack"}, {label: "P3", side: "attack"},
		{label: "P6", side: "defense", operator: "MUTE"}, {label: "P7", side: "defense", operator: "MAESTRO"}, {label: "P8", side: "defense"}} {
		b.players = append(b.players, &player{playerRow: p})
	}
	b.objectRows = []objectRow{
		{label: "O1", kind: "thrown", owner: "P6", end: "20"},            // a defender's charge, set off
		{label: "O2", kind: "camera", owner: "P7"},                       // an Evil Eye
		{label: "O3", typeID: 0x512B6EFE33, kind: "thrown", owner: "P8"}, // a Gu mine
	}
	b.worldRows["object_states.csv"] = [][]string{
		{"5", "O1", inWorld, "true", "0", "0", "1"}, {"20", "O1", "reserve", "", "", "", ""},
		{"5", "O2", inWorld, "true", "20", "0", "2"},
		{"5", "O3", inWorld, "true", "40", "0", "1"},
	}
	b.positions = []posRow{{t: 9, label: "P1", x: 2}, {t: 9, label: "P2", x: 23}, {t: 9, label: "P3", x: 40.5, z: 0.5}}
	b.healths = []healthRow{
		{t: 9, label: "P1", health: 100}, {t: 20.1, label: "P1", health: 37}, // 2 m from the charge
		{t: 9, label: "P2", health: 100}, {t: 12, label: "P2", health: 95}, // the Evil Eye's laser
		{t: 9, label: "P3", health: 100}, {t: 12, label: "P3", health: 97}, // the Gu
	}
	b.damageCauses()
	var got []string
	for _, h := range b.healths {
		got = append(got, h.cause+"/"+h.by)
	}
	if want := []string{"/", "nitro_cell/P6", "/", "evil_eye/P7", "/", "gu/P8"}; !reflect.DeepEqual(got, want) {
		t.Errorf("health causes %v, want %v", got, want)
	}
}

func TestRazorbloom(t *testing.T) {
	b := deducedBuilder()
	b.objectRows = []objectRow{{label: "O1", typeID: 0x55192E34C1, owner: "P4"}}
	b.worldRows["object_states.csv"] = [][]string{{"5", "O1", inWorld, "true", "0", "0", "1"}}
	b.worldRows["effects.csv"] = [][]string{{"30", "36.5", "E1", strconv.FormatUint(razorbloomBurst, 10), "", "0", "0.2", "1", "", ""}}
	b.positions = []posRow{{t: 9, label: "P1", x: 4}, {t: 9, label: "P2", x: 9}}
	b.healths = []healthRow{
		{t: 9, label: "P1", health: 100}, {t: 30.3, label: "P1", health: 80}, // 4 m away
		{t: 9, label: "P2", health: 100}, {t: 30.3, label: "P2", health: 80}, // 9 m away
	}
	b.damageCauses()
	var got []string
	for _, h := range b.healths {
		got = append(got, h.cause+"/"+h.by)
	}
	if want := []string{"/", "razorbloom/P4", "/", "/"}; !reflect.DeepEqual(got, want) {
		t.Errorf("health causes %v, want %v", got, want)
	}
}

func TestBulletAndImpactGrenade(t *testing.T) {
	b := deducedBuilder()
	for _, p := range []playerRow{{label: "P1", side: "defense"}, {label: "P2", side: "defense"}, {label: "P3", side: "defense"}, {label: "P6", side: "attack"}} {
		b.players = append(b.players, &player{playerRow: p})
	}
	b.worldRows["shots.csv"] = [][]string{
		{"20", "P6", "O9", "10", "0", "1", "0.3", "0", "1.2"}, // ends on P1, through P3
		{"20", "P2", "O8", "10", "3", "1", "5.2", "3", "1"},   // a teammate's shot on P2's spot
	}
	b.worldRows["effects.csv"] = [][]string{{"40", "", "E1", "1", "impact", "5", "2", "0", "", "P6"}}
	b.positions = []posRow{{t: 9, label: "P1"}, {t: 9, label: "P2", x: 5, y: 3}, {t: 9, label: "P3", x: 7}}
	b.healths = []healthRow{
		{t: 9, label: "P1", health: 100}, {t: 20.1, label: "P1", health: 60}, // bullet
		{t: 9, label: "P2", health: 100}, {t: 20.1, label: "P2", health: 70}, // not an enemy shot
		{t: 40.1, label: "P2", health: 40},                                   // impact grenade 1 m away
		{t: 9, label: "P3", health: 100}, {t: 20.1, label: "P3", health: 70}, // the bullet went through
	}
	b.damageCauses()
	var got []string
	for _, h := range b.healths {
		got = append(got, h.cause+"/"+h.by)
	}
	if want := []string{"/", "bullet/P6", "/", "/", "impact_grenade/P6", "/", "bullet/P6"}; !reflect.DeepEqual(got, want) {
		t.Errorf("health causes %v, want %v", got, want)
	}
}

func TestHealCauses(t *testing.T) {
	b := deducedBuilder()
	for _, p := range []playerRow{{label: "P1", side: "attack", operator: "FINKA"}, {label: "P2", side: "attack"}, {label: "P3", side: "attack"},
		{label: "P6", side: "defense", operator: "THUNDERBIRD"}, {label: "P7", side: "defense"}} {
		b.players = append(b.players, &player{playerRow: p})
	}
	b.objectRows = []objectRow{{label: "O1", typeID: 0x532A0CC9B9, owner: "P6"}}
	b.worldRows["object_states.csv"] = [][]string{{"5", "O1", inWorld, "true", "10", "0", "0"}}
	b.positions = []posRow{{t: 1, label: "P1", x: -20}, {t: 1, label: "P2"}, {t: 1, label: "P3", x: 0.5}, {t: 1, label: "P7", x: 11}}
	b.healths = []healthRow{
		{t: 1, label: "P2", health: 100, max: 100}, {t: 1, label: "P3", health: 50, max: 100},
		{t: 10, label: "P2", health: 120, max: 100, state: "overheal"}, {t: 10.02, label: "P3", health: 70, max: 100}, // boost
		{t: 20, label: "P2", health: 0, max: 100, state: "dbno"}, {t: 30, label: "P2", health: 20, max: 100, state: "wounded"}, // P3 revives
		{t: 1, label: "P7", health: 60, max: 100}, {t: 40, label: "P7", health: 80, max: 100}, {t: 40.3, label: "P7", health: 81, max: 100},
		{t: 50, label: "P7", health: 82, max: 100}, // too late for the Kona
	}
	b.healCauses()
	var got []string
	for _, h := range b.healths {
		got = append(got, h.cause+"/"+h.by)
	}
	want := []string{"/", "/", "finka/P1", "finka/P1", "/", "revive/P3", "/", "kona/P6", "kona/P6", "/"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("heal causes %v, want %v", got, want)
	}
}

// Doc's E-HEAL Monitor: the gains of his side while its effect lasts, and the
// revive that gives 100 health.
func TestEHeal(t *testing.T) {
	b := deducedBuilder()
	for _, p := range []playerRow{{label: "P6", side: "defense", operator: "DOC"}, {label: "P7", side: "defense"}, {label: "P8", side: "defense"}, {label: "P1", side: "attack"}} {
		b.players = append(b.players, &player{playerRow: p})
	}
	b.worldRows["effects.csv"] = [][]string{{"5", "6", "E1", "447219121625", "e_heal", "", "", "", "", ""}}
	b.positions = []posRow{{t: 1, label: "P6"}, {t: 1, label: "P7", x: 3, y: 4}, {t: 1, label: "P8", x: 1}, {t: 29, label: "P7", x: 6, y: 8}}
	b.healths = []healthRow{
		{t: 1, label: "P7", health: 60, max: 100}, {t: 1, label: "P1", health: 60, max: 100},
		{t: 5, label: "P7", health: 62, max: 100}, {t: 5.5, label: "P1", health: 62, max: 100},
		{t: 5.5, label: "P7", health: 64, max: 100}, {t: 6, label: "P7", health: 67, max: 100},
		{t: 9, label: "P7", health: 70, max: 100}, // the effect is over
		{t: 20, label: "P7", health: 0, max: 100, state: "dbno"}, {t: 30, label: "P7", health: 100, max: 100},
	}
	b.healCauses()
	b.heals()
	want := []healRow{
		{t: 5, end: 6, player: "P7", source: "doc", by: "P6", from: 60, to: 67, distance: 5, hasDist: true},
		{t: 5.5, end: 5.5, player: "P1", from: 60, to: 62},
		{t: 9, end: 9, player: "P7", from: 67, to: 70},
		{t: 30, end: 30, player: "P7", source: "revive", by: "P6", from: 0, to: 100, revive: true, distance: 10, hasDist: true},
	}
	if !reflect.DeepEqual(b.healRows, want) {
		t.Errorf("heals = %+v", b.healRows)
	}
}

// Skopós takes her other body: not a heal.
func TestBodySwap(t *testing.T) {
	b := deducedBuilder()
	b.players = append(b.players, &player{playerRow: playerRow{label: "P6", side: "defense", operator: "SKOPÓS"}})
	b.worldRows["actions.csv"] = [][]string{{"50.03", "P6", "deploy", "14", "568", "V10 Pantheon Shells"}}
	b.healths = []healthRow{{t: 1, label: "P6", health: 40, max: 100}, {t: 50, label: "P6", health: 100, max: 100}}
	b.healCauses()
	b.heals()
	if b.healths[1].cause != "body_swap" || len(b.healRows) != 0 {
		t.Errorf("swap: %+v, heals %+v", b.healths[1], b.healRows)
	}
}

// A player who leaves gets a dead life state later: not a death. A death with a
// kill after he came back is kept.
func TestLeaverDeath(t *testing.T) {
	b := deducedBuilder()
	b.events = []event{
		{t: 35, kind: "player_left", player: "P3"}, {t: 102, kind: "death", player: "P3"},
		{t: 40, kind: "player_left", player: "P4"}, {t: 90, kind: "kill", player: "P1", target: "P4"}, {t: 90.1, kind: "death", player: "P4"},
	}
	b.dropLeaverDeaths()
	if len(b.events) != 4 {
		t.Fatalf("events = %+v", b.events)
	}
	if got, want := b.outAt(), map[string]float64{"P3": 35, "P4": 90.1}; !reflect.DeepEqual(got, want) {
		t.Errorf("outAt = %v, want %v", got, want)
	}
}

// A replacement takes a place whose flag "left" is already set: when he leaves,
// only the account of the place changes.
func TestReplacementLeaves(t *testing.T) {
	b := combatBuilder()
	b.byAccount = map[uint64]*player{101: b.players[0], 102: b.players[1]}
	frames := make([]rec.FrameTime, 100)
	for i := range frames {
		frames[i] = rec.FrameTime{Frame: uint32(i), Seconds: float64(i) / 10}
	}
	b.r, b.f = &rec.Replay{Container: &rec.Container{LastFrame: 99, FrameTimes: frames}}, &format.File{}
	account := func(tick int, obj, v uint64) format.Op {
		return format.Op{Tick: tick, Obj: obj, Code: format.OpSet, Hash: format.PropAccountID, Val: binary.LittleEndian.AppendUint64(nil, v)}
	}
	left := func(tick int, obj uint64) format.Op {
		return format.Op{Tick: tick, Obj: obj, Code: format.OpSet, Hash: propHasLeft, Val: []byte{1}}
	}
	b.ops = []format.Op{
		account(-1, 1, 101), left(-1, 1), account(-1, 2, 102),
		left(50, 1), account(50, 1, 900), // the replacement leaves
		left(60, 2), account(60, 2, 901), // a player with no flag yet: one event
		account(70, 2, 902), // somebody who never played
	}
	b.statusEvents()
	got := ""
	for _, e := range b.events {
		got += fmt.Sprint(e.kind, e.player, e.t, " ")
	}
	want := fmt.Sprint("player_left", b.players[0].label, 5.0, " ", "player_left", b.players[1].label, 6.0, " ")
	if got != want {
		t.Errorf("events = %q, want %q", got, want)
	}
}

// The timer on screen goes to the defuser's 45 s when it is planted.
func TestPlantClock(t *testing.T) {
	timers := []timerRow{{t: 148.06, seconds: 76}, {t: 149.04, seconds: 75}, {t: 149.69, seconds: 44}, {t: 150.65, seconds: 43}}
	if got := plantClock(timers, 149.686); got != "1:15" {
		t.Errorf("plant clock = %s, want 1:15", got)
	}
	for target, want := range map[string]string{"planted": "1:15", "disabled": "0:44"} {
		if got := eventClock(timers, event{t: 149.7, kind: "defuser", target: target}); got != want {
			t.Errorf("clock of %s = %s, want %s", target, got, want)
		}
	}
	late := []timerRow{{t: 10, seconds: 12}, {t: 11, seconds: 11}, {t: 11.6, seconds: 44}, {t: 11.65, seconds: 44}}
	if got := plantClock(late, 11.65); got != "0:11" {
		t.Errorf("late plant clock = %s, want 0:11", got)
	}
}

func TestObjectEnds(t *testing.T) {
	b := deducedBuilder()
	b.objectRows = []objectRow{
		{label: "O1", kind: "gadget", owner: "P6", end: "20"}, // shot
		{label: "O2", kind: "gadget", owner: "P6", end: "30"}, // frag
		{label: "O3", kind: "gadget", owner: "P6"},            // picked up
		{label: "O4", kind: "gadget", owner: "P6", end: "50"}, // nothing seen
	}
	b.worldRows["object_states.csv"] = [][]string{
		{"5", "O1", inWorld, "true", "0", "0", "1"},
		{"5", "O2", inWorld, "true", "10", "0", "1"},
		{"5", "O3", inWorld, "true", "20", "0", "1"}, {"40", "O3", "reserve", "", "", "", ""},
		{"5", "O4", inWorld, "true", "30", "0", "1"},
	}
	b.worldRows["shots.csv"] = [][]string{{"19.8", "P1", "O9", "5", "0", "1", "0.2", "0", "1"}}
	b.worldRows["effects.csv"] = [][]string{{"29.9", "", "E1", "1", "frag", "12", "0", "1", "", "P2"}}
	b.positions = []posRow{{t: 39, label: "P6", x: 20.5}}
	b.objectEnds()
	var got []string
	for _, o := range b.objectRows {
		got = append(got, o.endCause+"/"+o.endedBy)
	}
	if want := []string{"shot/P1", "frag/P2", "picked_up/P6", "/"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ends %v, want %v", got, want)
	}
}

func TestSelmaStages(t *testing.T) {
	b := deducedBuilder()
	strip := uint64(0x5A6B9CE245)
	b.objectRows = []objectRow{
		{label: "O1", typeID: strip, owner: "P1"},
		{label: "O2", typeID: strip, owner: "P1"}, // 0.53 m lower, 3.9 s later
		{label: "O3", typeID: strip, owner: "P1"}, // another wall
		{label: "O4", typeID: strip, owner: "P2"}, // same place, other owner
	}
	b.worldRows["object_states.csv"] = [][]string{
		{"10", "O1", inWorld, "", "0", "0", "2"},
		{"13.9", "O2", inWorld, "", "0", "0", "1.47"},
		{"14", "O3", inWorld, "", "5", "0", "1.47"},
		{"14", "O4", inWorld, "", "0", "0.01", "1.47"},
	}
	b.selmaStages()
	var got []string
	for _, o := range b.objectRows {
		got = append(got, o.follows)
	}
	if want := []string{"", "O1", "", ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("follows %v, want %v", got, want)
	}
}

func TestDroppedGadgets(t *testing.T) {
	b := deducedBuilder()
	b.objectRows = []objectRow{{label: "O1", kind: "loot"}, {label: "O2", kind: "loot"}, {label: "O3", kind: "drone"}}
	b.worldRows["object_states.csv"] = [][]string{
		{"20.3", "O1", inWorld, "", "1.1", "0", "0"},
		{"20.3", "O2", inWorld, "", "5", "0", "0"}, // nobody died there
		{"20.3", "O3", inWorld, "", "1", "0", "0"},
	}
	b.positions = []posRow{{t: 19.9, label: "P3", x: 1}, {t: 19.9, label: "P7", x: 3}}
	b.events = []event{{t: 20, kind: "death", player: "P3"}, {t: 20.1, kind: "death", player: "P7"}}
	b.droppedGadgets()
	if got := []string{b.objectRows[0].droppedBy, b.objectRows[1].droppedBy, b.objectRows[2].droppedBy}; !reflect.DeepEqual(got, []string{"P3", "", ""}) {
		t.Errorf("dropped_by %v", got)
	}
}

func TestSoundKind(t *testing.T) {
	for _, c := range []struct {
		id   uint64
		cat  uint32
		want string
	}{
		{0x61AC2AD309, 4, "step_walk_run"},
		{0x61AC2AD27D, 4, "crouch"},
		{0x61AC2AD27F, 4, ""}, // same crouch, second sound
		{0x61AC2ACFC3, 4, "lean_back"},
		{0x306A9210, 11, "hurt"},
		{0x306A9210, 4, ""},
		{0x61AC2AD27D, 1, ""},
	} {
		if got := soundKind(strconv.FormatUint(c.id, 10), c.cat); got != c.want {
			t.Errorf("soundKind(%#x, %d) = %q, want %q", c.id, c.cat, got, c.want)
		}
	}
}
