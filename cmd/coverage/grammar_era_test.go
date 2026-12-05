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
	for i := 1; i <= 4; i++ {
		if lv[i] > levelFramed {
			t.Errorf("list header byte %d marked %v", i, lv[i])
		}
	}
}

func spanLevels(n int, spans []span) []level {
	lv := make([]level, n)
	for _, sp := range spans {
		for i := sp.a; i < sp.z; i++ {
			if sp.l > lv[i] {
				lv[i] = sp.l
			}
		}
	}
	return lv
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
			return spanLevels(len(b), c.o.spans)
		}
		lv := levels(block(0, tc.n1))
		for _, off := range append(tc.decoded, tc.pitch) {
			if lv[4+off] != levelDecoded {
				t.Errorf("%s: +%d level %v, want decoded", tc.name, off, lv[4+off])
			}
		}
		if lv[4+tc.other[0]] != levelProbable || lv[4+tc.other[1]] > levelFramed {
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
		if lv := spanLevels(len(b), c.o.spans); lv[4] != levelDecoded || lv[20] != levelProbable || lv[35] != levelProbable {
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
		if lv := spanLevels(len(b), c.o.spans); lv[0] != want || lv[3] != want {
			t.Errorf("%08X: hash level %v, want %v", h, lv[0], want)
		}
	}
}
