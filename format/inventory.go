package format

import (
	"bytes"
	"encoding/binary"
	"math"
	"sort"
)

// HUD links and values of the loadout of a player.
const (
	PropPlayerLoadoutVM   uint32 = 0x39E5D1E8 // PlayerViewModel -> loadout
	PropPrimaryWeaponVM   uint32 = 0x2BA12793 // loadout -> weapon
	PropSecondaryWeaponVM uint32 = 0x83409903
	PropWeaponAmmoVM      uint32 = 0xD67FD11E // weapon -> ammo
	PropPrimaryGadgetVM   uint32 = 0xC7A0D64C // loadout -> gadget (ability)
	PropSecondaryGadgetVM uint32 = 0xF7B590D8
	PropAmmoInWeapon      uint32 = 0xDE96CA77
	PropAmmoLeft          uint32 = 0x3E6D5B6D // H-104
	PropMagazineSize      uint32 = 0x0A44F556 // H-104
	PropGadgetAmmo        uint32 = 0x4FBDD114 // H-104
	PropGadgetMaxAmmo     uint32 = 0xDC43B23E // H-104
	PropEquippedSlot      uint32 = 0x2477AC66 // 2 = primary weapon, 3 = secondary weapon
)

// Stock is the number of rounds or gadgets a player has in one slot after a tick.
type Stock struct {
	Tick    int
	Slot    string // primary_weapon, secondary_weapon, primary_gadget, secondary_gadget
	Count   int    // rounds in the weapon, or gadgets left; -1 unknown
	Reserve int    // rounds outside the weapon; -1 unknown or not a weapon
	Max     int    // magazine size or maximum number of gadgets; -1 unknown
	New     bool   // first value of another HUD object: not a change of the count before it (H-1935)
}

// Reload is one reload of a weapon.
type Reload struct {
	Slot               string
	StartTick, EndTick int
}

// Equipped is a change of the slot in hand.
type Equipped struct{ Tick, Slot int }

// Inventory is what the HUD says about the loadout of one player.
type Inventory struct {
	Stocks   []Stock
	Reloads  []Reload
	Equipped []Equipped
}

// span is the time during which the HUD links a player to an object: [from, to).
type span struct {
	obj      uint64
	from, to int
}

// Inventories returns the inventory of each PlayerViewModel object. The game can
// make a new object for a weapon during the round (Skopós changes body, a player
// picks his weapon up again): each object counts while it is linked (H-1935).
func Inventories(ops []Op) map[uint64]Inventory {
	type key struct {
		obj  uint64
		hash uint32
	}
	type val struct{ tick, v int }
	links := map[key][]span{}
	sets := map[key][]val{}
	var players []uint64
	for i := range ops {
		op := &ops[i]
		k := key{op.Obj, op.Hash}
		if op.IsRef() {
			if op.Ref2 != 0 {
				l := links[k]
				if op.Hash == PropPlayerLoadoutVM && len(l) == 0 {
					players = append(players, op.Obj)
				}
				if n := len(l); n == 0 || l[n-1].obj != op.Ref2 {
					if n > 0 {
						l[n-1].to = op.Tick
					}
					links[k] = append(l, span{op.Ref2, op.Tick, math.MaxInt})
				}
			}
			continue
		}
		switch op.Hash {
		case PropAmmoInWeapon, PropAmmoLeft, PropMagazineSize, PropGadgetAmmo, PropGadgetMaxAmmo, PropEquippedSlot, PropIsReloading:
		default:
			continue
		}
		if !op.IsSet() || op.Tick < 0 || len(op.Val) == 0 || len(op.Val) > 4 {
			continue
		}
		var v4 [4]byte
		copy(v4[:], op.Val)
		v := int(binary.LittleEndian.Uint32(v4[:]))
		if s := sets[k]; len(s) == 0 || s[len(s)-1].v != v {
			sets[k] = append(s, val{op.Tick, v})
		}
	}
	// follow gives the objects at the end of a chain of links, in order of time.
	follow := func(in []span, hash uint32) (out []span) {
		for _, a := range in {
			for _, x := range links[key{a.obj, hash}] {
				x.from, x.to = max(x.from, a.from), min(x.to, a.to)
				if x.from >= x.to {
					continue
				}
				if n := len(out); n > 0 && out[n-1].obj == x.obj && out[n-1].to == x.from {
					out[n-1].to = x.to
				} else {
					out = append(out, x)
				}
			}
		}
		return out
	}
	// during gives the values of a property while its object is linked. What the
	// object already had is its value at the start of the link. The first object
	// keeps the times of the file: it is often filled before it is linked.
	during := func(x span, hash uint32, first bool) (out []val) {
		for _, v := range sets[key{x.obj, hash}] {
			if v.tick >= x.to {
				break
			}
			if v.tick <= x.from && !first {
				out = []val{{x.from, v.v}}
				continue
			}
			out = append(out, v)
		}
		return out
	}
	// merge gives one Stock per tick where the count, the reserve or the maximum changes.
	merge := func(slot string, count, reserve, most []val) (out []Stock) {
		type ev struct{ tick, field, v int }
		var all []ev
		for f, s := range [][]val{count, reserve, most} {
			for _, x := range s {
				all = append(all, ev{x.tick, f, x.v})
			}
		}
		sort.SliceStable(all, func(i, j int) bool { return all[i].tick < all[j].tick })
		cur := Stock{Slot: slot, Count: -1, Reserve: -1, Max: -1}
		for _, e := range all {
			*[]*int{&cur.Count, &cur.Reserve, &cur.Max}[e.field] = e.v
			cur.Tick = e.tick
			if n := len(out); n > 0 && out[n-1].Tick == e.tick {
				out[n-1] = cur
			} else {
				out = append(out, cur)
			}
		}
		return out
	}
	res := map[uint64]Inventory{}
	for _, p := range players {
		var inv Inventory
		lo := follow([]span{{p, -1, math.MaxInt}}, PropPlayerLoadoutVM)
		for _, l := range lo {
			for _, s := range during(l, PropEquippedSlot, len(inv.Equipped) == 0) {
				if n := len(inv.Equipped); n == 0 || inv.Equipped[n-1].Slot != s.v {
					inv.Equipped = append(inv.Equipped, Equipped{s.tick, s.v})
				}
			}
		}
		// stocks adds the counts of a slot, object after object.
		stocks := func(slot string, objs []span, count, reserve, most uint32) {
			first := true
			for _, x := range objs {
				var left []val
				if reserve != 0 {
					left = during(x, reserve, first)
				}
				st := merge(slot, during(x, count, first), left, during(x, most, first))
				if len(st) == 0 {
					continue
				}
				if !first {
					last := inv.Stocks[len(inv.Stocks)-1]
					if last.Count == st[0].Count && last.Reserve == st[0].Reserve && last.Max == st[0].Max {
						st = st[1:] // the new object only repeats the old one
					} else {
						st[0].New = true
					}
				}
				inv.Stocks = append(inv.Stocks, st...)
				first = false
			}
		}
		for _, w := range []struct {
			slot string
			hash uint32
		}{{"primary_weapon", PropPrimaryWeaponVM}, {"secondary_weapon", PropSecondaryWeaponVM}} {
			vms := follow(lo, w.hash)
			stocks(w.slot, follow(vms, PropWeaponAmmoVM), PropAmmoInWeapon, PropAmmoLeft, PropMagazineSize)
			for i, vm := range vms {
				start := -1
				for _, r := range during(vm, PropIsReloading, i == 0) {
					if r.v != 0 {
						start = r.tick
					} else if start >= 0 {
						inv.Reloads = append(inv.Reloads, Reload{w.slot, start, r.tick})
						start = -1
					}
				}
			}
		}
		// A gadget only gets another object when the player changes operator in the
		// preparation phase: the last one is his.
		last := func(l []span) []span { return l[max(0, len(l)-1):] }
		stocks("primary_gadget", last(follow(lo, PropPrimaryGadgetVM)), PropGadgetAmmo, 0, PropGadgetMaxAmmo)
		stocks("secondary_gadget", last(follow(lo, PropSecondaryGadgetVM)), PropGadgetAmmo, 0, PropGadgetMaxAmmo)
		res[p] = inv
	}
	return res
}

// FindActorPosture looks for a player animation blob in an update record:
// [u16 len1][u32 schema hash][u16 len2]. DetectAnimBlob also needs a marker that
// most records do not have.
func FindActorPosture(payload []byte) (ActorPosture, bool) {
	for h, sc := range AnimSchemas {
		head := binary.LittleEndian.AppendUint16(nil, sc.Len1)
		head = binary.LittleEndian.AppendUint32(head, h)
		head = binary.LittleEndian.AppendUint16(head, sc.Len2)
		k := bytes.Index(payload, head)
		if k < 0 || k+2+int(sc.Len1) > len(payload) {
			continue
		}
		a, ok := DecodeActorPosture(payload[k+2 : k+2+int(sc.Len1)])
		if ok && a.Loco <= 15 && a.Gait <= 7 && a.Stance >= 0 {
			return a, true
		}
	}
	return ActorPosture{}, false
}
