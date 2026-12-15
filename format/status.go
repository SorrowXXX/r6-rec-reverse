package format

import "sort"

// The list of status effects the HUD keeps for each player (H-1925):
// PlayerViewModel -> EffectsVM -> OperatorEffectsShort, one object per effect.
const (
	propEffectsVM     uint32 = 0x5C23374C // PlayerViewModel -> EffectsVM
	propEffectList    uint32 = 0x0FBF04B5 // OperatorEffectsShort, array of effects
	propEffectType    uint32 = 0x2CECF817 // Type
	propEffectState   uint32 = 0x6252FDFF // State
	propEffectActive  uint32 = 0x7300948E // IsActive
	propEffectOff     uint32 = 0x50A168D0 // IsDisabled
	propEffectCount   uint32 = 0x44186B66 // Count
	propEffectCounter uint32 = 0x94D35E2C // HasCounter
)

// Status is one stay of a status effect on the list of a player.
type Status struct {
	Tick  int
	End   int    // -1: still listed when the replay stops
	Code  uint32 // Type: which effect
	State uint32 // State: 1, 2 or 3
	Count int    // the largest counter shown, -1 if the effect has no counter
}

// StatusEffects returns, for each PlayerViewModel object, the effects that the
// HUD listed on the player, in order of appearance.
func StatusEffects(ops []Op) map[uint64][]Status {
	effectsOf := map[uint64]uint64{} // EffectsVM object -> PlayerViewModel
	owner := map[uint64]uint64{}     // effect object -> PlayerViewModel
	for i := range ops {             // the lot of the effects can come before the lot of the player
		if op := &ops[i]; op.Ref2 != 0 && op.Hash == propEffectsVM {
			effectsOf[op.Ref2] = op.Obj
		}
	}
	for i := range ops {
		if op := &ops[i]; op.Ref2 != 0 && op.Hash == propEffectList {
			if vm := effectsOf[op.Obj]; vm != 0 {
				owner[op.Ref2] = vm
			}
		}
	}

	// The game keeps the list by writing it again in full: a set of the property
	// on the list, then one reference per effect still there.
	type state struct {
		code, state uint32
		count       int
		member      bool // on the list
		active, off bool
		counter     bool
		current     int // index in the player's list, -1 if not open
		written     bool
	}
	objects := map[uint64]*state{}
	members := map[uint64][]uint64{} // list -> effects on it
	out := map[uint64][]Status{}
	var changed []uint64 // effects written, listed or removed at the current tick
	tick := -1
	touch := func(obj uint64) *state {
		s := objects[obj]
		if s == nil {
			s = &state{current: -1}
			objects[obj] = s
		}
		if !s.written {
			s.written = true
			changed = append(changed, obj)
		}
		return s
	}
	apply := func() {
		for _, obj := range changed {
			s := objects[obj]
			s.written = false
			vm := owner[obj]
			listed := s.member && s.active && !s.off && s.code != 0
			if s.current >= 0 {
				row := &out[vm][s.current]
				if !listed || row.Code != s.code {
					row.End = tick
					s.current = -1
				}
			}
			if !listed {
				continue
			}
			if s.current < 0 {
				s.current = len(out[vm])
				out[vm] = append(out[vm], Status{Tick: tick, End: -1, Code: s.code, Count: -1})
			}
			row := &out[vm][s.current]
			row.State = s.state
			if s.counter && s.count > row.Count {
				row.Count = s.count
			}
		}
		changed = changed[:0]
	}
	for i := range ops {
		op := &ops[i]
		list := op.Hash == propEffectList && effectsOf[op.Obj] != 0
		if !list && (owner[op.Obj] == 0 || !op.IsSet()) {
			continue
		}
		if op.Tick != tick {
			apply()
			tick = op.Tick
		}
		if list {
			if op.Ref2 != 0 {
				members[op.Obj] = append(members[op.Obj], op.Ref2)
				touch(op.Ref2).member = true
			} else if op.IsSet() {
				for _, obj := range members[op.Obj] {
					touch(obj).member = false
				}
				members[op.Obj] = members[op.Obj][:0]
			}
			continue
		}
		if len(op.Val) == 0 || len(op.Val) > 4 {
			continue
		}
		var v uint32
		for i, b := range op.Val {
			v |= uint32(b) << (8 * i)
		}
		switch op.Hash {
		case propEffectType:
			touch(op.Obj).code = v
		case propEffectState:
			touch(op.Obj).state = v
		case propEffectActive:
			touch(op.Obj).active = v != 0
		case propEffectOff:
			touch(op.Obj).off = v != 0
		case propEffectCount:
			touch(op.Obj).count = int(v)
		case propEffectCounter:
			touch(op.Obj).counter = v != 0
		}
	}
	apply()
	for vm := range out {
		list := out[vm]
		sort.SliceStable(list, func(i, j int) bool { return list[i].Tick < list[j].Tick })
	}
	return out
}
