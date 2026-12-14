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

func buildTestAnimBlob(schemaHash uint32, stance, loco, gait uint32, lean, ads, pitch float32, dead bool, hit format.HitInfo, reinforcing bool) []byte {
	sc := format.AnimSchemas[schemaHash]
	blob := make([]byte, sc.Len1)
	binary.LittleEndian.PutUint32(blob[0:4], sc.Hash)
	binary.LittleEndian.PutUint16(blob[4:6], sc.Len2)
	if sc.Len1-sc.Len2 == 28 {
		// Sub-block 2 header: [u32 16][16 B], as in real player blobs.
		binary.LittleEndian.PutUint32(blob[8+int(sc.Len2):], 16)
	}
	binary.LittleEndian.PutUint32(blob[sc.Loco:], loco)
	binary.LittleEndian.PutUint32(blob[sc.StanceU32:], stance)
	binary.LittleEndian.PutUint32(blob[sc.LeanTgt:], math.Float32bits(lean))
	binary.LittleEndian.PutUint32(blob[sc.ADSBlend:], math.Float32bits(ads))
	if sc.ADSBool >= 0 {
		if ads > 0.5 {
			binary.LittleEndian.PutUint32(blob[sc.ADSBool:], 1)
		}
	}
	binary.LittleEndian.PutUint32(blob[sc.Gait:], gait)
	binary.LittleEndian.PutUint32(blob[sc.Pitch:], math.Float32bits(pitch))

	switch schemaHash {
	case 0x42D554AB, 0x1DA01F18:
		if dead {
			binary.LittleEndian.PutUint32(blob[8:], 1)
		}
		binary.LittleEndian.PutUint32(blob[48:], hit.DamageType)
		binary.LittleEndian.PutUint32(blob[60:], hit.HitSide)
		binary.LittleEndian.PutUint32(blob[64:], hit.HitZone)
		if schemaHash == 0x1DA01F18 && reinforcing {
			binary.LittleEndian.PutUint32(blob[72:], 207)
			binary.LittleEndian.PutUint32(blob[76:], 8)
			binary.LittleEndian.PutUint32(blob[88:], 12)
			binary.LittleEndian.PutUint32(blob[220:], math.Float32bits(4.5))
		}
	case 0x93FD52AC:
		if dead {
			binary.LittleEndian.PutUint32(blob[16:], 256)
		}
		binary.LittleEndian.PutUint32(blob[44:], hit.DamageType)
		binary.LittleEndian.PutUint32(blob[56:], hit.HitSide)
		binary.LittleEndian.PutUint32(blob[60:], hit.HitZone)
	case 0x2405010A:
		if dead {
			binary.LittleEndian.PutUint32(blob[64:], 6)
			binary.LittleEndian.PutUint32(blob[16:], 256)
		}
		binary.LittleEndian.PutUint32(blob[44:], hit.DamageType)
		binary.LittleEndian.PutUint32(blob[56:], hit.HitSide)
		binary.LittleEndian.PutUint32(blob[60:], hit.HitZone)
		if reinforcing {
			binary.LittleEndian.PutUint32(blob[68:], 8)
			binary.LittleEndian.PutUint32(blob[72:], 12)
			binary.LittleEndian.PutUint32(blob[76:], 207)
			binary.LittleEndian.PutUint32(blob[376:], math.Float32bits(4.5))
		}
	}
	return blob
}

func TestDetectAnimBlobUnmarkedAndCrossSeason(t *testing.T) {
	for _, hash := range []uint32{0x42D554AB, 0x2405010A, 0x1DA01F18} {
		sc := format.AnimSchemas[hash]
		blob := buildTestAnimBlob(hash, 1, 0, 2, -90, 0.8, 15.0, false, format.HitInfo{}, false)

		// Realistic unmarked FC-UPDATE: [0xFE857360][M=0x10][S=0x04][u16 len1][blob] (no 0x4CB9B20C marker).
		var pay bytes.Buffer
		var tmp [4]byte
		binary.LittleEndian.PutUint32(tmp[:], format.ArchUpdate)
		pay.Write(tmp[:])
		pay.Write([]byte{0x10, 0x04})
		binary.LittleEndian.PutUint16(tmp[:2], sc.Len1)
		pay.Write(tmp[:2])
		pay.Write(blob)

		got, gotSc, ok := format.DetectAnimBlob(pay.Bytes())
		if !ok || gotSc.Hash != hash || len(got) != int(sc.Len1) {
			t.Fatalf("0x%08X unmarked DetectAnimBlob = (len=%d, 0x%08X, %v)", hash, len(got), gotSc.Hash, ok)
		}
		pos, pok := format.DecodeActorPosture(got)
		if !pok || pos.Stance != 1 || pos.Lean != -1 || pos.Gait != 2 || !pos.HasPitch || math.Abs(float64(pos.PitchDeg-15.0)) > 1e-4 {
			t.Fatalf("0x%08X DecodeActorPosture = (%+v, %v)", hash, pos, pok)
		}

		// Also verify marker-preceded payload still works.
		var marked bytes.Buffer
		marked.Write(tmp[:4])
		marked.Write([]byte{0x10, 0x06, 0x01, 0, 0, 0, 0})
		marked.Write(format.AnimTableMarker)
		binary.LittleEndian.PutUint16(tmp[:2], sc.Len1)
		marked.Write(tmp[:2])
		marked.Write(blob)
		if _, sc2, ok2 := format.DetectAnimBlob(marked.Bytes()); !ok2 || sc2.Hash != hash {
			t.Fatalf("0x%08X marked DetectAnimBlob failed", hash)
		}

		// Corrupt len2 must be rejected.
		corrupt := append([]byte(nil), pay.Bytes()...)
		corrupt[12] ^= 0xFF
		if _, _, ok3 := format.DetectAnimBlob(corrupt); ok3 {
			t.Fatalf("0x%08X corrupt len2 unexpectedly matched", hash)
		}
	}

	// Short/noise payloads must be rejected.
	if _, _, ok := format.DetectAnimBlob(make([]byte, 100)); ok {
		t.Fatalf("short zero buffer unexpectedly matched")
	}
	noise := make([]byte, 1200)
	for i := range noise {
		noise[i] = byte((i*73 + 19) & 0xFF)
	}
	if _, _, ok := format.DetectAnimBlob(noise); ok {
		t.Fatalf("noise buffer unexpectedly matched")
	}
}

func TestDecodeLastHitDeathReactionAndReinforcingCrossSeason(t *testing.T) {
	// Non-lethal chest hit from behind with SMG (Y11S4).
	hit := format.HitInfo{DamageType: 1, HitSide: 2, HitZone: 8}
	blob := buildTestAnimBlob(0x1DA01F18, 0, 0, 2, 0, 0, 0, false, hit, true)
	gotHit, ok := format.DecodeLastHit(blob)
	if !ok || gotHit != hit || gotHit.DamageTypeName() != "smg" || gotHit.HitSideName() != "back" || gotHit.HitZoneRegion() != "upper_torso" || gotHit.IsHead() {
		t.Fatalf("DecodeLastHit = (%+v, %v)", gotHit, ok)
	}
	if _, ok := format.DecodeDeathReaction(blob); ok {
		t.Fatalf("DecodeDeathReaction matched alive player")
	}
	if dur, ok := format.IsReinforcing(blob); !ok || math.Abs(float64(dur-4.5)) > 1e-4 {
		t.Fatalf("IsReinforcing(Y11S4) = (%v, %v), want (4.5, true)", dur, ok)
	}

	// Headshot kills across Y11S1, Y11S2, Y11S3, Y11S4.
	hs := format.HitInfo{DamageType: 0, HitSide: 1, HitZone: 1}
	for _, hash := range []uint32{0x42D554AB, 0x93FD52AC, 0x2405010A, 0x1DA01F18} {
		deadBlob := buildTestAnimBlob(hash, 1, 6, 5, 0, 0, 0, true, hs, false)
		dr, ok := format.DecodeDeathReaction(deadBlob)
		if !ok || dr.DamageType != 0 || dr.HitSide != 1 || dr.HitZone != 1 {
			t.Fatalf("0x%08X DecodeDeathReaction = (%+v, %v)", hash, dr, ok)
		}
		lh, ok := format.DecodeLastHit(deadBlob)
		if !ok || !lh.IsHead() || lh.HitZoneRegion() != "head" || lh.HitSideName() != "front" || lh.DamageTypeName() != "ar" {
			t.Fatalf("0x%08X DecodeLastHit = (%+v, %v)", hash, lh, ok)
		}
	}

	// Y11S2: the death marker needs the dead locomotion state (6 at +68).
	if _, ok := format.DecodeDeathReaction(buildTestAnimBlob(0x93FD52AC, 1, 0, 5, 0, 0, 0, true, hs, false)); ok {
		t.Fatal("Y11S2 DecodeDeathReaction matched a living player")
	}

	// Y11S3 reinforcing.
	y3Reinf := buildTestAnimBlob(0x2405010A, 0, 0, 0, 0, 0, 0, false, format.HitInfo{}, true)
	if dur, ok := format.IsReinforcing(y3Reinf); !ok || math.Abs(float64(dur-4.5)) > 1e-4 {
		t.Fatalf("IsReinforcing(Y11S3) = (%v, %v)", dur, ok)
	}
}

func encodeEntityFrame(recs []struct {
	ref  uint64
	arch uint32
	body []byte
}) []byte {
	var b bytes.Buffer
	var tmp [8]byte
	binary.LittleEndian.PutUint16(tmp[:2], uint16(len(recs)))
	b.Write(tmp[:2])
	for _, r := range recs {
		binary.LittleEndian.PutUint64(tmp[:8], r.ref)
		b.Write(tmp[:8])
		binary.LittleEndian.PutUint32(tmp[:4], uint32(4+len(r.body)))
		b.Write(tmp[:4])
		binary.LittleEndian.PutUint32(tmp[:4], r.arch)
		b.Write(tmp[:4])
		b.Write(r.body)
	}
	return b.Bytes()
}

func buildSpawnBody(ref uint64, pos [3]float32, quat [4]float32, parent uint64, cls uint32, archUID uint64) []byte {
	var b bytes.Buffer
	var tmp [8]byte
	w32 := func(v uint32) { binary.LittleEndian.PutUint32(tmp[:4], v); b.Write(tmp[:4]) }
	w64 := func(v uint64) { binary.LittleEndian.PutUint64(tmp[:8], v); b.Write(tmp[:8]) }
	w64(ref)
	w32(0)
	for _, v := range pos {
		w32(math.Float32bits(v))
	}
	for _, v := range quat {
		w32(math.Float32bits(v))
	}
	b.WriteByte(0) // flags
	w64(parent)
	w32(1)
	w32(cls)
	w64(archUID)
	w32(0)
	w32(0)                    // m = 0 slots
	b.Write(make([]byte, 17)) // 17 B tail
	return b.Bytes()
}

func TestPlayerAndDroneMovementEndToEnd(t *testing.T) {
	const (
		pawnRef  uint64 = 0xF0010001
		droneRef uint64 = 0xF0020002
	)
	var tmp [8]byte
	wF32 := func(b *bytes.Buffer, v float32) {
		binary.LittleEndian.PutUint32(tmp[:4], math.Float32bits(v))
		b.Write(tmp[:4])
	}

	// Prelude EntityChannel SPAWNs for player pawn + drone.
	prelude := encodeEntityFrame([]struct {
		ref  uint64
		arch uint32
		body []byte
	}{
		{pawnRef, format.ArchSpawn, buildSpawnBody(pawnRef, [3]float32{1, 2, 0}, [4]float32{0, 0, 0, 1}, 0, format.ClassPlayerHash, 0x1111)},
		{droneRef, format.ArchSpawn, buildSpawnBody(droneRef, [3]float32{0, 0, -100}, [4]float32{0, 0, 0, 1}, pawnRef, format.ClassDroneHash, 0x2222)},
	})

	// Tick 1: M=0xFC initial snapshot (Transform + 12B + Lists(0) + P-packet sb=0xFF + Player D bit0 list + bit1 aim quat).
	var t1 bytes.Buffer
	t1.WriteByte(0xFC) // M
	t1.WriteByte(0x03) // Transform: pos + quat
	wF32(&t1, 10.5)
	wF32(&t1, -3.25)
	wF32(&t1, 0.5)
	wF32(&t1, 0)
	wF32(&t1, 0)
	wF32(&t1, 0)
	wF32(&t1, 0)
	wF32(&t1, 1)
	t1.Write(make([]byte, 12)) // M&0x40
	t1.WriteByte(0)            // M&0x20 Lists nl=0
	// M&0x10 P-packet with sb=0xFF (full snapshot)
	blob1 := buildTestAnimBlob(0x1DA01F18, 0, 0, 3, 90, 0.9, 10.0, false, format.HitInfo{DamageType: 0, HitSide: 3, HitZone: 8}, false)
	t1.WriteByte(0xFF) // sb
	t1.WriteByte(1)    // S&0x01
	t1.WriteByte(0)    // S&0x02 n=0
	binary.LittleEndian.PutUint16(tmp[:2], uint16(len(blob1)))
	t1.Write(tmp[:2])
	t1.Write(blob1)
	t1.WriteByte(0) // S&0x08 n=0
	t1.WriteByte(0) // S&0x10 n=0
	// M&0x08 Player D: bit 0 (1 ref) + bit 1 (aim quat: +90 deg pitch = looking straight up? use yaw=0 pitch=0 identity)
	binary.LittleEndian.PutUint32(tmp[:4], 0x0003)
	t1.Write(tmp[:4])
	binary.LittleEndian.PutUint16(tmp[:2], 1)
	t1.Write(tmp[:2])
	binary.LittleEndian.PutUint64(tmp[:8], 0xF0099999)
	t1.Write(tmp[:8])
	// Aim quat: identity (forward = +Y -> yaw=90 deg, pitch=0 deg)
	wF32(&t1, 0)
	wF32(&t1, 0)
	wF32(&t1, 0)
	wF32(&t1, 1)

	// Tick 2: Aim-only update (M=0x08, no anim blob) + Drone update (M=0x60: 120B pos + camera aim quat).
	var t2Pawn bytes.Buffer
	t2Pawn.WriteByte(0x08)
	binary.LittleEndian.PutUint32(tmp[:4], 0x0002)
	t2Pawn.Write(tmp[:4])
	// Rotate +Y around +Z by -90 deg (facing +X, yaw=0): q = (0, 0, -sin(45), cos(45))
	s45 := float32(math.Sqrt2 / 2)
	wF32(&t2Pawn, 0)
	wF32(&t2Pawn, 0)
	wF32(&t2Pawn, -s45)
	wF32(&t2Pawn, s45)

	var t2Drone bytes.Buffer
	t2Drone.WriteByte(0x60) // M&0x40 (120B drone block) | M&0x20 (drone camera)
	var dblk [120]byte
	binary.LittleEndian.PutUint32(dblk[9:13], 0x42700000) // f32 60.0
	binary.LittleEndian.PutUint32(dblk[95:99], math.Float32bits(4.5))
	binary.LittleEndian.PutUint32(dblk[99:103], math.Float32bits(6.5))
	binary.LittleEndian.PutUint32(dblk[103:107], math.Float32bits(0.2))
	t2Drone.Write(dblk[:])
	t2Drone.WriteByte(0x01) // drone camera aim quat
	wF32(&t2Drone, 0)
	wF32(&t2Drone, 0)
	wF32(&t2Drone, 0)
	wF32(&t2Drone, 1)

	// Tick 3: Fatal headshot update (M=0x10).
	var t3Pawn bytes.Buffer
	t3Pawn.WriteByte(0x10)
	t3Pawn.WriteByte(0x04)
	blob3 := buildTestAnimBlob(0x1DA01F18, 0, 6, 5, 0, 0, 0, true, format.HitInfo{DamageType: 0, HitSide: 1, HitZone: 1}, false)
	binary.LittleEndian.PutUint16(tmp[:2], uint16(len(blob3)))
	t3Pawn.Write(tmp[:2])
	t3Pawn.Write(blob3)

	c := &rec.Container{
		Version:    8,
		Label:      "UNKNOWN",
		FirstFrame: 0,
		LastFrame:  3,
		Header:     rec.Header{Pairs: []rec.Pair{{Key: "version", Value: "Y11S4_Alpha05"}}},
		FrameTimes: []rec.FrameTime{{Frame: 0, Seconds: 0}, {Frame: 1, Seconds: 0.016}, {Frame: 2, Seconds: 0.033}, {Frame: 3, Seconds: 0.050}},
		RegistryRows: []rec.RegistryRow{
			{Key: 1, Kind: format.EntityChannel, FirstFrame: 0, LastFrame: 3, BackingID: 1, Payload: prelude},
		},
		Blocks: []rec.Block{{
			BlockKey: 0, BackingID: 0, FirstFrame: 0, LastFrame: 3,
			Streams: []rec.Stream{{
				Kind: format.EntityChannel, Key: 1,
				Records: []rec.Record{
					{Frame: 0},
					{Frame: 1, Data: encodeEntityFrame([]struct {
						ref  uint64
						arch uint32
						body []byte
					}{{pawnRef, format.ArchUpdate, t1.Bytes()}})},
					{Frame: 2, Data: encodeEntityFrame([]struct {
						ref  uint64
						arch uint32
						body []byte
					}{
						{pawnRef, format.ArchUpdate, t2Pawn.Bytes()},
						{droneRef, format.ArchUpdate, t2Drone.Bytes()},
					})},
					{Frame: 3, Data: encodeEntityFrame([]struct {
						ref  uint64
						arch uint32
						body []byte
					}{{pawnRef, format.ArchUpdate, t3Pawn.Bytes()}})},
				},
			}},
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
		t.Fatalf("format.Frame failed")
	}

	spawns := format.SpawnTransforms(rep.Data, f)
	if len(spawns) != 2 || spawns[0].ClassHash != format.ClassPlayerHash || spawns[1].ClassHash != format.ClassDroneHash || spawns[1].ParentRef != pawnRef {
		t.Fatalf("SpawnTransforms = %+v", spawns)
	}

	pm := format.PlayerMovement(rep.Data, f)
	if len(pm) != 1 || len(pm[pawnRef]) != 4 {
		t.Fatalf("PlayerMovement len=%d samples=%d, want 1 pawn / 4 samples", len(pm), len(pm[pawnRef]))
	}
	tr := pm[pawnRef]
	// Sample 0: prelude SPAWN
	if !tr[0].IsSpawn || !tr[0].HasPos || tr[0].Pos != [3]float32{1, 2, 0} {
		t.Fatalf("sample 0 = %+v", tr[0])
	}
	// Sample 1: M=0xFC full snapshot
	if !tr[1].HasPos || tr[1].Pos[0] != 10.5 || !tr[1].HasAim || math.Abs(tr[1].Aim.YawDeg-90) > 1e-2 ||
		!tr[1].HasPosture || tr[1].Posture.Lean != 1 || !tr[1].Posture.ADSBool ||
		!tr[1].HasHit || tr[1].LastHit.HitSideName() != "left" || tr[1].LastHit.HitZoneRegion() != "upper_torso" || tr[1].Dead {
		t.Fatalf("sample 1 = %+v", tr[1])
	}
	// Sample 2: aim-only M=0x08 (facing +X => yaw=0 deg)
	if tr[2].HasPos || !tr[2].HasAim || math.Abs(tr[2].Aim.YawDeg) > 1e-2 {
		t.Fatalf("sample 2 = %+v", tr[2])
	}
	// Sample 3: fatal headshot
	if !tr[3].HasDead || !tr[3].Dead || !tr[3].HasHit || !tr[3].LastHit.IsHead() {
		t.Fatalf("sample 3 = %+v", tr[3])
	}

	// Drone track via EntityMovement
	dm := format.EntityMovement(rep.Data, f, []uint64{droneRef})
	if len(dm[droneRef]) != 2 || !dm[droneRef][1].HasPos || dm[droneRef][1].Pos[0] != 4.5 || !dm[droneRef][1].HasAim {
		t.Fatalf("drone track = %+v", dm[droneRef])
	}
}

func TestDecodeRealBlastHolesY11S4Gap5(t *testing.T) {
	// Y11S4 RealBlast multi-group update (extra 0x00 byte at s+4 before u32 n at s+5).
	var rb bytes.Buffer
	var tmp [8]byte
	binary.LittleEndian.PutUint32(tmp[:4], format.ArchUpdate)
	rb.Write(tmp[:4])
	rb.WriteByte(0x40)
	binary.LittleEndian.PutUint32(tmp[:4], 2) // 2 groups (1 hole group + 1 0xFE sentinel)
	rb.Write(tmp[:4])
	var grp [101]byte
	grp[0] = 2 // op_code
	binary.LittleEndian.PutUint64(grp[49:57], 0x000930B0CE39)
	ident := [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	for i, v := range ident {
		binary.LittleEndian.PutUint32(grp[65+i*4:], math.Float32bits(v))
	}
	rb.Write(grp[:])
	binary.LittleEndian.PutUint32(tmp[:4], 0xFFFFFFFF)
	rb.Write(tmp[:4])
	rb.WriteByte(0x00) // Y11S4 5-byte gap extra zero byte
	binary.LittleEndian.PutUint32(tmp[:4], 1)
	rb.Write(tmp[:4])
	var hole [40]byte
	binary.LittleEndian.PutUint32(hole[0:4], math.Float32bits(-0.15))
	binary.LittleEndian.PutUint32(hole[4:8], math.Float32bits(0.25))
	binary.LittleEndian.PutUint32(hole[8:12], math.Float32bits(1.40))
	binary.LittleEndian.PutUint32(hole[12:16], math.Float32bits(0.0))
	binary.LittleEndian.PutUint32(hole[20:24], math.Float32bits(-1.0)) // unit dir -Y
	binary.LittleEndian.PutUint32(hole[32:36], 35)
	binary.LittleEndian.PutUint32(hole[36:40], math.Float32bits(1.0))
	rb.Write(hole[:])
	rb.WriteByte(0xFE) // empty group sentinel

	holes, ok := format.DecodeRealBlastHoles(rb.Bytes())
	if !ok || len(holes) != 1 || holes[0].SrcUID != 0x000930B0CE39 || holes[0].HoleType != 35 || holes[0].Scale != 1.0 {
		t.Fatalf("DecodeRealBlastHoles(Y11S4 gap5) = (%+v, %v)", holes, ok)
	}
}
