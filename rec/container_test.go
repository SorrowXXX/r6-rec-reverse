package rec_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

func sampleV8Container() *rec.Container {
	return &rec.Container{
		Version:    8,
		Label:      "UNKNOWN",
		FirstFrame: 0,
		LastFrame:  2,
		Header: rec.Header{
			Pairs: []rec.Pair{
				{Key: "version", Value: "Y11S1_Alpha03"},
				{Key: "code", Value: "9838928"},
				{Key: "worldid", Value: "407193663917"},
				{Key: "teamscore0", Value: "1"},
				{Key: "teamscore1", Value: "0"},
				{Key: "endtime", Value: "1792340500000"},
			},
		},
		OpaqueHeaderValue: 0x005F5E1001234567,
		FrameTimes: []rec.FrameTime{
			{Frame: 0, Seconds: 0.0},
			{Frame: 1, Seconds: 1.0 / 60.0},
			{Frame: 2, Seconds: 2.0 / 60.0},
		},
		RegistryRows: []rec.RegistryRow{
			{Key: 0x1111, Kind: 0x1C78F6E3, FirstFrame: 0, LastFrame: 2, Flag: 0, BackingID: 1, Payload: []byte{0x05, 0xA0, 0x86, 0x01, 0x00, 0x04, 0x00}},
			{Key: 0x2222, Kind: 0x67425EBE, FirstFrame: 0, LastFrame: 2, Flag: 0, BackingID: 2, Payload: nil},
		},
		Blocks: []rec.Block{
			{
				BlockKey:   0,
				BackingID:  0,
				FirstFrame: 0,
				LastFrame:  2,
				Streams: []rec.Stream{
					{
						Kind: 0x1C78F6E3,
						Key:  0x1111,
						Flag: 0,
						Records: []rec.Record{
							{Frame: 0, Data: nil},
							{Frame: 1, Data: []byte{0x04, 0x08, 0x00}},
							{Frame: 2, Data: nil},
						},
					},
					{
						Kind: 0x67425EBE,
						Key:  0x2222,
						Flag: 0,
						Records: []rec.Record{
							{Frame: 0, Data: nil},
							{Frame: 2, Data: nil},
						},
					},
				},
			},
		},
	}
}

func TestV8ContainerDecodeCompressedAndDirect(t *testing.T) {
	src := sampleV8Container()
	for _, compressed := range []bool{false, true} {
		raw, err := rectest.EncodeV8(src, compressed)
		if err != nil {
			t.Fatalf("EncodeV8(compressed=%v): %v", compressed, err)
		}
		rep, err := rec.Decode(bytes.NewReader(raw))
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
	c := &rec.Container{
		Version:    8,
		FirstFrame: 0,
		LastFrame:  5,
		RegistryRows: []rec.RegistryRow{
			{Key: 1, Kind: 0x1C78F6E3, FirstFrame: 0, LastFrame: 5, BackingID: 1, Payload: []byte{0x04, 0x04, 0x00}},
		},
		Blocks: []rec.Block{
			{
				BlockKey: 0, BackingID: 0, FirstFrame: 0, LastFrame: 2,
				Streams: []rec.Stream{{
					Kind: 0x1C78F6E3, Key: 1,
					Records: []rec.Record{
						{Frame: 0, Data: []byte{0x04, 0x04, 0x00}}, // opening duplicate -> strip
						{Frame: 1, Data: []byte{0x04, 0x08, 0x00}},
					},
				}},
			},
			{
				BlockKey: 1, BackingID: 1, FirstFrame: 2, LastFrame: 5,
				Streams: []rec.Stream{{
					Kind: 0x1C78F6E3, Key: 1,
					Records: []rec.Record{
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

// TestDecodeContainerRejectsV7TableOffOverflow verifies that a crafted V7
// trailer with tableOff near 2^64 is rejected without uint64 wraparound panic.
func TestDecodeContainerRejectsV7TableOffOverflow(t *testing.T) {
	raw := make([]byte, 64)
	copy(raw[0:4], []byte{0x28, 0xB5, 0x2F, 0xFD})                     // zstd magic
	binary.LittleEndian.PutUint64(raw[len(raw)-16:], math.MaxUint64-2) // tableOff + 4 wraps to 1
	copy(raw[len(raw)-8:], []byte{0x6D, 0x88, 0x5F, 0xE5, 0xB7, 0x9C, 0xA3, 0x21})
	if _, _, err := rec.DecodeContainer(raw); err == nil {
		t.Fatalf("expected error on crafted V7 tableOff overflow, got nil")
	}
}

// TestDecodeContainerRejectsZstdOversizedDecompression verifies that a crafted
// 200VRPMC chunk declaring a small raw_size but expanding much larger is
// aborted by zstd.WithDecodeAllCapLimit rather than allocating unbounded RAM.
func TestDecodeContainerRejectsZstdOversizedDecompression(t *testing.T) {
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatalf("zstd.NewWriter: %v", err)
	}
	defer enc.Close()

	// Compress 1 MiB of zeros into a tiny zstd frame, then lie in the 200VRPMC header
	// claiming raw_size = 1000.
	bomb := enc.EncodeAll(make([]byte, 1<<20), nil)
	var backing bytes.Buffer
	var tmp [8]byte
	binary.LittleEndian.PutUint32(tmp[:4], 1) // mode 1: 200VRPMC
	backing.Write(tmp[:4])
	backing.WriteString("200VRPMC")
	binary.LittleEndian.PutUint32(tmp[:4], 1000) // declared raw_size
	backing.Write(tmp[:4])
	binary.LittleEndian.PutUint32(tmp[:4], uint32(len(bomb)))
	backing.Write(tmp[:4])
	backing.Write(bomb)

	raw := buildRawV8WithOneRegistryBacking(backing.Bytes())
	if _, _, err := rec.DecodeContainer(raw); err == nil {
		t.Fatalf("expected error on oversized zstd expansion, got nil")
	}
}

// TestDecodeContainerRejectsBlockPayloadOversizedCounts verifies that tiny
// BlockPayloads declaring huge streamCnt or recCnt are rejected immediately
// without attempting giant slice allocations.
func TestDecodeContainerRejectsBlockPayloadOversizedCounts(t *testing.T) {
	// Case 1: 16-byte BlockPayload claiming MaxRows streams.
	var bp1 bytes.Buffer
	var tmp [8]byte
	binary.LittleEndian.PutUint32(tmp[:4], 0)
	bp1.Write(tmp[:4])
	binary.LittleEndian.PutUint32(tmp[:4], 1)
	bp1.Write(tmp[:4])
	binary.LittleEndian.PutUint64(tmp[:8], rec.MaxRows)
	bp1.Write(tmp[:8])
	if _, _, err := rec.DecodeContainer(buildRawV8WithOneBlockPayload(bp1.Bytes())); err == nil {
		t.Fatalf("expected error on huge streamCnt in 16-byte BlockPayload")
	}

	// Case 2: 37-byte BlockPayload with 1 stream claiming MaxRecords records.
	var bp2 bytes.Buffer
	binary.LittleEndian.PutUint32(tmp[:4], 0)
	bp2.Write(tmp[:4])
	binary.LittleEndian.PutUint32(tmp[:4], 1)
	bp2.Write(tmp[:4])
	binary.LittleEndian.PutUint64(tmp[:8], 1) // 1 stream
	bp2.Write(tmp[:8])
	binary.LittleEndian.PutUint32(tmp[:4], 0x1C78F6E3) // kind
	bp2.Write(tmp[:4])
	binary.LittleEndian.PutUint64(tmp[:8], 1) // key
	bp2.Write(tmp[:8])
	bp2.WriteByte(0)                                       // flag
	binary.LittleEndian.PutUint64(tmp[:8], rec.MaxRecords) // huge recCnt
	bp2.Write(tmp[:8])
	if _, _, err := rec.DecodeContainer(buildRawV8WithOneBlockPayload(bp2.Bytes())); err == nil {
		t.Fatalf("expected error on huge recCnt in 37-byte BlockPayload")
	}
}

func buildRawV8Prefix() *bytes.Buffer {
	var b bytes.Buffer
	var tmp [8]byte
	wU32 := func(v uint32) { binary.LittleEndian.PutUint32(tmp[:4], v); b.Write(tmp[:4]) }
	wU64 := func(v uint64) { binary.LittleEndian.PutUint64(tmp[:8], v); b.Write(tmp[:8]) }
	b.WriteString("dissect\x00")
	wU32(8)
	wU64(1)
	b.WriteByte('X')
	wU32(0)
	wU32(1)
	wU64(0) // 0 metadata pairs
	wU64(0) // opaque
	wU32(1) // 1 frame time
	wU32(0)
	wU64(0)
	wU32(0) // 0 aux rows
	wU32(0) // 0 history rows
	wU32(0) // 0 history dir entries
	return &b
}

func buildRawV8WithOneRegistryBacking(backing []byte) []byte {
	b := buildRawV8Prefix()
	var tmp [8]byte
	wU32 := func(v uint32) { binary.LittleEndian.PutUint32(tmp[:4], v); b.Write(tmp[:4]) }
	wU64 := func(v uint64) { binary.LittleEndian.PutUint64(tmp[:8], v); b.Write(tmp[:8]) }
	wU32(1) // 1 registry row
	wU64(1)
	wU32(0x1C78F6E3)
	wU32(0)
	wU32(1)
	b.WriteByte(0)
	wU32(1) // backing id
	wU32(1) // 1 dir entry
	off := uint64(b.Len()) + 36
	wU32(1)
	wU64(off)
	wU64(uint64(len(backing)))
	wU64(uint64(len(backing)))
	wU32(0)
	wU32(0)
	b.Write(backing)
	wU64(0) // 0 blocks
	wU32(0) // 0 block dir entries
	return b.Bytes()
}

func buildRawV8WithOneBlockPayload(blockPayload []byte) []byte {
	b := buildRawV8Prefix()
	var tmp [8]byte
	wU32 := func(v uint32) { binary.LittleEndian.PutUint32(tmp[:4], v); b.Write(tmp[:4]) }
	wU64 := func(v uint64) { binary.LittleEndian.PutUint64(tmp[:8], v); b.Write(tmp[:8]) }
	wU32(0) // 0 registry rows
	wU32(0) // 0 registry dir entries
	wU64(1) // 1 block
	wU32(0) // block key
	wU32(1) // backing id
	// Direct mode=0 backing wrapping blockPayload
	backing := make([]byte, 4+len(blockPayload))
	binary.LittleEndian.PutUint32(backing[:4], 0)
	copy(backing[4:], blockPayload)
	wU32(1) // 1 block dir entry
	off := uint64(b.Len()) + 36
	wU32(1)
	wU64(off)
	wU64(uint64(len(backing)))
	wU64(uint64(len(backing)))
	wU32(0)
	wU32(0)
	b.Write(backing)
	return b.Bytes()
}
