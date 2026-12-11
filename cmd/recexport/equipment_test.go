package main

import (
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

func TestFixLoadout(t *testing.T) {
	bb := &player{playerRow: playerRow{operator: "BLACKBEARD",
		loadout: [4]string{"", "1", "2", "3"}, loadoutNames: [4]string{"", "MK17 CQB", "H.U.L.L.", "SHEET CHARGE"},
		loadoutLevels: [4]string{"", "list", "deduced", "list"}}}
	bb.fixLoadout()
	if bb.loadout != [4]string{"1", "", "2", "3"} || bb.loadoutNames != [4]string{"MK17 CQB", "", "H.U.L.L.", "Breach Charge"} ||
		bb.loadoutLevels[0] != "list" || bb.slotName("secondary_weapon") != "primary_weapon" {
		t.Errorf("Blackbeard: %+v", bb.playerRow)
	}
	mo := &player{playerRow: playerRow{operator: "MONTAGNE",
		loadout: [4]string{"", "4", "5", ""}, loadoutNames: [4]string{"", "P9", "EXTENDABLE SHIELD", ""}, loadoutLevels: [4]string{"", "list", "list", ""}}}
	mo.fixLoadout()
	if mo.loadout[0] != "" || mo.loadoutNames[0] != "Le Roc Shield" || mo.loadoutNames[2] != "Le Roc Shield" || mo.slotName("secondary_weapon") != "secondary_weapon" {
		t.Errorf("Montagne: %+v", mo.playerRow)
	}
}

func TestNoteStart(t *testing.T) {
	p := &player{}
	p.noteStart("secondary_gadget", format.Stock{Count: 0, Reserve: -1, Max: 0}) // placeholder before the loadout
	p.noteStart("secondary_gadget", format.Stock{Count: 2, Reserve: -1, Max: 2})
	p.noteStart("primary_weapon", format.Stock{Count: 31, Reserve: 150, Max: 30})
	p.noteStart("primary_weapon", format.Stock{Count: 20, Reserve: 150, Max: 30}) // later: ignored
	got := p.startCells()
	want := []string{"30", "31", "150", "", "", "", "", "", "2", "2", "", "", ""}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("startCells = %v, want %v", got, want)
		}
	}
}
