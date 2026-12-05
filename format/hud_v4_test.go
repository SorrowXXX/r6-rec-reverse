package format

import (
	"encoding/binary"
	"testing"
)

// hb builds little-endian test bytes.
type hb []byte

func (b hb) u8(v byte) hb    { return append(b, v) }
func (b hb) u32(v uint32) hb { return binary.LittleEndian.AppendUint32(b, v) }
func (b hb) u64(v uint64) hb { return binary.LittleEndian.AppendUint64(b, v) }
func (b hb) str(s string) hb { return append(b.u64(uint64(len(s))), s...) }

// hudEnv wraps a channel-0 body in the four-channel envelope.
func hudEnv(ch0 hb) []byte {
	return hb{4}.u32(uint32(len(ch0))).add(ch0).u32(0).u32(0).u32(0)
}

func (b hb) add(c hb) hb { return append(b, c...) }

var hudTestSchema = map[uint32][]HudKindV4{
	0:     ParseHudKindsV4("R 4 AR S"), // bits: 1 R, 2 V4, 3 array header, elements, then S
	0x100: ParseHudKindsV4("1 R"),
}

// hudTestSnapshot: root 1 with child 2 (R), V4, array [owned 3, ref 2], S "hi".
func hudTestSnapshot(t *testing.T) *HudStateV4 {
	t.Helper()
	ch0 := hb{}.u64(0x7F).u64(1).
		u8(0).u32(0x100).u64(3).u64(2).u8(0x11). // fi0: child 2, its R absent
		u32(42).                                 // fi1
		u32(2).                                  // fi2: two elements (bits 4, 5)
		u8(0).u32(0x100).u64(3).u64(3).u8(0x22).
		u8(1).u64(2).
		str("hi") // fi3 at bit 6
	st, err := parseHudSnapshotV4(hudEnv(ch0), hudTestSchema, nil)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestHudV4SnapshotAndWalk(t *testing.T) {
	st := hudTestSnapshot(t)
	root := st.Roots[0]
	if root.ID != 1 || root.Kids[0].ID != 2 || len(root.Arr[2]) != 2 || root.Arr[2][1].Ref != 2 {
		t.Fatalf("tree: %+v", root)
	}
	// No change: root mask, child walk, owned element walk, reference 01.
	rec := hudEnv(hb{}.u64(0).u8(0).u64(0).u8(0).u64(0).u8(1))
	var structBytes int
	if err := st.Apply(rec, func(a, z int, k HudSpanKindV4) {
		if k == HudSpanStruct {
			structBytes += z - a
		}
	}); err != nil {
		t.Fatal(err)
	}
	if structBytes != len(rec) {
		t.Errorf("structure bytes %d of %d", structBytes, len(rec))
	}
}

func TestHudV4ArraySetMovesLaterBits(t *testing.T) {
	st := hudTestSnapshot(t)
	// Set fi1 and grow the array to 3: header bit 3, new element bit 6; the
	// S field moves to bit 7.
	mask := uint64(1<<2 | 1<<3 | 1<<6)
	rec := hudEnv(hb{}.u64(mask).u8(0).u64(0).u32(7).
		u32(3).u8(0).u64(0).u8(1).u8(1).u64(3))
	if err := st.Apply(rec, nil); err != nil {
		t.Fatal(err)
	}
	if a := st.Roots[0].Arr[2]; len(a) != 3 || a[2].Ref != 3 {
		t.Fatalf("array %+v", a)
	}
	// Bit 7 is now the string.
	rec = hudEnv(hb{}.u64(1 << 7).u8(0).u64(0).u8(0).u64(0).u8(1).u8(1).str("abc"))
	if err := st.Apply(rec, nil); err != nil {
		t.Fatal(err)
	}
}

func TestHudV4ErrorLeavesTree(t *testing.T) {
	st := hudTestSnapshot(t)
	called := false
	// Element walk tag 2 is invalid; the R clear before it must be undone.
	rec := hudEnv(hb{}.u64(1 << 1).u8(1).u8(0).u64(0).u8(2))
	if err := st.Apply(rec, func(int, int, HudSpanKindV4) { called = true }); err == nil {
		t.Fatal("bad record read")
	}
	if called {
		t.Error("spans reported for a failed record")
	}
	if _, ok := st.Roots[0].Kids[0]; !ok {
		t.Error("R clear not rolled back")
	}
	// Trailing byte.
	rec = hudEnv(hb{}.u64(0).u8(0).u64(0).u8(0).u64(0).u8(1).u8(0))
	if st.Apply(rec, nil) == nil {
		t.Error("trailing byte accepted")
	}
}

func TestHudV4ClearAndRewrite(t *testing.T) {
	st := hudTestSnapshot(t)
	// Child 2 written again in full (mask bit 0), same id.
	rec := hudEnv(hb{}.u64(0).u8(0).u64(3).u64(2).u8(0x33).u8(0).u64(0).u8(1))
	if err := st.Apply(rec, nil); err != nil {
		t.Fatal(err)
	}
	// Another id is refused.
	rec = hudEnv(hb{}.u64(0).u8(0).u64(3).u64(9).u8(0x33).u8(0).u64(0).u8(1))
	if st.Apply(rec, nil) == nil {
		t.Error("rewrite with another id accepted")
	}
	// Clear the R: later walks skip it.
	if err := st.Apply(hudEnv(hb{}.u64(1<<1).u8(1).u8(0).u64(0).u8(1)), nil); err != nil {
		t.Fatal(err)
	}
	if err := st.Apply(hudEnv(hb{}.u64(0).u8(0).u64(0).u8(1)), nil); err != nil {
		t.Fatal(err)
	}
	// The reference to 2 is now the only holder: written as 00 + delta.
	if err := st.Apply(hudEnv(hb{}.u64(0).u8(0).u64(0).u8(0).u64(0)), nil); err != nil {
		t.Fatal(err)
	}
}

func TestHudV4UnknownWidthFails(t *testing.T) {
	sc := map[uint32][]HudKindV4{0: ParseHudKindsV4("4 U")}
	ok := hudEnv(hb{}.u64(3).u64(1).u32(5))
	if _, err := parseHudSnapshotV4(ok, sc, nil); err != nil {
		t.Fatal(err)
	}
	bad := hudEnv(hb{}.u64(7).u64(1).u32(5).u8(1))
	if _, err := parseHudSnapshotV4(bad, sc, nil); err == nil {
		t.Error("field of unknown width read")
	}
}

func TestHudV4SchemaParses(t *testing.T) {
	for _, ch := range []int{0, 1, 3} {
		if len(HudSchemaV4[HudRootV4(ch)]) == 0 {
			t.Errorf("no root schema for channel %d", ch)
		}
	}
}
