package format

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"
)

func u32Op(tick int, obj uint64, hash uint32, v uint32) Op {
	return Op{Tick: tick, Obj: obj, Code: OpSet, Hash: hash, Val: binary.LittleEndian.AppendUint32(nil, v)}
}

func boolOp(tick int, obj uint64, hash uint32, v bool) Op {
	b := byte(0)
	if v {
		b = 1
	}
	return Op{Tick: tick, Obj: obj, Code: OpSet, Hash: hash, Val: []byte{b}}
}

func TestStatusEffects(t *testing.T) {
	list := func(tick int, effects ...uint64) []Op {
		ops := []Op{boolOp(tick, 20, propEffectList, true)}
		for i, e := range effects {
			ops = append(ops, Op{Tick: tick, Obj: 20, Code: OpArrayRef, Hash: propEffectList, Idx: uint32(i), Ref2: e})
		}
		return ops
	}
	effect := func(tick int, obj uint64, code, state uint32) []Op {
		return []Op{boolOp(tick, obj, propEffectActive, true), u32Op(tick, obj, propEffectType, code), u32Op(tick, obj, propEffectState, state),
			boolOp(tick, obj, propEffectOff, false), u32Op(tick, obj, propEffectCount, 0), boolOp(tick, obj, propEffectCounter, false)}
	}
	ops := []Op{{Tick: -1, Obj: 1, Code: OpRef, Hash: propEffectsVM, Ref2: 20}}
	ops = append(ops, list(10, 30)...)
	ops = append(ops, effect(10, 30, 8, 3)...)
	ops = append(ops, list(15, 30, 31)...)
	ops = append(ops, effect(15, 31, 34, 2)...)
	ops = append(ops, u32Op(16, 30, 0xD373835C, 5)) // ProgressRatio: no change of the list
	ops = append(ops, list(20, 31)...)              // the first effect leaves the list
	ops = append(ops, boolOp(25, 31, propEffectActive, false))
	want := []Status{
		{Tick: 10, End: 20, Code: 8, State: 3, Count: -1},
		{Tick: 15, End: 25, Code: 34, State: 2, Count: -1},
	}
	if got := StatusEffects(ops)[1]; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestToolStates(t *testing.T) {
	id := func(tick int, obj, ref uint64) Op {
		return Op{Tick: tick, Obj: obj, Code: OpSet, Hash: propUniqueID, Val: binary.LittleEndian.AppendUint64(nil, ref)}
	}
	cool := func(tick int, obj uint64, v float32) Op {
		return Op{Tick: tick, Obj: obj, Code: OpSet, Hash: 0xB5F44CC8, Val: binary.LittleEndian.AppendUint32(nil, math.Float32bits(v))}
	}
	ops := []Op{
		id(-1, 5, 500), u32Op(-1, 5, propDroneState, 1), boolOp(-1, 5, propCatcherZone, false),
		id(-1, 6, 500), // a second view model of the same drone
		boolOp(10, 5, propCatcherZone, true), boolOp(10, 6, propCatcherZone, true),
		boolOp(12, 5, propCatcherZone, false),
		{Tick: 13, Obj: 5, Code: OpRef, Hash: propHackingInfo, Ref2: 7},
		boolOp(13, 7, propHacking, true), boolOp(14, 7, propHacking, false),
		cool(13, 5, 0), cool(14, 5, 0.52), cool(15, 5, 0.53), cool(16, 5, 1),
		u32Op(20, 5, propDroneState, 2), u32Op(21, 6, propDroneState, 2),
	}
	want := []ToolState{
		{10, 500, "catcher zone", true}, {12, 500, "catcher zone", false},
		{13, 500, "hacking", true}, {14, 500, "hacking", false},
		{20, 500, "destroyed", true},
	}
	if got := ToolStates(ops); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	wantCool := []ToolGauge{{13, 500, 0}, {14, 500, 50}, {16, 500, 100}}
	if got := ToolCooldowns(ops); !reflect.DeepEqual(got, wantCool) {
		t.Fatalf("got %+v, want %+v", got, wantCool)
	}
}
