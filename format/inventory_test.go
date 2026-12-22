package format

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// The HUD can link a player to a new weapon object during the round: the counts of
// both objects are read, and the first count of the new one is no shot (H-1935).
func TestInventoriesFollowNewObjects(t *testing.T) {
	link := func(tick int, obj uint64, hash uint32, to uint64) Op {
		return Op{Tick: tick, Obj: obj, Code: OpRef, Hash: hash, Ref2: to}
	}
	set := func(tick int, obj uint64, hash uint32, v uint32) Op {
		return Op{Tick: tick, Obj: obj, Code: OpSet, Hash: hash, Val: binary.LittleEndian.AppendUint32(nil, v)}
	}
	ops := []Op{
		link(-1, 1, PropPlayerLoadoutVM, 10),
		link(-1, 10, PropPrimaryWeaponVM, 20),
		link(-1, 20, PropWeaponAmmoVM, 30),
		link(-1, 10, PropPrimaryGadgetVM, 40),
		set(5, 30, PropAmmoInWeapon, 32),
		set(6, 30, PropAmmoInWeapon, 31),
		set(7, 40, PropGadgetAmmo, 0), // operator picked before
		// Another body: new loadout, filled before it is linked.
		link(8, 11, PropPrimaryWeaponVM, 21),
		link(8, 21, PropWeaponAmmoVM, 31),
		set(9, 31, PropAmmoInWeapon, 29),
		link(10, 1, PropPlayerLoadoutVM, 11),
		link(10, 11, PropPrimaryGadgetVM, 41),
		set(10, 41, PropGadgetAmmo, 2),
		set(12, 31, PropAmmoInWeapon, 28),
		set(13, 30, PropAmmoInWeapon, 5), // the old object is not his any more
	}
	want := []Stock{
		{5, "primary_weapon", 32, -1, -1, false}, {6, "primary_weapon", 31, -1, -1, false},
		{10, "primary_weapon", 29, -1, -1, true}, {12, "primary_weapon", 28, -1, -1, false},
		{10, "primary_gadget", 2, -1, -1, false},
	}
	if got := Inventories(ops)[1].Stocks; !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}
