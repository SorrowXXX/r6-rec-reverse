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

func TestPlayerBlockY10S3Fields(t *testing.T) {
	block := func(loco uint32) []byte {
		b := binary.LittleEndian.AppendUint32(nil, format.PlayerBlockHashY10S3)
		b = binary.LittleEndian.AppendUint32(b, 677)
		b = append(b, make([]byte, 677)...)
		b = binary.LittleEndian.AppendUint32(b, 16)
		b = append(b, make([]byte, 16)...)
		binary.LittleEndian.PutUint32(b[4+92:], loco)
		return b
	}
	levels := func(b []byte) []level {
		c, ok := readAll(format.UpdateEraY10S3, b, func(c *cur) { gAnimBlock(c, len(b)) })
		if !ok {
			t.Fatal("block not read exactly")
		}
		lv := make([]level, len(b))
		for _, sp := range c.o.spans {
			for i := sp.a; i < sp.z; i++ {
				if sp.l > lv[i] {
					lv[i] = sp.l
				}
			}
		}
		return lv
	}
	lv := levels(block(0))
	for off, want := range map[int]level{92: levelDecoded, 28: levelDecoded, 168: levelDecoded, 212: levelDecoded, 332: levelProbable} {
		if got := lv[4+off]; got != want {
			t.Errorf("+%d level %v, want %v", off, got, want)
		}
	}
	if lv[4+640] > levelFramed {
		t.Error("+640 marked")
	}
	if lv := levels(block(6)); lv[4+212] > levelFramed {
		t.Error("aim pitch marked while dead")
	}
	short := block(0)
	binary.LittleEndian.PutUint32(short[4:], 676) // n1 off by one: no field table
	if lv := levels(short); lv[4+92] > levelFramed {
		t.Error("field table applied to a block with the wrong split")
	}
}
