package format_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// entityRecordU16 builds one record in the pre-Y10 layout:
// [ref u64][size u16][archetype u32][body].
func entityRecordU16(ref uint64, arch uint32, body []byte) []byte {
	size := 4 + len(body)
	b := make([]byte, 10+size)
	binary.LittleEndian.PutUint64(b, ref)
	binary.LittleEndian.PutUint16(b[8:], uint16(size))
	binary.LittleEndian.PutUint32(b[10:], arch)
	copy(b[14:], body)
	return b
}

func entityEntryU16(recs ...[]byte) []byte {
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
	payload := entityEntryU16(
		entityRecordU16(0x1111, 0xFE857361, []byte{1, 2, 3, 4, 5, 6, 7, 8}),
		entityRecordU16(0x2222, 0xFE857362, []byte{9, 10, 11, 12}),
	)
	recs, ok := format.EntityRecordsInEntryU16(payload, 77)
	if !ok {
		t.Fatal("u16 entry did not frame exactly")
	}
	if len(recs) != 2 {
		t.Fatalf("got %d records, want 2", len(recs))
	}
	r0 := recs[0]
	if r0.Ref != 0x1111 || r0.Archetype != 0xFE857361 || r0.Size != 12 || r0.Tick != 77 {
		t.Fatalf("record 0 fields wrong: %+v", r0)
	}
	if !bytes.Equal(r0.Body, []byte{1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Fatalf("record 0 body = %v", r0.Body)
	}
	if !bytes.Equal(r0.Payload, append([]byte{0x61, 0x73, 0x85, 0xFE}, r0.Body...)) {
		t.Fatalf("record 0 payload = %v", r0.Payload)
	}
	if recs[1].Ref != 0x2222 || recs[1].Size != 8 {
		t.Fatalf("record 1 fields wrong: %+v", recs[1])
	}
}

func TestEntityRecordsLayoutsRejectEachOther(t *testing.T) {
	u16Payload := entityEntryU16(entityRecordU16(0x1, 0xFE857361, []byte{1, 2, 3, 4}))
	if _, ok := format.EntityRecordsInEntry(u16Payload, 0); ok {
		t.Fatal("u32 walker accepted a u16 entry")
	}
	u32Payload := entityEntry(entityRecord(0x1, 0xFE857361, []byte{1, 2, 3, 4}))
	if _, ok := format.EntityRecordsInEntryU16(u32Payload, 0); ok {
		t.Fatal("u16 walker accepted a u32 entry")
	}
	// Auto accepts both, in the right layout.
	if recs, ok := format.EntityRecordsInEntryAuto(u16Payload, 0); !ok || len(recs) != 1 || recs[0].Size != 8 {
		t.Fatalf("auto on u16 entry: ok=%v recs=%v", ok, recs)
	}
	if recs, ok := format.EntityRecordsInEntryAuto(u32Payload, 0); !ok || len(recs) != 1 || recs[0].Size != 8 {
		t.Fatalf("auto on u32 entry: ok=%v recs=%v", ok, recs)
	}
}

func TestEntityRecordsInEntryU16Truncated(t *testing.T) {
	payload := entityEntryU16(entityRecordU16(0x1, 0xFE857361, []byte{1, 2, 3, 4, 5, 6, 7, 8}))
	if _, ok := format.EntityRecordsInEntryU16(payload[:len(payload)-1], 0); ok {
		t.Fatal("truncated u16 entry framed exactly")
	}
	if _, ok := format.EntityRecordsInEntryU16(payload[:5], 0); ok {
		t.Fatal("severely truncated u16 entry framed exactly")
	}
}
