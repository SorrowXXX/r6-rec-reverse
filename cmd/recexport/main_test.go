package main

import (
	"bytes"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

func TestBuildExportOnSyntheticReplay(t *testing.T) {
	c := &rec.Container{
		Version:    8,
		Label:      "UNKNOWN",
		FirstFrame: 0,
		LastFrame:  1,
		Header:     rec.Header{Pairs: []rec.Pair{{Key: "version", Value: "Y11S1_Alpha03"}, {Key: "code", Value: "9500000"}}},
		FrameTimes: []rec.FrameTime{{Frame: 0, Seconds: 0}, {Frame: 1, Seconds: 0.016}},
		RegistryRows: []rec.RegistryRow{
			{Key: 1, Kind: format.WorldChannel, FirstFrame: 0, LastFrame: 1, BackingID: 1, Payload: rectest.EncodeWorldChannel(format.WorldFrame{HasPhaseMask: true, PhaseMask: 0x0004})},
		},
		Blocks: []rec.Block{{
			BlockKey: 0, BackingID: 0, FirstFrame: 0, LastFrame: 1,
			Streams: []rec.Stream{{
				Kind: format.WorldChannel, Key: 1,
				Records: []rec.Record{
					{Frame: 0, Data: nil},
					{Frame: 1, Data: rectest.EncodeWorldChannel(format.WorldFrame{HasPhaseMask: true, PhaseMask: 0x0008})},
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
	doc, err := buildExport(rep)
	if err != nil {
		t.Fatalf("buildExport: %v", err)
	}
	if doc.Version != "Y11S1_Alpha03" || doc.Code != "9500000" {
		t.Fatalf("header = %+v", doc)
	}
	if len(doc.World) == 0 {
		t.Fatal("no world events exported from the synthetic replay")
	}
	if doc.RecordCounts == nil {
		t.Fatal("record counts missing")
	}
}
