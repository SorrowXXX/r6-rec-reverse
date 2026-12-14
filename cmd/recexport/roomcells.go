package main

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
)

// The room at each place of the maps played in Y11S1 and Y11S2, where the game
// writes the room of each player (H-1900). It gives the room in the files that
// have no name, Y11S3 and later (H-1904). Built by scripts/room_cells.py.

//go:embed room_cells.txt
var roomCellsTxt string

// Sizes of the cells in metres, and the distance of the search around a place
// that no player visited.
const (
	roomCell, roomFineCell, roomCellHeight = 1.0, 0.5, 1.5
	roomSearch                             = 2 // cells of 1 m
)

type roomKey struct{ z, y, x int }

type roomMap struct{ coarse, fine map[roomKey]string }

var roomMaps = sync.OnceValue(func() map[string]*roomMap {
	m, err := parseRoomCells(roomCellsTxt)
	if err != nil {
		panic("room_cells.txt: " + err.Error())
	}
	return m
})

func parseRoomCells(txt string) (map[string]*roomMap, error) {
	maps := map[string]*roomMap{}
	var m *roomMap
	var rooms []string
	for i, l := range strings.Split(txt, "\n") {
		word, rest, _ := strings.Cut(l, " ")
		switch {
		case l == "" || word == "#":
		case word == "map":
			m, rooms = &roomMap{map[roomKey]string{}, map[roomKey]string{}}, nil
			maps[rest] = m
		case word == "room" && m != nil:
			rooms = append(rooms, rest)
		case (word == "c" || word == "f") && m != nil:
			cells := m.coarse
			if word == "f" {
				cells = m.fine
			}
			if err := readRoomLine(cells, rooms, strings.Fields(rest)); err != nil {
				return nil, fmt.Errorf("line %d: %w", i+1, err)
			}
		default:
			return nil, fmt.Errorf("line %d: unknown word %q", i+1, word)
		}
	}
	return maps, nil
}

// readRoomLine reads "<z> <y> <x>:<room>[*<cells>]...".
func readRoomLine(cells map[roomKey]string, rooms, f []string) error {
	if len(f) < 3 {
		return fmt.Errorf("%d fields", len(f))
	}
	z, errZ := strconv.Atoi(f[0])
	y, errY := strconv.Atoi(f[1])
	if errZ != nil || errY != nil {
		return fmt.Errorf("bad place %q %q", f[0], f[1])
	}
	for _, run := range f[2:] {
		at, what, _ := strings.Cut(run, ":")
		room, count, many := strings.Cut(what, "*")
		x, errX := strconv.Atoi(at)
		id, errID := strconv.Atoi(room)
		n := 1
		var errN error
		if many {
			n, errN = strconv.Atoi(count)
		}
		if errX != nil || errID != nil || errN != nil || id < 0 || id >= len(rooms) {
			return fmt.Errorf("bad cells %q", run)
		}
		for i := range n {
			cells[roomKey{z, y, x + i}] = rooms[id]
		}
	}
	return nil
}

// at is the room at a place: the one of its cell, else of the nearest cell at the
// same height within roomSearch. "" if there is none.
func (m *roomMap) at(x, y, z float64) string {
	key := func(size float64) roomKey {
		return roomKey{int(math.Floor(z / roomCellHeight)), int(math.Floor(y / size)), int(math.Floor(x / size))}
	}
	if r := m.fine[key(roomFineCell)]; r != "" {
		return r
	}
	c := key(roomCell)
	if r := m.coarse[c]; r != "" {
		return r
	}
	best, room := math.Inf(1), ""
	for dy := -roomSearch; dy <= roomSearch; dy++ {
		for dx := -roomSearch; dx <= roomSearch; dx++ {
			k := roomKey{c.z, c.y + dy, c.x + dx}
			if r := m.coarse[k]; r != "" {
				if d := math.Hypot(float64(k.x)+0.5-x, float64(k.y)+0.5-y); d < best {
					best, room = d, r
				}
			}
		}
	}
	return room
}

// deduceRooms gives their room to the positions of a file with no room name, from
// the place alone (H-1904). Like the names of the game, it is empty after the death.
func (b *builder) deduceRooms() {
	m := roomMaps()[b.info.Map]
	if m == nil {
		b.warn("no room names in this file (only Y11S1 and Y11S2 replays are known to have them), and no room table for this map: the room columns are empty")
		return
	}
	death := map[string]float64{}
	for _, e := range b.events {
		if e.kind == "death" {
			death[e.player] = e.t
		}
	}
	b.rooms = roomLog{}
	for _, p := range b.positions {
		room := ""
		if t, dead := death[p.label]; !dead || p.t <= t {
			room = m.at(p.x, p.y, p.z)
		}
		if l := b.rooms[p.label]; len(l) == 0 || l[len(l)-1].room != room {
			b.rooms[p.label] = append(l, roomChange{p.t, room})
		}
	}
	b.info.Confidence["positions.room"] = deduced
	b.warn("no room names in this file: the room columns are deduced from the positions")
}
