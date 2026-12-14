package main

import (
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// clockContainer gives a time to ticks 0 to 999: 0.05 s each.
func clockContainer() *rec.Replay {
	c := &rec.Container{LastFrame: 999}
	for i := uint32(0); i < 1000; i++ {
		c.FrameTimes = append(c.FrameTimes, rec.FrameTime{Frame: i, Seconds: float64(i) * 0.05})
	}
	return &rec.Replay{Container: c}
}

// A player who comes back has a new scoreboard object that starts at 0, and a
// score can be negative (H-1916).
func TestScoreboardAfterReturn(t *testing.T) {
	b := combatBuilder()
	b.r = clockContainer()
	b.byAccount = map[uint64]*player{7: b.players[0]}
	u32 := func(v int32) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(v)) }
	score := func(tick int, obj uint64, v int32) format.Op {
		return format.Op{Tick: tick, Obj: obj, Code: format.OpSet, Hash: propMatchScore, Val: u32(v)}
	}
	b.ops = []format.Op{
		{Tick: -1, Obj: 1, Code: format.OpSet, Hash: format.PropAccountID, Val: binary.LittleEndian.AppendUint64(nil, 7)},
		{Tick: -1, Obj: 1, Code: format.OpRef, Hash: format.PropPlayerStatsVM, Ref2: 10},
		score(-1, 10, 50), score(100, 10, 60),
		{Tick: 200, Obj: 1, Code: format.OpRef, Hash: format.PropPlayerStatsVM, Ref2: 11},
		score(200, 11, 0), score(202, 11, 60), score(300, 11, -40),
	}
	b.scoreboard()
	b.scoreChanges()
	if p := b.players[0]; p.scoreboard[0] != "-40" || p.scoreboard[4] != "-90" {
		t.Errorf("scoreboard = %q", p.scoreboard)
	}
	var got []int64
	for _, s := range b.scoreRows {
		got = append(got, s.change)
	}
	if !reflect.DeepEqual(got, []int64{10, -100}) {
		t.Errorf("changes = %v", got)
	}
}

// A cancelled round writes dead, then alive, with the health unchanged (H-1917).
func TestDropReset(t *testing.T) {
	b := combatBuilder()
	b.r = clockContainer()
	alive := format.LifeSample{Tick: 10, Health: 110, MaxHealth: 110, State: format.LifeAlive}
	dead, again := alive, alive
	dead.Tick, dead.State, again.Tick = 50, format.LifeDead, 51
	evs := []format.LifeEvent{{Tick: 50, State: format.LifeDead}}
	if s, e := b.dropReset([]format.LifeSample{alive, dead, again}, append([]format.LifeEvent(nil), evs...)); len(s) != 1 || len(e) != 0 {
		t.Errorf("cancelled round: %+v %+v", s, e)
	}
	if s, e := b.dropReset([]format.LifeSample{alive, dead}, evs); len(s) != 2 || len(e) != 1 {
		t.Errorf("real death: %+v %+v", s, e)
	}
}

// A weapon loaded one shell at a time fires during its reload (H-1913).
func TestBulletsFiredDuringReload(t *testing.T) {
	shot := func(at string) []string {
		return []string{at, "P1", "O1", "", "", "", "", "", "", "", "", "", "", "", "", "primary_weapon"}
	}
	r := &round{worldRows: map[string][][]string{
		"inventory.csv": {
			{"1", "P1", "primary_weapon", "3", "20", "7"},
			{"2", "P1", "primary_weapon", "4", "19", "7"},
			{"2.5", "P1", "primary_weapon", "3", "19", "7"}, // a shot
			{"3", "P1", "primary_weapon", "2", "19", "7"},   // no shot
		},
		"reloads.csv": {{"1.5", "4", "P1", "primary_weapon"}},
		"shots.csv":   {shot("2.45")},
	}}
	if got := r.bulletsFired()["P1"]; got != 1 {
		t.Errorf("bullets = %d, want 1", got)
	}
}

// The shots of a gadget mounted under the rifle are not shots of the rifle (H-1914).
func TestRifleGadgetShots(t *testing.T) {
	b := combatBuilder()
	b.players[0].loadout = [4]string{"11", "", "33", ""}
	b.players[0].loadoutNames = [4]string{"C8-SFW", "", "Skeleton Key", ""}
	shot := func(at string) []string {
		return []string{at, "P1", "O1", "", "", "", "", "", "", "", "", "", "", "11", "C8-SFW", "primary_weapon"}
	}
	b.worldRows["shots.csv"] = [][]string{shot("1"), shot("2"), shot("2.3")}
	b.worldRows["inventory.csv"] = [][]string{
		{"0", "P1", "primary_gadget", "31", "", "31"}, {"2.04", "P1", "primary_gadget", "30", "", "31"}}
	b.rifleGadgetShots()
	var got []string
	for _, r := range b.worldRows["shots.csv"] {
		got = append(got, r[shotWeaponID]+" "+r[shotWeapon]+" "+r[shotSlot])
	}
	want := []string{"11 C8-SFW primary_weapon", "33 Skeleton Key primary_gadget", "11 C8-SFW primary_weapon"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("shots = %q", got)
	}
}

// Two kills at once raise the scoreboard by 2 in one change (H-1915).
func TestCreditOfTwoKills(t *testing.T) {
	b := combatBuilder()
	b.events = []event{{t: 10, kind: "kill", player: "P1", target: "P3"}, {t: 10, kind: "kill", player: "P1", target: "P4"}}
	b.scoreRows = []scoreRow{{t: 10, player: "P1", stat: "kills", value: 2, change: 2}}
	b.killDetails()
	if len(b.killRows) != 2 || b.killRows[0].credited != "P1" || b.killRows[1].credited != "P1" {
		t.Errorf("kill details = %+v", b.killRows)
	}
}

// The file has no impact for some hits: the line of fire gives the shooter (H-1918).
func TestDamageWithoutImpact(t *testing.T) {
	b := combatBuilder()
	b.healths = []healthRow{
		{t: 1, label: "P3", health: 100, max: 100, state: "alive"},
		{t: 5, label: "P3", health: 60, max: 100, state: "alive"},
		{t: 9, label: "P3", health: 50, max: 100, state: "alive"}, // an explosion
	}
	b.positions = []posRow{{t: 0, label: "P3", x: 10, y: 0, z: 0}}
	b.hitWords = map[string][]hitSample{"P3": {
		{t: 5.02, has: true, hit: format.HitInfo{DamageType: 0, HitSide: 1, HitZone: 8}},
		{t: 9.02, has: true, hit: format.HitInfo{DamageType: 9, HitSide: 6, HitZone: 8}},
	}}
	b.worldRows["shots.csv"] = [][]string{
		{"4.98", "P1", "O1", "0", "0", "1.4", "9.5", "0.2", "1.4"}, // stops just before the body
		{"4.99", "P2", "O2", "0", "0", "1.4", "0", "20", "1.4"},    // elsewhere
		{"9", "P1", "O1", "0", "0", "1.4", "9.5", "0.2", "1.4"},
	}
	b.damages()
	if len(b.damageRows) != 1 || b.damageRows[0].player != "P1" || b.damageRows[0].damage != 40 {
		t.Fatalf("damage = %+v", b.damageRows)
	}
	if got := b.damageRows[0].at.place(); !reflect.DeepEqual(got, []string{"", "", ""}) {
		t.Errorf("place = %q, want empty", got)
	}
}

// Timeline of Y11S1 and Y11S2 names nobody for a plant (H-1920).
func TestNameDefuser(t *testing.T) {
	b := combatBuilder()
	b.events = []event{{t: 57, kind: "defuser", target: "planted"}, {t: 90, kind: "defuser", player: "P3", target: "disabled"}}
	b.nameDefuser("planted", "P1", 57.1)
	b.nameDefuser("disabled", "P4", 90)
	if b.events[0].player != "P1" || b.events[1].player != "P3" {
		t.Errorf("events = %+v", b.events)
	}
}
