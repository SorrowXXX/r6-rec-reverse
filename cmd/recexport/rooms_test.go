package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

func TestReadRooms(t *testing.T) {
	const vm, body, tool, toolRoom = 1, 2, 3, 4
	name := func(tick int, obj uint64, idx uint32, v string) format.Op {
		return format.Op{Tick: tick, Obj: obj, Code: format.OpArraySet, Hash: propLocationName, Idx: idx, Val: []byte(v)}
	}
	links := []format.Op{
		{Tick: -1, Obj: vm, Code: format.OpSetObj, Hash: format.PropAccountID, Val: u64s(nil, 77)},
		{Tick: -1, Obj: vm, Code: format.OpRefObj, Hash: propLocation, Ref2: body},
		{Tick: -1, Obj: tool, Code: format.OpRefObj, Hash: propLocation, Ref2: toolRoom},
	}
	c := &rec.Container{}
	for i := uint32(0); i <= 100; i++ {
		c.FrameTimes = append(c.FrameTimes, rec.FrameTime{Frame: i, Seconds: float64(i) / 10})
	}
	build := func(ops ...format.Op) *builder {
		b := &builder{round: &round{}, r: &rec.Replay{Container: c}, ops: append(links[:len(links):len(links)], ops...),
			byAccount: map[uint64]*player{77: {playerRow: playerRow{label: "P1"}}}}
		b.info.Confidence = map[string]string{}
		b.readRooms()
		return b
	}

	b := build(name(-1, body, 0, ""), name(10, body, 0, "1F Bar"), name(10, body, 1, "\x00"),
		name(15, toolRoom, 0, "B Garage"), // the room of his drone, not his
		name(20, body, 0, "EXT Garden"), name(30, body, 0, ""))
	if want := (roomLog{"P1": {{0, ""}, {1, "1F Bar"}, {2, "EXT Garden"}, {3, ""}}}); !reflect.DeepEqual(b.rooms, want) {
		t.Errorf("rooms = %v, want %v", b.rooms, want)
	}
	for at, want := range map[float64]string{0.5: "", 1: "1F Bar", 1.6: "1F Bar", 2.5: "EXT Garden", 9: ""} {
		if got := b.rooms.at("P1", at); got != want {
			t.Errorf("room at %v = %q, want %q", at, got, want)
		}
	}
	if b.rooms.at("P2", 5) != "" || b.info.Confidence["positions.room"] != probable || len(b.info.Warnings) != 0 {
		t.Errorf("confidence %v, warnings %v", b.info.Confidence, b.info.Warnings)
	}

	// Y11S3 and Y11S4: the objects are there, with no name.
	b = build(name(-1, body, 0, ""))
	if b.rooms.at("P1", 5) != "" || b.info.Confidence["positions.room"] != "" || !strings.Contains(strings.Join(b.info.Warnings, "\n"), "no room names") {
		t.Errorf("no name: rooms %v, confidence %v, warnings %v", b.rooms, b.info.Confidence, b.info.Warnings)
	}
}
