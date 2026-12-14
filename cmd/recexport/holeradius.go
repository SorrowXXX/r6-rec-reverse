package main

import "strings"

// Hole sizes (H-1670). The file stores no size for a hole (H-1669): each hole
// is a disc whose radius is set by the family of its source (holes.source)
// times its scale for bullets and pellets, the scale falling with the
// shooter's distance. The radii were fitted on 1 336 crossings and 93 457
// later holes of 147 Y11S3 rounds: a crossing must find its body (a column
// 0.3 m wide from the feet + 0.15 m up to + 1.5 m walking, + 1 m crouched or
// vaulting) at least 90 % inside the discs present then; a hole made later on
// the same panel must not lie inside earlier discs. Bullets, frame breaks and
// blows get 0: adding them covers solid wall more than it explains crossings.
// Sledge's hammer is no such blow (H-1912): after it the bullets that hit the
// panel stay 0.8 m away from its point, where they were everywhere before.
var holeRadius = map[string]float64{
	"bullet": 0, "slug": 0.4, "lmg": 0.4,
	"shell_low": 0.34, "shell_mid": 0.3, "shell_high": 0.24,
	"frame": 0, "charge": 1.12, "grenade": 0.94, "vault": 0.58, "blow": 0, "hammer": 0.8, "other": 0.4,
}

// scaled are the families whose radius is multiplied by holes.scale.
var scaled = map[string]bool{"bullet": true, "slug": true, "lmg": true, "shell_low": true, "shell_mid": true, "shell_high": true}

// holeFamily is the family of a hole source (holes.source).
func holeFamily(src string) string {
	switch {
	case src == "Bullet_BOSG":
		return "slug"
	case strings.HasPrefix(src, "Bullet_DP28"):
		return "lmg"
	case strings.HasPrefix(src, "Bullet_"):
		return "bullet"
	case strings.HasPrefix(src, "Shell_LowRadius"):
		return "shell_low"
	case strings.HasPrefix(src, "Shell_MidRadius"):
		return "shell_mid"
	case strings.HasPrefix(src, "Shell_HighRadius"):
		return "shell_high"
	case src == "Shotguns_Generic":
		return "frame"
	case strings.HasPrefix(src, "WaterBreacher"), strings.HasPrefix(src, "SecondaryHardBreacher"),
		strings.HasPrefix(src, "ThermalExplosion"), strings.HasPrefix(src, "Sheet_Charge"),
		src == "ExplosiveLanceExplosion", src == "Cluster_Charge", src == "BonFire":
		return "charge"
	case strings.HasPrefix(src, "FragGrenade"), src == "ImpactGrenade", src == "ContactGrenade",
		src == "NitroCell", src == "Flash_Explosion", src == "Explosion_Default":
		return "grenade"
	case src == "SledgeHammer":
		return "hammer"
	case strings.HasPrefix(src, "SkeletonKey"): // Buck's shotgun (H-1912)
		return "shell_low"
	case src == "Melee", strings.Contains(src, "BlowTorch"):
		return "blow"
	case strings.HasPrefix(src, "Vault"):
		return "vault"
	}
	return "other"
}
