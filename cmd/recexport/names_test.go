package main

import "testing"

func TestUIDName(t *testing.T) {
	for _, c := range []struct {
		v     uint64
		types []string
		want  string
	}{
		{0x0037802D1E3A, contentTypes, "Signal Disruptor"}, // "SIGNAL DISRUPTOR" in the list
		{0x0037802D1E3A, []string{"Weapon"}, ""},           // a gadget, not a weapon
		{0, contentTypes, ""},
	} {
		if got := uidName(c.v, c.types...); got != c.want {
			t.Errorf("uidName(%#x, %v) = %q, want %q", c.v, c.types, got, c.want)
		}
	}
}

func TestSourceFamilies(t *testing.T) {
	for name, want := range map[string]string{
		"Bullet_BOSG": "bullet", "Shell_HighRadius_0m": "shotgun", "Melee": "melee", "Falling": "falling",
		"VaultSmall": "vault", "FragGrenade_Mid": "frag_grenade", "Gadget_BlowTorch": "blowtorch",
		"PropDestructionInput_BlowTorch": "blowtorch", "Slicer": "", "": "",
	} {
		if got := familyOfSource(name); got != want {
			t.Errorf("familyOfSource(%q) = %q, want %q", name, got, want)
		}
	}
	if got := sourceName(0x309B7854FB); got != "Shotguns_Generic" {
		t.Errorf("sourceName(frame) = %q", got)
	}
}
