package main

import (
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

func TestDefuserCarriers(t *testing.T) {
	b := deducedBuilder()
	b.events = []event{{t: 30, kind: "death", player: "P2"}, {t: 49.9, kind: "dbno", target: "P3"}}
	site := vec{5, 5, 0}
	b.defuserLog = []defuserUpdate{
		{t: 1, object: "O1", carrier: "P1"},
		{t: 10, object: "O1", detach: true, hasPos: true, pos: vec{1, 2, 3}, flag: true}, // dropped
		{t: 10.5, object: "O1", hasPos: true, pos: vec{1, 2, 2.5}},                       // falls
		{t: 12, object: "O1", hasPos: true},                                              // taken again by P1
		{t: 20, object: "O1", carrier: "P2", detach: true},                               // given to P2
		{t: 30, object: "O1", detach: true, hasPos: true, pos: vec{3, 3, 3}, flag: true}, // P2 dies
		{t: 40, object: "O1", carrier: "P3"},
		{t: 50, object: "O1", detach: true, hasPos: true, pos: vec{4, 4, 4}, flag: true}, // P3 is down
		{t: 55, object: "O1", carrier: "P4"},
		{t: 60, object: "O1", hasPos: true, pos: site},            // a plant starts
		{t: 62, object: "O1", hasPos: true, pos: vec{0, 0, -100}}, // it stops
		{t: 70, object: "O1", hasPos: true, pos: site},            // another one
		{t: 77, object: "O1", detach: true, flag: true},           // planted
		{t: 78, object: "O2", carrier: "P5"},                      // another defuser
	}
	got := b.defuserCarriers()
	if len(got) != 5 {
		t.Fatalf("carries = %+v", got)
	}
	want := [][]string{
		{"1", "10", "P1", "dropped", "1", "2", "3", "1", "2", "2.5"},
		{"12", "20", "P1", "passed", "", "", "", "", "", ""},
		{"20", "30", "P2", "death", "3", "3", "3", "3", "3", "3"},
		{"40", "50", "P3", "dbno", "4", "4", "4", "4", "4", "4"},
		{"55", "77", "P4", "planted", "5", "5", "0", "", "", ""},
	}
	if rows := b.worldRows["defuser_carriers.csv"]; !reflect.DeepEqual(rows, want) {
		t.Errorf("defuser_carriers.csv =\n%v\nwant\n%v", rows, want)
	}
}

func TestDefuserActions(t *testing.T) {
	b := deducedBuilder()
	c := &rec.Container{FirstFrame: 0, LastFrame: 1000}
	for i := uint32(0); i <= 1000; i++ {
		c.FrameTimes = append(c.FrameTimes, rec.FrameTime{Frame: i, Seconds: float64(i) * 0.1})
	}
	b.r = &rec.Replay{Container: c}
	b.byAccount = map[uint64]*player{}
	for i, l := range []string{"P1", "P6"} {
		p := &player{account: uint64(100 + i)}
		p.label = l
		b.players = append(b.players, p)
		b.byAccount[p.account] = p
	}
	acc := func(obj, v uint64) format.Op {
		val := make([]byte, 8)
		binary.LittleEndian.PutUint64(val, v)
		return format.Op{Tick: -1, Obj: obj, Code: format.OpSetObj, Hash: format.PropAccountID, Val: val}
	}
	kind := func(tick int, obj uint64, k uint32) format.Op {
		val := make([]byte, 4)
		binary.LittleEndian.PutUint32(val, k)
		return format.Op{Tick: tick, Obj: obj, Code: format.OpSet, Hash: propInteractionKind, Val: val}
	}
	left := func(tick int, obj uint64, s string) format.Op {
		return format.Op{Tick: tick, Obj: obj, Code: format.OpSet, Hash: propInteractionLeft, Val: []byte(s)}
	}
	b.ops = []format.Op{
		acc(1, 100), acc(2, 101),
		{Tick: 5, Obj: 1, Code: format.OpRefObj, Hash: propInteractionVM, Ref2: 11},
		{Tick: 5, Obj: 2, Code: format.OpRefObj, Hash: propInteractionVM, Ref2: 12},
		// P1 plants and stops with 4.5 s left (the last value comes with the stop)
		kind(100, 11, 0), left(100, 11, "6.980"), left(120, 11, "5.000"), kind(125, 11, 2), left(125, 11, "4.500"),
		// P1 plants to the end
		kind(200, 11, 0), left(200, 11, "7.000"), left(269, 11, "0.020"), kind(270, 11, 2),
		// P6 disables; the round ends before the HUD stops
		kind(400, 12, 1), left(400, 12, "6.950"), left(469, 12, "0.030"),
	}
	b.info.Phases = []phase{{Name: "end", T: 47}}
	b.events = []event{{t: 46.95, kind: "defuser", target: "disabled"}}
	carries := []carry{{t: 1, end: 27.05, player: "P1", how: "planted"}}
	b.defuserLog = []defuserUpdate{{t: 10, object: "O1", hasPos: true, pos: vec{5, 5, 0}}}
	b.defuserActions(carries)
	want := [][]string{
		{"10", "12.5", "P1", "plant", "stopped", "4.5", "5", "5", "0"},
		{"20", "27.05", "P1", "plant", "done", "0.02", "5", "5", "0"},
		{"40", "46.95", "P6", "disable", "done", "0.03", "5", "5", "0"},
	}
	if rows := b.worldRows["defuser_actions.csv"]; !reflect.DeepEqual(rows, want) {
		t.Errorf("defuser_actions.csv =\n%v\nwant\n%v", rows, want)
	}
}

// The round can end before the HUD shows that the defuser is disabled.
func TestMissedDisable(t *testing.T) {
	attempts := []*attempt{{t: 30, last: 32, kind: 1, left: 5}, {t: 40, last: 46.9, kind: 1, left: 0.046}}
	planted := event{t: 20, kind: "defuser", target: "planted"}
	defense, attack := 1, 0
	for _, c := range []struct {
		name     string
		winner   int
		events   []event
		attempts []*attempt
		want     bool
	}{
		{"missed", defense, []event{planted}, attempts, true},
		{"attack won", attack, []event{planted}, attempts, false},
		{"no plant", defense, nil, attempts, false},
		{"already there", defense, []event{planted, {t: 46.9, kind: "defuser", target: "disabled"}}, attempts, false},
		{"stopped far from the end", defense, []event{planted}, attempts[:1], false},
	} {
		b := combatBuilder()
		b.players[2].side, b.players[3].side = "defense", "defense"
		b.info.WinnerTeam = &c.winner
		b.events = c.events
		at, ok := b.missedDisable(c.attempts, 47)
		if ok != c.want || ok && at != 46.9 {
			t.Errorf("%s: %v %v", c.name, at, ok)
		}
	}
}
