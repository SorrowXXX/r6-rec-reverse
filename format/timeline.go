package format

// TimelineChannel event kinds (H-334, validated on 11 Y11S4 rounds: 80/80
// entries exact; 73/73 kills match PlayerLifeState -> 4, 72/72 headshots match
// IsHeadshot, 16/16 DBNOs match PlayerLifeState -> 3).
const (
	TimelineKill      byte = 0x01 // 62 bytes: kill with weapon, killer/victim accounts, headshot flag
	TimelineTeamKill  byte = 0x02 // 62 bytes: same layout as a kill (H-414, probable)
	TimelineSuicide   byte = 0x03 // 41 bytes: weapon, source, victim (H-414, probable, never seen by the maintainer)
	TimelineRevive    byte = 0x07 // 53 bytes: same layout as a DBNO, actor = reviver (H-414 and H-433, probable: 16 cases)
	TimelineDBNO      byte = 0x05 // 53 bytes: DBNO with attacker/victim accounts
	TimelinePhase     byte = 0x09 // 9 bytes: phase marker (e.g. action phase start)
	TimelineObjective byte = 0x0A // 26 bytes: round / objective event with actor account
)

// TimelineEvent is one typed event from the cumulative TimelineChannel stream.
type TimelineEvent struct {
	Kind           byte
	Tick           uint32
	WeaponID       uint64 // TimelineKill
	ActorPawn      uint64 // TimelineKill / TimelineDBNO
	ActorAccount   uint64 // killer (Kill), attacker (DBNO), or actor (Objective)
	ActorOperator  uint64
	ActorTeam      uint32
	VictimAccount  uint64 // TimelineKill / TimelineDBNO
	VictimOperator uint64
	VictimTeam     uint32
	IsHeadshot     bool   // TimelineKill
	PhaseCode      uint32 // TimelinePhase
	Flag           byte   // TimelineObjective
}

// parseTimelineTyped reads one Y11S4 typed TimelineChannel payload:
// [u32 n] + n typed events (exact or rejected).
func parseTimelineTyped(b []byte, p, e int) ([]TimelineEvent, bool) {
	c := &cursor{b: b, p: p, e: e}
	n := int(c.u32())
	if c.bad || n < 0 || n > (e-c.p)/9 {
		return nil, false
	}
	out := make([]TimelineEvent, 0, n)
	for i := 0; i < n && !c.bad; i++ {
		kind := byte(c.u8())
		ev := TimelineEvent{Kind: kind, Tick: c.u32()}
		switch kind {
		case TimelineKill, TimelineTeamKill:
			ev.WeaponID = c.u64()
			ev.ActorPawn = c.u64()
			ev.ActorAccount = c.u64()
			ev.ActorOperator = c.u64()
			ev.ActorTeam = c.u32()
			ev.VictimAccount = c.u64()
			ev.VictimOperator = c.u64()
			ev.VictimTeam = c.u32()
			ev.IsHeadshot = c.u8() != 0
		case TimelineSuicide:
			ev.WeaponID = c.u64()
			ev.ActorPawn = c.u64()
			ev.VictimAccount = c.u64()
			ev.VictimOperator = c.u64()
			ev.VictimTeam = c.u32()
		case TimelineDBNO, TimelineRevive:
			ev.ActorPawn = c.u64()
			ev.ActorAccount = c.u64()
			ev.ActorOperator = c.u64()
			ev.ActorTeam = c.u32()
			ev.VictimAccount = c.u64()
			ev.VictimOperator = c.u64()
			ev.VictimTeam = c.u32()
		case TimelinePhase:
			ev.PhaseCode = c.u32()
		case TimelineObjective:
			ev.ActorAccount = c.u64()
			ev.ActorOperator = c.u64()
			ev.ActorTeam = c.u32()
			ev.Flag = byte(c.u8())
		default:
			c.bad = true
		}
		if !c.bad {
			out = append(out, ev)
		}
	}
	if c.bad || c.p != e {
		return nil, false
	}
	return out, true
}

// TimelineEvents returns the typed events from the last non-empty
// TimelineChannel entry (the channel re-sends the full cumulative list on each
// update). Returns nil if the section is absent, uses the older untyped
// 57-byte Y11S1 layout, or if that last entry does not read exactly: an earlier
// entry would silently miss the latest events.
func TimelineEvents(b []byte, f *File) []TimelineEvent {
	sc := f.Section(TimelineChannel)
	if sc == nil {
		return nil
	}
	for i := len(sc.Entries) - 1; i >= 0; i-- {
		en := sc.Entries[i]
		if en.Len == 0 {
			continue
		}
		evs, _ := parseTimelineTyped(b, en.Off, en.Off+en.Len)
		return evs
	}
	return nil
}
