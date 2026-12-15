package format

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"
)

func TestAbilityGauges(t *testing.T) {
	link := func(obj uint64, hash uint32, to uint64) Op {
		return Op{Tick: -1, Obj: obj, Code: OpRef, Hash: hash, Ref2: to}
	}
	set := func(tick int, obj uint64, hash uint32, v float32) Op {
		return Op{Tick: tick, Obj: obj, Code: OpSet, Hash: hash, Val: binary.LittleEndian.AppendUint32(nil, math.Float32bits(v))}
	}
	ops := []Op{
		link(1, PropPlayerLoadoutVM, 10),
		link(10, PropPrimaryGadgetVM, 20),
		link(20, propGadgetDetail, 30),
		set(-1, 20, uint32(0x9B814FCB), 0.3), // end of the previous round: left out
		set(5, 20, uint32(0x9B814FCB), 1),
		set(6, 20, uint32(0x9B814FCB), 0.99), // 95: not full any more
		set(7, 20, uint32(0x9B814FCB), 0.96), // same step, no row
		set(8, 20, uint32(0x9B814FCB), 0),
		set(9, 20, uint32(0xB5F44CC8), 0.5), // never moves: left out
		set(10, 30, uint32(0xBCD91DD5), 0.2),
		set(11, 30, uint32(0xBCD91DD5), 0.4),
		set(12, 30, uint32(0x9B814FCB), 0.7), // the gadget itself has this gauge
	}
	want := []Gauge{
		{5, "resource", 100}, {6, "resource", 95}, {8, "resource", 0},
		{10, "deathmark", 20}, {11, "deathmark", 40},
	}
	if got := AbilityGauges(ops)[1]; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
