package format_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// recordU16 builds one record in the pre-Y10 layout:
// [ref u64][size u16][archetype u32][body].
func recordU16(ref uint64, arch uint32, body []byte) []byte {
	size := 4 + len(body)
	b := make([]byte, 10+size)
	binary.LittleEndian.PutUint64(b, ref)
	binary.LittleEndian.PutUint16(b[8:], uint16(size))
	binary.LittleEndian.PutUint32(b[10:], arch)
	copy(b[14:], body)
	return b
}

// recordU32 builds one record in the current (Y11) layout.
func recordU32(ref uint64, arch uint32, body []byte) []byte {
	size := 4 + len(body)
	b := make([]byte, 12+size)
	binary.LittleEndian.PutUint64(b, ref)
	binary.LittleEndian.PutUint32(b[8:], uint32(size))
	binary.LittleEndian.PutUint32(b[12:], arch)
	copy(b[16:], body)
	return b
}

func entryOf(recs ...[]byte) []byte {
	var buf bytes.Buffer
	var n [2]byte
	binary.LittleEndian.PutUint16(n[:], uint16(len(recs)))
	buf.Write(n[:])
	for _, r := range recs {
		buf.Write(r)
	}
	return buf.Bytes()
}

func TestEntityRecordsInEntryU16(t *testing.T) {
	payload := entryOf(
		recordU16(0x1111, 0xFE857361, []byte{1, 2, 3, 4, 5, 6, 7, 8}),
		recordU16(0x2222, 0xFE857362, []byte{9, 10, 11, 12}),
	)
	recs, ok := format.EntityRecordsInEntryU16(payload, 77)
	if !ok {
		t.Fatal("u16 entry did not frame exactly")
	}
	if len(recs) != 2 {
		t.Fatalf("got %d records, want 2", len(recs))
	}
	r0 := recs[0]
	if r0.Ref != 0x1111 || r0.Kind != 0x61 || r0.Tick != 77 {
		t.Fatalf("record 0 fields wrong: %+v", r0)
	}
	if !bytes.Equal(r0.Payload, append([]byte{0x61, 0x73, 0x85, 0xFE}, []byte{1, 2, 3, 4, 5, 6, 7, 8}...)) {
		t.Fatalf("record 0 payload = %v", r0.Payload)
	}
	if recs[1].Ref != 0x2222 || recs[1].Kind != 0x62 {
		t.Fatalf("record 1 fields wrong: %+v", recs[1])
	}
}

func TestEntityRecordsLayoutsRejectEachOther(t *testing.T) {
	u16Payload := entryOf(recordU16(0x1, 0xFE857361, []byte{1, 2, 3, 4}))
	if _, ok := format.EntityRecordsInEntry(u16Payload, 0); ok {
		t.Fatal("u32 walker accepted a u16 entry")
	}
	u32Payload := entryOf(recordU32(0x1, 0xFE857361, []byte{1, 2, 3, 4}))
	if _, ok := format.EntityRecordsInEntryU16(u32Payload, 0); ok {
		t.Fatal("u16 walker accepted a u32 entry")
	}
	if recs, ok := format.EntityRecordsInEntryAuto(u16Payload, 0); !ok || len(recs) != 1 {
		t.Fatalf("auto on u16 entry: ok=%v n=%d", ok, len(recs))
	}
	if recs, ok := format.EntityRecordsInEntryAuto(u32Payload, 0); !ok || len(recs) != 1 {
		t.Fatalf("auto on u32 entry: ok=%v n=%d", ok, len(recs))
	}
}

func TestEntityRecordsInEntryU16Truncated(t *testing.T) {
	payload := entryOf(recordU16(0x1, 0xFE857361, []byte{1, 2, 3, 4, 5, 6, 7, 8}))
	if _, ok := format.EntityRecordsInEntryU16(payload[:len(payload)-1], 0); ok {
		t.Fatal("truncated u16 entry framed exactly")
	}
	if _, ok := format.EntityRecordsInEntryU16(payload[:5], 0); ok {
		t.Fatal("severely truncated u16 entry framed exactly")
	}
}

func TestWalkEntitiesU16OnSyntheticReplay(t *testing.T) {
	entityEntry := entryOf(
		recordU16(0xAAAA, 0xFE857361, []byte{1, 2, 3, 4}),
		recordU16(0xBBBB, 0xFE857360, []byte{5, 6, 7, 8}),
	)
	c := &rec.Container{
		Version:    8,
		Label:      "UNKNOWN",
		FirstFrame: 0,
		LastFrame:  1,
		Header:     rec.Header{Pairs: []rec.Pair{{Key: "version", Value: "Y9S1"}, {Key: "code", Value: "8211379"}}},
		FrameTimes: []rec.FrameTime{{Frame: 0, Seconds: 0}, {Frame: 1, Seconds: 0.016}},
		RegistryRows: []rec.RegistryRow{
			{Key: 1, Kind: format.WorldChannel, FirstFrame: 0, LastFrame: 1, BackingID: 1, Payload: rectest.EncodeWorldChannel(format.WorldFrame{HasPhaseMask: true, PhaseMask: 0x0004})},
		},
		Blocks: []rec.Block{{
			BlockKey: 0, BackingID: 0, FirstFrame: 0, LastFrame: 1,
			Streams: []rec.Stream{{
				Kind: format.EntityChannel, Key: 1,
				Records: []rec.Record{
					{Frame: 0, Data: nil},
					{Frame: 1, Data: entityEntry},
				},
			}},
		}},
	}
	raw, err := rectest.EncodeV8(c, true)
	if err != nil {
		t.Fatalf("EncodeV8: %v", err)
	}
	rep, err := rec.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	f, ok := format.Frame(rep.Data)
	if !ok {
		t.Fatal("synthetic replay did not frame")
	}
	var got []format.EntityRecord
	format.WalkEntitiesU16(rep.Data, f, func(r format.EntityRecord) { got = append(got, r) })
	if len(got) != 2 || got[0].Ref != 0xAAAA || got[0].Kind != 0x61 || got[1].Ref != 0xBBBB || got[1].Kind != 0x60 {
		t.Fatalf("WalkEntitiesU16 got %+v", got)
	}
	n := 0
	format.WalkEntities(rep.Data, f, func(r format.EntityRecord) { n++ })
	if n != 0 {
		t.Fatalf("u32 WalkEntities read %d records of a u16 file, want 0", n)
	}
}

func TestEntityRecordsInEntryForCode(t *testing.T) {
	u16Payload := entryOf(recordU16(0x1, 0xFE857361, []byte{1, 2, 3, 4}))
	u32Payload := entryOf(recordU32(0x1, 0xFE857361, []byte{1, 2, 3, 4}))
	// Measured u16 codes (Y8S4, Y9S1): u16 accepted, u32 rejected.
	for _, code := range []int{7958800, 8211379} {
		if _, ok := format.EntityRecordsInEntryForCode(u16Payload, 0, code); !ok {
			t.Fatalf("code %d: u16 entry rejected", code)
		}
		if _, ok := format.EntityRecordsInEntryForCode(u32Payload, 0, code); ok {
			t.Fatalf("code %d: u32 entry accepted under the u16 layout", code)
		}
	}
	// Measured u32 codes (Y9S2 beta, Y10S3, Y11S1): u32 accepted, u16 rejected.
	for _, code := range []int{8365666, 9319182, 9540659} {
		if _, ok := format.EntityRecordsInEntryForCode(u32Payload, 0, code); !ok {
			t.Fatalf("code %d: u32 entry rejected", code)
		}
		if _, ok := format.EntityRecordsInEntryForCode(u16Payload, 0, code); ok {
			t.Fatalf("code %d: u16 entry accepted under the u32 layout", code)
		}
	}
	// Unmeasured window and unknown code: exactness decides, both fit.
	for _, code := range []int{0, 8300000} {
		if _, ok := format.EntityRecordsInEntryForCode(u16Payload, 0, code); !ok {
			t.Fatalf("code %d: u16 entry rejected in the auto window", code)
		}
		if _, ok := format.EntityRecordsInEntryForCode(u32Payload, 0, code); !ok {
			t.Fatalf("code %d: u32 entry rejected in the auto window", code)
		}
	}
}
