package format

import (
	"encoding/binary"
	"math"
	"sort"
)

// HUD links and values of the gauges of an ability (H-1922, H-1926).
const (
	propGadgetDetail   uint32 = 0x29AA7AA5 // gadget -> Detail
	propRadarGadget    uint32 = 0x1378F8D7 // Detail -> RadarGadget (Solid Snake)
	propSelectedPlayer uint32 = 0x20434024 // Detail -> CurrentlySelectedPlayer (Dokkaebi, Deimos)
	gaugePercentSteps         = 20         // a row per 5 %
)

// gaugeProps are the ratios of 0 to 1 that the HUD shows for an ability. The
// names are the game's when it is known, else the hash of the property.
var gaugeProps = []struct {
	hash uint32
	name string
}{
	{0xB5F44CC8, "cooldown"},          // CooldownRatio
	{0x9B814FCB, "resource"},          // ResourceProgressRatio
	{0x54E5D055, "refill"},            // RefillRatio
	{0xEC0D4FF6, "battery"},           // BatteryProgressRatio
	{0xBCD91DD5, "deathmark"},         // DeathmarkProgressRatio
	{0xFF1B67B0, "cooldown progress"}, // CooldownProgressRatio
	{0x11B51A34, "scan cooldown"},     // ScanCooldown
	{0x81CB6303, "pre-tracking"},      // PreTrackingCountdown
	{0xFD997976, "FD997976"},          // Fenrir
	{0x76A5F09A, "76A5F09A"},          // Thatcher
	{0xA06FEEB9, "A06FEEB9"},          // Solis
	{0xA436B096, "A436B096"},          // Deimos, Dokkaebi
}

// Gauge is a new value of a gauge of the ability of a player.
type Gauge struct {
	Tick    int
	Name    string // see gaugeProps; "target ..." for the enemy that the ability aims at
	Percent int    // 0..100 in steps of 5, rounded down
}

// AbilityGauges returns, for each PlayerViewModel object, the changes of the
// gauges that the HUD shows for its ability (the primary gadget and the
// objects under it). A gauge that never moves, or that repeats another one, is
// left out. What each one counts depends on the operator (H-1922, H-1926).
func AbilityGauges(ops []Op) map[uint64][]Gauge {
	type key struct {
		obj  uint64
		hash uint32
	}
	isGauge := map[uint32]bool{}
	for _, g := range gaugeProps {
		isGauge[g.hash] = true
	}
	refs := map[key]uint64{}
	selected := map[uint64][]uint64{} // Detail -> every object it aimed at
	sets := map[key][]Gauge{}
	bad := map[key]bool{} // not a ratio
	var players []uint64
	for i := range ops {
		op := &ops[i]
		k := key{op.Obj, op.Hash}
		if op.IsRef() {
			if op.Ref2 != 0 {
				if op.Hash == PropPlayerLoadoutVM && refs[k] == 0 {
					players = append(players, op.Obj)
				}
				if op.Hash == propSelectedPlayer {
					selected[op.Obj] = append(selected[op.Obj], op.Ref2)
				}
				refs[k] = op.Ref2 // the last link: the earlier ones belong to the previous round
			}
			continue
		}
		if !isGauge[op.Hash] || !op.IsSet() || op.Tick < 0 || len(op.Val) != 4 {
			continue
		}
		v := math.Float32frombits(binary.LittleEndian.Uint32(op.Val))
		if v != v { // NaN
			continue
		}
		if v < -1e-3 || v > 1.001 {
			bad[k] = true
		}
		steps := int(math.Floor(float64(v)*gaugePercentSteps + 1e-4))
		pct := min(max(steps, 0), gaugePercentSteps) * 100 / gaugePercentSteps
		sets[k] = append(sets[k], Gauge{Tick: op.Tick, Percent: pct})
	}
	// series keeps the changes of a gauge written on these objects.
	series := func(hash uint32, objs ...uint64) []Gauge {
		var all []Gauge
		for _, o := range objs {
			if o == 0 || bad[key{o, hash}] {
				return nil
			}
			all = append(all, sets[key{o, hash}]...)
		}
		sort.SliceStable(all, func(i, j int) bool { return all[i].Tick < all[j].Tick })
		var out []Gauge
		for _, g := range all {
			if len(out) == 0 || out[len(out)-1].Percent != g.Percent {
				out = append(out, g)
			}
		}
		if len(out) < 2 {
			return nil
		}
		return out
	}
	same := func(a, b []Gauge) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].Tick != b[i].Tick || a[i].Percent != b[i].Percent {
				return false
			}
		}
		return true
	}
	res := map[uint64][]Gauge{}
	for _, p := range players {
		gadget := refs[key{refs[key{p, PropPlayerLoadoutVM}], PropPrimaryGadgetVM}]
		if gadget == 0 {
			continue
		}
		detail := refs[key{gadget, propGadgetDetail}]
		var kept [][]Gauge
		var out []Gauge
		add := func(name string, s []Gauge) {
			if s == nil {
				return
			}
			for _, k := range kept {
				if same(k, s) {
					return
				}
			}
			kept = append(kept, s)
			for _, x := range s {
				x.Name = name
				out = append(out, x)
			}
		}
		for _, g := range gaugeProps {
			// The first of these objects that has the gauge gives it: the others
			// repeat it, or show it again on the Detail object.
			first := ""
			for _, o := range []uint64{gadget, refs[key{gadget, PropWeaponAmmoVM}], detail, refs[key{detail, propRadarGadget}]} {
				if s := series(g.hash, o); s != nil {
					name := g.name
					if first != "" {
						name += " (detail)"
					}
					first = name
					add(name, s)
				}
			}
			if detail != 0 {
				add("target "+g.name, series(g.hash, selected[detail]...))
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Tick < out[j].Tick })
		if len(out) > 0 {
			res[p] = out
		}
	}
	return res
}
