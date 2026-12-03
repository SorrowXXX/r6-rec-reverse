package main

import (
	"encoding/binary"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// u16Entry builds one EntityChannel entry payload in the pre-Y10
// (u16 size) layout holding a single record of the given archetype.
func u16Entry(arch uint32, body []byte) []byte {
	size := 4 + len(body)
	b := make([]byte, 2+10+size)
	binary.LittleEndian.PutUint16(b, 1)
	binary.LittleEndian.PutUint64(b[2:], 0x42)
	binary.LittleEndian.PutUint16(b[10:], uint16(size))
	binary.LittleEndian.PutUint32(b[12:], arch)
	copy(b[16:], body)
	return b
}

func TestBuildContainerExport(t *testing.T) {
	c := &rec.Container{
		Version:    7,
		Label:      "UNKNOWN",
		FirstFrame: 0,
		LastFrame:  10,
		Header:     rec.Header{Pairs: []rec.Pair{{Key: "version", Value: "Y8S1"}, {Key: "code", Value: "7441957"}}},
		FrameTimes: []rec.FrameTime{{Frame: 0, Seconds: 0}, {Frame: 10, Seconds: 2.5}},
		Blocks: []rec.Block{{
			FirstFrame: 0,
			LastFrame:  10,
			Streams: []rec.Stream{
				{Kind: format.EntityChannel, Records: []rec.Record{
					{Frame: 3, Data: u16Entry(0xFE857360, []byte{1, 2, 3, 4})},
					{Frame: 4, Data: u16Entry(0xFE857363, []byte{5, 6, 7, 8})},
				}},
				{Kind: format.WorldChannel, Records: []rec.Record{
					{Frame: 3, Data: []byte{0x00}},
				}},
			},
		}},
	}
	r := &rec.Replay{Header: c.Header, Container: c}
	doc, err := buildContainerExport(r)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Source != "container" {
		t.Fatalf("source = %q", doc.Source)
	}
	if doc.RecordCounts["update"] != 1 || doc.RecordCounts["destroy"] != 1 {
		t.Fatalf("record counts = %v", doc.RecordCounts)
	}
	if doc.ChannelEntries["EntityChannel"] != 2 || doc.ChannelEntries["WorldChannel"] != 1 {
		t.Fatalf("channel entries = %v", doc.ChannelEntries)
	}
	if doc.DurationSeconds != 2.5 {
		t.Fatalf("duration = %v", doc.DurationSeconds)
	}
}
