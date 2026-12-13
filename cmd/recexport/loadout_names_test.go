package main

import (
	"strconv"
	"testing"
)

func TestDeducedLoadoutName(t *testing.T) {
	cases := []struct {
		uid         uint64
		slot        int
		season      string
		name, level string
	}{
		{377423979820, 0, "Y11S3", "9x19VSN", "validated"},          // Azami, kills named in the feed
		{339570004345, 2, "Y11S1", "Remote Gas Grenade", "deduced"}, // Smoke's unique ability
		{319577383929, 2, "Y11S1", "Logic Bomb", "deduced"},         // Dokkaebi before Y11S2
		{319577383929, 2, "Y11S3", "Jegeo Payload", "deduced"},      // Dokkaebi from Y11S2
		{319577383929, 2, "", "", ""},                               // season unknown: no name
		{377423979820, 1, "Y11S3", "", ""},                          // wrong slot
		{1, 0, "Y11S3", "", ""},                                     // unknown id
	}
	for _, c := range cases {
		n, l := deducedLoadoutName(c.uid, c.slot, c.season)
		if n != c.name || l != c.level {
			t.Errorf("deducedLoadoutName(%d, %d, %q) = %q, %q; want %q, %q", c.uid, c.slot, c.season, n, l, c.name, c.level)
		}
	}
}

func TestLoadoutNamesTable(t *testing.T) {
	loadoutNamesOnce.Do(loadLoadoutNames)
	if len(loadoutNames) < 280 {
		t.Fatalf("%d ids in loadout_names.csv, want at least 280", len(loadoutNames))
	}
	kinds := map[string]string{"primary_weapon": "Weapon", "secondary_weapon": "Weapon", "primary_gadget": "Gadget", "secondary_gadget": "Gadget"}
	for k, ns := range loadoutNames {
		var uid uint64
		var slot string
		for i := range k {
			if k[i] == '/' {
				uid, _ = strconv.ParseUint(k[:i], 10, 64)
				slot = k[i+1:]
			}
		}
		if uid == 0 || kinds[slot] == "" {
			t.Errorf("bad key %q", k)
			continue
		}
		// A deduced name never overrides the public list.
		if n := uidName(uid, kinds[slot]); n != "" {
			t.Errorf("%s is already named %q by the UID list", k, n)
		}
		for _, n := range ns {
			if n.name == "" || (n.level != "validated" && n.level != "deduced" && n.level != "probable") {
				t.Errorf("%s: bad row %+v", k, n)
			}
			if len(ns) > 1 && n.from == "" && n.to == "" {
				t.Errorf("%s: several names without season limits", k)
			}
		}
	}
}
