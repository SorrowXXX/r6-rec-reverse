package format

// Round phase bitmask values carried by WorldChannel (H-335, validated on 11
// Y11S4 rounds: PhaseAction matches HUD Clock.ActionStart at exact 0-tick
// offset on 11/11 rounds).
const (
	PhasePrep   uint16 = 0x0004 // preparation phase (45 000 ms)
	PhaseAction uint16 = 0x0008 // action phase (180 000 ms)
	PhaseEnd    uint16 = 0x0010 // round end / outro (3 000 ms)
)

// WorldEvent is one WorldChannel (0x1C78F6E3) entry or prelude block (H-335):
//
//	[u8 mask]
//	+ [u32 duration_ms]  if mask&0x01
//	+ [u8 flag]          if mask&0x02 (prelude)
//	+ [u16 phase]        if mask&0x04 (PhasePrep / PhaseAction / PhaseEnd)
type WorldEvent struct {
	Tick        int // -1 for the prelude block
	Mask        byte
	DurationMs  uint32
	HasDuration bool
	Flag        byte
	HasFlag     bool
	Phase       uint16
	HasPhase    bool
}

func parseWorld(b []byte, p, e, tick int) (WorldEvent, bool) {
	c := &cursor{b: b, p: p, e: e}
	m := byte(c.u8())
	if c.bad || m&^0x07 != 0 || m == 0 {
		return WorldEvent{}, false
	}
	ev := WorldEvent{Tick: tick, Mask: m}
	if m&0x01 != 0 {
		ev.DurationMs = c.u32()
		ev.HasDuration = true
	}
	if m&0x02 != 0 {
		ev.Flag = byte(c.u8())
		ev.HasFlag = true
	}
	if m&0x04 != 0 {
		if !c.need(2) {
			return WorldEvent{}, false
		}
		ev.Phase = uint16(b[c.p]) | uint16(b[c.p+1])<<8
		c.p += 2
		ev.HasPhase = true
	}
	if c.bad || c.p != e {
		return WorldEvent{}, false
	}
	return ev, true
}

// WorldEvents returns every WorldChannel event in the section (and prelude
// block if present) that reads exactly.
func WorldEvents(b []byte, f *File) []WorldEvent {
	sc := f.Section(WorldChannel)
	if sc == nil {
		return nil
	}
	var out []WorldEvent
	for _, en := range sc.Entries {
		if en.Len == 0 {
			continue
		}
		if ev, ok := parseWorld(b, en.Off, en.Off+en.Len, en.Tick); ok {
			out = append(out, ev)
		}
	}
	return out
}
