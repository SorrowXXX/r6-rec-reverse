package format

import "strings"

// Switch groups of SoundSwitch (H-504): the FNV-1 hashes of their Wwise names.
const (
	SwitchMaterial     uint32 = 0x1C73C779 // sw_physic_mat: the surface a sound is made on
	SwitchWeaponFamily uint32 = 0xC856C2C9 // sw_f_nav_weapontype: the weapon in hand of a player who makes a sound
)

// soundMaterials are the known values of SwitchMaterial, without their prefix
// "sw_physic_mat_". The names of the last line were found by their hash (H-1903).
var soundMaterials = soundValues("sw_physic_mat_", `
	concrete_nb hardwoodfloor_nb wood_gen_nb metalhard_nb metalthin_nb tiles_nb stone_nb carpet_nb snowlight_nb
	woodhard_nb rubber_nb gravel_nb brick_nb plasticthin_nb gypsum_nb grass_nb bodyflesh_b fabric_nb leaves_nb
	paper_nb glass_nb mud_nb glassproof_nb metalgrill_nb snowdeep_nb metalpipe_b piano_nb metalroofing cartonbox_b
	ceramics_nb metalshelf_b metalgrid_nb woodtree_b car_nb glassbottle_b plasticthick_nb dirt_nb metalfence_b
	metalsheet_nb metalcan plasticbin_b metalshield_b metalobject_b woodthin_nb glasstv_b
	granite_nb metalladder_nb asphaltwet_nb rooftop_nb waterpuddle_nb bache_b`)

var soundWeaponFamilies = soundValues("sw_f_nav_weapon_", "mg smg handgun shotgun lmg")

// soundValues maps the hash of prefix+name to the name, without its ending _nb or _b.
func soundValues(prefix, names string) map[uint32]string {
	m := map[uint32]string{}
	for _, n := range strings.Fields(names) {
		m[wwiseHash(prefix+n)] = strings.TrimSuffix(strings.TrimSuffix(n, "_nb"), "_b")
	}
	return m
}

// wwiseHash is the 32-bit FNV-1 hash of a lowercase Wwise name.
func wwiseHash(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h *= 16777619
		h ^= uint32(s[i])
	}
	return h
}

// SoundMaterial names a value of SwitchMaterial ("concrete", "carpet"), "" if unknown.
func SoundMaterial(v uint32) string { return soundMaterials[v] }

// SoundWeaponFamily names a value of SwitchWeaponFamily: "rifle" (mg in the
// files), "smg", "lmg" (light machine guns and some marksman rifles, H-1788),
// "handgun" or "shotgun"; "" if unknown.
func SoundWeaponFamily(v uint32) string {
	if n := soundWeaponFamilies[v]; n != "mg" {
		return n
	}
	return "rifle"
}
