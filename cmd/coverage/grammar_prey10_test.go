package main

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Synthetic era A weapon update: transform (position + quaternion), weapon D
// with a shot trace, P packet, lists with one 0x03 attachment item.
func weaponUpdatePreY10() []byte {
	var b []byte
	u8 := func(v ...byte) { b = append(b, v...) }
	u16 := func(v uint16) { b = binary.LittleEndian.AppendUint16(b, v) }
	u32 := func(v uint32) { b = binary.LittleEndian.AppendUint32(b, v) }
	f32 := func(v float32) { u32(math.Float32bits(v)) }
	u8(0xE8) // transform, weapon D, packet, lists
	u8(0x03)
	f32(1)
	f32(2)
	f32(3)
	u32(0)
	f32(0)
	f32(0)
	f32(0)
	f32(1)
	u8(1, 0x06) // one tag: shot trace
	u16(0)
	f32(1)
	f32(2)
	f32(1.5)
	f32(1)
	f32(0)
	f32(1)
	f32(0)
	f32(0)
	f32(30)
	f32(12)
	u32(0)
	u8(1, 0xFF)
	u16(4 + 8)
	u32(0x65264652)
	b = append(b, make([]byte, 8)...)
	u8(0)
	u8(1, 1, 0, 0, 1, 1) // one list, one item
	u8(0x03)
	u32(0x092BA12D)
	u16(1)
	b = binary.LittleEndian.AppendUint64(b, 0xF001CB16)
	u32(0)
	f32(1)
	u16(0)
	return b
}

func TestUpdatePreY10Scoring(t *testing.T) {
	b := weaponUpdatePreY10()
	chain := []uint32{format.CompWeaponD, format.CompPacket, format.CompLink, format.CompLists}
	s := newScanner(b)
	s.setCode("7601998")
	o := &out{}
	c := &cur{b: b, e: len(b), o: o}
	s.gUpdatePreY10(c, 0, chain)
	if c.bad || c.p != c.e {
		t.Fatalf("not read exactly: bad %v, %d of %d", c.bad, c.p, c.e)
	}
	s.commit(o)
	if s.lv[0] != levelProbable {
		t.Errorf("group mask level %v, want probable", s.lv[0])
	}
	if s.lv[2] != levelProbable || s.lv[17] != levelProbable {
		t.Errorf("position / quaternion levels %v %v, want probable", s.lv[2], s.lv[17])
	}
	// Shot origin starts after mask, transform (33 B), count, tag, u16.
	if org := 1 + 33 + 2 + 2; s.lv[org] != levelProbable {
		t.Errorf("shot origin level %v, want probable", s.lv[org])
	}

	s2 := newScanner(b)
	s2.setCode("9319182") // Y10S3: modern layouts only
	c2 := &cur{b: b, e: len(b), o: &out{}}
	s2.gUpdatePreY10(c2, 0, chain)
	if !c2.bad {
		t.Error("a Y10S3 file must not use the pre-Y10 walker")
	}
}

func TestRecordSpawnMetaPreY10(t *testing.T) {
	body := make([]byte, 53)
	body = binary.LittleEndian.AppendUint32(body, 2)
	body = binary.LittleEndian.AppendUint32(body, format.CompPacket)
	body = binary.LittleEndian.AppendUint32(body, format.CompLink)
	body = binary.LittleEndian.AppendUint64(body, 0x3780)
	body = append(body, make([]byte, 16)...)
	s := newScanner(body)
	s.setCode("8119619")
	s.recordSpawnMeta(7, 0, len(body))
	if ch := s.spawnChain[7]; len(ch) != 2 || ch[1] != format.CompLink || s.spawnAsset[7] != 0x3780 {
		t.Fatalf("chain %x asset %x", ch, s.spawnAsset[7])
	}
}

func TestPreY10PlayerBlockFields(t *testing.T) {
	for h, pb := range preY10PlayerBlocks {
		body := make([]byte, pb.Size)
		binary.LittleEndian.PutUint32(body, uint32(pb.N1))
		binary.LittleEndian.PutUint32(body[4+pb.N1:], uint32(pb.Size-8-pb.N1))
		for _, f := range pb.Fields {
			if f.Off < 4 || f.Off+4 > 4+pb.N1 {
				t.Errorf("%08X: field %q at +%#x outside sub-block 1", h, f.Name, f.Off)
			}
		}
		o := &out{}
		c := &cur{b: body, e: len(body), o: o}
		scorePBlock(c, h, pb.Size+4)
		s := newScanner(body)
		s.commit(o)
		for _, f := range pb.Fields {
			if s.lv[f.Off] != levelProbable {
				t.Errorf("%08X +%#x level %v, want probable", h, f.Off, s.lv[f.Off])
			}
		}
		// A sub-block 1 length that does not match the schema marks nothing.
		binary.LittleEndian.PutUint32(body, uint32(pb.N1-8))
		o2 := &out{}
		scorePBlock(&cur{b: body, e: len(body), o: o2}, h, pb.Size+4)
		s2 := newScanner(body)
		s2.commit(o2)
		if s2.lv[pb.Fields[0].Off] == levelProbable {
			t.Errorf("%08X: fields marked with a wrong sub-block length", h)
		}
	}
}

// Era A player D group with the stance (bit 14) and lean (bit 15) bytes.
func TestPlayerDStanceLeanPreY10(t *testing.T) {
	b := []byte{0x40}                                          // M: player D only
	b = binary.LittleEndian.AppendUint16(b, 1<<12|1<<14|1<<15) // mask
	b = append(b, 1, 2, 1)                                     // bit 12 = 1, stance 2, lean 1
	chain := []uint32{format.CompPlayerD, format.CompPawn, format.CompPacket, format.CompLink, format.CompLists}
	s := newScanner(b)
	s.setCode("7601998")
	o := &out{}
	c := &cur{b: b, e: len(b), o: o}
	s.gUpdatePreY10(c, 0, chain)
	if c.bad || c.p != c.e {
		t.Fatalf("not read exactly: bad %v, %d of %d", c.bad, c.p, c.e)
	}
	s.commit(o)
	if s.lv[3] == levelProbable || s.lv[4] != levelProbable || s.lv[5] != levelProbable {
		t.Errorf("bit 12 / stance / lean levels %v %v %v", s.lv[3], s.lv[4], s.lv[5])
	}
}

// Drone + camera update (H-533): the camera ref is decoded only when it is
// the entity's own ref.
func TestDroneCameraPreY10(t *testing.T) {
	b := []byte{0x90, 0x01}
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(10))
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(-5))
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(1))
	b = append(b, 0, 0, 0, 0)
	cam := len(b)
	b = binary.LittleEndian.AppendUint64(b, 0xF001AC15)
	b = append(b, b[2:14]...) // XYZ = transform XYZ
	b = append(b, 0, 0, 0, 0)
	b = append(b, make([]byte, 12)...)
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(1)) // unit quaternion
	b = append(b, 0)
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(60))
	b = append(b, 1, 0, 0)
	b = append(b, make([]byte, 8)...)
	chain := []uint32{format.CompDrone, format.CompPawn, format.CompCamera, 0x16F69084}
	for _, tc := range []struct {
		ref uint64
		own bool
	}{{0xF001AC15, true}, {0xF001AC16, false}} {
		s := newScanner(b)
		s.setCode("7601998")
		o := &out{}
		c := &cur{b: b, e: len(b), o: o}
		s.gUpdatePreY10(c, tc.ref, chain)
		if c.bad || c.p != c.e {
			t.Fatalf("not read exactly: bad %v, %d of %d", c.bad, c.p, c.e)
		}
		s.commit(o)
		if (s.lv[cam] == levelDecoded) != tc.own || s.lv[cam+8] != levelDecoded {
			t.Errorf("ref %x: ref level %v, XYZ level %v", tc.ref, s.lv[cam], s.lv[cam+8])
		}
	}
}

// Synthetic pre-Y9S2 SPAWN body (H-535) in one of the three layouts, with a
// loadout of one item holding two child items.
func spawnPreY10(layout int, ref uint64) []byte {
	var b []byte
	u32 := func(v uint32) { b = binary.LittleEndian.AppendUint32(b, v) }
	u64 := func(v uint64) { b = binary.LittleEndian.AppendUint64(b, v) }
	f32 := func(v float32) { u32(math.Float32bits(v)) }
	u64(ref)
	u32(0)
	u32(0x123456)
	f32(1)
	f32(2)
	f32(3)
	f32(0)
	f32(0)
	f32(0)
	f32(1)
	if layout == spawnPreY10FlagU32 {
		u32(1)
	} else {
		b = append(b, 1)
	}
	u64(0)
	if layout != spawnPreY10Plain {
		u32(1)
		u64(0x2A9CB9B840)
	}
	u32(2)
	u32(format.CompWeaponD)
	u32(format.CompPacket)
	u64(0x37802D1E3E) // asset
	u32(0)
	u32(1) // one top-level item
	for i, n := range []uint32{2, 0, 0} {
		u64(0)
		u64(0x37802CCD72 + uint64(i))
		u32(0x49CE4B2E)
		u32(n)
	}
	u64(0)
	return b
}

func TestSpawnPreY10Layouts(t *testing.T) {
	for _, tc := range []struct {
		code   string
		layout int
	}{{"7338571", spawnPreY10FlagU32}, {"7601998", spawnPreY10List}, {"8119619", spawnPreY10Plain}} {
		for _, ref := range []uint64{0xF001AB2A, 0xF001AB2B} {
			b := spawnPreY10(tc.layout, 0xF001AB2A)
			s := newScanner(b)
			s.setCode(tc.code)
			o := &out{}
			c := &cur{b: b, e: len(b), o: o}
			if !s.trySpawnPreY10(c, ref) {
				t.Fatalf("code %s: not read exactly", tc.code)
			}
			s.commit(o)
			if (s.lv[0] == levelDecoded) != (ref == 0xF001AB2A) {
				t.Errorf("code %s ref %x: echo level %v", tc.code, ref, s.lv[0])
			}
		}
		b := spawnPreY10(tc.layout, 1)
		s := newScanner(b)
		s.setCode(tc.code)
		c := &cur{b: b, e: len(b) - 1, o: &out{}}
		if s.trySpawnPreY10(c, 1) {
			t.Errorf("code %s: a truncated body must be rejected", tc.code)
		}
	}
}
