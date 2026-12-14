package main

import "testing"

func TestHoleFamily(t *testing.T) {
	for src, want := range map[string]string{
		"Bullet_MidRadius": "bullet", "Bullet_BOSG": "slug", "Bullet_DP28_2m": "lmg", "Shell_MidRadius_7m": "shell_mid",
		"Shotguns_Generic": "frame", "WaterBreacherStick": "charge", "FragGrenade_Near": "grenade", "SledgeHammer": "hammer",
		"SkeletonKey": "shell_low", "Melee": "blow",
		"VaultLarge": "vault", "Falling": "other", "": "other",
	} {
		if got := holeFamily(src); got != want {
			t.Errorf("holeFamily(%q) = %q, want %q", src, got, want)
		}
	}
}
