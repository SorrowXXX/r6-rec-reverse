package format

import (
	"encoding/binary"
	"testing"
)

// timelineSection frames one TimelineChannel section with the given entries.
func timelineSection(entries ...[]byte) []byte {
	var b []byte
	u32 := func(v uint32) { b = binary.LittleEndian.AppendUint32(b, v) }
	for i := 0; i < 7; i++ { // two empty prelude blocks, u32 0, (N, x, 0)
		v := uint32(0)
		switch i {
		case 5:
			v = 100
		case 6:
			v = 2
		}
		u32(v)
	}
	u32(0)
	u32(TimelineChannel)
	u32(0)
	u32(0)
	b = append(b, 0)
	u32(uint32(len(entries)))
	u32(0)
	for i, en := range entries {
		u32(uint32(10 + i))
		u32(uint32(len(en)))
		u32(0)
		b = append(b, en...)
	}
	return b
}

func TestTimelineTeamKillSuicideRevive(t *testing.T) {
	var tl []byte
	u32 := func(v uint32) { tl = binary.LittleEndian.AppendUint32(tl, v) }
	u64 := func(v uint64) { tl = binary.LittleEndian.AppendUint64(tl, v) }
	seat := func(id uint64) { u64(id); u64(0x4444); u32(3) }
	u32(3)
	tl = append(tl, TimelineTeamKill)
	u32(100)
	u64(0x5555)
	u64(0xF0000001)
	seat(1)
	seat(2)
	tl = append(tl, 0)
	tl = append(tl, TimelineSuicide)
	u32(200)
	u64(0x5555)
	u64(0xF0000003)
	seat(3)
	tl = append(tl, TimelineRevive)
	u32(300)
	u64(0xF0000004)
	seat(4)
	seat(5)

	older := binary.LittleEndian.AppendUint32(nil, 1)
	older = append(older, TimelinePhase)
	older = binary.LittleEndian.AppendUint32(older, 1)
	older = binary.LittleEndian.AppendUint32(older, 3)

	b := timelineSection(older, tl)
	f, ok := Frame(b)
	if !ok {
		t.Fatal("Frame failed")
	}
	evs := TimelineEvents(b, f)
	if len(evs) != 3 {
		t.Fatalf("got %d events, want the 3 of the last entry", len(evs))
	}
	if evs[0].Kind != TimelineTeamKill || evs[0].ActorAccount != 1 || evs[0].VictimAccount != 2 {
		t.Fatalf("team kill = %+v", evs[0])
	}
	if evs[1].Kind != TimelineSuicide || evs[1].VictimAccount != 3 {
		t.Fatalf("suicide = %+v", evs[1])
	}
	if evs[2].Kind != TimelineRevive || evs[2].ActorAccount != 4 || evs[2].VictimAccount != 5 {
		t.Fatalf("revive = %+v", evs[2])
	}

	// An unreadable last entry must not be replaced by an older, shorter list.
	bad := binary.LittleEndian.AppendUint32(nil, 1)
	bad = append(bad, 0x7F, 0, 0, 0, 0, 0, 0, 0, 0)
	b = timelineSection(older, bad)
	if f, ok = Frame(b); !ok {
		t.Fatal("Frame failed")
	}
	if evs := TimelineEvents(b, f); evs != nil {
		t.Fatalf("unreadable last entry returned %+v, want nil", evs)
	}
}

func TestDetectAnimBlobWithoutMarker(t *testing.T) {
	sc := AnimSchemas[0x2405010A]
	pay := []byte{0x60, 0x73, 0x85, 0xFE, 0x10, 0x04}
	pay = binary.LittleEndian.AppendUint16(pay, sc.Len1)
	blob := make([]byte, sc.Len1)
	binary.LittleEndian.PutUint32(blob, sc.Hash)
	binary.LittleEndian.PutUint32(blob[4:], uint32(sc.Len2))
	binary.LittleEndian.PutUint32(blob[8+int(sc.Len2):], 16) // second sub-block
	pay = append(pay, blob...)
	got, gotSc, ok := DetectAnimBlob(pay)
	if !ok || gotSc.Hash != sc.Hash || len(got) != int(sc.Len1) {
		t.Fatalf("DetectAnimBlob = (%d bytes, %+v, %v)", len(got), gotSc, ok)
	}
	if _, _, ok := DetectAnimBlob(pay[:len(pay)-1]); ok {
		t.Fatal("truncated block accepted")
	}
}

func TestDefuserDisabledTick(t *testing.T) {
	ratio := func(v float64) [][2]float64 { return [][2]float64{{500, v}} }
	for _, tc := range []struct {
		name string
		st   DefuserState
		end  int
		want int
	}{
		{"not planted", DefuserState{EndTick: -1, LastRatioTick: -1}, 600, -1},
		{"end written", DefuserState{Planted: true, EndTick: 510, LastRatioTick: 500, RatioSamples: ratio(0.3)}, 600, 510},
		{"countdown stops before the end", DefuserState{Planted: true, EndTick: -1, LastRatioTick: 500, RatioSamples: ratio(0.3)}, 600, 500},
		{"countdown goes on after the end", DefuserState{Planted: true, EndTick: -1, LastRatioTick: 500, RatioSamples: ratio(0.3)}, 400, -1},
		{"countdown complete", DefuserState{Planted: true, EndTick: -1, LastRatioTick: 500, RatioSamples: ratio(1)}, 600, -1},
		{"no end phase", DefuserState{Planted: true, EndTick: -1, LastRatioTick: 500, RatioSamples: ratio(0.3)}, -1, -1},
	} {
		if got := tc.st.DisabledTick(tc.end); got != tc.want {
			t.Errorf("%s: DisabledTick = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestMarkerTargetRef(t *testing.T) {
	var rec [55]byte
	binary.LittleEndian.PutUint32(rec[0:], 0x3F800000)
	binary.LittleEndian.PutUint64(rec[16:], 0xF0000010)
	binary.LittleEndian.PutUint32(rec[32:], 1)
	binary.LittleEndian.PutUint32(rec[48:], 6)
	b := append([]byte{1, 0}, rec[:]...)
	b = append(b, 0, 0)
	m, err := DecodeMarkerChannel(b)
	if err != nil || len(m.Pings) != 1 || m.Pings[0].OwnerID != 0 || m.Pings[0].TargetRef != 0xF0000010 {
		t.Fatalf("DecodeMarkerChannel = (%+v, %v)", m, err)
	}
}

func TestPlayerSpawnRefsSkipsDeployedObjects(t *testing.T) {
	spawn := func(ref uint64, slots int) []byte {
		body := binary.LittleEndian.AppendUint64(nil, ref)
		body = append(body, make([]byte, 41)...)
		body = binary.LittleEndian.AppendUint32(body, 1)
		body = binary.LittleEndian.AppendUint32(body, 0x8FC28A7A)
		body = append(body, make([]byte, 12)...)
		body = binary.LittleEndian.AppendUint32(body, uint32(slots))
		body = append(body, make([]byte, 16*slots+17)...)
		out := binary.LittleEndian.AppendUint64(nil, ref)
		out = binary.LittleEndian.AppendUint32(out, uint32(4+len(body)))
		out = binary.LittleEndian.AppendUint32(out, 0xFE857361)
		return append(out, body...)
	}
	b := []byte{2, 0}
	b = append(b, spawn(0xF0000001, 23)...)
	b = append(b, spawn(0xF0000002, 3)...)
	f := &File{Blocks: []Block{{Off: 0, Len: len(b)}}}
	refs := playerSpawnRefs(b, f)
	if len(refs) != 1 || !refs[0xF0000001] {
		t.Fatalf("playerSpawnRefs = %v, want only the player", refs)
	}
}
