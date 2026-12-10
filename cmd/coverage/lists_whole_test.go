package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// tItem is one synthetic Lists L item: type, hash, and for types 0x00 / 0x04
// its XYZ, the word after it and its last f32 (weight).
type tItem struct {
	t      byte
	h      uint32
	xyz    [3]float32
	w4     uint32 // word after the XYZ (f32 1.0 on most items)
	weight float32
}

// oneList builds [nL = 1][X][0][a][cnt] items [Y] and returns the bytes and
// the payload offset of each item.
func oneList(x, a byte, items []tItem, y uint16) ([]byte, []int) {
	b := []byte{1, x, 0, a, byte(len(items))}
	u32 := func(v uint32) { b = binary.LittleEndian.AppendUint32(b, v) }
	f32 := func(v float32) { u32(math.Float32bits(v)) }
	var pays []int
	for _, it := range items {
		b = append(b, it.t)
		u32(it.h)
		pays = append(pays, len(b))
		switch it.t {
		case 0x00, 0x04:
			for _, v := range it.xyz {
				f32(v)
			}
			u32(it.w4)
			for _, v := range []float32{0, 0, 0, 1} {
				f32(v)
			}
			if it.t == 0x00 {
				f32(it.weight)
			} else {
				u32(0xFFFFFF0C)
			}
		case 0x07:
			b = binary.LittleEndian.AppendUint16(b, 0x12)
			b = binary.LittleEndian.AppendUint64(b, 0xF000000000000042)
			u32(0)
			u32(0xFFFFFF00)
		}
	}
	b = binary.LittleEndian.AppendUint16(b, y)
	return b, pays
}

// readList reads b with gLists and returns the level of each byte.
func readList(t *testing.T, b []byte, checked bool, chain []uint32) []level {
	t.Helper()
	c := &cur{b: b, e: len(b), o: &out{}, era: format.UpdateEraModern, listsChecked: checked, chain: chain}
	gLists(c)
	if c.bad || c.p != c.e {
		t.Fatalf("list not read exactly: bad %v, p %d / %d", c.bad, c.p, c.e)
	}
	return spanLevels(len(b), c.o)
}

func item(t byte, h uint32, w float32) tItem {
	return tItem{t: t, h: h, w4: f32One, weight: w}
}

// TestListKeyNearFar: the byte a of the hand lists and of the world-frame
// feet list is decoded for 0 and 3 only, on the exact item sets (H-1000).
func TestListKeyNearFar(t *testing.T) {
	hands := func(h1, h2 uint32) []tItem { return []tItem{item(0x07, h1, 0), item(0x07, h2, 0)} }
	feet := []tItem{item(0x00, boneLeftFoot, 1), item(0x00, boneRightFoot, 1)}
	for _, tc := range []struct {
		name    string
		x, a    byte
		items   []tItem
		y       uint16
		checked bool
		want    level
	}{
		{"X2 right-left a3", 2, 3, hands(boneRightHand, boneLeftHand), 0, true, levelDecoded},
		{"X2 right-left a0", 2, 0, hands(boneRightHand, boneLeftHand), 0x0101, true, levelDecoded},
		{"X2 right-left a1", 2, 1, hands(boneRightHand, boneLeftHand), 0, true, levelProbable},
		{"X2 left-right", 2, 3, hands(boneLeftHand, boneRightHand), 0, true, levelProbable},
		{"X1 left-right a0", 1, 0, hands(boneLeftHand, boneRightHand), 0, true, levelDecoded},
		{"X1 right-left", 1, 3, hands(boneRightHand, boneLeftHand), 0, true, levelProbable},
		{"X2 three items", 2, 3, append(hands(boneRightHand, boneLeftHand), item(0x07, boneLeftHand, 0)), 0, true, levelProbable},
		{"feet Y0 a3", 0, 3, feet, 0, true, levelDecoded},
		{"feet Y0 a0", 0, 0, feet, 0, true, levelDecoded},
		{"feet local frame", 0, 3, feet, 0x0101, true, levelProbable},
		{"season not checked", 2, 3, hands(boneRightHand, boneLeftHand), 0, false, levelProbable},
	} {
		b, _ := oneList(tc.x, tc.a, tc.items, tc.y)
		lv := readList(t, b, tc.checked, nil)
		if lv[3] != tc.want {
			t.Errorf("%s: a is %v, want %v", tc.name, lv[3], tc.want)
		}
	}
}

// TestListFeetWeights: the weight of the world-frame feet (keys (0, 3) and
// (0, 0)) and toes (key (0, 1)) is decoded in [0, 1] (H-1002, H-1003).
func TestListFeetWeights(t *testing.T) {
	for _, tc := range []struct {
		name string
		a    byte
		h    uint32
		w    float32
		y    uint16
		want level
	}{
		{"fade in feet", 3, boneLeftFoot, 0.5, 0, levelDecoded},
		{"fade out feet", 0, boneRightFoot, 0.25, 0, levelDecoded},
		{"toes (0, 1)", 1, boneLeftToeBase, 0.5, 0, levelDecoded},
		{"toes on (0, 3)", 3, boneRightToeBase, 0.5, 0, levelProbable},
		{"feet on (0, 1)", 1, boneLeftFoot, 0.5, 0, levelProbable},
		{"feet local frame", 3, boneLeftFoot, 0.5, 0x0101, levelProbable},
		{"feet out of range", 0, boneLeftFoot, 1.5, 0, levelUnknown},
	} {
		b, pays := oneList(0, tc.a, []tItem{item(0x00, tc.h, tc.w)}, tc.y)
		lv := readList(t, b, true, nil)
		if got := lv[pays[0]+32]; got != tc.want {
			t.Errorf("%s: weight is %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestGun3rdHeldOffset: the Gun3rd XYZ of the key (2, 2) is decoded for the
// three offsets set by the object held only (H-1004).
func TestGun3rdHeldOffset(t *testing.T) {
	for _, tc := range []struct {
		xyz  [3]float32
		a    byte
		want level
	}{
		{[3]float32{0, 0, 0}, 2, levelDecoded},
		{[3]float32{0, 0.01, 0}, 2, levelDecoded},
		{[3]float32{0, -0.05, 0.03}, 2, levelDecoded},
		{[3]float32{0, 0.02, 0}, 2, levelProbable},
		{[3]float32{0.01, 0, 0}, 2, levelProbable},
		{[3]float32{0, 0.01, 0}, 3, levelProbable},
	} {
		it := tItem{t: 0x04, h: listRootOriginHash, xyz: tc.xyz, w4: f32One}
		b, pays := oneList(2, tc.a, []tItem{it}, 0)
		lv := readList(t, b, true, nil)
		for off := 0; off < 12; off++ {
			if lv[pays[0]+off] != tc.want {
				t.Fatalf("%v a=%d +%d: %v, want %v", tc.xyz, tc.a, off, lv[pays[0]+off], tc.want)
			}
		}
	}
}

// TestKibaBones: the 36-bone list of the entity with the Kiba chain is
// decoded (XYZ, quaternion, weight in [0, 1]) with its zero word constant;
// another chain or another item order leaves it probable (H-1006).
func TestKibaBones(t *testing.T) {
	for k, h := range kibaBones {
		if want := fmt.Sprintf("Bone%03d", 36-k); boneHashes[h] != want {
			t.Fatalf("kibaBones[%d] = %s, want %s", k, boneHashes[h], want)
		}
	}
	bones := func() []tItem {
		var it []tItem
		for k, h := range kibaBones {
			it = append(it, tItem{t: 0x00, h: h, xyz: [3]float32{0.1 * float32(k), 0.2, 0}, weight: 0.4})
		}
		return it
	}
	b, pays := oneList(1, 1, bones(), 0)
	lv := readList(t, b, true, kibaChain)
	for _, p := range pays {
		wantLevels(t, "kiba", lv, p, map[[2]int]level{
			{0, 12}: levelDecoded, {12, 16}: levelConstant, {16, 36}: levelDecoded,
		})
	}
	other := []uint32{0x9A86604C, 0xC09B72AE, 0x24A9CE56}
	swapped := bones()
	swapped[0], swapped[1] = swapped[1], swapped[0]
	for _, tc := range []struct {
		name  string
		items []tItem
		chain []uint32
		y     uint16
	}{
		{"other chain", bones(), other, 0},
		{"item order", swapped, kibaChain, 0},
		{"local frame", bones(), kibaChain, 0x0101},
	} {
		b, pays := oneList(1, 1, tc.items, tc.y)
		lv := readList(t, b, true, tc.chain)
		if lv[pays[2]] != levelProbable || lv[pays[2]+32] != levelProbable {
			t.Errorf("%s: XYZ %v, weight %v, want probable", tc.name, lv[pays[2]], lv[pays[2]+32])
		}
	}
}
