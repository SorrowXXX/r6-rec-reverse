package format

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"hash/crc32"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func fnv1Wwise(s string) uint32 {
	var h uint32 = 2166136261
	for _, b := range []byte(strings.ToLower(s)) {
		h = (h * 16777619) ^ uint32(b)
	}
	return h
}

func TestHashesCSVDedupAndExactChecksums(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "data", "hashes.csv"))
	if err != nil {
		t.Fatalf("read hashes.csv: %v", err)
	}
	if bytes.ContainsRune(raw, '\r') {
		t.Fatalf("data/hashes.csv must use LF-only line endings")
	}
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("parse hashes.csv: %v", err)
	}
	if len(rows) < 500 {
		t.Fatalf("unexpected row count: %d", len(rows))
	}
	seenActive := make(map[uint32]string, len(rows))
	validStatus := map[string]bool{"decoded": true, "probable": true, "uncertain": true, "wrong": true}
	for i, r := range rows[1:] {
		if len(r) != 5 {
			t.Fatalf("row %d: expected 5 columns, got %d", i+2, len(r))
		}
		h64, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimPrefix(r[0], "0x"), "0X"), 16, 32)
		if err != nil {
			t.Fatalf("row %d: invalid hash %q: %v", i+2, r[0], err)
		}
		h := uint32(h64)
		name, ctx, status := r[1], r[3], r[4]
		if !validStatus[status] {
			t.Fatalf("row %d: invalid status %q", i+2, status)
		}
		if status != "wrong" {
			if prev, dup := seenActive[h]; dup {
				t.Fatalf("row %d: duplicate active hash 0x%08X (%q vs %q)", i+2, h, prev, name)
			}
			seenActive[h] = name
		}
		if strings.HasPrefix(name, "~") {
			continue
		}
		if strings.Contains(ctx, "Wwise FNV-1") {
			if got := fnv1Wwise(name); got != h {
				t.Fatalf("row %d: Wwise FNV-1 mismatch for %q: got 0x%08X, want 0x%08X", i+2, name, got, h)
			}
		} else {
			if got := crc32.ChecksumIEEE([]byte(name)); got != h {
				t.Fatalf("row %d: IEEE CRC-32 mismatch for %q: got 0x%08X, want 0x%08X", i+2, name, got, h)
			}
		}
	}
}

func TestBugB1DetectAnimBlobWithoutFactionMarkerAndLocoDead(t *testing.T) {
	// Construct a delta P-packet carrying a 722 B Y11S4 0x1DA01F18 anim block
	// WITHOUT the rare 0x4CB9B20C Faction P2 tag before it (Fix B1).
	const blockSize = 722
	var body bytes.Buffer
	body.Write([]byte{0x10, 0x04}) // M=0x10, S=0x04 (no S&0x02 tags!)
	var tmp [4]byte
	binary.LittleEndian.PutUint16(tmp[:2], 4+blockSize) // l1 = 726
	body.Write(tmp[:2])
	binary.LittleEndian.PutUint32(tmp[:4], 0x1DA01F18) // Y11S4 hash
	body.Write(tmp[:4])
	blk := make([]byte, blockSize)
	binary.LittleEndian.PutUint32(blk[0x000:], 0x02BA) // l2 = 698 (l1 - l2 = 28)
	binary.LittleEndian.PutUint32(blk[0x004:], 1)      // dead
	binary.LittleEndian.PutUint32(blk[0x01C:], 1)      // crouch
	binary.LittleEndian.PutUint32(blk[0x038:], 2)      // hitSide = back (Fix B12)
	binary.LittleEndian.PutUint32(blk[0x03C:], 1)      // head
	binary.LittleEndian.PutUint32(blk[0x060:], 6)      // loco = dead (Fix B11)
	binary.LittleEndian.PutUint32(blk[0x094:], math.Float32bits(-90))
	binary.LittleEndian.PutUint32(blk[0x0E4:], math.Float32bits(-12.5))
	binary.LittleEndian.PutUint32(blk[0x104:], math.Float32bits(0.0))
	binary.LittleEndian.PutUint32(blk[0x108:], 1)
	binary.LittleEndian.PutUint32(blk[0x158:], 1)
	binary.LittleEndian.PutUint32(blk[0x15C:], 1)
	binary.LittleEndian.PutUint32(blk[0x1D0:], math.Float32bits(0.75))
	binary.LittleEndian.PutUint32(blk[0x280:], math.Float32bits(0.5))
	binary.LittleEndian.PutUint32(blk[0x28C:], 3)
	binary.LittleEndian.PutUint32(blk[0x2BE:], 0x10)
	body.Write(blk)

	blob, sc, ok := DetectAnimBlob(body.Bytes())
	if !ok {
		t.Fatalf("DetectAnimBlob failed on delta packet without 0x4CB9B20C marker")
	}
	if sc.Hash != 0x1DA01F18 || len(blob) != 4+blockSize {
		t.Fatalf("got hash=0x%08X len=%d, want 0x1DA01F18 len=%d", sc.Hash, len(blob), 4+blockSize)
	}
	p, ok := DecodeActorPosture(blob)
	if !ok {
		t.Fatalf("DecodeActorPosture returned ok=false")
	}
	if p.Stance != 1 || p.Loco != 6 || p.LocoName() != "dead" || p.ADSBlend != 0.75 {
		t.Fatalf("unexpected posture: %+v (loco=%q)", p, p.LocoName())
	}
	// Also test DecodePlayerAnimStateY11S4 directly on [hash][722 B].
	st, ok := DecodePlayerAnimStateY11S4(blob)
	if !ok {
		t.Fatalf("DecodePlayerAnimStateY11S4 failed")
	}
	if !st.Dead || st.StanceU32 != 1 || st.Loco != 6 || st.HitSide != 2 || st.HitZone != 1 || !st.Leaning || st.LeanDeg != -90 || !st.ADSFlag || st.ReloadSubstate != 3 || st.WeaponPhase != 0.5 {
		t.Fatalf("unexpected PlayerAnimStateY11S4: %+v", st)
	}
}

func TestBugB2CharacterCosmeticsSwap(t *testing.T) {
	// Verify 0x4EEE953C -> CardBackgroundUID and 0x76F16CA7 -> CelebrationUID
	// inside a 0xFE857361 character-create SPAWN payload.
	var b bytes.Buffer
	hdr := make([]byte, 57+16) // arch(4)+...(53)+comps=0(4)+opUID(8)+pad(4)+cnt=4(4)
	binary.LittleEndian.PutUint32(hdr[0:], 0xFE857361)
	binary.LittleEndian.PutUint32(hdr[53:], 0) // 0 comps
	binary.LittleEndian.PutUint64(hdr[57:], 0x1234567890)
	binary.LittleEndian.PutUint32(hdr[69:], 4) // 4 cosmetic slots
	b.Write(hdr)
	writePair := func(val uint64, key uint32) {
		var rec [16]byte
		binary.LittleEndian.PutUint64(rec[0:8], val)
		binary.LittleEndian.PutUint32(rec[8:12], key)
		binary.LittleEndian.PutUint32(rec[12:16], 0)
		b.Write(rec[:])
	}
	writePair(0xAAAA11112222, 0xC3CEE486) // Headgear
	writePair(0xBBBB33334444, 0x3991402B) // Uniform
	writePair(0x111122223333, 0x4EEE953C) // OperatorCardBackground
	writePair(0x444455556666, 0x76F16CA7) // MVPData
	c, ok := DecodeCharacterCosmetics(b.Bytes())
	if !ok {
		t.Fatalf("DecodeCharacterCosmetics returned ok=false")
	}
	if c.CardBackgroundUID != 0x111122223333 {
		t.Fatalf("CardBackgroundUID = 0x%X, want 0x111122223333", c.CardBackgroundUID)
	}
	if c.CelebrationUID != 0x444455556666 {
		t.Fatalf("CelebrationUID = 0x%X, want 0x444455556666", c.CelebrationUID)
	}
}

func TestBugB3TimelineY11S2FiveSubtables(t *testing.T) {
	var b bytes.Buffer
	w32 := func(v uint32) { var t [4]byte; binary.LittleEndian.PutUint32(t[:], v); b.Write(t[:]) }
	w64 := func(v uint64) { var t [8]byte; binary.LittleEndian.PutUint64(t[:], v); b.Write(t[:]) }
	wSeat := func(pid, img uint64, side uint32) { w64(pid); w64(img); w32(side) }

	w32(0) // 0 kills
	w32(0) // 0 downs
	w32(0) // 0 revives
	w32(1) // 1 phase
	w32(500)
	w32(3)
	// Truncated 4-subtable buffer MUST fail now that Y11S2 is proved 5-subtable.
	if _, err := DecodeTimelineY11S2(b.Bytes()); err == nil {
		t.Fatalf("expected error on truncated 4-subtable Y11S2 payload")
	}
	w32(1) // 1 defuser (36 B)
	w32(1200)
	w32(2)
	w64(0xF0000010)
	wSeat(42, 99, 0)

	fr, err := DecodeTimelineY11S2(b.Bytes())
	if err != nil {
		t.Fatalf("DecodeTimelineY11S2(5-list): %v", err)
	}
	if len(fr.Phases) != 1 || len(fr.Defusers) != 1 {
		t.Fatalf("got phases=%d defusers=%d, want 1, 1", len(fr.Phases), len(fr.Defusers))
	}
	if fr.Defusers[0].Tick != 1200 || fr.Defusers[0].ActionKind != 2 || fr.Defusers[0].Actor.PlayerID != 42 {
		t.Fatalf("unexpected defuser: %+v", fr.Defusers[0])
	}
}

func TestBugB7AndB8SoundChannelVersionedAndDuration(t *testing.T) {
	// 1) Modern Y11S4 payload with DurationSec at ext +16 and PlayingID.
	var b bytes.Buffer
	w16 := func(v uint16) { var t [2]byte; binary.LittleEndian.PutUint16(t[:], v); b.Write(t[:]) }
	w32 := func(v uint32) { var t [4]byte; binary.LittleEndian.PutUint32(t[:], v); b.Write(t[:]) }
	w16(0x0001) // list 0 only
	w16(1)      // 1 event
	hdr := make([]byte, 56)
	binary.LittleEndian.PutUint64(hdr[0:], 0xF0001111)
	binary.LittleEndian.PutUint64(hdr[12:], 0x55556666)
	binary.LittleEndian.PutUint16(hdr[36:], 0x0007)
	binary.LittleEndian.PutUint16(hdr[38:], 0x0042)
	b.Write(hdr)
	b.WriteByte(1) // slot 0: kn=1
	b.WriteByte(0) // tag != 0xFF
	ext := make([]byte, 38)
	binary.LittleEndian.PutUint32(ext[0:], 0xAABBCCDD)
	binary.LittleEndian.PutUint32(ext[8:], math.Float32bits(400.0)) // maxDist = 20 m
	binary.LittleEndian.PutUint32(ext[16:], math.Float32bits(1.25)) // duration = 1.25 s
	b.Write(ext)
	b.WriteByte(0) // slot 1: kn=0

	sf, err := DecodeSoundChannel(b.Bytes())
	if err != nil {
		t.Fatalf("DecodeSoundChannel: %v", err)
	}
	if len(sf.Events) != 1 {
		t.Fatalf("events=%d, want 1", len(sf.Events))
	}
	ev := sf.Events[0]
	if ev.PlayingID() != 0x00420007 || ev.WwiseEvent3P != 0xAABBCCDD || ev.MaxDistance != 20.0 || ev.DurationSec != 1.25 {
		t.Fatalf("unexpected sound event: %+v", ev)
	}

	// 2) Reject kn > 1 (Fix B7).
	bad := append([]byte(nil), b.Bytes()...)
	bad[4+56] = 2
	if _, err := DecodeSoundChannel(bad); err == nil {
		t.Fatalf("expected error on kn=2")
	}

	// 3) Historical Y9S1 (53 B L0, L5=8, L6=4) + exact EOF check (Fix B8).
	var hist bytes.Buffer
	hw16 := func(v uint16) { var t [2]byte; binary.LittleEndian.PutUint16(t[:], v); hist.Write(t[:]) }
	hw16(0x0061) // bits 0, 5, 6
	hw16(1)      // 1 list-0 record
	hist.Write(make([]byte, 53))
	hist.Write([]byte{0, 0}) // 2 empty ext slots
	hw16(1)                  // 1 list-5 record (8 B)
	hist.Write(make([]byte, 8))
	hw16(1) // 1 list-6 record (4 B)
	hist.Write(make([]byte, 4))

	if _, err := DecodeSoundChannelVersioned(hist.Bytes(), CodeY8S2); err != nil {
		t.Fatalf("DecodeSoundChannelVersioned(Y8S2/Y9S1): %v", err)
	}
	if _, err := DecodeSoundChannelVersioned(append(hist.Bytes(), 0x00), CodeY8S2); err == nil {
		t.Fatalf("expected trailing-byte rejection in DecodeSoundChannelVersioned")
	}
	_ = w32
}

func TestBugB13RealBlast104And105AndCollapse(t *testing.T) {
	buildRB := func(hdrAfterOp int, withCollapse bool) []byte {
		var b bytes.Buffer
		w32 := func(v uint32) { var t [4]byte; binary.LittleEndian.PutUint32(t[:], v); b.Write(t[:]) }
		w32(0xFE857360)
		b.WriteByte(0)
		if withCollapse {
			w32(2) // 2 groups: 1 collapse + 1 hole group
			b.WriteByte(0xFE)
		} else {
			w32(1)
		}
		hdr := make([]byte, 1+hdrAfterOp) // 1 B op + 104 B (Y8S1-Y11S3) or 105 B (Y11S4)
		hdr[0] = 1
		binary.LittleEndian.PutUint64(hdr[49:57], 0x001234567890)
		for i, v := range [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1} {
			binary.LittleEndian.PutUint32(hdr[65+i*4:], math.Float32bits(v))
		}
		binary.LittleEndian.PutUint32(hdr[101:105], 0xFFFFFFFF)
		// hdr[105] == 0 when hdrAfterOp == 105 (Y11S4)
		b.Write(hdr)
		w32(1) // 1 hole
		var hole [40]byte
		binary.LittleEndian.PutUint32(hole[0:4], math.Float32bits(1.0))
		binary.LittleEndian.PutUint32(hole[12:16], math.Float32bits(1.0))
		binary.LittleEndian.PutUint32(hole[16:20], math.Float32bits(1.0)) // unit dir
		binary.LittleEndian.PutUint32(hole[36:40], math.Float32bits(0.4))
		b.Write(hole[:])
		return b.Bytes()
	}

	for _, tc := range []struct {
		name       string
		hdrAfterOp int
		collapse   bool
	}{
		{"Y8S1-Y11S3_104B", 104, false},
		{"Y11S4_105B_collapse", 105, true},
	} {
		upd, ok := DecodeRealBlast(buildRB(tc.hdrAfterOp, tc.collapse))
		if !ok {
			t.Fatalf("%s: DecodeRealBlast failed", tc.name)
		}
		if upd.HeaderSize != tc.hdrAfterOp {
			t.Fatalf("%s: HeaderSize=%d, want %d", tc.name, upd.HeaderSize, tc.hdrAfterOp)
		}
		if len(upd.Holes) != 1 || upd.Holes[0].SrcUID != 0x001234567890 {
			t.Fatalf("%s: unexpected holes: %+v", tc.name, upd.Holes)
		}
		if tc.collapse && !upd.Collapsed {
			t.Fatalf("%s: expected Collapsed=true, got false", tc.name)
		}
		holes, okH := DecodeRealBlastHoles(buildRB(tc.hdrAfterOp, tc.collapse))
		if !okH || len(holes) != 1 {
			t.Fatalf("%s: DecodeRealBlastHoles ok=%v len=%d, want true 1", tc.name, okH, len(holes))
		}
	}
}

func TestBugB14TimelineSuicide41AndTeamKillRevive(t *testing.T) {
	var b bytes.Buffer
	w32 := func(v uint32) { var t [4]byte; binary.LittleEndian.PutUint32(t[:], v); b.Write(t[:]) }
	w64 := func(v uint64) { var t [8]byte; binary.LittleEndian.PutUint64(t[:], v); b.Write(t[:]) }
	wSeat := func(pid, op uint64, team uint32) { w64(pid); w64(op); w32(team) }

	w32(3) // 3 events: teamkill (0x02), suicide (0x03 = 41 B), revive (0x07 = 53 B)
	// 1. TeamKill (62 B)
	b.WriteByte(TimelineTeamKill)
	w32(100)
	w64(0x1111)
	w64(0xF001)
	wSeat(10, 20, 0)
	wSeat(11, 21, 0)
	b.WriteByte(1)
	// 2. Suicide (41 B — NO headshot byte!)
	b.WriteByte(TimelineSuicide)
	w32(200)
	w64(0x2222)
	w64(0xF002)
	wSeat(12, 22, 1)
	// 3. Revive (53 B)
	b.WriteByte(TimelineRevive)
	w32(300)
	w64(0xF003)
	wSeat(13, 23, 1)
	wSeat(14, 24, 1)

	evs, ok := parseTimelineTyped(b.Bytes(), 0, b.Len())
	if !ok || len(evs) != 3 {
		t.Fatalf("parseTimelineTyped: ok=%v len=%d", ok, len(evs))
	}
	if evs[0].Kind != TimelineTeamKill || !evs[0].IsHeadshot || evs[1].Kind != TimelineSuicide || evs[1].VictimAccount != 12 || evs[2].Kind != TimelineRevive || evs[2].VictimAccount != 14 {
		t.Fatalf("unexpected events: %+v", evs)
	}
	// Verify DecodeTimelineY11S3 also decodes the exact same bytes.
	y3, err := DecodeTimelineY11S3(b.Bytes())
	if err != nil || len(y3) != 3 {
		t.Fatalf("DecodeTimelineY11S3: err=%v len=%d", err, len(y3))
	}
}

func TestPass5NewDecodersAndCatalogs(t *testing.T) {
	// 1. ComputeAnimSchemaHash matches all 14 Y11S4 P-block hashes and 7/9 historical AnimSchemas.
	wantHashes := map[int]uint32{
		1: 0xECBB4B55, 2: 0x190A55AD, 3: 0xF288B395, 4: 0x758D6336, 5: 0x8E2318E6,
		6: 0xBAF465AE, 7: 0x1BBEADBD, 8: 0xC2A8FA9D, 10: 0xAA075363, 11: 0x2F505E6F,
		14: 0x3D215B63, 16: 0x0D968558, 172: 0xDB309A6C, 178: 0x33F3D4A0,
		179: 0x42D554AB, 182: 0x93FD52AC, 184: 0x2405010A, 187: 0x1DA01F18, 257: 0x8827FBFF,
	}
	for n, want := range wantHashes {
		if got := ComputeAnimSchemaHash(n); got != want {
			t.Fatalf("ComputeAnimSchemaHash(%d) = 0x%08X, want 0x%08X", n, got, want)
		}
	}

	// 2. BombDefuserState (0x2959F6D0): [mask 0x0F][active=1][flag1=0xFF][site=1][global=0x0B][tail=0].
	bd := []byte{0x0F, 0x01, 0xFF, 0x01, 0x0B, 0x00}
	st, ok := DecodeBombDefuserState(bd)
	if !ok || !st.HasActive || !st.Active || st.SiteLabel != 1 || !st.SiteDiscovered() || !st.DefuserPlanted() || st.DefuserDisabled() || !st.DefuserDropped() {
		t.Fatalf("unexpected BombDefuserState: %+v ok=%v", st, ok)
	}

	// 3. WeaponAnimState (0x3D215B63 92 B & 0xAA075363 76 B).
	w92 := make([]byte, 92)
	binary.LittleEndian.PutUint32(w92[0:], 0x3D215B63)
	binary.LittleEndian.PutUint32(w92[4:], 0x20)
	binary.LittleEndian.PutUint32(w92[8:], 4) // fire
	binary.LittleEndian.PutUint32(w92[16:], math.Float32bits(0.08))
	binary.LittleEndian.PutUint32(w92[28:], math.Float32bits(0.75))
	binary.LittleEndian.PutUint32(w92[40:], 0x30)
	binary.LittleEndian.PutUint64(w92[44:], 0x1234567890AB)
	ws, ok := DecodeWeaponAnimState(w92)
	if !ok || ws.State != 4 || ws.DurationSec != 0.08 || ws.Progress != 0.75 || ws.ClipUIDs[0] != 0x1234567890AB {
		t.Fatalf("unexpected WeaponAnimState 92 B: %+v ok=%v", ws, ok)
	}

	// 4. BulletRay ImpactM vs RangeM inside a 0xFE857360 weapon update.
	var ray bytes.Buffer
	var rtmp [4]byte
	binary.LittleEndian.PutUint32(rtmp[:], 0xFE857360)
	ray.Write(rtmp[:])
	ray.Write([]byte{0x08, 0x01})       // M=0x08, n=1
	ray.Write([]byte{0x06, 0x00, 0x00}) // rayPrefix
	wf := func(v float32) {
		var t [4]byte
		binary.LittleEndian.PutUint32(t[:], math.Float32bits(v))
		ray.Write(t[:])
	}
	wf(1)
	wf(2)
	wf(3)
	wf(1) // origin + 1.0 (+3..+18)
	wf(1)
	wf(0)
	wf(0)
	wf(0)                               // unit dir + 0 (+19..+34)
	wf(50.0)                            // RangeM (+35..+38)
	wf(12.5)                            // ImpactM (+39..+42)
	ray.Write(make([]byte, 4))          // u32 (+43..+46)
	ray.Write([]byte{0x03, 0x10, 0x00}) // rayTrailer (+47..+49)
	rays := DecodeBulletRays(ray.Bytes())
	if len(rays) != 1 || rays[0].RangeM != 50.0 || rays[0].ImpactM != 12.5 || rays[0].DistM != 12.5 {
		t.Fatalf("unexpected bullet rays: %+v", rays)
	}

	// 5. FXChannel Y8S1 headerless 7-list era.
	var fx bytes.Buffer
	w32 := func(v uint32) { var t [4]byte; binary.LittleEndian.PutUint32(t[:], v); fx.Write(t[:]) }
	w32(1) // 1 spawn (24 B)
	sp := make([]byte, 24)
	binary.LittleEndian.PutUint32(sp[0:], BloodVFXHash)
	binary.LittleEndian.PutUint32(sp[16:], 77)
	fx.Write(sp)
	w32(0)
	w32(0) // ints, floats
	w32(1) // 1 vec4 pos
	v4 := make([]byte, 24)
	binary.LittleEndian.PutUint32(v4[0:], 77)
	binary.LittleEndian.PutUint32(v4[4:], VFXWorldPosHash)
	binary.LittleEndian.PutUint32(v4[8:], math.Float32bits(5.0))
	fx.Write(v4)
	w32(0)
	w32(0)
	w32(0) // quats, stops, clouds
	spawns, err := DecodeFXSpawnsVersioned(fx.Bytes(), CodeY8S2-1)
	if err != nil || len(spawns) != 1 || !spawns[0].HasPos || spawns[0].Pos[0] != 5.0 {
		t.Fatalf("DecodeFXSpawnsVersioned Y8S1 headerless: err=%v spawns=%+v", err, spawns)
	}

	// 6. CameraEffectChannel.
	var cam bytes.Buffer
	cw32 := func(v uint32) { var t [4]byte; binary.LittleEndian.PutUint32(t[:], v); cam.Write(t[:]) }
	cw64 := func(v uint64) { var t [8]byte; binary.LittleEndian.PutUint64(t[:], v); cam.Write(t[:]) }
	cw32(1)
	cw64(0x13163EF7B1)
	cw64(9001)
	cw32(1)
	cw64(0)
	cw64(9002)
	cf, err := DecodeCameraEffectChannel(cam.Bytes())
	if err != nil || len(cf.Ended) != 1 || cf.Ended[0].TargetAccountID != 9001 || len(cf.Started) != 1 || cf.Started[0].TargetAccountID != 9002 {
		t.Fatalf("DecodeCameraEffectChannel: err=%v cf=%+v", err, cf)
	}

	// 7. DecalChannel Tangent + Stretch + Scale.
	var dec bytes.Buffer
	dw32 := func(v uint32) { var t [4]byte; binary.LittleEndian.PutUint32(t[:], v); dec.Write(t[:]) }
	dw32(1)
	drec := make([]byte, 82)
	binary.LittleEndian.PutUint32(drec[24:], math.Float32bits(2.5)) // stretch when +28 == 0
	binary.LittleEndian.PutUint32(drec[28:], math.Float32bits(0.0))
	binary.LittleEndian.PutUint32(drec[32:], math.Float32bits(1.0))
	binary.LittleEndian.PutUint32(drec[44:], math.Float32bits(1.0)) // normal (1,0,0)
	binary.LittleEndian.PutUint32(drec[60:], math.Float32bits(1.0)) // unit tangent (0,1,0)
	binary.LittleEndian.PutUint32(drec[68:], math.Float32bits(0.2))
	dec.Write(drec)
	df, err := DecodeDecalChannel(dec.Bytes())
	if err != nil || len(df.Decals) != 1 || !df.Decals[0].HasTangent || df.Decals[0].Tangent[1] != 1.0 || df.Decals[0].Stretch != 2.5 {
		t.Fatalf("DecodeDecalChannel: err=%v df=%+v", err, df)
	}

	// 8. MarkerChannel 42 B Secondary.
	var mk bytes.Buffer
	mk.Write([]byte{0, 0, 1, 0}) // cnt1=0, cnt2=1
	s42 := make([]byte, 42)
	binary.LittleEndian.PutUint32(s42[0:], 3)
	binary.LittleEndian.PutUint32(s42[4:], 9)
	binary.LittleEndian.PutUint64(s42[12:], 0xF0001234)
	s42[21] = 1
	binary.LittleEndian.PutUint32(s42[22:], math.Float32bits(3.5))
	binary.LittleEndian.PutUint32(s42[38:], 1)
	mk.Write(s42)
	mf, err := DecodeMarkerChannel(mk.Bytes())
	if err != nil || len(mf.Secondary) != 1 || mf.Secondary[0].Action != 3 || !mf.Secondary[0].Updated || mf.Secondary[0].Pos[0] != 3.5 {
		t.Fatalf("DecodeMarkerChannel secondary: err=%v mf=%+v", err, mf)
	}

	// 9. HolsterSlotHashes exact CRC-32 (Fix B5) and new catalogs populated.
	for h, name := range HolsterSlotHashes {
		if strings.HasPrefix(name, "~") {
			continue
		}
		if got := crc32.ChecksumIEEE([]byte(name)); got != h {
			t.Fatalf("HolsterSlotHashes CRC mismatch for %q: got 0x%08X, want 0x%08X", name, got, h)
		}
	}
	if len(GameModes) < 15 || len(UniqueGadgets) < 75 || len(OperatorCards) < 75 || len(GadgetVFXHashes) < 40 || len(EventVFXHashes) < 35 || len(MarkerTargetObjects) < 20 {
		t.Fatalf("expected populated Pass 5 catalogs")
	}
}

func TestPass5AdversarialRegressions(t *testing.T) {
	// 1. Y11S1 compact 41-byte kill at tick 515 (0x00000203 -> low byte 0x03 == TimelineSuicide)
	//    with weapon 77 MUST decode in DecodeTimelineY11S1 and be REJECTED by parseTimelineTyped
	//    and DecodeTimelineY11S3.
	var tl bytes.Buffer
	var t4 [4]byte
	var t8 [8]byte
	binary.LittleEndian.PutUint32(t4[:], 1)
	tl.Write(t4[:])
	binary.LittleEndian.PutUint32(t4[:], 515) // tick 515 = 0x03, 0x02, 0x00, 0x00
	tl.Write(t4[:])
	binary.LittleEndian.PutUint32(t4[:], 1) // kind
	tl.Write(t4[:])
	binary.LittleEndian.PutUint64(t8[:], 0xF0001001) // source
	tl.Write(t8[:])
	binary.LittleEndian.PutUint64(t8[:], 101) // killer
	tl.Write(t8[:])
	binary.LittleEndian.PutUint64(t8[:], 202) // victim
	tl.Write(t8[:])
	binary.LittleEndian.PutUint64(t8[:], 77) // weapon 77
	tl.Write(t8[:])
	tl.WriteByte(1) // headshot
	ks, err := DecodeTimelineY11S1(tl.Bytes())
	if err != nil || len(ks) != 1 || ks[0].Tick != 515 || ks[0].WeaponID != 77 {
		t.Fatalf("DecodeTimelineY11S1 failed on 41 B kill: err=%v ks=%+v", err, ks)
	}
	if evs, ok := parseTimelineTyped(tl.Bytes(), 0, tl.Len()); ok {
		t.Fatalf("parseTimelineTyped mis-decoded Y11S1 41 B kill as typed event: %+v", evs)
	}
	if evs, err := DecodeTimelineY11S3(tl.Bytes()); err == nil {
		t.Fatalf("DecodeTimelineY11S3 mis-decoded Y11S1 41 B kill: %+v", evs)
	}

	// 2. RealBlast collapse-only 0xFE returns HeaderSize=0; NaN direction and bad sentinel are rejected.
	collapseOnly := make([]byte, 10)
	binary.LittleEndian.PutUint32(collapseOnly[0:], 0xFE857360)
	collapseOnly[4] = 0
	binary.LittleEndian.PutUint32(collapseOnly[5:], 1)
	collapseOnly[9] = 0xFE
	rb, ok := DecodeRealBlast(collapseOnly)
	if !ok || !rb.Collapsed || rb.HeaderSize != 0 || len(rb.Holes) != 0 {
		t.Fatalf("collapse-only RealBlast: ok=%v rb=%+v", ok, rb)
	}
	// Construct a 105 B header + 1 hole and corrupt (a) sentinel and (b) NaN direction.
	makeRB := func(sentinel uint32, dirX float32) []byte {
		var b bytes.Buffer
		binary.LittleEndian.PutUint32(t4[:], 0xFE857360)
		b.Write(t4[:])
		b.WriteByte(0)
		binary.LittleEndian.PutUint32(t4[:], 1)
		b.Write(t4[:])
		hdr := make([]byte, 106) // 1 B op + 105 B
		hdr[0] = 1
		binary.LittleEndian.PutUint64(hdr[49:57], 0x123456)
		for i, v := range [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1} {
			binary.LittleEndian.PutUint32(hdr[65+i*4:], math.Float32bits(v))
		}
		binary.LittleEndian.PutUint32(hdr[101:105], sentinel)
		b.Write(hdr)
		binary.LittleEndian.PutUint32(t4[:], 1)
		b.Write(t4[:])
		var hole [40]byte
		binary.LittleEndian.PutUint32(hole[0:4], math.Float32bits(1.0))
		binary.LittleEndian.PutUint32(hole[16:20], math.Float32bits(dirX))
		b.Write(hole[:])
		return b.Bytes()
	}
	if _, ok := DecodeRealBlast(makeRB(0x12345678, 1.0)); ok {
		t.Fatalf("DecodeRealBlast accepted bad sentinel 0x12345678")
	}
	if _, ok := DecodeRealBlast(makeRB(0xFFFFFFFF, float32(math.NaN()))); ok {
		t.Fatalf("DecodeRealBlast accepted NaN hole direction")
	}

	// 3. ComputeAnimSchemaHash bounds check (no panic/OOM).
	if got := ComputeAnimSchemaHash(-1); got != 0 {
		t.Fatalf("ComputeAnimSchemaHash(-1) = 0x%08X, want 0", got)
	}
	if got := ComputeAnimSchemaHash(1 << 25); got != 0 {
		t.Fatalf("ComputeAnimSchemaHash(1<<25) = 0x%08X, want 0", got)
	}

	// 4. SoundEvent.PosXY stays zeroed even when +28..+35 carries nonzero padding junk.
	var snd bytes.Buffer
	snd.Write([]byte{0x01, 0x00, 0x01, 0x00}) // mask=1, n=1
	shdr := make([]byte, 56)
	binary.LittleEndian.PutUint32(shdr[28:], math.Float32bits(123.5))
	binary.LittleEndian.PutUint32(shdr[32:], math.Float32bits(-45.25))
	snd.Write(shdr)
	snd.Write([]byte{0, 0})
	sf, err := DecodeSoundChannel(snd.Bytes())
	if err != nil || len(sf.Events) != 1 || sf.Events[0].PosXY != [2]float32{0, 0} {
		t.Fatalf("SoundEvent.PosXY must remain zeroed (H-309 falsified): err=%v ev=%+v", err, sf.Events)
	}

	// 5. 32-bit overflow malformed FX count must fail cleanly without panic.
	for _, badCount := range []uint32{0xFFFFFFFF, 0x40000001, 0x80000001} {
		buf := make([]byte, 1+4+4)
		buf[0] = 0x04 // list 2 (12 B stride)
		binary.LittleEndian.PutUint32(buf[1:], badCount)
		if _, err := DecodeFXSpawns(buf); err == nil {
			t.Fatalf("DecodeFXSpawns accepted overflowing count 0x%08X", badCount)
		}
		hdrless := make([]byte, 12)
		binary.LittleEndian.PutUint32(hdrless[0:], 0) // 0 spawns
		binary.LittleEndian.PutUint32(hdrless[4:], badCount)
		if _, err := DecodeFXSpawnsVersioned(hdrless, CodeY8S2-1); err == nil {
			t.Fatalf("DecodeFXSpawnsVersioned(headerless) accepted overflowing count 0x%08X", badCount)
		}
	}
}
