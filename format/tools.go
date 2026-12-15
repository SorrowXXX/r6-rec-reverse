package format

// The HUD keeps a view model for each observation tool a player can use
// (drones, cameras, Yokai, Black Eye...). Its UniqueID is the entity reference
// of the tool, so a state can be tied to the object (H-1927).
const (
	propUniqueID      uint32 = 0x0AD3AA3E // UniqueID: entity reference of the tool
	propLosingSignal  uint32 = 0x6B830155 // IsLosingSignal
	propSignalLost    uint32 = 0xF799693C // HasSignalBeenLost
	propConnecting    uint32 = 0x5438EED9 // IsConnecting
	propCatcherZone   uint32 = 0xC9D2E2A6 // IsInDroneCatcherWarningZone
	propDroneState    uint32 = 0x8485355B // DroneState
	propHackingInfo   uint32 = 0xEED1A8C2 // HackingDroneInfo: tool -> its hacking state (Brava)
	propHacking       uint32 = 0x44D559DE // IsHackingSomething
	droneStateDestroy        = 2
)

// ToolState is a change of the state of an observation tool.
type ToolState struct {
	Tick  int
	Ref   uint64 // entity reference of the tool
	State string // losing signal, signal lost, connecting, catcher zone, hacking, destroyed
	On    bool   // the state starts (true) or ends (false); destroyed only starts
}

var toolFlags = map[uint32]string{
	propLosingSignal: "losing signal",
	propSignalLost:   "signal lost",
	propConnecting:   "connecting",
	propCatcherZone:  "catcher zone",
	propHacking:      "hacking",
}

// ToolStates returns the changes of the states of the observation tools, in
// order. The same tool can have several view models: a change is kept once.
func ToolStates(ops []Op) []ToolState {
	ref := map[uint64]uint64{}  // view model -> tool
	info := map[uint64]uint64{} // hacking state -> view model of the tool
	type key struct {
		ref   uint64
		state string
	}
	cur := map[key]bool{}
	var out []ToolState
	for i := range ops {
		op := &ops[i]
		if op.IsRef() && op.Hash == propHackingInfo && op.Ref2 != 0 {
			info[op.Ref2] = op.Obj
		}
		if !op.IsSet() {
			continue
		}
		if op.Hash == propUniqueID {
			if v, ok := op.U64(); ok {
				ref[op.Obj] = v
			}
			continue
		}
		name, flag := toolFlags[op.Hash]
		obj := op.Obj
		if op.Hash == propHacking {
			obj = info[obj]
		}
		if (!flag && op.Hash != propDroneState) || len(op.Val) == 0 || ref[obj] == 0 {
			continue
		}
		v := uint32(op.Val[0])
		on := v != 0
		if !flag {
			name, on = "destroyed", v == droneStateDestroy
		}
		k := key{ref[obj], name}
		if cur[k] == on {
			continue
		}
		cur[k] = on
		if op.Tick < 0 || (!flag && !on) {
			continue // the state at the start, or a destroyed tool used again
		}
		out = append(out, ToolState{Tick: op.Tick, Ref: k.ref, State: name, On: on})
	}
	return out
}

// ToolGauge is a new value of the cooldown of an observation tool: the shot of
// a Shock Drone, the burst of a Yokai (H-1927).
type ToolGauge struct {
	Tick    int
	Ref     uint64
	Percent int // 0..100 in steps of 5, rounded down
}

// ToolCooldowns returns the changes of the cooldowns of the observation tools,
// in order. A tool whose cooldown never moves is left out.
func ToolCooldowns(ops []Op) []ToolGauge {
	ref := map[uint64]uint64{}
	last := map[uint64]int{}
	n := map[uint64]int{}
	var out []ToolGauge
	for i := range ops {
		op := &ops[i]
		if !op.IsSet() {
			continue
		}
		if op.Hash == propUniqueID {
			if v, ok := op.U64(); ok {
				ref[op.Obj] = v
			}
			continue
		}
		r := ref[op.Obj]
		if op.Hash != 0xB5F44CC8 || r == 0 || op.Tick < 0 {
			continue
		}
		v, ok := op.F32()
		if !ok || v != v || v < -1e-3 || v > 1.001 {
			continue
		}
		steps := int(float64(v)*gaugePercentSteps + 1e-4)
		pct := min(max(steps, 0), gaugePercentSteps) * 100 / gaugePercentSteps
		if p, seen := last[r]; seen && p == pct {
			continue
		}
		last[r] = pct
		n[r]++
		out = append(out, ToolGauge{Tick: op.Tick, Ref: r, Percent: pct})
	}
	kept := out[:0]
	for _, g := range out {
		if n[g.Ref] > 1 {
			kept = append(kept, g)
		}
	}
	return kept
}
