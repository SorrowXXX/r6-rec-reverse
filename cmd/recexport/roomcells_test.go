package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

func TestRoomMap(t *testing.T) {
	maps, err := parseRoomCells("# comment\nmap M\nroom 1F  Bar\nroom EXT Garden\nc 0 -2 -3:0*2 -1:1\nf 0 -3 -3:1\nmap N\nroom 2F Office\nc 1 0 0:0\n")
	if err != nil {
		t.Fatal(err)
	}
	m := maps["M"]
	if len(maps) != 2 || len(m.coarse) != 3 || len(m.fine) != 1 {
		t.Fatalf("maps = %+v", maps)
	}
	for _, c := range []struct {
		x, y, z float64
		want    string
	}{
		{-2.9, -1.9, 0, "1F  Bar"}, // first cell, the name as the game writes it
		{-0.1, -1.1, 1.49, "EXT Garden"},
		{-1.2, -1.2, 0.5, "EXT Garden"}, // the 0.5 m cell wins
		{-1.2, -1.9, 0.5, "1F  Bar"},    // same 1 m cell, other 0.5 m cell
		{1.5, -1.5, 0, "EXT Garden"},    // 2 cells away
		{2.5, -1.5, 0, ""},              // 3 cells away
		{-0.1, -1.1, 1.5, ""},           // the floor above
		{-0.1, -1.1, -0.1, ""},          // the floor below
	} {
		if got := m.at(c.x, c.y, c.z); got != c.want {
			t.Errorf("room at %v %v %v = %q, want %q", c.x, c.y, c.z, got, c.want)
		}
	}
	for _, bad := range []string{"c 0 0 0:0", "map M\nroom A\nc 0 0 0:1", "map M\nroom A\nc 0 0", "map M\nroom A\nc 0 z 0:0", "map M\nroom A\nc 0 0 0:0*z", "what"} {
		if _, err := parseRoomCells(bad); err == nil {
			t.Errorf("%q is read without an error", bad)
		}
	}
}

// Every map of the embedded table is a known map, with rooms and cells.
func TestRoomCellsFile(t *testing.T) {
	known := map[string]bool{}
	for _, n := range format.Worlds {
		known[n] = true
	}
	if len(roomMaps()) != 10 {
		t.Errorf("%d maps, want 10", len(roomMaps()))
	}
	for n, m := range roomMaps() {
		rooms := map[string]bool{}
		for _, r := range m.coarse {
			rooms[r] = true
		}
		if !known[n] || len(m.coarse) < 4000 || len(rooms) < 40 || rooms[""] {
			t.Errorf("%s: known %v, %d cells, %d rooms", n, known[n], len(m.coarse), len(rooms))
		}
	}
}

func TestDeduceRooms(t *testing.T) {
	m := roomMaps()["BankY10"]
	var x, y, z float64
	for k, r := range m.coarse {
		if r == "1F Lobby" && m.at(float64(k.x)+0.5, float64(k.y)+0.5, (float64(k.z)+0.5)*roomCellHeight) == r {
			x, y, z = float64(k.x)+0.5, float64(k.y)+0.5, (float64(k.z)+0.5)*roomCellHeight
			break
		}
	}
	b := deducedBuilder()
	b.info.Map = "BankY10"
	b.events = []event{{t: 3, kind: "death", player: "P1"}}
	b.positions = []posRow{{t: 1, label: "P1", x: x, y: y, z: z}, {t: 1, label: "P2", x: 1e6}, {t: 2, label: "P1", x: x, y: y, z: z}, {t: 4, label: "P1", x: x, y: y, z: z}}
	b.deduceRooms()
	if want := (roomLog{"P1": {{1, "1F Lobby"}, {4, ""}}, "P2": {{1, ""}}}); !reflect.DeepEqual(b.rooms, want) {
		t.Errorf("rooms = %v, want %v", b.rooms, want)
	}
	if b.info.Confidence["positions.room"] != deduced || !strings.Contains(strings.Join(b.info.Warnings, "\n"), "deduced from the positions") {
		t.Errorf("confidence %v, warnings %v", b.info.Confidence, b.info.Warnings)
	}

	b = deducedBuilder()
	b.info.Map = "Villa" // no table
	b.deduceRooms()
	if b.rooms != nil || b.info.Confidence["positions.room"] != "" || !strings.Contains(strings.Join(b.info.Warnings, "\n"), "no room table for this map") {
		t.Errorf("Villa: rooms %v, confidence %v, warnings %v", b.rooms, b.info.Confidence, b.info.Warnings)
	}
}
