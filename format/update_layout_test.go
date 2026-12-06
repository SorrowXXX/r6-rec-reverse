package format_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// animBlock returns [len u16][hash][u32 n1][n1 B][u32 n2][n2 B].
func animBlock(hash uint32, n1, n2 int) []byte {
	var b bytes.Buffer
	var t [4]byte
	binary.LittleEndian.PutUint16(t[:2], uint16(4+4+n1+4+n2))
	b.Write(t[:2])
	binary.LittleEndian.PutUint32(t[:], hash)
	b.Write(t[:])
	binary.LittleEndian.PutUint32(t[:], uint32(n1))
	b.Write(t[:])
	b.Write(bytes.Repeat([]byte{0x11}, n1))
	binary.LittleEndian.PutUint32(t[:], uint32(n2))
	b.Write(t[:])
	b.Write(bytes.Repeat([]byte{0x22}, n2))
	return b.Bytes()
}

func TestReadLegacyPacket(t *testing.T) {
	blk := animBlock(0xE43A66D2, 24, 136)
	pkt := append([]byte{0x01, 0xFF}, blk...)
	pkt = append(pkt, 0x01)
	pkt = append(pkt, make([]byte, 15)...)
	pkt = append(pkt, 0xAB, 0xCD) // bytes of the next group
	got, ok := format.ReadLegacyPacket(pkt)
	if !ok || len(got.Blocks) != 1 || got.Tail != 1 || got.Len != len(pkt)-2 {
		t.Fatalf("ReadLegacyPacket = %+v, %v", got, ok)
	}
	b := got.Blocks[0]
	if b.Slot != 0xFF || b.Hash != 0xE43A66D2 || b.Off != 4 || b.Len != 172 || got.TailOff != 4+172 {
		t.Fatalf("block = %+v, tail at %d", b, got.TailOff)
	}
	// Slot 2: two tag pairs before the block length (H-615).
	tp := append([]byte{0x01, 0x02}, make([]byte, 16)...)
	tp = append(append(tp, blk...), 0x00)
	if got, ok := format.ReadLegacyPacket(tp); !ok || got.Blocks[0].Tags != 2 || got.Blocks[0].Off != 20 || got.Len != len(tp) {
		t.Fatalf("tagged packet = %+v, %v", got, ok)
	}
	// Empty packet: no block, no 15-byte record.
	if got, ok := format.ReadLegacyPacket([]byte{0, 0}); !ok || got.Len != 2 || len(got.Blocks) != 0 {
		t.Fatalf("empty packet = %+v, %v", got, ok)
	}
	for name, bad := range map[string][]byte{
		"truncated block": pkt[:40],
		"no tail byte":    append([]byte{0x01, 0xFF}, blk...),
		"len below 4":     {0x01, 0xFF, 0x02, 0x00, 0, 0, 0},
		"too many blocks": {0x09, 0xFF, 0x04, 0x00, 1, 2, 3, 4, 0},
		"short tail":      {0x00, 0x02, 0x00},
	} {
		if _, ok := format.ReadLegacyPacket(bad); ok {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUpdateEraTables(t *testing.T) {
	if format.UpdateEraY9S2.ListHeaderLen() != 4 || format.UpdateEraY10S3.ListHeaderLen() != 3 || format.UpdateEraModern.ListHeaderLen() != 3 {
		t.Fatal("ListHeaderLen")
	}
	for typ, want := range map[byte]int{1: 24, 2: 24, 3: 64} {
		if n, ok := format.HistoryItemLen(typ); !ok || n != want {
			t.Errorf("HistoryItemLen(%d) = %d, %v", typ, n, ok)
		}
	}
	if _, ok := format.HistoryItemLen(4); ok {
		t.Error("HistoryItemLen(4) accepted")
	}
	// The two layouts differ from Y11S1 only where measured: bit 2 is 16 B,
	// and Y9S2 bit 7 is the history list instead of 4 bytes.
	if format.PlayerDY9S2.Size[2] != 16 || format.PlayerDY10S3.Size[2] != 16 {
		t.Error("bit 2 size")
	}
	if _, fixed := format.PlayerDY9S2.Size[7]; fixed || format.PlayerDY9S2.HistoryBit != 7 {
		t.Error("Y9S2 bit 7")
	}
	if format.PlayerDY10S3.Size[7] != 4 || format.PlayerDY10S3.HistoryBit != -1 {
		t.Error("Y10S3 bit 7")
	}
}

// eraReplay builds a framed replay whose EntityChannel holds n copies of one
// update body.
func eraReplay(t *testing.T, body []byte, n int) ([]byte, *format.File) {
	t.Helper()
	recs := make([]rec.Record, 0, n+1)
	recs = append(recs, rec.Record{Frame: 0})
	for i := 0; i < n; i++ {
		recs = append(recs, rec.Record{Frame: uint32(i + 1), Data: encodeEntityFrame([]struct {
			ref  uint64
			arch uint32
			body []byte
		}{{0xF0000001, format.ArchUpdate, body}})})
	}
	c := &rec.Container{
		Version: 8, Label: "UNKNOWN", FirstFrame: 0, LastFrame: uint32(n),
		Header:     rec.Header{Pairs: []rec.Pair{{Key: "version", Value: "test"}}},
		FrameTimes: []rec.FrameTime{{Frame: 0, Seconds: 0}, {Frame: uint32(n), Seconds: float64(n) / 60}},
		RegistryRows: []rec.RegistryRow{
			{Key: 1, Kind: format.EntityChannel, FirstFrame: 0, LastFrame: uint32(n), BackingID: 1, Payload: encodeEntityFrame(nil)},
		},
		Blocks: []rec.Block{{
			BlockKey: 0, BackingID: 0, FirstFrame: 0, LastFrame: uint32(n),
			Streams: []rec.Stream{{Kind: format.EntityChannel, Key: 1, Records: recs}},
		}},
	}
	raw, err := rectest.EncodeV8(c, false)
	if err != nil {
		t.Fatalf("EncodeV8: %v", err)
	}
	rep, err := rec.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("rec.Decode: %v", err)
	}
	f, ok := format.Frame(rep.Data)
	if !ok {
		t.Fatal("format.Frame failed")
	}
	return rep.Data, f
}

func TestDetectUpdateEra(t *testing.T) {
	legacy := append([]byte{0x40, 0x01, 0xFF}, animBlock(0xF288B395, 12, 0)...)
	legacy = append(legacy, 0x00)
	modern := append([]byte{0x40, 0x04}, animBlock(0xF288B395, 12, 0)...)
	y10s3 := append([]byte{0x10, 0x04}, animBlock(format.PlayerBlockHashY10S3, 677, 16)...)
	for _, tc := range []struct {
		name string
		body []byte
		n    int
		want format.UpdateEra
	}{
		{"Y9S2 packets", legacy, 10, format.UpdateEraY9S2},
		{"too few Y9S2 packets", legacy, 3, format.UpdateEraModern},
		{"modern packets", modern, 10, format.UpdateEraModern},
		{"Y10S3 player block", y10s3, 10, format.UpdateEraY10S3},
	} {
		b, f := eraReplay(t, tc.body, tc.n)
		if got := format.DetectUpdateEra(b, f); got != tc.want {
			t.Errorf("%s: DetectUpdateEra = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestActorPostureY10S3(t *testing.T) {
	sc, ok := format.AnimSchemas[format.PlayerBlockHashY10S3]
	if !ok || sc.Len1 != 705 || sc.Len2 != 677 {
		t.Fatalf("Y10S3 schema = %+v, %v", sc, ok)
	}
	blob := make([]byte, sc.Len1)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(blob[off:], v) }
	put(0, format.PlayerBlockHashY10S3)
	put(4, 677)
	put(4+4+677, 16)
	put(sc.StanceU32, 1)
	put(sc.LeanTgt, math.Float32bits(90))
	put(sc.Pitch, math.Float32bits(-12.5))
	put(sc.Gait, 3)
	put(sc.ADSBlend, math.Float32bits(1))
	got, ok := format.DecodeActorPosture(blob)
	if !ok || got.Stance != 1 || got.Lean != 1 || !got.HasPitch || got.PitchDeg != -12.5 || got.Gait != 3 || got.ADSBlend != 1 {
		t.Fatalf("DecodeActorPosture = %+v, %v", got, ok)
	}
	pay := append([]byte{0x60, 0x73, 0x85, 0xFE, 0x10, 0x04}, binary.LittleEndian.AppendUint16(nil, sc.Len1)...)
	pay = append(pay, blob...)
	if b, s, ok := format.DetectAnimBlob(pay); !ok || s.Hash != format.PlayerBlockHashY10S3 || len(b) != 705 {
		t.Fatal("DetectAnimBlob missed the Y10S3 block")
	}
}

func TestAnimSchemaVars(t *testing.T) {
	for h, want := range map[uint32]int{
		format.PlayerBlockHashY9S2: 251, format.PlayerBlockHashY10S3: 176, 0x1DA01F18: 187, 0xF288B395: 3,
	} {
		if n, ok := format.AnimSchemaVars(h); !ok || n != want {
			t.Errorf("AnimSchemaVars(%08X) = %d, %v, want %d", h, n, ok, want)
		}
	}
	for _, n := range []int{0, 1, 999, 4096} {
		if got, ok := format.AnimSchemaVars(format.ComputeAnimSchemaHash(n)); !ok || got != n {
			t.Errorf("round trip %d: %d, %v", n, got, ok)
		}
	}
	if _, ok := format.AnimSchemaVars(0x30A3D8C3); ok {
		t.Error("non-schema hash accepted")
	}
}
