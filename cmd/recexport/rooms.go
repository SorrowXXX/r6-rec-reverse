package main

import "github.com/SorrowXXX/r6-rec-reverse/format"

// propLocation links a PlayerViewModel to the LocationViewModel of its body
// (H-1900). An ObservationalToolsViewModel has the same property: that one is the
// room of the drone or camera in use (H-1901), and is not read here.
const propLocation uint32 = 0xA7E8EB9D

type roomChange struct {
	t    float64
	room string
}

// roomLog holds the rooms of each player, in order of time.
type roomLog map[string][]roomChange

// at is the room of a player at t, "" if unknown.
func (l roomLog) at(label string, t float64) string {
	room := ""
	for _, c := range l[label] {
		if c.t > t {
			break
		}
		room = c.room
	}
	return room
}

// readRooms reads the room of each player, as the game names it ("1F Bar", "EXT
// Garden"). Each change writes LocationName three times: a string id that is always
// FF, the name as element 0 of an array, and an element 1 that is always 0. Y11S3
// and Y11S4 replays have no name there.
func (b *builder) readRooms() {
	account := map[uint64]uint64{}
	link := map[uint64]uint64{} // LocationViewModel -> PlayerViewModel
	for i := range b.ops {
		op := &b.ops[i]
		switch {
		case op.IsSet() && op.Hash == format.PropAccountID && account[op.Obj] == 0:
			account[op.Obj], _ = op.U64()
		case op.IsRef() && op.Hash == propLocation && op.Ref2 != 0:
			link[op.Ref2] = op.Obj
		}
	}
	b.rooms = roomLog{}
	for i := range b.ops {
		op := &b.ops[i]
		if op.Code != format.OpArraySet || op.Hash != propLocationName || op.Idx != 0 {
			continue
		}
		p := b.byAccount[account[link[op.Obj]]]
		if p == nil {
			continue
		}
		if t, ok := b.seconds(op.Tick); ok {
			b.rooms[p.label] = append(b.rooms[p.label], roomChange{t, string(op.Val)})
		}
	}
	for _, l := range b.rooms {
		for _, c := range l {
			if c.room != "" {
				b.info.Confidence["positions.room"] = probable // H-1900
				return
			}
		}
	}
	b.rooms = nil
	b.warn("no room names in this file (only Y11S1 and Y11S2 replays are known to have them): the room columns are empty")
}
