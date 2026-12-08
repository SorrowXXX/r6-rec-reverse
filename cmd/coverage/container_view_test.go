package main

import (
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// The rebuilt view must follow the prelude + sections model, with one prelude
// block per registry row and one entry per merged timed record.
func TestContainerViewFramesAsModernFile(t *testing.T) {
	c := &rec.Container{
		FirstFrame: 0,
		RegistryRows: []rec.RegistryRow{
			{Key: 1, Kind: secRecords, Payload: []byte{1, 2, 3}},
			{Key: 2, Kind: sec3D6A, Payload: []byte{4}},
		},
		Blocks: []rec.Block{{Streams: []rec.Stream{
			{Kind: secRecords, Key: 1, Records: []rec.Record{{Frame: 5, Data: []byte{9, 9}}, {Frame: 7, Data: []byte{8}}}},
		}}},
	}
	view, kinds, _ := containerView(c)
	if len(kinds) != 2 || kinds[0] != secRecords || kinds[1] != sec3D6A {
		t.Fatalf("kinds = %x", kinds)
	}
	s := newScanner(view)
	s.maxPrelude = len(kinds)
	if !s.frameFile() {
		t.Fatal("view does not follow the prelude + sections model")
	}
	if len(s.blocks) != 2 || len(s.secs) != 1 || s.secs[0].hash != secRecords {
		t.Fatalf("blocks %d secs %+v", len(s.blocks), s.secs)
	}
	if n := len(s.secs[0].entries); n == 0 || n > 2 {
		t.Fatalf("entries = %d", n)
	}
}
