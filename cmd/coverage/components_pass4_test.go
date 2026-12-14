package main

import (
	"encoding/binary"
	"math"
	"testing"
)

const (
	codeTestY11S1 = 9636829
	codeTestY11S3 = 9966156
)

// readWith runs g on b with a cursor of the given season and returns the
// level of each byte.
func readWith(t *testing.T, b []byte, checked bool, code int, g func(*cur)) []level {
	t.Helper()
	c := &cur{b: b, e: len(b), o: &out{}, listsChecked: checked, code: code}
	g(c)
	if c.bad || c.p != c.e {
		t.Fatalf("not read exactly: bad %v, p %d / %d", c.bad, c.p, c.e)
	}
	return spanLevels(len(b), c.o)
}

func le32(b []byte, v uint32) []byte { return binary.LittleEndian.AppendUint32(b, v) }

func lef32(b []byte, v float32) []byte { return le32(b, math.Float32bits(v)) }

// TestPacketPitchRate: the f32 of the P-packet property 0xA5B2F3A5 is
// decoded where checked, whatever its value (H-1020).
func TestPacketPitchRate(t *testing.T) {
	b := le32(le32([]byte{1}, cameraItemHash), 1)
	b = le32(b, 0x80000000) // aim still
	for _, tc := range []struct {
		checked bool
		want    level
	}{{true, levelDecoded}, {false, levelProbable}} {
		lv := readWith(t, b, tc.checked, 0, gPacketProps)
		wantLevels(t, "pitch rate", lv, 9, map[[2]int]level{{0, 4}: tc.want})
	}
}

// TestPolylineRappel: rope vertices w = 0 and 1 are decoded, w = 4 and 2
// have their w decoded and their zero XYZ constant (H-1021, H-1022).
func TestPolylineRappel(t *testing.T) {
	b := le32(nil, 5)
	for _, v := range [][4]float32{{1, 2, 3, 0}, {1.2, 2.2, 3.2, 1}, {1, 2, 0, 3}, {0, 0, 0, 4}, {0, 1, 0, 2}} {
		for _, f := range v {
			b = lef32(b, f)
		}
	}
	lv := readWith(t, b, true, 0, gPolyline)
	wantLevels(t, "rope", lv, 4, map[[2]int]level{
		{0, 32}:  levelDecoded,  // w = 0, w = 1
		{48, 60}: levelConstant, // w = 4 zero XYZ
		{60, 64}: levelDecoded,
		{64, 76}: levelUnknown, // w = 2 with a non-zero XYZ: framed
		{76, 80}: levelDecoded,
	})
	lv = readWith(t, b, false, 0, gPolyline)
	wantLevels(t, "rope unchecked", lv, 4, map[[2]int]level{{0, 32}: levelProbable, {60, 64}: levelProbable})
}

// TestPlayerDHitWords: the hit timer, hit amplitude and speed fields are
// decoded on the season each Player D mode was checked in (H-1023..H-1025).
func TestPlayerDHitWords(t *testing.T) {
	build := func(mask uint32) []byte {
		b := le32(nil, mask)
		b = lef32(b, 0.25) // amplitude
		b = lef32(b, 2.0)  // timer
		b = le32(b, playerDBit20Hash)
		b = lef32(b, 3.5) // speed
		return append(b, 0)
	}
	s1 := build(1<<7 | 1<<8 | 1<<20)
	read := func(code int, mode playerDMode) []level {
		return readWith(t, s1, true, code, func(c *cur) { gPlayerD(c, mode) })
	}
	wantLevels(t, "Y11S1", read(codeTestY11S1, playerModeY11S1), 4, map[[2]int]level{
		{0, 8}: levelDecoded, {8, 12}: levelConstant, {12, 16}: levelDecoded,
	})
	wantLevels(t, "Y11S1 mode on Y11S3", read(codeTestY11S3, playerModeY11S1), 4, map[[2]int]level{
		{0, 8}: levelUnknown, {8, 16}: levelProbable,
	})
	s3 := build(1<<6 | 1<<7 | 1<<19)
	lv := readWith(t, s3, true, codeTestY11S3, func(c *cur) { gPlayerD(c, playerModeY11S2) })
	wantLevels(t, "Y11S3", lv, 4, map[[2]int]level{
		{0, 8}: levelDecoded, {8, 12}: levelConstant, {12, 16}: levelDecoded,
	})
	lv = readWith(t, s3, true, codeTestY11S3, func(c *cur) { gPlayerD(c, playerModeY11S4) })
	wantLevels(t, "Y11S3, Y11S4 mode", lv, 4, map[[2]int]level{
		{0, 8}: levelDecoded, {8, 12}: levelConstant, {12, 16}: levelDecoded,
	})
	lv = readWith(t, s3, true, codeTestY11S1, func(c *cur) { gPlayerD(c, playerModeY11S2) })
	wantLevels(t, "Y11S2 mode on Y11S1", lv, 4, map[[2]int]level{{0, 8}: levelUnknown, {8, 16}: levelProbable})
}

// TestWeaponDAim: tag 0x04 aim flag decoded (f32 probable), tag 0x03 low
// byte decoded for 0x00 and 0x10 only (H-1026, H-1027).
func TestWeaponDAim(t *testing.T) {
	build := func(t03 byte) []byte {
		b := []byte{2, 0x04, 0, 1}
		b = lef32(b, 0.5)
		return append(b, 0x03, t03, 0)
	}
	g := func(c *cur) { gD266Tags(c, false, false) }
	lv := readWith(t, build(0x10), true, 0, g)
	wantLevels(t, "checked", lv, 0, map[[2]int]level{
		{2, 3}: levelConstant, {3, 4}: levelDecoded, {4, 8}: levelProbable,
		{9, 10}: levelDecoded, {10, 11}: levelConstant,
	})
	lv = readWith(t, build(0x18), true, 0, g)
	wantLevels(t, "bit 3 set", lv, 0, map[[2]int]level{{9, 10}: levelUnknown})
	lv = readWith(t, build(0x00), false, 0, g)
	wantLevels(t, "unchecked", lv, 0, map[[2]int]level{{3, 8}: levelProbable, {9, 10}: levelProbable})
}
