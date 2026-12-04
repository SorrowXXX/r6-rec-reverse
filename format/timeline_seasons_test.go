package format_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
)

type tlw struct{ bytes.Buffer }

func (w *tlw) u32(v uint32) *tlw {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	w.Write(b[:])
	return w
}
func (w *tlw) u64(v uint64) *tlw {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	w.Write(b[:])
	return w
}
func (w *tlw) seat(pid, img uint64, side uint32) *tlw { return w.u64(pid).u64(img).u32(side) }

// buildTimelineY9S2 mirrors the measured R01 final payload shape.
func buildTimelineY9S2() []byte {
	w := &tlw{}
	w.u32(0) // leading word, always 0 in the measured corpus
	w.u32(2) // kills
	w.u32(10343).u32(1).u64(0xf062e8fa).u32(3)
	w.WriteByte(1)
	w.u32(11194).u32(1).u64(0xf062e8fa).u32(3)
	w.WriteByte(2)
	w.u32(3) // phases
	w.u32(2).u32(1)
	w.u32(6462).u32(2)
	w.u32(20889).u32(3)
	return w.Bytes()
}

func TestDecodeTimelineY9S2(t *testing.T) {
	fr, err := format.DecodeTimelineY9S2(buildTimelineY9S2())
	if err != nil {
		t.Fatalf("DecodeTimelineY9S2: %v", err)
	}
	if len(fr.Kills) != 2 || len(fr.Phases) != 3 {
		t.Fatalf("frame = %+v", fr)
	}
	k := fr.Kills[1]
	if k.Tick != 11194 || k.Kind != 1 || k.KillerRef != 0xf062e8fa || k.Side != 3 || k.Ordinal != 2 {
		t.Fatalf("kill[1] = %+v", k)
	}
	if fr.Phases[0] != (format.TimelinePhaseY9S2{Tick: 2, Code: 1}) ||
		fr.Phases[2] != (format.TimelinePhaseY9S2{Tick: 20889, Code: 3}) {
		t.Fatalf("phases = %+v", fr.Phases)
	}
	// Empty payload (two empty lists) is 12 zero bytes.
	fr, err = format.DecodeTimelineY9S2(make([]byte, 12))
	if err != nil || len(fr.Kills) != 0 || len(fr.Phases) != 0 {
		t.Fatalf("empty frame = (%+v, %v)", fr, err)
	}
}

func TestDecodeTimelineY9S2Rejects(t *testing.T) {
	// Non-zero leading word: an unmeasured first list — must not guess.
	b := buildTimelineY9S2()
	binary.LittleEndian.PutUint32(b[:4], 1)
	if _, err := format.DecodeTimelineY9S2(b); err == nil {
		t.Fatal("non-zero leading word accepted")
	}
	// Truncations.
	full := buildTimelineY9S2()
	for _, n := range []int{0, 4, 11, 20, len(full) - 1} {
		if _, err := format.DecodeTimelineY9S2(full[:n]); err == nil {
			t.Fatalf("truncated payload (%d B) accepted", n)
		}
	}
	// Trailing garbage.
	if _, err := format.DecodeTimelineY9S2(append(buildTimelineY9S2(), 0)); err == nil {
		t.Fatal("trailing byte accepted")
	}
}

// buildTimelineY11S2 mirrors the measured five-list layout.
func buildTimelineY11S2(withObjectives bool) []byte {
	w := &tlw{}
	w.u32(1) // kills
	w.u32(6906).u32(1).seat(0x1111, 0x2222, 3).seat(0x3333, 0x4444, 4).u64(1366019316).u64(0xf0052cf8)
	w.WriteByte(1)
	w.u32(1) // downs
	w.u32(7407).seat(0x1111, 0x2222, 3).seat(0x3333, 0x4444, 4).u64(0xf0052f04)
	w.u32(0) // revives
	w.u32(1) // phases
	w.u32(5433).u32(3)
	if withObjectives {
		w.u32(2) // objectives
		w.u32(11304).u32(1).u64(0xf0052c81).seat(0x27cf1bd0ee15c5f3, 0x1842301c45, 3)
		w.u32(12146).u32(2).u64(0xf0052c81).seat(0x27cf1bd0ee15c5f3, 0x1842301c45, 3)
	}
	return w.Bytes()
}

func TestDecodeTimelineY11S2FiveLists(t *testing.T) {
	fr, err := format.DecodeTimelineY11S2(buildTimelineY11S2(true))
	if err != nil {
		t.Fatalf("DecodeTimelineY11S2: %v", err)
	}
	if len(fr.Kills) != 1 || len(fr.Downs) != 1 || len(fr.Revives) != 0 || len(fr.Phases) != 1 || len(fr.Objectives) != 2 {
		t.Fatalf("frame = %+v", fr)
	}
	if !fr.Kills[0].Headshot || fr.Kills[0].WeaponID != 1366019316 || fr.Downs[0].Kind != 5 {
		t.Fatalf("kills/downs = %+v / %+v", fr.Kills, fr.Downs)
	}
	ob := fr.Objectives[1]
	if ob.Tick != 12146 || ob.ActionKind != 2 || ob.ActorAccount != 0xf0052c81 ||
		ob.Actor.PlayerID != 0x27cf1bd0ee15c5f3 || ob.Actor.ImageID != 0x1842301c45 || ob.Actor.Side != 3 {
		t.Fatalf("objective[1] = %+v", ob)
	}
	if len(fr.Defusers) != 2 || fr.Defusers[1].Kind != 10 || fr.Defusers[1].Tick != 12146 ||
		fr.Defusers[1].ActionKind != 2 || fr.Defusers[1].SourceID != 0xf0052c81 || fr.Defusers[1].Actor != ob.Actor {
		t.Fatalf("defusers = %+v", fr.Defusers)
	}
	// A payload ending exactly after the phases (no fifth count word) is
	// rejected: every measured real payload carries it.
	if fr, err = format.DecodeTimelineY11S2(buildTimelineY11S2(false)); err == nil {
		t.Fatalf("phases-final frame accepted: %+v", fr)
	}
}

// Negative controls: the season variants must not frame each other's
// payloads.
func TestTimelineSeasonNegativeControls(t *testing.T) {
	y9s2 := buildTimelineY9S2()
	y11s2 := buildTimelineY11S2(true)

	// Y11S1 flat layout: [u32 n][n x 57 B].
	w := &tlw{}
	w.u32(1)
	w.u32(500).u32(1).u64(101).u64(202).u64(1366019316).u64(0)
	w.WriteByte(1)
	w.u64(0).u64(0) // 57 B record total: 4+4+8+8+8+8+1+16
	y11s1 := w.Bytes()
	if len(y11s1) != 4+57 {
		t.Fatalf("synthetic Y11S1 payload is %d B", len(y11s1))
	}

	y11s3, err := rectest.EncodeTimelineY11S3([]format.TimelineEventY11S3{{
		Kind: 1, Tick: 500, WeaponID: 1366019316,
		Actor: format.TimelineSeat{PlayerID: 101, Side: 3}, Target: format.TimelineSeat{PlayerID: 202, Side: 4},
	}})
	if err != nil {
		t.Fatalf("EncodeTimelineY11S3: %v", err)
	}

	if _, err := format.DecodeTimelineY9S2(y11s1); err == nil {
		t.Fatal("Y9S2 decoder framed a Y11S1 payload")
	}
	if _, err := format.DecodeTimelineY9S2(y11s2); err == nil {
		t.Fatal("Y9S2 decoder framed a Y11S2 payload")
	}
	if _, err := format.DecodeTimelineY9S2(y11s3); err == nil {
		t.Fatal("Y9S2 decoder framed a Y11S3 payload")
	}
	if _, err := format.DecodeTimelineY11S2(y9s2); err == nil {
		t.Fatal("Y11S2 decoder framed a Y9S2 payload")
	}
	if _, err := format.DecodeTimelineY11S2(y11s3); err == nil {
		t.Fatal("Y11S2 decoder framed a Y11S3 payload")
	}
	if _, err := format.DecodeTimelineY11S1(y9s2); err == nil {
		t.Fatal("Y11S1 decoder framed a Y9S2 payload")
	}
	if _, err := format.DecodeTimelineY11S3(y9s2); err == nil {
		t.Fatal("Y11S3 decoder framed a Y9S2 payload")
	}
	if _, err := format.DecodeTimelineY11S3(y11s2); err == nil {
		t.Fatal("Y11S3 decoder framed a Y11S2 payload")
	}
}
