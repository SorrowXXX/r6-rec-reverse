package rec_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// The V4 entity stream kind: not the later EntityChannel hash, and its
// channel name is not yet known (measured on the Y6S1 replays).
const entityKindV4 = 0x97324344

func sampleV4Container() *rec.Container {
	worldPayload := []byte{0x05, 0xA0, 0x86, 0x01, 0x00, 0x04, 0x00}
	return &rec.Container{
		Version:    4,
		Label:      "Unofficial_4.4.2",
		FirstFrame: 0,
		LastFrame:  2,
		Header: rec.Header{
			Pairs: []rec.Pair{
				{Key: "version", Value: "6185636"},
				{Key: "datetime", Value: "2021-05-14-21-40-25"},
				{Key: "id", Value: "4042a3fd-c58c-47f9-969d-84e33676545b"},
			},
		},
		FrameTimes: []rec.FrameTime{
			{Frame: 0, Seconds: 0.0},
			{Frame: 1, Seconds: 1.0 / 60.0},
			{Frame: 2, Seconds: 2.0 / 60.0},
		},
		RegistryRows: []rec.RegistryRow{
			{Key: 0x1111, Kind: 0x1C78F6E3, FirstFrame: 0, LastFrame: 2, Flag: 0, BackingID: 1, Payload: worldPayload},
			{Key: 0x2222, Kind: entityKindV4, FirstFrame: 0, LastFrame: 2, Flag: 1, BackingID: 2, Payload: []byte{0x62, 0x73, 0x85, 0xFE, 0x00, 0x00, 0x00, 0x00}},
		},
		Blocks: []rec.Block{
			{
				BlockKey:   0,
				BackingID:  1,
				FirstFrame: 0,
				LastFrame:  2,
				Streams: []rec.Stream{
					{
						Kind: 0x1C78F6E3,
						Key:  0x1111,
						Flag: 0,
						Records: []rec.Record{
							{Frame: 0, Data: worldPayload}, // opening duplicate -> stripped by MergeStreams
							{Frame: 1, Data: []byte{0x04, 0x08, 0x00}},
						},
					},
					{
						Kind: entityKindV4,
						Key:  0x2222,
						Flag: 1,
						Records: []rec.Record{
							{Frame: 0, Data: nil}, // empty placeholder -> stripped by MergeStreams
							{Frame: 2, Data: []byte{0x60, 0x73, 0x85, 0xFE, 0x01}},
						},
					},
				},
			},
		},
	}
}

func TestV4ContainerDecode(t *testing.T) {
	raw, err := rectest.EncodeV4(sampleV4Container())
	if err != nil {
		t.Fatalf("EncodeV4: %v", err)
	}
	rep, err := rec.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if rep.Container == nil {
		t.Fatalf("expected non-nil Container")
	}
	c := rep.Container
	if c.Version != 4 || c.Label != "Unofficial_4.4.2" {
		t.Fatalf("unexpected header version=%d label=%q", c.Version, c.Label)
	}
	if got := c.Header.Get("version"); got != "6185636" {
		t.Fatalf("version pair = %q", got)
	}
	if got := c.Header.Get("id"); got != "4042a3fd-c58c-47f9-969d-84e33676545b" {
		t.Fatalf("id pair after the first pairs dropped: got %q", got)
	}
	sec, ok := c.FrameSeconds(1)
	if !ok || math.Abs(sec-1.0/60.0) > 1e-12 {
		t.Fatalf("FrameSeconds(1) = (%v, %v)", sec, ok)
	}
	if math.Abs(c.DurationSeconds()-2.0/60.0) > 1e-12 {
		t.Fatalf("DurationSeconds() = %v", c.DurationSeconds())
	}
	if len(c.PreludeKinds) != 2 || c.PreludeKinds[0] != 0x1C78F6E3 || c.PreludeKinds[1] != entityKindV4 {
		t.Fatalf("PreludeKinds = %#x", c.PreludeKinds)
	}
	op, ok := c.Opening(0x1C78F6E3)
	if !ok || len(op) != 7 {
		t.Fatalf("Opening(WorldChannel) = (%x, %v)", op, ok)
	}
	if len(rep.Data) == 0 {
		t.Fatalf("expected non-empty reconstructed stream Data")
	}
	merged := c.MergeStreams()
	if recs := merged[0x1C78F6E3]; len(recs) != 1 || recs[0].Frame != 1 {
		t.Fatalf("MergeStreams WorldChannel = %+v, want one record at frame 1", recs)
	}
	if recs := merged[entityKindV4]; len(recs) != 1 || recs[0].Frame != 2 {
		t.Fatalf("MergeStreams entity kind = %+v, want one record at frame 2", recs)
	}
}

// TestDecodeContainerRejectsV4TableOffOverflow verifies that a crafted V4
// trailer with tableOff near 2^64 is rejected without uint64 wraparound panic.
func TestDecodeContainerRejectsV4TableOffOverflow(t *testing.T) {
	raw := make([]byte, 64)
	copy(raw[0:4], []byte{0x28, 0xB5, 0x2F, 0xFD})                     // zstd magic
	binary.LittleEndian.PutUint64(raw[len(raw)-16:], math.MaxUint64-2) // tableOff + 4 wraps to 1
	copy(raw[len(raw)-8:], []byte{0x49, 0xCC, 0xD5, 0x76, 0xF4, 0x05, 0x5A, 0x22})
	if _, _, err := rec.DecodeContainer(raw); err == nil {
		t.Fatalf("expected error on crafted V4 tableOff overflow, got nil")
	}
}

// Streams keeps each stream's own records (the V4 entity channel has one
// stream per entity) and strips the same placeholders as MergeStreams.
func TestV4ContainerStreams(t *testing.T) {
	c := sampleV4Container()
	c.Blocks = append(c.Blocks, rec.Block{Streams: []rec.Stream{
		{Kind: entityKindV4, Key: 0x2222, Flag: 1, Records: []rec.Record{
			{Frame: 2, Data: []byte{0x60, 0x73, 0x85, 0xFE, 0x01}}, // prior-segment repeat -> stripped
			{Frame: 3, Data: []byte{0x63, 0x73, 0x85, 0xFE}},
		}},
		{Kind: entityKindV4, Key: 0x3333, Flag: 1, Records: []rec.Record{{Frame: 3, Data: []byte{0x63, 0x73, 0x85, 0xFE}}}},
	}})
	st := c.Streams()
	if len(st) != 3 {
		t.Fatalf("Streams = %d streams, want 3", len(st))
	}
	if st[0].Kind != 0x1C78F6E3 || len(st[0].Records) != 1 || st[0].Records[0].Frame != 1 {
		t.Fatalf("world stream = %+v", st[0])
	}
	if st[1].Key != 0x2222 || len(st[1].Records) != 2 || st[1].Records[0].Frame != 2 || st[1].Records[1].Frame != 3 {
		t.Fatalf("entity stream 0x2222 = %+v", st[1])
	}
	if st[2].Key != 0x3333 || len(st[2].Records) != 1 {
		t.Fatalf("entity stream 0x3333 = %+v", st[2])
	}
	if n := len(c.MergeStreams()[entityKindV4]); n != 3 {
		t.Fatalf("MergeStreams entity records = %d, want 3", n)
	}
}
