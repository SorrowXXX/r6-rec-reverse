package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

func combatBuilder() *builder {
	b := &builder{round: &round{}, players: []*player{{}, {}, {}, {}}}
	for i, p := range b.players {
		p.label = []string{"P1", "P2", "P3", "P4"}[i]
		p.team = []string{"0", "0", "1", "1"}[i]
	}
	b.info.Confidence = map[string]string{}
	b.worldRows = map[string][][]string{}
	return b
}

func TestDamages(t *testing.T) {
	b := combatBuilder()
	b.healths = []healthRow{
		{t: 1, label: "P3", health: 100, max: 100, state: "alive"},
		{t: 10, label: "P3", health: 70, max: 100, state: "wounded"},
		{t: 12, label: "P3", health: 55, max: 100, state: "wounded", cause: "gas"}, // another cause
		{t: 14, label: "P3", health: 40, max: 100, state: "wounded"},               // no impact
		{t: 20, label: "P3", health: 0, max: 100, state: "dead"},
	}
	b.worldRows["impacts.csv"] = [][]string{{"10.02", "5", "0", "1", "P3"}, {"20.1", "5", "3", "1", "P3"}}
	b.worldRows["shots.csv"] = [][]string{
		{"9.98", "P3", "O1", "0", "0", "1", "10", "0", "1"}, // the player hit himself: not the shooter
		{"9.99", "P1", "O2", "0", "0.2", "1", "10", "0.2", "1"},
		{"20.0", "P2", "O3", "0", "9", "1", "10", "9", "1"}, // 6 m from the impact
	}
	b.damages()
	want := []damageRow{{t: 10, player: "P1", target: "P3", damage: 30, health: 70, at: vec{5, 0, 1}, weapon: "O2"}}
	if !reflect.DeepEqual(b.damageRows, want) {
		t.Errorf("damage = %+v", b.damageRows)
	}
	if b.info.Confidence["damage"] != deduced {
		t.Error("damage must be deduced")
	}
}

func TestTrades(t *testing.T) {
	b := combatBuilder()
	b.events = []event{
		{t: 10, kind: "kill", player: "P3", target: "P1"},
		{t: 13, kind: "kill", player: "P2", target: "P3"}, // trade for P1, 3 s later
		{t: 20, kind: "kill", player: "P4", target: "P2"},
		{t: 26, kind: "kill", player: "P1", target: "P4"}, // 6 s later: not a trade
		{t: 27, kind: "kill", player: "P4", target: "P3"}, // team kill: left out
	}
	b.trades()
	if want := []tradeRow{{13, "P2", "P3", "P1", 3}}; !reflect.DeepEqual(b.tradeRows, want) {
		t.Errorf("trades = %+v", b.tradeRows)
	}
}

func TestWoundsAndKillDetails(t *testing.T) {
	b := combatBuilder()
	b.players[0].loadoutNames = [4]string{"R4-C", "P12", "", ""}
	chest := format.HitInfo{DamageType: 0, HitSide: 1, HitZone: 8}
	arm := format.HitInfo{DamageType: 0, HitSide: 3, HitZone: 3}
	b.hitWords = map[string][]hitSample{"P3": {
		{t: 9.9, hit: chest, has: true},
		{t: 15.05, hit: arm, has: true},
		{t: 20, hit: arm, has: true, dead: true, death: format.DeathReaction{HitSide: 2, HitZone: 17}},
	}}
	b.healths = []healthRow{
		{t: 1, label: "P3", health: 100, state: "alive"},
		{t: 10, label: "P3", health: 70, state: "alive"},   // chest, changed 0.1 s before
		{t: 11, label: "P3", health: 40, state: "alive"},   // no change: same as the last hit
		{t: 15, label: "P3", health: 20, state: "wounded"}, // arm
		{t: 20, label: "P3", health: 0, state: "wounded"},  // the kill
		{t: 20.04, label: "P3", health: 0, state: "dead"},
	}
	b.events = []event{
		{t: 20, kind: "kill", player: "P1", target: "P3", weapon: "R4-C"},
		{t: 20.04, kind: "death", player: "P3"},
	}
	b.scoreRows = []scoreRow{{t: 20.01, player: "P1", stat: "kills", value: 1, change: 1}}
	b.worldRows["posture.csv"] = [][]string{{"19", "P3", "standing", "0", "false", "idle", "rappel"}}
	b.losses()
	b.wounds()
	got := []string{}
	for _, w := range b.woundRows {
		got = append(got, w.player+" "+strings.Join(w.hit, "/")+" "+w.words+" "+w.by)
	}
	want := []string{"P3 8/upper_torso/front/ar new ", "P3 8/upper_torso/front/ar same ", "P3 3/right_arm/left/ar new ", "P3 17/head/back/ar death P1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wounds = %q", got)
	}
	b.killDetails()
	if len(b.killRows) != 1 {
		t.Fatalf("kill details = %+v", b.killRows)
	}
	k := b.killRows[0]
	if k.slot != "primary" || k.credited != "P1" || k.hit[1] != "head" || k.words != "death" || k.victimRappel != "true" || k.killerRappel != "" {
		t.Errorf("kill detail = %+v", k)
	}
}

// The author of a loss: the killer, then the shooter of damage.csv, then the one
// health.csv deduces. players.csv counts as dealt what the other team lost only.
func TestLossesAndTotals(t *testing.T) {
	b := combatBuilder()
	b.healths = []healthRow{
		{t: 1, label: "P3", health: 120, max: 100, state: "overheal"},
		{t: 2, label: "P3", health: 119, max: 100, state: "overheal", cause: "overheal"},
		{t: 10, label: "P3", health: 89, max: 100, state: "alive", cause: "gas", by: "P2"},
		{t: 12, label: "P3", health: 69, max: 100, state: "alive", cause: "bullet", by: "P1"}, // no impact in the file
		{t: 14, label: "P3", health: 59, max: 100, state: "alive"},                            // shot of damage.csv
		{t: 16, label: "P3", health: 54, max: 100, state: "alive", cause: "fire", by: "P4"},   // his teammate
		{t: 18, label: "P3", health: 44, max: 100, state: "alive", cause: "frag", by: "P3"},   // himself
		{t: 19, label: "P3", health: 40, max: 100, state: "alive"},                            // unknown
		{t: 20, label: "P3", health: 0, max: 100, state: "wounded", cause: "bullet", by: "P2"},
		{t: 1, label: "P4", health: 100, max: 100, state: "alive"},
		{t: 60, label: "P4", health: 0, max: 0, state: "dead"}, // he left at 30
		// killed with 80 left: the file keeps the health before the shot
		{t: 1, label: "P2", health: 100, max: 100, state: "alive"},
		{t: 5, label: "P2", health: 80, max: 100, state: "alive"},
		{t: 25, label: "P2", health: 80, max: 100, state: "dead"},
		{t: 25.1, label: "P2", health: 80, max: 110, state: "dead"},
		// the same, with the 0 just after
		{t: 1, label: "P1", health: 100, max: 100, state: "alive"},
		{t: 26, label: "P1", health: 100, max: 100, state: "dead"},
		{t: 26.04, label: "P1", health: 0, max: 100, state: "dead"},
	}
	b.damageRows = []damageRow{{t: 14, player: "P1", target: "P3", damage: 10, health: 59}}
	b.events = []event{{t: 20.1, kind: "kill", player: "P1", target: "P3"}, {t: 20.1, kind: "death", player: "P3"},
		{t: 25, kind: "kill", player: "P4", target: "P2"}, {t: 25, kind: "death", player: "P2"},
		{t: 26, kind: "kill", player: "P4", target: "P1"}, {t: 26, kind: "death", player: "P1"}, {t: 30, kind: "player_left", player: "P4"}}
	b.losses()
	got := ""
	for _, l := range b.lossRows {
		got += fmt.Sprintf("%s-%d ", l.by, l.damage)
	}
	if want := "-1 -20 P2-30 P1-20 P1-10 P4-5 P3-10 -4 P1-40 P4-80 P4-100 "; got != want {
		t.Errorf("losses = %q, want %q", got, want)
	}
	b.players[3].loadoutNames = [4]string{"MP5", "P12", "", ""}
	for i := range b.events {
		if e := &b.events[i]; e.kind == "kill" && e.player == "P4" {
			e.weapon = "MP5"
		}
	}
	b.killDetails()
	for _, p := range b.players {
		b.round.players = append(b.round.players, p.playerRow)
	}
	s := newSummary()
	s.add(1, 1, "f", b.round)
	want := map[string][3]string{"P1": {"3", "70", "100"}, "P2": {"0", "30", "100"}, "P3": {"0", "0", "119"}, "P4": {"2", "180", "0"}}
	for _, r := range s.players[1:] {
		if g := [3]string{r[12], r[13], r[14]}; g != want[r[2]] {
			t.Errorf("%s: hits, dealt, taken = %v, want %v", r[2], g, want[r[2]])
		}
	}
}

// damage.csv of all rounds has each loss with an author, its cause and its weapon,
// without the wear of a boost (H-1936).
func TestSummaryDamage(t *testing.T) {
	b := combatBuilder()
	shot := func(t, by, weapon string) []string {
		r := make([]string, shotSlot+1)
		r[0], r[1], r[shotWeapon], r[shotSlot] = t, by, weapon, "primary_weapon"
		return r
	}
	b.worldRows["shots.csv"] = [][]string{shot("11.7", "P1", "P12"), shot("11.9", "P1", "R4-C"), shot("12.2", "P1", "P12"), shot("12", "P2", "MP5")}
	b.healths = []healthRow{
		{t: 1, label: "P3", health: 120, max: 100, state: "overheal"},
		{t: 2, label: "P3", health: 100, max: 100, state: "overheal", cause: "overheal", by: "P3"},
		{t: 10, label: "P3", health: 90, max: 100, state: "alive", cause: "gas", by: "P2"},
		{t: 12, label: "P3", health: 70, max: 100, state: "alive", cause: "bullet", by: "P1"},
		{t: 14, label: "P3", health: 60, max: 100, state: "alive"}, // unknown
	}
	b.losses()
	b.wounds()
	s := newSummary()
	s.add(1, 1, "f", b.round)
	got := []string{}
	for _, r := range s.damage[1:] {
		got = append(got, strings.Join([]string{r[2], r[4], r[5], r[6], r[7], r[11], r[12]}, " "))
	}
	if want := []string{"10 P2 P3 10 90 gas ", "12 P1 P3 20 70 bullet R4-C"}; !reflect.DeepEqual(got, want) {
		t.Errorf("damage = %q, want %q", got, want)
	}
}

func TestDownEnds(t *testing.T) {
	b := combatBuilder()
	b.events = []event{
		{t: 10, kind: "dbno", target: "P3"},               // finished by P2, downed by P1 (scoreboard)
		{t: 12, kind: "kill", player: "P2", target: "P3"}, // the feed names the finisher
		{t: 12, kind: "death", player: "P3"},
		{t: 20, kind: "dbno", player: "P3", target: "P1"},
		{t: 25, kind: "revive", player: "P2", target: "P1"},
		{t: 30, kind: "dbno", player: "P1", target: "P4"},
	}
	b.killRows = []killDetail{{t: 12, player: "P2", target: "P3", credited: "P1"}}
	b.downEnds()
	got := []string{}
	for _, d := range b.downRows {
		got = append(got, strings.Join([]string{d.player, d.target, d.source, d.end, d.finishedBy, d.revivedBy, d.credited}, " "))
	}
	want := []string{"P1 P3 scoreboard finished P2  P1", "P3 P1 timeline revived  P2 ", "P1 P4 timeline round_end   "}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("downs = %q", got)
	}
}

func TestClutches(t *testing.T) {
	b := combatBuilder()
	w := 1
	b.info.WinnerTeam = &w
	b.events = []event{
		{t: 10, kind: "death", player: "P4"}, // team 1: P3 left alone against 2
		{t: 20, kind: "death", player: "P1"}, // team 0: P2 alone against 1
	}
	b.clutches()
	want := []clutchRow{{10, "P3", 2, "true"}, {20, "P2", 1, "false"}}
	if !reflect.DeepEqual(b.clutchRows, want) {
		t.Errorf("clutches = %+v", b.clutchRows)
	}
}
