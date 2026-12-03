package format_test

import (
	"encoding/binary"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

func entityRecord(ref uint64, arch uint32, body []byte) []byte {
	size := 4 + len(body)
	b := make([]byte, 12+size)
	binary.LittleEndian.PutUint64(b, ref)
	binary.LittleEndian.PutUint32(b[8:], uint32(size))
	binary.LittleEndian.PutUint32(b[12:], arch)
	copy(b[16:], body)
	return b
}

func entityEntry(recs ...[]byte) []byte {
	b := make([]byte, 2)
	binary.LittleEndian.PutUint16(b, uint16(len(recs)))
	for _, r := range recs {
		b = append(b, r...)
	}
	return b
}

func TestEntityRecordsInEntry(t *testing.T) {
	pay := entityEntry(
		entityRecord(0xF000000000001234, 0xFE857361, []byte{1, 2, 3, 4}),
		entityRecord(0xF000000000005678, 0xFE857360, []byte{0xB8, 9, 8}),
	)
	recs, ok := format.EntityRecordsInEntry(pay, 4242)
	if !ok || len(recs) != 2 {
		t.Fatalf("EntityRecordsInEntry = (%v, %v)", recs, ok)
	}
	if recs[0].Ref != 0xF000000000001234 || recs[0].Archetype != 0xFE857361 || recs[0].Tick != 4242 || len(recs[0].Body) != 4 || len(recs[0].Payload) != 8 {
		t.Fatalf("record 0 = %+v", recs[0])
	}
	if recs[1].Ref != 0xF000000000005678 || len(recs[1].Body) != 3 {
		t.Fatalf("record 1 = %+v", recs[1])
	}
	// Trailing garbage and a truncated record must reject the entry.
	if _, ok := format.EntityRecordsInEntry(append(append([]byte{}, pay...), 0), 0); ok {
		t.Fatal("trailing byte accepted")
	}
	if _, ok := format.EntityRecordsInEntry(pay[:len(pay)-1], 0); ok {
		t.Fatal("truncated record accepted")
	}
	// A count that disagrees with the records must reject the entry.
	bad := append([]byte{}, pay...)
	bad[0] = 3
	if _, ok := format.EntityRecordsInEntry(bad, 0); ok {
		t.Fatal("wrong count accepted")
	}
}

func TestEntityRecordsWholeFile(t *testing.T) {
	entry := entityEntry(entityRecord(0xF0000000000000AA, 0xFE857363, nil))
	// Decompressed stream: prelude of 1 empty block, then one
	// EntityChannel section with one entry holding the record.
	var b []byte
	u32 := func(v uint32) { var t [4]byte; binary.LittleEndian.PutUint32(t[:], v); b = append(b, t[:]...) }
	u32(0)
	u32(0) // block: len 0, 0
	u32(0) // prelude terminator
	u32(99)
	u32(1)
	u32(0) // (N=99, x=1, 0)
	u32(format.EntityChannel)
	u32(0)
	u32(0)
	b = append(b, 0) // section header pad byte
	u32(1)           // entry count
	u32(0)
	u32(7) // entry tick
	u32(uint32(len(entry)))
	u32(0)
	b = append(b, entry...)

	f, ok := format.Frame(b)
	if !ok {
		t.Fatal("Frame rejected the synthetic stream")
	}
	recs := format.EntityRecords(b, f)
	if len(recs) != 1 || recs[0].Ref != 0xF0000000000000AA || recs[0].Tick != 7 || recs[0].Archetype != 0xFE857363 {
		t.Fatalf("EntityRecords = %+v", recs)
	}
	if recs[0].Off < 0 || recs[0].Off+12+recs[0].Size > len(b) {
		t.Fatalf("record offset out of range: %+v", recs[0])
	}
}
