package rec

import (
	"bytes"
	"math"
	"testing"
)

func sampleV8Container() *Container {
	return &Container{
		Version:    8,
		Label:      "UNKNOWN",
		FirstFrame: 0,
		LastFrame:  2,
		Header: Header{
			Pairs: []Pair{
				{Key: "version", Value: "Y11S1_Alpha03"},
				{Key: "code", Value: "9838928"},
				{Key: "worldid", Value: "407193663917"},
				{Key: "teamscore0", Value: "1"},
				{Key: "teamscore1", Value: "0"},
				{Key: "endtime", Value: "1792340500000"},
			},
		},
		OpaqueHeaderValue: 0x005F5E1001234567,
		FrameTimes: []FrameTime{
			{Frame: 0, Seconds: 0.0},
			{Frame: 1, Seconds: 1.0 / 60.0},
			{Frame: 2, Seconds: 2.0 / 60.0},
		},
		RegistryRows: []RegistryRow{
			{Key: 0x1111, Kind: 0x1C78F6E3, FirstFrame: 0, LastFrame: 2, Flag: 0, BackingID: 1, Payload: []byte{0x05, 0xA0, 0x86, 0x01, 0x00, 0x04, 0x00}},
			{Key: 0x2222, Kind: 0x67425EBE, FirstFrame: 0, LastFrame: 2, Flag: 0, BackingID: 2, Payload: nil},
		},
		Blocks: []Block{
			{
				BlockKey:   0,
				BackingID:  0,
				FirstFrame: 0,
				LastFrame:  2,
				Streams: []Stream{
					{
						Kind: 0x1C78F6E3,
						Key:  0x1111,
						Flag: 0,
						Records: []Record{
							{Frame: 0, Data: nil},
							{Frame: 1, Data: []byte{0x04, 0x08, 0x00}},
							{Frame: 2, Data: nil},
						},
					},
					{
						Kind: 0x67425EBE,
						Key:  0x2222,
						Flag: 0,
						Records: []Record{
							{Frame: 0, Data: nil},
							{Frame: 2, Data: nil},
						},
					},
				},
			},
		},
	}
}

func TestV8ContainerRoundTripCompressedAndDirect(t *testing.T) {
	src := sampleV8Container()
	for _, compressed := range []bool{false, true} {
		raw, err := EncodeV8(src, compressed)
		if err != nil {
			t.Fatalf("EncodeV8(compressed=%v): %v", compressed, err)
		}
		rep, err := Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("Decode(compressed=%v): %v", compressed, err)
		}
		if rep.Container == nil {
			t.Fatalf("expected non-nil Container for compressed=%v", compressed)
		}
		c := rep.Container
		if c.Version != 8 || c.Label != "UNKNOWN" {
			t.Fatalf("unexpected header version=%d label=%q", c.Version, c.Label)
		}
		if got := c.Header.Get("endtime"); got != "1792340500000" {
			t.Fatalf("endtime after teamscore1 dropped: got %q", got)
		}
		sec, ok := c.FrameSeconds(1)
		if !ok || math.Abs(sec-1.0/60.0) > 1e-12 {
			t.Fatalf("FrameSeconds(1) = (%v, %v)", sec, ok)
		}
		if math.Abs(c.DurationSeconds()-2.0/60.0) > 1e-12 {
			t.Fatalf("DurationSeconds() = %v", c.DurationSeconds())
		}
		if len(c.PreludeKinds) != 2 || c.PreludeKinds[0] != 0x1C78F6E3 || c.PreludeKinds[1] != 0x67425EBE {
			t.Fatalf("PreludeKinds = %#x", c.PreludeKinds)
		}
		op, ok := c.Opening(0x1C78F6E3)
		if !ok || len(op) != 7 {
			t.Fatalf("Opening(WorldChannel) = (%x, %v)", op, ok)
		}
		if len(rep.Data) == 0 {
			t.Fatalf("expected non-empty reconstructed stream Data")
		}
	}
}

func TestContainerMergeStreamsDedup(t *testing.T) {
	c := &Container{
		Version:    8,
		FirstFrame: 0,
		LastFrame:  5,
		RegistryRows: []RegistryRow{
			{Key: 1, Kind: 0x1C78F6E3, FirstFrame: 0, LastFrame: 5, BackingID: 1, Payload: []byte{0x04, 0x04, 0x00}},
		},
		Blocks: []Block{
			{
				BlockKey: 0, BackingID: 0, FirstFrame: 0, LastFrame: 2,
				Streams: []Stream{{
					Kind: 0x1C78F6E3, Key: 1,
					Records: []Record{
						{Frame: 0, Data: []byte{0x04, 0x04, 0x00}}, // opening duplicate -> strip
						{Frame: 1, Data: []byte{0x04, 0x08, 0x00}},
					},
				}},
			},
			{
				BlockKey: 1, BackingID: 1, FirstFrame: 2, LastFrame: 5,
				Streams: []Stream{{
					Kind: 0x1C78F6E3, Key: 1,
					Records: []Record{
						{Frame: 1, Data: []byte{0x04, 0x08, 0x00}}, // prior-segment repeat -> strip
						{Frame: 4, Data: []byte{0x04, 0x10, 0x00}},
						{Frame: 5, Data: nil}, // closing empty sentinel -> strip
					},
				}},
			},
		},
	}
	merged := c.MergeStreams()
	recs := merged[0x1C78F6E3]
	if len(recs) != 2 || recs[0].Frame != 1 || recs[1].Frame != 4 {
		t.Fatalf("MergeStreams = %+v, want frames [1, 4]", recs)
	}
}
