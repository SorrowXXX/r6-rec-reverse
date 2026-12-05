package main

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

func readAll(era format.UpdateEra, b []byte, fn func(c *cur)) (*cur, bool) {
	c := &cur{b: b, e: len(b), o: &out{}, era: era}
	fn(c)
	return c, !c.bad && c.p == c.e
}

// y9s2Lists returns one Y9S2 list ([X u16][a u8][b u8][cnt u8], H-451) with a
// type 0x03 item, then [Y u16].
func y9s2Lists() []byte {
	b := []byte{0x01, 0x01, 0x00, 0x00, 0x01, 0x01, 0x03}
	b = binary.LittleEndian.AppendUint32(b, 0x092BA12D)
	b = append(b, 0x01, 0x00)
	b = binary.LittleEndian.AppendUint64(b, 0xF062C500)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(1))
	return append(b, 0x00, 0x00)
}

func TestListsHeaderByEra(t *testing.T) {
	l := y9s2Lists()
	if _, ok := readAll(format.UpdateEraY9S2, l, gLists); !ok {
		t.Fatal("Y9S2 list not read exactly")
	}
	if _, ok := readAll(format.UpdateEraModern, l, gLists); ok {
		t.Fatal("Y9S2 list read with the 4-byte header")
	}
}

func TestPacketY9S2(t *testing.T) {
	// [n=1][slot 0xFF][len][hash][n1=12][12 B][n2=8][8 B] [k=1][15 B]
	var p []byte
	p = append(p, 0x01, 0xFF)
	p = binary.LittleEndian.AppendUint16(p, 4+4+12+4+8)
	p = binary.LittleEndian.AppendUint32(p, 0xF288B395)
	p = binary.LittleEndian.AppendUint32(p, 12)
	p = append(p, make([]byte, 12)...)
	p = binary.LittleEndian.AppendUint32(p, 8)
	p = append(p, make([]byte, 8)...)
	p = append(p, 0x01)
	p = append(p, make([]byte, 15)...)
	c, ok := readAll(format.UpdateEraY9S2, p, gPacket)
	if !ok {
		t.Fatalf("Y9S2 packet not read exactly: p=%d e=%d", c.p, c.e)
	}
	marked := false
	for _, sp := range c.o.spans {
		if sp.a == 8 && sp.z == 12 { // n1 length word
			marked = true
		}
	}
	if !marked {
		t.Error("two-sub-block lengths not marked")
	}
	if _, ok := readAll(format.UpdateEraModern, p, gPacket); ok {
		t.Error("Y9S2 packet read as a bit-mask packet")
	}
	if _, ok := readAll(format.UpdateEraY9S2, p[:len(p)-1], gPacket); ok {
		t.Error("truncated Y9S2 packet accepted")
	}
}

// historyItem returns one type-3 history item (65 B).
func historyItem() []byte {
	b := []byte{0x03}
	b = binary.LittleEndian.AppendUint64(b, 0x7FF754CDB528)
	return append(b, make([]byte, 56)...)
}

func TestPlayerDY9S2AndY10S3(t *testing.T) {
	quat := func(b []byte) []byte {
		for _, v := range []float32{0, 0, 0, 1} {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
		return b
	}
	// bits 1, 2 (two quaternions), 7 and the tail.
	build := func(bit7 []byte) []byte {
		b := binary.LittleEndian.AppendUint32(nil, 1<<1|1<<2|1<<7)
		b = quat(quat(b))
		b = append(b, bit7...)
		return append(b, 0x00)
	}
	hist := binary.LittleEndian.AppendUint32(nil, 2)
	hist = append(hist, historyItem()...)
	hist = append(hist, historyItem()...)
	y9 := build(hist)
	if _, ok := readAll(format.UpdateEraY9S2, y9, func(c *cur) { gPlayerD(c, playerModeY9S2) }); !ok {
		t.Error("Y9S2 player D with a bit 7 history list not read exactly")
	}
	y10 := build([]byte{1, 2, 3, 4})
	if _, ok := readAll(format.UpdateEraY10S3, y10, func(c *cur) { gPlayerD(c, playerModeY10S3) }); !ok {
		t.Error("Y10S3 player D not read exactly")
	}
	if _, ok := readAll(format.UpdateEraModern, y10, func(c *cur) { gPlayerD(c, playerModeY11S1) }); ok {
		t.Error("Y10S3 player D read with the Y11S1 layout")
	}
}

func TestPawnHistoryY10S3(t *testing.T) {
	b := []byte{0x20}
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = append(b, historyItem()...)
	b = append(b, 0x01)
	b = binary.LittleEndian.AppendUint64(b, 0x7FF754CDB4E8)
	b = append(b, make([]byte, 16)...)
	if _, ok := readAll(format.UpdateEraY10S3, b, gPawn8FC2); !ok {
		t.Error("Y10S3 pawn history not read exactly")
	}
	if _, ok := readAll(format.UpdateEraModern, b, gPawn8FC2); ok {
		t.Error("pawn bit 0x20 accepted outside Y10S3")
	}
	bad := append([]byte(nil), b...)
	bad[3] = 0x09 // unknown item type
	if _, ok := readAll(format.UpdateEraY10S3, bad, gPawn8FC2); ok {
		t.Error("unknown history item type accepted")
	}
}

func TestStructuralWordsMarked(t *testing.T) {
	l := y9s2Lists()
	c, ok := readAll(format.UpdateEraY9S2, l, gLists)
	if !ok {
		t.Fatal("list not read")
	}
	lv := make([]level, len(l))
	for _, sp := range c.o.spans {
		for i := sp.a; i < sp.z; i++ {
			if sp.l > lv[i] {
				lv[i] = sp.l
			}
		}
	}
	// nl at 0, header 1..4, cnt at 5, item type at 6.
	for _, i := range []int{0, 5, 6} {
		if lv[i] != structLevel {
			t.Errorf("byte %d level %v, want %v", i, lv[i], structLevel)
		}
	}
	// Y9S2 header [X][b][0][a]: X and b are the list key (H-610), the zero
	// byte is constant when it is 0, a is open.
	want := []level{1: levelProbable, 2: levelProbable, 3: levelConstant, 4: levelFramed}
	if l[3] != 0 {
		want[3] = levelFramed
	}
	for i := 1; i <= 4; i++ {
		if lv[i] != want[i] && !(want[i] == levelFramed && lv[i] < levelFramed) {
			t.Errorf("list header byte %d marked %v, want %v", i, lv[i], want[i])
		}
	}
}

// TestListFrameFlagAndBoneIndex: the [Y u16] trailer is probable only when it
// is a frame flag (0 or 0x0101), the u16 of a type 0x03 item always (H-470).
func TestListFrameFlagAndBoneIndex(t *testing.T) {
	levels := func(b []byte) []level {
		c, ok := readAll(format.UpdateEraY9S2, b, gLists)
		if !ok {
			t.Fatal("list not read")
		}
		lv := make([]level, len(b))
		for _, sp := range c.o.spans {
			for i := sp.a; i < sp.z; i++ {
				lv[i] = max(lv[i], sp.l)
			}
		}
		return lv
	}
	l := y9s2Lists()
	n := len(l)
	for _, tc := range []struct {
		y    uint16
		want bool
	}{{0, true}, {0x0101, true}, {0x0202, false}} {
		binary.LittleEndian.PutUint16(l[n-2:], tc.y)
		lv := levels(l)
		if (lv[n-2] == levelProbable) != tc.want || lv[n-1] != lv[n-2] {
			t.Errorf("Y %#x marked %v", tc.y, lv[n-2])
		}
		if lv[11] != levelProbable || lv[12] != levelProbable {
			t.Errorf("item bone index marked %v", lv[11])
		}
	}
}

func TestPlayerBlockFieldsY10S3AndY9S2(t *testing.T) {
	for _, tc := range []struct {
		name           string
		era            format.UpdateEra
		hash           uint32
		n1, n2         int
		loco, pitch    int
		decoded, other []int
	}{
		{"Y10S3", format.UpdateEraY10S3, format.PlayerBlockHashY10S3, 677, 16, 92, 212, []int{8, 28, 92, 168}, []int{332, 640}},
		{"Y9S2", format.UpdateEraY9S2, format.PlayerBlockHashY9S2, 953, 40, 680, 588, []int{28, 152, 680, 812}, []int{12, 900}},
	} {
		block := func(loco uint32, n1 int) []byte {
			b := binary.LittleEndian.AppendUint32(nil, tc.hash)
			b = binary.LittleEndian.AppendUint32(b, uint32(n1))
			b = append(b, make([]byte, n1)...)
			b = binary.LittleEndian.AppendUint32(b, uint32(tc.n2+tc.n1-n1))
			b = append(b, make([]byte, tc.n2+tc.n1-n1)...)
			binary.LittleEndian.PutUint32(b[4+tc.loco:], loco)
			return b
		}
		levels := func(b []byte) []level {
			c, ok := readAll(tc.era, b, func(c *cur) { gAnimBlock(c, len(b)) })
			if !ok {
				t.Fatalf("%s: block not read exactly", tc.name)
			}
			return spanLevels(len(b), c.o)
		}
		lv := levels(block(0, tc.n1))
		for _, off := range append(tc.decoded, tc.pitch) {
			if lv[4+off] != levelDecoded {
				t.Errorf("%s: +%d level %v, want decoded", tc.name, off, lv[4+off])
			}
		}
		if lv[4+tc.other[0]] != levelProbable || lv[4+tc.other[1]] > levelConstant {
			t.Errorf("%s: +%d %v, +%d %v", tc.name, tc.other[0], lv[4+tc.other[0]], tc.other[1], lv[4+tc.other[1]])
		}
		if lv := levels(block(6, tc.n1)); lv[4+tc.pitch] > levelFramed {
			t.Errorf("%s: aim pitch marked while dead", tc.name)
		}
		// n1 off by 8 (n2 still a multiple of 8): no field table.
		if lv := levels(block(0, tc.n1-8)); lv[4+tc.loco] > levelFramed {
			t.Errorf("%s: field table applied to a block with the wrong split", tc.name)
		}
	}
}

func TestPlayerDAimCopyBit(t *testing.T) {
	b := binary.LittleEndian.AppendUint32(nil, 1<<1|1<<2)
	for i := 0; i < 2; i++ {
		for _, v := range []float32{0, 0, 0, 1} {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
	}
	b = append(b, 0x00)
	for _, tc := range []struct {
		era  format.UpdateEra
		mode playerDMode
	}{{format.UpdateEraY10S3, playerModeY10S3}, {format.UpdateEraY9S2, playerModeY9S2}} {
		c, ok := readAll(tc.era, b, func(c *cur) { gPlayerD(c, tc.mode) })
		if !ok {
			t.Fatalf("%v: not read exactly", tc.era)
		}
		if lv := spanLevels(len(b), c.o); lv[4] != levelDecoded || lv[20] != levelProbable || lv[35] != levelProbable {
			t.Errorf("%v: bit 1 %v, bit 2 %v..%v", tc.era, lv[4], lv[20], lv[35])
		}
	}
}

func TestAnimBlockSchemaHashMarked(t *testing.T) {
	for h, want := range map[uint32]level{0xF288B395: levelDecoded, 0x30A3D8C3: levelUnknown} {
		b := binary.LittleEndian.AppendUint32(nil, h)
		b = binary.LittleEndian.AppendUint32(b, 8)
		b = append(b, make([]byte, 8)...)
		b = binary.LittleEndian.AppendUint32(b, 8)
		b = append(b, make([]byte, 8)...)
		c, ok := readAll(format.UpdateEraModern, b, func(c *cur) { gAnimBlock(c, len(b)) })
		if !ok {
			t.Fatalf("%08X: not read", h)
		}
		if lv := spanLevels(len(b), c.o); lv[0] != want || lv[3] != want {
			t.Errorf("%08X: hash level %v, want %v", h, lv[0], want)
		}
	}
}

func f32s(b []byte, vs ...float32) []byte {
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	return b
}

func TestDroneY9S2(t *testing.T) {
	cam := func(f2 byte) []byte {
		b := binary.LittleEndian.AppendUint64(nil, 0xF062BD5F)
		b = f32s(b, 1, 2, 3)
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = f32s(b, 0, 0, 0.6, 0.8)
		b = append(b, 0)
		b = f32s(b, 60)
		b = append(b, 1, 0, f2)
		if f2 == 0 {
			return append(b, make([]byte, 8)...)
		}
		b = append(b, make([]byte, 79)...)
		b = f32s(b, 1, 2, 3)
		return append(b, make([]byte, 13)...)
	}
	for _, f2 := range []byte{0, 1} {
		b := cam(f2)
		c, ok := readAll(format.UpdateEraY9S2, b, gCamera725AY9S2)
		if !ok {
			t.Fatalf("725A f2=%d not read exactly", f2)
		}
		if lv := spanLevels(len(b), c.o); lv[8] != levelDecoded || lv[41] != levelDecoded || lv[20] != levelConstant {
			t.Errorf("725A f2=%d levels: XYZ %v, FOV %v, pad %v", f2, lv[8], lv[41], lv[20])
		}
		if _, ok := readAll(format.UpdateEraModern, b, gCamera725A); ok {
			t.Errorf("725A f2=%d read with the modern layout", f2)
		}
	}
	bad := cam(1)
	bad[40] = 1 // the u8 before the FOV is 0
	if _, ok := readAll(format.UpdateEraY9S2, bad, gCamera725AY9S2); ok {
		t.Error("725A with a non-zero pad byte accepted")
	}
	d := f32s(nil, 0, 0, 0.6, 0.8)
	d = append(d, 0, 0, 0, 0, 0, 1)
	if _, ok := readAll(format.UpdateEraY9S2, d, gDrone00F6Y9S2); !ok {
		t.Error("00F6 not read exactly")
	}
	d[16] = 7
	if _, ok := readAll(format.UpdateEraY9S2, d, gDrone00F6Y9S2); ok {
		t.Error("00F6 with a non-zero pad accepted")
	}
}

func TestWeaponDShort0AY9S2(t *testing.T) {
	// [n=2] [0x02][fl u16] [0x0A][fl u16][sub=8][f32][f32 1.0][u32 0]
	b := []byte{0x02, 0x02, 0x04, 0x00, 0x0A, 0x06, 0x00}
	b = binary.LittleEndian.AppendUint32(b, 8)
	b = f32s(b, -29.67, 1)
	b = binary.LittleEndian.AppendUint32(b, 0)
	if _, ok := readAll(format.UpdateEraY9S2, b, func(c *cur) { gD266Tags(c, false, true) }); !ok {
		t.Error("short tag 0x0A not read exactly")
	}
	if _, ok := readAll(format.UpdateEraY9S2, b, func(c *cur) { gD266(c, false) }); ok {
		t.Error("short tag 0x0A read with the 14-byte layout")
	}
	b[7] = 0 // sub = 0: no extra 8 bytes
	if _, ok := readAll(format.UpdateEraY9S2, b[:len(b)-8], func(c *cur) { gD266Tags(c, false, true) }); !ok {
		t.Error("short tag 0x0A with sub 0 not read exactly")
	}
}

// y9s2Spawn returns a Y9S2 SPAWN / 0x62 body (H-471) with m slot entries.
func y9s2Spawn(id uint32, m int) []byte {
	b := binary.LittleEndian.AppendUint64(nil, 0xF062BD5F)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, id)
	for _, v := range []float32{1, 2, 3, 0, 0, 0, 1} { // XYZ, unit quaternion
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	b = append(b, 0x01)
	b = binary.LittleEndian.AppendUint64(b, 0)
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = binary.LittleEndian.AppendUint32(b, 0x351CA56E)
	b = binary.LittleEndian.AppendUint64(b, 0x5420_6C60AC)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, uint32(m))
	b = append(b, make([]byte, 16*m)...)
	return append(b, make([]byte, 16)...)
}

func TestSpawnLayoutY9S2(t *testing.T) {
	for _, m := range []int{0, 2} {
		b := y9s2Spawn(0x2BC689, m)
		if _, ok := readAll(format.UpdateEraY9S2, b, func(c *cur) { gSpawnLayoutY9S2(c, false) }); !ok {
			t.Errorf("Y9S2 spawn with %d slots not read exactly", m)
		}
		if _, ok := readAll(format.UpdateEraModern, b, func(c *cur) { gSpawnLayout(c, false, false) }); ok {
			t.Errorf("Y9S2 spawn with %d slots read with the later layout", m)
		}
	}
	if _, ok := readAll(format.UpdateEraY9S2, y9s2Spawn(0, 0)[:92], func(c *cur) { gSpawnLayoutY9S2(c, true) }); ok {
		t.Error("truncated Y9S2 0x62 body accepted")
	}
}

// TestWeaponBlockStateY10S3AndY9S2: the state and duration words of the
// Y10S3 / Y9S2 weapon blocks are probable only with the measured sub-block size
// (H-473).
func TestWeaponBlockStateY10S3AndY9S2(t *testing.T) {
	for _, tc := range []struct {
		hash      uint32
		n1, n2    int
		want, not []int
	}{
		{0xADC7574D, 20, 120, []int{4, 12}, []int{8, 16, 20}},
		{0xE43A66D2, 24, 136, []int{4, 8}, []int{12, 16, 20, 24}},
		{0x65264652, 32, 112, []int{4, 8}, []int{12, 16, 20, 24}},
		{0x34B5CEA2, 32, 128, []int{4, 8}, []int{12, 16, 20, 24}},
	} {
		for _, n1 := range []int{tc.n1, tc.n1 + 4} {
			b := binary.LittleEndian.AppendUint32(nil, uint32(n1))
			b = append(b, make([]byte, n1)...)
			b = binary.LittleEndian.AppendUint32(b, uint32(tc.n2))
			b = append(b, make([]byte, tc.n2)...)
			c := &cur{b: b, e: len(b), o: &out{}}
			scorePBlock(c, tc.hash, len(b)+4)
			lv := make([]level, len(b))
			for _, sp := range c.o.spans {
				for i := sp.a; i < sp.z; i++ {
					lv[i] = max(lv[i], sp.l)
				}
			}
			for _, o := range tc.want {
				if got := lv[o] == levelProbable; got != (n1 == tc.n1) {
					t.Errorf("%08X n1 %d: +%d marked %v", tc.hash, n1, o, lv[o])
				}
			}
			for _, o := range tc.not {
				if o < 4+n1 && lv[o] > levelConstant {
					t.Errorf("%08X n1 %d: +%d marked %v", tc.hash, n1, o, lv[o])
				}
			}
		}
	}
}

// TestTransformBit20Y9S2: transform sub-mask bit 0x20 adds one byte in Y9S2
// only (H-474).
func TestTransformBit20Y9S2(t *testing.T) {
	b := []byte{0x3F}
	for _, v := range []float32{1, 2, 3, 0, 0, 0, 0, 1} { // XYZ, w, unit quaternion
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	b = append(b, 0x01, 0x00, 0x80, 0x00, 0x00) // u8, u16, attachment count 0, bit 0x20 byte
	if _, ok := readAll(format.UpdateEraY9S2, b, func(c *cur) { gTransform(c, false) }); !ok {
		t.Error("Y9S2 transform with bit 0x20 not read exactly")
	}
	if _, ok := readAll(format.UpdateEraModern, b, func(c *cur) { gTransform(c, false) }); ok {
		t.Error("transform bit 0x20 accepted outside Y9S2")
	}
}
