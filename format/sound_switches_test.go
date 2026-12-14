package format

import (
	"encoding/csv"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The table has no two names for a hash, and every name is in data/hashes.csv.
func TestSoundSwitchNames(t *testing.T) {
	if len(soundMaterials) != 51 || len(soundWeaponFamilies) != 5 {
		t.Errorf("%d materials and %d weapon families, want 51 and 5", len(soundMaterials), len(soundWeaponFamilies))
	}
	if wwiseHash("sw_physic_mat") != SwitchMaterial || wwiseHash("sw_f_nav_weapontype") != SwitchWeaponFamily {
		t.Error("the groups are not the hashes of their names")
	}
	for v, want := range map[uint32]string{0x95C53048: "concrete", 0x82347AE1: "bodyflesh", 0x2BA153ED: "metalroofing", 0xA1491A05: "granite", 1: ""} {
		if got := SoundMaterial(v); got != want {
			t.Errorf("SoundMaterial(%08X) = %q, want %q", v, got, want)
		}
	}
	for v, want := range map[uint32]string{0x80CA888C: "rifle", 0x60F7A92F: "smg", 0x60D2D808: "lmg", 0xB948BEA7: "handgun", 0x4F7B686A: "shotgun", 1: ""} {
		if got := SoundWeaponFamily(v); got != want {
			t.Errorf("SoundWeaponFamily(%08X) = %q, want %q", v, got, want)
		}
	}

	f, err := os.Open("../data/hashes.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	listed := map[uint32]bool{}
	for _, r := range rows[1:] {
		h, _ := strconv.ParseUint(strings.TrimPrefix(r[0], "0x"), 16, 32)
		listed[uint32(h)] = true
		if strings.HasPrefix(r[1], "sw_physic_mat_") && soundMaterials[uint32(h)] == "" {
			t.Errorf("%s of hashes.csv is not in the table", r[1])
		}
	}
	for h, n := range soundMaterials {
		if !listed[h] {
			t.Errorf("%s (%08X) is not in hashes.csv", n, h)
		}
	}
}
