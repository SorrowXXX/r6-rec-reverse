package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

func TestClassNamesCRC32(t *testing.T) {
	for h, name := range classNames {
		if got := crc32.ChecksumIEEE([]byte(name)); got != h {
			t.Fatalf("classNames CRC-32 mismatch for %q: got 0x%08X, want 0x%08X", name, got, h)
		}
	}
}

func TestSyntheticV8CoverageAndShuffleControl(t *testing.T) {
	worldPay := rectest.EncodeWorldChannel(format.WorldFrame{
		HasDuration: true, DurationMs: 180000, HasRoundIndex: true, RoundIndex: 1, HasPhaseMask: true, PhaseMask: 0x0008,
	})
	decalPay := rectest.EncodeDecalChannel(format.DecalFrame{
		Decals:      []format.DecalRecord{{SurfaceUID: 0x123456789ABC, DecalType: 4, Pos: [3]float32{1, 2, 3}}},
		FreezeZones: [][3]float32{{5, 6, 1.5}},
	})
	markerPay := rectest.EncodeMarkerChannel([]format.MarkerPing{
		{Pos: [3]float32{10, 20, 3}, OwnerID: 0xF0000010, Channel: 3, KindCode: 6},
		{Pos: [3]float32{4, 5, 1}, OwnerID: 12345, Channel: 4, KindCode: 1},
	})
	fxPay := rectest.EncodeFXSpawns([]format.FXSpawn{{
		Hash: format.BloodVFXHash, SubHash: 1, EntityA: 0xF0000010, InstanceID: 7, EntityB: 0xF0000020,
		HasPos: true, Pos: [3]float32{12, -4, 3},
	}})
	soundPay := rectest.EncodeSoundChannel(format.SoundFrame{
		Events: []format.SoundEvent{{
			SoundObj: 0xF0000099, SoundUID: 0xAABBCCDDEEFF, PosXY: [2]float32{4, 5},
			KeyA: 1, Seq: 2, CarrierRef: 0xF0000010, Category: 4,
			WwiseEvent3P: 0x11223344, MaxDistance: 20,
		}},
		Positions: []format.SoundPosition{{SoundObj: 0xF0000099, Pos: [3]float32{4, 5, 1.5}}},
	})
	tlPay, err := rectest.EncodeTimelineY11S3([]format.TimelineEventY11S3{
		{Kind: 9, Tick: 1, PhaseRaw: 3},
	})
	if err != nil {
		t.Fatalf("EncodeTimelineY11S3: %v", err)
	}

	// Build a ControllerChannel Y11S1 payload with g&0x02 (pawn) and g&0x10 (N=2 -> 22 B list).
	var ctrlBuf bytes.Buffer
	var tmp [8]byte
	ctrlBuf.WriteByte(1)
	binary.LittleEndian.PutUint64(tmp[:8], 777)
	ctrlBuf.Write(tmp[:8])
	ctrlBuf.Write([]byte{0x20, 0x12}) // f=0x20, g=0x02|0x10
	ctrlBuf.WriteByte(0xFF)
	binary.LittleEndian.PutUint64(tmp[:8], 0xF0001234)
	ctrlBuf.Write(tmp[:8]) // g&0x02 pawn
	binary.LittleEndian.PutUint32(tmp[:4], 2)
	ctrlBuf.Write(tmp[:4]) // g&0x10 count=2
	for i := 0; i < 2; i++ {
		binary.LittleEndian.PutUint64(tmp[:8], uint64(100+i))
		ctrlBuf.Write(tmp[:8])
		ctrlBuf.WriteByte(byte(i))
	}

	// Build an EntityChannel record containing a RealBlast hole update.
	var entPay bytes.Buffer
	binary.LittleEndian.PutUint16(tmp[:2], 1) // 1 record
	entPay.Write(tmp[:2])
	var rbBody bytes.Buffer
	binary.LittleEndian.PutUint32(tmp[:4], 0xFE857360)
	rbBody.Write(tmp[:4])
	rbBody.WriteByte(0)
	binary.LittleEndian.PutUint32(tmp[:4], 1)
	rbBody.Write(tmp[:4])
	var grp [101]byte
	grp[0] = 1
	binary.LittleEndian.PutUint64(grp[49:57], 0x001234567890)
	for i, v := range [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1} {
		binary.LittleEndian.PutUint32(grp[65+i*4:], math.Float32bits(v))
	}
	rbBody.Write(grp[:])
	rbBody.Write(make([]byte, 4))
	binary.LittleEndian.PutUint32(tmp[:4], 1)
	rbBody.Write(tmp[:4])
	var hole [40]byte
	binary.LittleEndian.PutUint32(hole[0:4], math.Float32bits(1.5))
	binary.LittleEndian.PutUint32(hole[4:8], math.Float32bits(2.0))
	binary.LittleEndian.PutUint32(hole[8:12], math.Float32bits(1.0))
	binary.LittleEndian.PutUint32(hole[12:16], math.Float32bits(1.0))
	binary.LittleEndian.PutUint32(hole[16:20], math.Float32bits(1.0))
	binary.LittleEndian.PutUint32(hole[36:40], math.Float32bits(0.5))
	rbBody.Write(hole[:])
	binary.LittleEndian.PutUint64(tmp[:8], 0x12345678) // static entity ref
	entPay.Write(tmp[:8])
	binary.LittleEndian.PutUint32(tmp[:4], uint32(rbBody.Len()))
	entPay.Write(tmp[:4])
	entPay.Write(rbBody.Bytes())

	c := &rec.Container{
		Version:    8,
		Label:      "UNKNOWN",
		FirstFrame: 0,
		LastFrame:  2,
		Header:     rec.Header{Pairs: []rec.Pair{{Key: "version", Value: "Y11S1_Alpha03"}}},
		FrameTimes: []rec.FrameTime{{Frame: 0, Seconds: 0}, {Frame: 1, Seconds: 0.016}, {Frame: 2, Seconds: 0.033}},
		RegistryRows: []rec.RegistryRow{
			{Key: 1, Kind: secRecords, FirstFrame: 0, LastFrame: 2, BackingID: 1, Payload: nil},
			{Key: 2, Kind: secD354, FirstFrame: 0, LastFrame: 2, BackingID: 2, Payload: nil},
			{Key: 3, Kind: sec3D6A, FirstFrame: 0, LastFrame: 2, BackingID: 3, Payload: nil},
			{Key: 4, Kind: sec35C4, FirstFrame: 0, LastFrame: 2, BackingID: 4, Payload: nil},
			{Key: 5, Kind: sec6F97, FirstFrame: 0, LastFrame: 2, BackingID: 5, Payload: nil},
			{Key: 6, Kind: secC1C2, FirstFrame: 0, LastFrame: 2, BackingID: 6, Payload: nil},
			{Key: 7, Kind: sec832D, FirstFrame: 0, LastFrame: 2, BackingID: 7, Payload: nil},
			{Key: 8, Kind: sec1C78, FirstFrame: 0, LastFrame: 2, BackingID: 8, Payload: worldPay},
		},
		Blocks: []rec.Block{{
			BlockKey: 0, BackingID: 0, FirstFrame: 0, LastFrame: 2,
			Streams: []rec.Stream{
				{Kind: secRecords, Key: 1, Records: []rec.Record{{Frame: 0}, {Frame: 1, Data: entPay.Bytes()}, {Frame: 2}}},
				{Kind: secD354, Key: 2, Records: []rec.Record{{Frame: 0}, {Frame: 1, Data: soundPay}, {Frame: 2}}},
				{Kind: sec3D6A, Key: 3, Records: []rec.Record{{Frame: 0}, {Frame: 1, Data: fxPay}, {Frame: 2}}},
				{Kind: sec35C4, Key: 4, Records: []rec.Record{{Frame: 0}, {Frame: 1, Data: ctrlBuf.Bytes()}, {Frame: 2}}},
				{Kind: sec6F97, Key: 5, Records: []rec.Record{{Frame: 0}, {Frame: 1, Data: decalPay}, {Frame: 2}}},
				{Kind: secC1C2, Key: 6, Records: []rec.Record{{Frame: 0}, {Frame: 1, Data: markerPay}, {Frame: 2}}},
				{Kind: sec832D, Key: 7, Records: []rec.Record{{Frame: 0}, {Frame: 1, Data: tlPay}, {Frame: 2}}},
				{Kind: sec1C78, Key: 8, Records: []rec.Record{{Frame: 0}, {Frame: 1, Data: worldPay}, {Frame: 2}}},
			},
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

	s := newScanner(rep.Data)
	s.preludeKinds = rep.Container.PreludeKinds
	s.hasTimeTable = len(rep.Container.FrameTimes) > 0
	s.run()
	if !s.framed {
		t.Fatalf("scanner failed to frame reconstructed V8 stream")
	}
	for name, st := range s.stats {
		if st.EntriesOK != st.Entries || st.BytesOK != st.Bytes {
			t.Fatalf("grammar %s did not read 100%%: entries %d/%d bytes %d/%d", name, st.EntriesOK, st.Entries, st.BytesOK, st.Bytes)
		}
	}
	if len(s.records) != 1 || !s.records[0].parsed || s.records[0].key != "update (RealBlast)" {
		t.Fatalf("expected RealBlast record parsed, got %+v", s.records)
	}

	// Anti-chance shuffle control: shuffled payloads must not be accepted by the grammars.
	shuf := newScanner(append([]byte(nil), rep.Data...))
	shuf.preludeKinds = rep.Container.PreludeKinds
	shuf.hasTimeTable = true
	shuf.shuffle = true
	shuf.run()
	var shufOK, shufTotal int64
	for _, st := range shuf.stats {
		shufOK += st.BytesOK
		shufTotal += st.Bytes
	}
	if shufTotal > 0 && shufOK*10 > shufTotal {
		t.Fatalf("shuffle control accepted too many bytes: %d/%d", shufOK, shufTotal)
	}
}
