package main

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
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

func TestContainerSummaryV7(t *testing.T) {
	spawnAndUpdate := entryOf(
		recordU16(0xAAAA, 0xFE857361, []byte{1, 2, 3, 4}),
		recordU16(0xBBBB, 0xFE857360, []byte{5, 6, 7, 8}),
	)
	destroy := entryOf(recordU16(0xAAAA, 0xFE857363, nil))
	rep := &rec.Replay{Container: &rec.Container{
		Version: 7,
		Blocks: []rec.Block{{
			BlockKey: 0, BackingID: 0, FirstFrame: 0, LastFrame: 2,
			Streams: []rec.Stream{
				{Kind: format.EntityChannel, Key: 1, Records: []rec.Record{
					{Frame: 0, Data: nil},
					{Frame: 1, Data: spawnAndUpdate},
					{Frame: 2, Data: destroy},
				}},
				{Kind: format.WorldChannel, Key: 2, Records: []rec.Record{
					{Frame: 0, Data: nil},
					{Frame: 1, Data: []byte{1, 2, 3}},
				}},
			},
		}},
	}}
	rows := containerSummary(rep)
	if len(rows) != 2 {
		t.Fatalf("got %d channel rows, want 2", len(rows))
	}
	var ent *streamSummary
	for i := range rows {
		if rows[i].Hash == format.EntityChannel {
			ent = &rows[i]
		}
	}
	if ent == nil {
		t.Fatal("no EntityChannel row")
	}
	if ent.Entries != 2 || ent.Records != 3 || ent.Unframed != 0 {
		t.Fatalf("entity summary = %+v", *ent)
	}
	if ent.Kinds[0x61] != 1 || ent.Kinds[0x60] != 1 || ent.Kinds[0x63] != 1 {
		t.Fatalf("entity kinds = %v", ent.Kinds)
	}
}
