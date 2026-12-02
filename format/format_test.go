package format

import (
	"encoding/binary"
	"testing"
)

func TestControllerElemsBothLayouts(t *testing.T) {
	// Helper to build a minimal valid framed file with 1 prelude block + 1 ControllerChannel section.
	buildFile := func(prelude, entry []byte) []byte {
		var b []byte
		// 1 prelude block: [len u32][0 u32][payload]
		b = binary.LittleEndian.AppendUint32(b, uint32(len(prelude)))
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = append(b, prelude...)
		// trailer: [0][N=100][x=1][0]
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = binary.LittleEndian.AppendUint32(b, 100)
		b = binary.LittleEndian.AppendUint32(b, 1)
		b = binary.LittleEndian.AppendUint32(b, 0)
		// section header: [hash][a=0][b=0][u8 0][cnt=1][u32 0]
		b = binary.LittleEndian.AppendUint32(b, ControllerChannel)
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = append(b, 0)
		b = binary.LittleEndian.AppendUint32(b, 1)
		b = binary.LittleEndian.AppendUint32(b, 0)
		// entry: [tick=50][len][0][payload]
		b = binary.LittleEndian.AppendUint32(b, 50)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(entry)))
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = append(b, entry...)
		return b
	}

	const acct = uint64(0x1122334455667788)
	const pawn = uint64(0x00000000F0035557)
	const obs = uint64(0x00000000F00354CB)
	const spec = uint64(0x99AABBCCDDEEFF00)

	// Y11S1 layout: f=0xA1 (0x80 obs + 0x20 h + 0x01), g=0x06 (0x02 pawn + 0x04 spec)
	var e1 []byte
	e1 = append(e1, 1)
	e1 = binary.LittleEndian.AppendUint64(e1, acct)
	e1 = append(e1, 0xA1, 0x06, 0xFF) // f, g, h
	e1 = binary.LittleEndian.AppendUint64(e1, obs)
	e1 = binary.LittleEndian.AppendUint64(e1, pawn)
	e1 = binary.LittleEndian.AppendUint64(e1, spec)

	raw1 := buildFile(nil, e1)
	f1, ok := Frame(raw1)
	if !ok {
		t.Fatalf("Frame failed on Y11S1 controller fixture")
	}
	elems1 := ControllerElems(raw1, f1)
	if len(elems1) != 1 {
		t.Fatalf("Y11S1: got %d elems, want 1", len(elems1))
	}
	if elems1[0].AccountID != acct || elems1[0].Observed != obs || elems1[0].Pawn != pawn || !elems1[0].HasPawn() || elems1[0].SpectatedAccount != spec || !elems1[0].HasSpectated() {
		t.Fatalf("Y11S1 mismatch: %+v", elems1[0])
	}

	// Y11S4 layout: f=0x61 (0x40 obs + 0x20 h + 0x01), g=0x0F (0x04 2xf32 + 0x01 pawn + 0x02 spec + 0x08 var list n=2)
	// Verifies wire order: 2xf32 (g&0x04) precedes pawn (g&0x01) and spectated (g&0x02), followed by variable-length list.
	var e4 []byte
	e4 = append(e4, 1)
	e4 = binary.LittleEndian.AppendUint64(e4, acct)
	e4 = append(e4, 0x61, 0x0F, 0xFF) // f, g, h
	e4 = binary.LittleEndian.AppendUint64(e4, obs)
	e4 = binary.LittleEndian.AppendUint64(e4, 0x3F800000BF800000) // 2 x f32 (g&0x04)
	e4 = binary.LittleEndian.AppendUint64(e4, pawn)
	e4 = binary.LittleEndian.AppendUint64(e4, spec)
	e4 = binary.LittleEndian.AppendUint32(e4, 2) // variable list count = 2 (g&0x08)
	e4 = binary.LittleEndian.AppendUint64(e4, 0x1111)
	e4 = append(e4, 1)
	e4 = binary.LittleEndian.AppendUint64(e4, 0x2222)
	e4 = append(e4, 0)

	raw4 := buildFile(nil, e4)
	f4, ok := Frame(raw4)
	if !ok {
		t.Fatalf("Frame failed on Y11S4 controller fixture")
	}
	elems4 := ControllerElems(raw4, f4)
	if len(elems4) != 1 {
		t.Fatalf("Y11S4: got %d elems, want 1", len(elems4))
	}
	if elems4[0].AccountID != acct || elems4[0].Observed != obs || elems4[0].Pawn != pawn || !elems4[0].HasPawn() || elems4[0].SpectatedAccount != spec || !elems4[0].HasSpectated() {
		t.Fatalf("Y11S4 mismatch: %+v", elems4[0])
	}
}

func TestTimelineAndWorldEvents(t *testing.T) {
	// Build TimelineChannel payload: 1 phase (0x09) + 1 DBNO (0x05) + 1 kill (0x01)
	var tl []byte
	tl = binary.LittleEndian.AppendUint32(tl, 3)
	// Phase
	tl = append(tl, TimelinePhase)
	tl = binary.LittleEndian.AppendUint32(tl, 17622)
	tl = binary.LittleEndian.AppendUint32(tl, 3)
	// DBNO
	tl = append(tl, TimelineDBNO)
	tl = binary.LittleEndian.AppendUint32(tl, 38971)
	tl = binary.LittleEndian.AppendUint64(tl, 0xF0033DA0)
	tl = binary.LittleEndian.AppendUint64(tl, 0x1111)
	tl = binary.LittleEndian.AppendUint64(tl, 0x2222)
	tl = binary.LittleEndian.AppendUint32(tl, 3)
	tl = binary.LittleEndian.AppendUint64(tl, 0x3333)
	tl = binary.LittleEndian.AppendUint64(tl, 0x4444)
	tl = binary.LittleEndian.AppendUint32(tl, 4)
	// Kill
	tl = append(tl, TimelineKill)
	tl = binary.LittleEndian.AppendUint32(tl, 39057)
	tl = binary.LittleEndian.AppendUint64(tl, 0x5555)
	tl = binary.LittleEndian.AppendUint64(tl, 0xF0033DA0)
	tl = binary.LittleEndian.AppendUint64(tl, 0x1111)
	tl = binary.LittleEndian.AppendUint64(tl, 0x2222)
	tl = binary.LittleEndian.AppendUint32(tl, 3)
	tl = binary.LittleEndian.AppendUint64(tl, 0x3333)
	tl = binary.LittleEndian.AppendUint64(tl, 0x4444)
	tl = binary.LittleEndian.AppendUint32(tl, 4)
	tl = append(tl, 1) // headshot

	// WorldChannel payload: mask 0x05, 180000 ms, PhaseAction (0x0008)
	var w []byte
	w = append(w, 0x05)
	w = binary.LittleEndian.AppendUint32(w, 180000)
	w = binary.LittleEndian.AppendUint16(w, PhaseAction)

	// Pack into a 2-section framed file
	var b []byte
	for i := 0; i < 2; i++ {
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = binary.LittleEndian.AppendUint32(b, 0)
	}
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, 40000)
	b = binary.LittleEndian.AppendUint32(b, 2)
	b = binary.LittleEndian.AppendUint32(b, 0)

	addSec := func(hash uint32, tick uint32, payload []byte) {
		b = binary.LittleEndian.AppendUint32(b, hash)
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = append(b, 0)
		b = binary.LittleEndian.AppendUint32(b, 1)
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = binary.LittleEndian.AppendUint32(b, tick)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(payload)))
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = append(b, payload...)
	}
	addSec(TimelineChannel, 39057, tl)
	addSec(WorldChannel, 17630, w)

	f, ok := Frame(b)
	if !ok {
		t.Fatalf("Frame failed")
	}
	evs := TimelineEvents(b, f)
	if len(evs) != 3 {
		t.Fatalf("got %d timeline events, want 3", len(evs))
	}
	if evs[0].Kind != TimelinePhase || evs[0].PhaseCode != 3 {
		t.Fatalf("unexpected phase event: %+v", evs[0])
	}
	if evs[1].Kind != TimelineDBNO || evs[1].VictimAccount != 0x3333 {
		t.Fatalf("unexpected dbno event: %+v", evs[1])
	}
	if evs[2].Kind != TimelineKill || !evs[2].IsHeadshot || evs[2].WeaponID != 0x5555 {
		t.Fatalf("unexpected kill event: %+v", evs[2])
	}

	wevs := WorldEvents(b, f)
	if len(wevs) != 1 || !wevs[0].HasDuration || wevs[0].DurationMs != 180000 || !wevs[0].HasPhase || wevs[0].Phase != PhaseAction {
		t.Fatalf("unexpected world events: %+v", wevs)
	}

	// Corrupted huge event count must be rejected without attempting a huge allocation.
	bad := binary.LittleEndian.AppendUint32(nil, 0x7FFFFFFF)
	if evs, ok := parseTimelineTyped(bad, 0, len(bad)); ok || evs != nil {
		t.Fatalf("expected huge count to be rejected, got ok=%v len=%d", ok, len(evs))
	}
}

func TestOperatorBans(t *testing.T) {
	u32b := func(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
	u64b := func(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }

	// Simulate prelude (tick -1) + in-round post-swap update (tick 49) with 1 active ban and 1 empty slot.
	ops := []Op{
		// Prelude (old half, should be superseded by tick 49)
		{Tick: -1, Code: OpArrayRef, Obj: 0x100, Hash: PropTeam0Bans, Idx: 0, Ref2: 0x200, Hash2: ClassBanSlotVM},
		{Tick: -1, Code: OpRefObj, Obj: 0x200, Hash: PropBanOperator, Ref2: 0x201},
		{Tick: -1, Code: OpSet, Obj: 0x200, Hash: PropBanState, Val: u32b(3)},
		{Tick: -1, Code: OpSet, Obj: 0x201, Hash: PropOperatorPortraitSm, Val: u64b(0xAAAA)},
		// Tick 49 (latest half)
		{Tick: 49, Code: OpArrayRef, Obj: 0x100, Hash: PropTeam0Bans, Idx: 0, Ref2: 0x300, Hash2: ClassBanSlotVM},
		{Tick: 49, Code: OpArrayRef, Obj: 0x100, Hash: PropTeam0Bans, Idx: 1, Ref2: 0x305, Hash2: ClassBanSlotVM},
		{Tick: 49, Code: OpRefObj, Obj: 0x300, Hash: PropBanOperator, Ref2: 0x301},
		{Tick: 49, Code: OpSet, Obj: 0x301, Hash: PropIsAttacker, Val: []byte{1}},
		{Tick: 49, Code: OpSet, Obj: 0x301, Hash: PropOperatorPortraitSm, Val: u64b(0x64D62DC518)},
		{Tick: 49, Code: OpRef, Obj: 0x301, Hash: PropOperatorInfo, Ref2: 0x302},
		{Tick: 49, Code: OpSetObj, Obj: 0x302, Hash: PropBadgeIcon, Val: u64b(0x660F6BBE21)},
		{Tick: 49, Code: OpSetObj, Obj: 0x300, Hash: PropBanHeroTeam, Val: u32b(1)},
		{Tick: 49, Code: OpSet, Obj: 0x300, Hash: PropBanTeamColor, Val: u32b(2)},
		{Tick: 49, Code: OpSet, Obj: 0x300, Hash: PropBanState, Val: u32b(3)},
		{Tick: 49, Code: OpSet, Obj: 0x300, Hash: PropBanResultType, Val: u32b(1)},
		// Empty slot (BanState=0)
		{Tick: 49, Code: OpSet, Obj: 0x305, Hash: PropBanState, Val: u32b(0)},
	}

	bans := OperatorBans(ops)
	if len(bans) != 1 {
		t.Fatalf("got %d bans, want 1: %+v", len(bans), bans)
	}
	b := bans[0]
	if b.Tick != 49 || b.TeamSlot != 0 || !b.IsAttacker || b.BanState != 3 || b.PortraitID != 0x64D62DC518 || b.BadgeIconID != 0x660F6BBE21 {
		t.Fatalf("unexpected ban: %+v", b)
	}
}
