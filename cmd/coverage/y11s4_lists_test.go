package main

import (
	"encoding/binary"
	"math"
	"testing"
)

const codeTestY11S4 = 10100000

type testItem struct {
	t   byte
	h   uint32
	pay []byte
}

func words(vs ...any) (b []byte) {
	for _, v := range vs {
		switch v := v.(type) {
		case uint16:
			b = binary.LittleEndian.AppendUint16(b, v)
		case uint32:
			b = binary.LittleEndian.AppendUint32(b, v)
		case uint64:
			b = binary.LittleEndian.AppendUint64(b, v)
		case float64:
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
		}
	}
	return b
}

// testListY11S4 reads one list and returns the levels, and the payload offsets.
func testListY11S4(t *testing.T, code int, x, a byte, y uint16, items ...testItem) ([]level, []int, int) {
	t.Helper()
	b := []byte{1, x, 0, a, byte(len(items))}
	var pays []int
	for _, it := range items {
		b = append(b, it.t)
		b = binary.LittleEndian.AppendUint32(b, it.h)
		pays = append(pays, len(b))
		b = append(b, it.pay...)
	}
	b = binary.LittleEndian.AppendUint16(b, y)
	c := &cur{b: b, e: len(b), o: &out{}, code: code, listsChecked: listsCheckedCode(code)}
	gLists(c)
	if c.bad || c.p != len(b) {
		t.Fatalf("list not read: p = %d of %d", c.p, len(b))
	}
	return spanLevels(len(b), c.o), pays, len(b) - 2
}

func footPay(w float64) []byte {
	return words(0.1, 0.2, 0.3, 1.0, 0.0, 0.0, 0.0, 1.0, w)
}

// TestListsY11S4: frame flag, fade weights and constants of the Y11S4 lists
// (H-1852, H-1856, H-1865). The rules of the other seasons that were not
// validated there stay closed (hand distance, Gun3rd).
func TestListsY11S4(t *testing.T) {
	feet := func(w float64) []testItem {
		return []testItem{{0x00, boneLeftFoot, footPay(w)}, {0x00, boneRightFoot, footPay(w)}}
	}
	for _, tc := range []struct {
		name         string
		a            byte
		y            uint16
		w            float64
		flag, weight level
	}{
		{"local frame", 0, 0x0101, 1, levelDecoded, levelConstant},
		{"local frame, weight 0.5", 0, 0x0101, 0.5, levelDecoded, levelProbable},
		{"world frame, fade out", 0, 0, 0.5, levelDecoded, levelDecoded},
		{"world frame, fade in", 3, 0, 0.5, levelConstant, levelDecoded},
		{"unknown flag", 0, 7, 1, levelUnknown, levelProbable},
	} {
		lv, pays, flag := testListY11S4(t, codeTestY11S4, 0, tc.a, tc.y, feet(tc.w)...)
		if got := max(lv[flag], levelFramed); got != max(tc.flag, levelFramed) {
			t.Errorf("%s: flag %v, want %v", tc.name, got, tc.flag)
		}
		if got := lv[pays[0]+32]; got != tc.weight {
			t.Errorf("%s: weight %v, want %v", tc.name, got, tc.weight)
		}
		if got := lv[3]; got != levelProbable {
			t.Errorf("%s: key byte a %v, want probable (H-1853 is not a rule)", tc.name, got)
		}
	}

	ref := uint64(0xF000000000000042)
	muzzle := testItem{0x03, socketMuzzle, words(uint16(1), ref, uint32(0), 1.0)}
	lv, pays, _ := testListY11S4(t, codeTestY11S4, 1, 1, 0, muzzle)
	if p := pays[0]; lv[p-4] != levelDecoded || lv[p] != levelConstant || lv[p+14] != levelConstant {
		t.Errorf("muzzle: hash %v, index %v, weight %v", lv[p-4], lv[p], lv[p+14])
	}
	butt := testItem{0x0B, socketShoulderButt, words(uint16(5), ref, uint32(0), 0.0, 1.0)}
	lv, pays, _ = testListY11S4(t, codeTestY11S4, 2, 1, 0, butt)
	if p := pays[0]; lv[p-4] != levelDecoded || lv[p] != levelProbable || lv[p+14] != levelConstant {
		t.Errorf("shoulder butt: hash %v, index %v, weights %v", lv[p-4], lv[p], lv[p+14])
	}
	// Y11S3 keeps its own rules.
	lv, pays, flag := testListY11S4(t, 9966156, 1, 1, 0, muzzle)
	if p := pays[0]; lv[p] != levelProbable || lv[p+14] != levelProbable || lv[flag] != levelProbable {
		t.Errorf("Y11S3 muzzle: index %v, weight %v, flag %v", lv[p], lv[p+14], lv[flag])
	}
	gun := testItem{0x04, listRootOriginHash, words(0.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.0, 1.0, uint32(0xFFFFFF0C))}
	for _, a := range []byte{1, 2} {
		lv, pays, _ = testListY11S4(t, codeTestY11S4, 2, a, 0, gun)
		if got := lv[pays[0]]; got != levelProbable {
			t.Errorf("Gun3rd a = %d: XYZ %v, want probable (H-1850, H-1851)", a, got)
		}
	}
}

// TestPolylineY11S4: the anchor (w = 0) and the end of the rappel (w = 2, 4)
// are checked, the top point of the rope (w = 1) is not (H-1863, H-1864).
func TestPolylineY11S4(t *testing.T) {
	b := words(uint32(4), 1.0, 2.0, 3.0, 0.0, 1.0, 2.0, 3.0, 1.0, 1.0, 2.0, 3.0, 3.0, 0.0, 0.0, 0.0, 4.0)
	c := &cur{b: b, e: len(b), o: &out{}, code: codeTestY11S4}
	gPolyline(c)
	lv := spanLevels(len(b), c.o)
	for i, want := range []level{levelDecoded, levelProbable, levelDecoded, levelConstant} {
		if got := lv[4+16*i]; got != want {
			t.Errorf("vertex %d: XYZ %v, want %v", i, got, want)
		}
	}
	if lv[4+16*3+12] != levelDecoded {
		t.Errorf("w = 4: %v, want decoded", lv[4+16*3+12])
	}
}

// TestWeaponDAimY11S4: the aim flag, the two ends of the aim fraction
// (H-1858) and the byte 0 of tag 0x03 (H-1859); 0x10 stays probable.
func TestWeaponDAimY11S4(t *testing.T) {
	for _, tc := range []struct {
		f       float32
		t03     byte
		ff, b03 level
	}{{1, 0x10, levelDecoded, levelProbable}, {0, 0, levelDecoded, levelDecoded}, {0.5, 0x18, levelProbable, levelUnknown}} {
		b := lef32([]byte{2, 0x04, 0, 1}, tc.f)
		b = append(b, 0x03, tc.t03, 0)
		c := &cur{b: b, e: len(b), o: &out{}, code: codeTestY11S4}
		gD266Tags(c, true, false)
		lv := spanLevels(len(b), c.o)
		if lv[3] != levelDecoded || lv[4] != tc.ff || max(lv[9], levelFramed) != max(tc.b03, levelFramed) {
			t.Errorf("f = %v, tag 03 = %#x: levels %v %v %v", tc.f, tc.t03, lv[3], lv[4], lv[9])
		}
	}
}
