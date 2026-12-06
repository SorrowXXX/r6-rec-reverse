package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// spanLevels applies the spans a grammar produced to a level slice.
func spanLevels(n int, o *out) []level {
	lv := make([]level, n)
	for _, sp := range o.spans {
		for p := sp.a; p < sp.z; p++ {
			if sp.l > lv[p] {
				lv[p] = sp.l
			}
		}
	}
	return lv
}

func wantLevels(t *testing.T, what string, lv []level, base int, want map[[2]int]level) {
	t.Helper()
	for rg, l := range want {
		for off := rg[0]; off < rg[1]; off++ {
			if lv[base+off] != l {
				t.Fatalf("%s +%d: level %v, want %v", what, off, lv[base+off], l)
			}
		}
	}
}

// H-560: pre-Y9S4 List 0 layouts read field by field.
func TestSoundOldEraList0Fields(t *testing.T) {
	for _, tc := range []struct {
		name   string
		prefix int
		want   map[[2]int]level
	}{
		{"Y8S2-Y9S3 53 B", 53, map[[2]int]level{
			{0, 8}: levelProbable, {8, 12}: levelConstant, {12, 28}: levelProbable,
			{28, 29}: levelConstant, {29, 36}: levelUnknown, {36, 40}: levelDecoded, {40, 53}: levelProbable,
		}},
		{"Y7S4-Y8S1 37 B", 37, map[[2]int]level{
			{0, 8}: levelProbable, {8, 12}: levelConstant, {12, 37}: levelProbable, // u32 0 (H-620)
		}},
	} {
		var b bytes.Buffer
		b.Write([]byte{0x01, 0x00, 0x01, 0x00}) // mask = list 0, n = 1
		rec := make([]byte, tc.prefix)
		binary.LittleEndian.PutUint64(rec, 0xF0063E5F) // emitter ref
		b.Write(rec)
		b.WriteByte(0) // kn = 0
		if tc.prefix == 53 {
			b.WriteByte(0) // second slot
		}
		s := newScanner(b.Bytes())
		c := &cur{b: b.Bytes(), e: b.Len(), o: &out{}}
		s.gD354(c, "test")
		if c.bad || c.p != c.e {
			t.Fatalf("%s: not read exactly", tc.name)
		}
		wantLevels(t, tc.name, spanLevels(b.Len(), c.o), 4, tc.want)
	}
}

// H-560: pre-Y9S4 List 5 is [f32 fade][u32 AkPlayingID].
func TestSoundOldEraList5(t *testing.T) {
	b := []byte{0x20, 0x00, 0x01, 0x00, 0xcd, 0xcc, 0x4c, 0x3e, 0x10, 0x00, 0x1d, 0x66}
	s := newScanner(b)
	c := &cur{b: b, e: len(b), o: &out{}}
	s.gD354(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	wantLevels(t, "L5", spanLevels(len(b), c.o), 4, map[[2]int]level{{0, 8}: levelProbable})
}

// H-561: the HUD lot root ref is probable, class/n stay framed for an unknown class.
func TestHUDLotRootRef(t *testing.T) {
	var lot bytes.Buffer
	lot.WriteByte(0x18)
	var tmp [8]byte
	binary.LittleEndian.PutUint64(tmp[:], 0x1D9F92B3F20)
	lot.Write(tmp[:])
	binary.LittleEndian.PutUint32(tmp[:4], 0x12345678) // unknown class
	lot.Write(tmp[:4])
	binary.LittleEndian.PutUint32(tmp[:4], 0) // n = 0
	lot.Write(tmp[:4])
	var b bytes.Buffer
	b.WriteByte(1)
	binary.LittleEndian.PutUint32(tmp[:4], uint32(lot.Len()))
	b.Write(tmp[:4])
	b.Write(lot.Bytes())
	s := newScanner(b.Bytes())
	c := &cur{b: b.Bytes(), e: b.Len(), o: &out{}}
	s.gOps(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	wantLevels(t, "lot", spanLevels(b.Len(), c.o), 5, map[[2]int]level{
		{0, 1}: levelConstant, {1, 9}: levelProbable, {9, 13}: levelUnknown, {13, 17}: levelDecoded,
	})
}

// hudPayload wraps lots into a one-channel HUD payload.
func hudPayload(lots ...[]byte) []byte {
	le := binary.LittleEndian
	var ch []byte
	for _, l := range lots {
		ch = append(ch, l...)
	}
	b := []byte{1}
	b = le.AppendUint32(b, uint32(len(ch)))
	return append(b, ch...)
}

// H-569: receivers, targets and classes are decoded when they agree with the
// object graph; a target written with two classes stays at its name level.
func TestHUDObjectGraph(t *testing.T) {
	le := binary.LittleEndian
	const root, a, bad = 0x1D9F92B3F20, 0x1D9F92B3F40, 0x1D9F92B3F60
	lot := []byte{0x18}
	lot = le.AppendUint64(lot, root)
	lot = le.AppendUint32(lot, 0x12345678) // lot class
	lot = le.AppendUint32(lot, 4)
	// 1B root.h -> a (class 0xAAAA0001)
	lot = append(lot, 0x1B)
	lot = le.AppendUint64(lot, root)
	lot = le.AppendUint32(lot, 0x0BADF00D)
	lot = le.AppendUint64(lot, a)
	lot = le.AppendUint32(lot, 0xAAAA0001)
	// 23 a.h = u8 7
	lot = append(lot, 0x23)
	lot = le.AppendUint64(lot, a)
	lot = le.AppendUint32(lot, 0x0BADF00E)
	lot = append(lot, 1, 7)
	// 1A h -> bad (class 1), then 1A h -> bad (class 2)
	for _, cls := range []uint32{1, 2} {
		lot = append(lot, 0x1A)
		lot = le.AppendUint32(lot, 0x0BADF00F)
		lot = le.AppendUint64(lot, bad)
		lot = le.AppendUint32(lot, cls)
	}
	b := hudPayload(lot)
	s := newScanner(b)
	s.hud = newHUDGraph()
	if !s.hud.addPayload(b, 0, len(b)) {
		t.Fatal("graph pre-pass did not read the payload")
	}
	c := &cur{b: b, e: len(b), o: &out{}}
	s.gOps(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	lv := spanLevels(len(b), c.o)
	wantLevels(t, "graph", lv, 0, map[[2]int]level{
		{0, 1}: levelUnknown, {1, 5}: levelDecoded, // K (1 here: not the constant 4), channel length
		{5, 6}: levelConstant, {6, 18}: levelDecoded, {18, 22}: levelDecoded, // lot
		{22, 23}: levelDecoded, {23, 31}: levelDecoded, {31, 35}: levelUnknown, {35, 47}: levelDecoded, // 1B
		{47, 48}: levelDecoded, {48, 56}: levelDecoded, {56, 60}: levelUnknown, {60, 61}: levelDecoded, {61, 62}: levelUnknown, // 23
		{62, 63}: levelDecoded, {63, 79}: levelUnknown, // 1A with a two-class target
	})
	// Without the pre-pass only the structural words are decoded.
	s.hud = nil
	c = &cur{b: b, e: len(b), o: &out{}}
	s.gOps(c, "test")
	wantLevels(t, "no graph", spanLevels(len(b), c.o), 0, map[[2]int]level{{23, 31}: levelUnknown, {35, 47}: levelUnknown})
}

// H-562: an FX kind-3 scalar of a named parameter keeps 4 B of value and
// leaves 12 B of stale bytes framed; the zero padding bytes are constant
// (H-619).
func TestFXKind3ScalarValue(t *testing.T) {
	var fx bytes.Buffer
	fx.WriteByte(0x80)
	fx.Write([]byte{1, 0, 0, 0})
	rec := make([]byte, 41)
	rec[0] = 3
	binary.LittleEndian.PutUint32(rec[5:], 0x3E3DC88F) // list-2 enum parameter
	rec[9] = 0                                         // u32 value
	binary.LittleEndian.PutUint64(rec[17:], 0xF00F7557)
	binary.LittleEndian.PutUint32(rec[25:], 4)
	for i := 29; i < 41; i++ {
		rec[i] = 0xAB
	}
	fx.Write(rec)
	s := newScanner(fx.Bytes())
	c := &cur{b: fx.Bytes(), e: fx.Len(), o: &out{}}
	s.g3D6A(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	wantLevels(t, "kind3", spanLevels(fx.Len(), c.o), 5, map[[2]int]level{
		{10, 13}: levelConstant, {13, 17}: levelUnknown, {17, 25}: levelProbable, {25, 29}: levelProbable, {29, 41}: levelUnknown,
	})
}

// H-564: the Y9S2 3-table timeline and the 41 B kill list.
func TestTimelineOldLayouts(t *testing.T) {
	le := binary.LittleEndian
	var y9 []byte
	y9 = le.AppendUint32(y9, 0)
	y9 = le.AppendUint32(y9, 1)
	y9 = le.AppendUint32(y9, 17139)      // tick
	y9 = le.AppendUint32(y9, 1)          // kind
	y9 = le.AppendUint64(y9, 0xF062E8FA) // killer pawn
	y9 = le.AppendUint32(y9, 3)          // team
	y9 = append(y9, 1)                   // kill count
	y9 = le.AppendUint32(y9, 1)
	y9 = le.AppendUint32(y9, 2257)
	y9 = le.AppendUint32(y9, 4)
	c := &cur{b: y9, e: len(y9), o: &out{}}
	gTimelineY9S2(c)
	if c.bad || c.p != c.e {
		t.Fatal("Y9S2 timeline not read exactly")
	}
	wantLevels(t, "Y9S2", spanLevels(len(y9), c.o), 0, map[[2]int]level{
		{0, 4}: levelConstant, {4, 8}: levelDecoded, {8, 29}: levelProbable, {29, 33}: levelDecoded, {33, 41}: levelProbable,
	})
	y9[12] = 2 // kind other than 1
	c = &cur{b: y9, e: len(y9), o: &out{}}
	gTimelineY9S2(c)
	if !c.bad {
		t.Fatal("Y9S2 timeline accepted kind 2")
	}

	k41 := le.AppendUint32(nil, 1)
	k41 = append(k41, make([]byte, 41)...)
	k41[4+40] = 1 // headshot
	c = &cur{b: k41, e: len(k41), o: &out{}}
	gTimelineY11S1(c)
	if c.bad || c.p != c.e {
		t.Fatal("41 B timeline not read exactly")
	}
	wantLevels(t, "41 B", spanLevels(len(k41), c.o), 0, map[[2]int]level{{0, 4}: levelDecoded, {4, 45}: levelProbable})
}

// H-565 / H-566: a zero decal tangent and the marker ping float.
func TestDecalZeroTangentAndMarkerFlag(t *testing.T) {
	le := binary.LittleEndian
	d := le.AppendUint32(nil, 1)
	d = append(d, make([]byte, 82)...)
	s := newScanner(d)
	c := &cur{b: d, e: len(d), o: &out{}}
	s.gSmall(sec6F97, c)
	if c.bad || c.p != c.e {
		t.Fatal("decal not read exactly")
	}
	wantLevels(t, "decal", spanLevels(len(d), c.o), 4, map[[2]int]level{{56, 68}: levelProbable, {80, 82}: levelUnknown})

	m := le.AppendUint16(nil, 1)
	m = append(m, make([]byte, 55)...)
	le.PutUint32(m[2+12:], 0x3F800000)
	m = le.AppendUint16(m, 0)
	c = &cur{b: m, e: len(m), o: &out{}}
	s.gSmall(secC1C2, c)
	if c.bad || c.p != c.e {
		t.Fatal("marker not read exactly")
	}
	wantLevels(t, "marker", spanLevels(len(m), c.o), 2, map[[2]int]level{{12, 16}: levelProbable, {40, 41}: levelUnknown, {41, 44}: levelConstant})
}

// H-567: the fourth lane of a List 4 colour is its alpha; other vectors keep it framed.
func TestFXList4ColourAlpha(t *testing.T) {
	le := binary.LittleEndian
	for _, tc := range []struct {
		hash uint32
		want level
	}{{0x4AB8E3F1, levelDecoded}, {0x31B59556, levelUnknown}} {
		fx := []byte{0x10} // list 4 only
		fx = le.AppendUint32(fx, 1)
		fx = le.AppendUint32(fx, 7)
		fx = le.AppendUint32(fx, tc.hash)
		fx = append(fx, make([]byte, 12)...)
		fx = le.AppendUint32(fx, 0x3E70F0F2) // 60/255
		s := newScanner(fx)
		c := &cur{b: fx, e: len(fx), o: &out{}}
		s.g3D6A(c, "test")
		if c.bad || c.p != c.e {
			t.Fatal("not read exactly")
		}
		wantLevels(t, "L4", spanLevels(len(fx), c.o), 5, map[[2]int]level{{20, 24}: tc.want})
	}
}

// H-568: a non-blood List 0 record keeps its entity B and tag when they agree.
func TestFXList0EntityB(t *testing.T) {
	le := binary.LittleEndian
	for _, tc := range []struct {
		eb   uint64
		tag  uint32
		want level
	}{{0, 0, levelProbable}, {0xF00F7557, 1, levelProbable}, {0, 2, levelUnknown}} {
		fx := []byte{0x01}
		fx = le.AppendUint32(fx, 1)
		fx = le.AppendUint64(fx, 0x1234)
		fx = le.AppendUint64(fx, 0xF0000001)
		fx = le.AppendUint32(fx, 9)
		fx = le.AppendUint32(fx, 0)
		fx = le.AppendUint64(fx, tc.eb)
		fx = le.AppendUint32(fx, tc.tag)
		s := newScanner(fx)
		c := &cur{b: fx, e: len(fx), o: &out{}}
		s.g3D6A(c, "test")
		if c.bad || c.p != c.e {
			t.Fatal("not read exactly")
		}
		wantLevels(t, "L0", spanLevels(len(fx), c.o), 5, map[[2]int]level{{20, 24}: levelUnknown, {24, 36}: tc.want})
	}
}

// H-571: masks, counts and size-deciding tags of Sound, FX and World are decoded.
func TestStructWordsDecoded(t *testing.T) {
	le := binary.LittleEndian
	snd := le.AppendUint16(nil, 0x01)
	snd = le.AppendUint16(snd, 1)
	snd = append(snd, make([]byte, 56)...)
	snd = append(snd, 1, 0xFF, 0) // slot 0: present, empty; slot 1: absent
	s := newScanner(snd)
	c := &cur{b: snd, e: len(snd), o: &out{}}
	s.gD354(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("sound not read exactly")
	}
	wantLevels(t, "sound", spanLevels(len(snd), c.o), 0, map[[2]int]level{
		{0, 4}: levelDecoded, {4 + 8, 4 + 12}: levelConstant, {60, 63}: levelDecoded, // u32 0 (H-620)
	})

	fx := []byte{0x80}
	fx = le.AppendUint32(fx, 1)
	fx = append(fx, 2, 9, 0, 0, 0, 4) // destroy instance 9
	c = &cur{b: fx, e: len(fx), o: &out{}}
	s.g3D6A(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("fx not read exactly")
	}
	wantLevels(t, "fx", spanLevels(len(fx), c.o), 0, map[[2]int]level{{0, 6}: levelDecoded, {10, 11}: levelUnknown})

	w := []byte{0x02, 3}
	c = &cur{b: w, e: len(w), o: &out{}}
	s.gSmall(sec1C78, c)
	if c.bad || c.p != c.e {
		t.Fatal("world not read exactly")
	}
	wantLevels(t, "world", spanLevels(len(w), c.o), 0, map[[2]int]level{{0, 2}: levelDecoded})
}

// H-572: List 0 emitter refs closed by List 7 and List 1-4 ids of objects with
// a closed sound are decoded; other ids stay probable.
func TestSoundKeysFromList7(t *testing.T) {
	le := binary.LittleEndian
	const r, other = 0x25EC44F5600, 0x25EC44F5700
	b := le.AppendUint16(nil, 0x83) // lists 0, 1, 7
	b = le.AppendUint16(b, 1)
	l0 := make([]byte, 56)
	le.PutUint64(l0, r)
	le.PutUint32(l0[36:], 0x06EE02A3)
	b = append(b, l0...)
	b = append(b, 0, 0) // two empty slots
	b = le.AppendUint16(b, 2)
	for _, id := range []uint64{r, other} {
		b = le.AppendUint64(b, id)
		b = append(b, make([]byte, 16)...)
	}
	b = le.AppendUint16(b, 1)
	b = le.AppendUint64(b, r)
	b = le.AppendUint32(b, 0x06EE02A3)
	keys, ok := soundList7(b, 0, len(b))
	if !ok || len(keys) != 1 {
		t.Fatalf("pre-pass: ok %v, %d keys", ok, len(keys))
	}
	s := newScanner(b)
	s.snd = &soundKeys{pairs: map[soundKey]bool{keys[0]: true}, refs: map[uint64]bool{r: true}}
	c := &cur{b: b, e: len(b), o: &out{}}
	s.gD354(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	l1 := 4 + 56 + 2 + 2
	wantLevels(t, "keys", spanLevels(len(b), c.o), 0, map[[2]int]level{
		{4, 12}: levelDecoded, {l1, l1 + 8}: levelDecoded, {l1 + 24, l1 + 32}: levelProbable,
	})
}

// H-573: FX ids that name a live effect / instance and kind-3 targets that are
// Sound game objects are decoded.
func TestFXLiveIDs(t *testing.T) {
	le := binary.LittleEndian
	const tgt = 0x25EC44F5600
	b := []byte{0x89} // lists 0, 3, 7
	b = le.AppendUint32(b, 1)
	l0 := make([]byte, 36)
	le.PutUint32(l0[16:], 5)
	b = append(b, l0...)
	b = le.AppendUint32(b, 2)
	for _, id := range []uint32{5, 6} {
		b = le.AppendUint32(b, id)
		b = le.AppendUint32(b, 0x12345678)
		b = le.AppendUint32(b, 0)
	}
	b = le.AppendUint32(b, 2)
	b = append(b, 1) // kind 1: create instance 9
	b = le.AppendUint32(b, 9)
	b = append(b, make([]byte, 29)...)
	k3 := len(b)
	b = append(b, 3) // kind 3 on instance 9
	b = le.AppendUint32(b, 9)
	b = le.AppendUint32(b, 0x12345678)
	b = append(b, 0)
	b = append(b, make([]byte, 7)...)
	b = le.AppendUint64(b, tgt)
	b = append(b, make([]byte, 16)...)
	s := newScanner(b)
	s.blocks = []preludeBlock{{off: 0, n: len(b)}}
	s.secs = []section{{hash: sec3D6A}}
	s.snd = &soundKeys{refs: map[uint64]bool{tgt: true}}
	s.collectFXLive()
	c := &cur{b: b, e: len(b), o: &out{}}
	s.g3D6A(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	l3 := 1 + 4 + 36 + 4
	wantLevels(t, "fx", spanLevels(len(b), c.o), 0, map[[2]int]level{
		{l3, l3 + 4}: levelDecoded, {l3 + 12, l3 + 16}: levelProbable,
		{k3 + 1, k3 + 5}: levelDecoded, {k3 + 17, k3 + 25}: levelDecoded,
	})
}

// H-575: in the 37 B era (no List 7) an emitter that is a spawned entity is decoded.
func TestSoundSpawnedEmitter(t *testing.T) {
	le := binary.LittleEndian
	const r = 0xF062BE9A
	b := le.AppendUint16(nil, 0x01)
	b = le.AppendUint16(b, 1)
	rec := make([]byte, 37)
	le.PutUint64(rec, r)
	b = append(b, rec...)
	b = append(b, 0)
	s := newScanner(b)
	s.snd = &soundKeys{spawned: map[uint64]bool{r: true}}
	c := &cur{b: b, e: len(b), o: &out{}}
	s.gD354(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	wantLevels(t, "37 B", spanLevels(len(b), c.o), 0, map[[2]int]level{{4, 12}: levelDecoded, {16, 20}: levelProbable})
}

// H-576: an FX List 0 owner that is a spawned entity is decoded.
func TestFXSpawnedOwner(t *testing.T) {
	le := binary.LittleEndian
	for _, tc := range []struct {
		owner uint64
		want  level
	}{{0xF062BE9A, levelDecoded}, {0xF062BEAA, levelProbable}} {
		b := []byte{0x01}
		b = le.AppendUint32(b, 1)
		b = le.AppendUint64(b, 0x1234)
		b = le.AppendUint64(b, tc.owner)
		b = append(b, make([]byte, 20)...)
		s := newScanner(b)
		s.snd = &soundKeys{spawned: map[uint64]bool{0xF062BE9A: true}}
		c := &cur{b: b, e: len(b), o: &out{}}
		s.g3D6A(c, "test")
		if c.bad || c.p != c.e {
			t.Fatal("not read exactly")
		}
		wantLevels(t, "owner", spanLevels(len(b), c.o), 5, map[[2]int]level{{0, 8}: levelProbable, {8, 16}: tc.want})
	}
}

// H-578: a decal whose impact XYZ is an FX List 4 position of the same tick
// is decoded, and its normal when it is the Z axis of an FX surface-normal
// quaternion; a decal 1 m away stays probable.
func TestDecalSeenByFX(t *testing.T) {
	le := binary.LittleEndian
	f := func(b []byte, v ...float32) []byte {
		for _, x := range v {
			b = le.AppendUint32(b, math.Float32bits(x))
		}
		return b
	}
	for _, tc := range []struct {
		dx   float32
		want level
	}{{0, levelDecoded}, {1, levelProbable}} {
		b := make([]byte, 12) // FX entry header
		b = append(b, 0x30)   // lists 4 and 5
		b = le.AppendUint32(b, 1)
		b = le.AppendUint32(b, 7)
		b = le.AppendUint32(b, 0x31B59556)
		b = f(b, 10, 20, 3, 1)
		b = le.AppendUint32(b, 1)
		b = le.AppendUint32(b, 7)
		b = le.AppendUint32(b, 0x5EE5E952)
		b = f(b, 0, 0, 0, 1) // identity: normal +Z
		fxLen := len(b) - 12
		dOff := len(b)
		b = append(b, make([]byte, 12)...) // Decal entry header
		p := len(b)
		b = le.AppendUint32(b, 1)
		rec := make([]byte, 32)
		rec = f(rec, 10+tc.dx, 20, 3, 0, 0, 1)
		rec = append(rec, make([]byte, 82-len(rec))...)
		b = append(b, rec...)
		s := newScanner(b)
		s.secs = []section{
			{hash: sec3D6A, entries: [][3]int{{0, 100, fxLen}}},
			{hash: sec6F97, entries: [][3]int{{dOff, 101, len(b) - p}}},
		}
		s.collectDecalFX()
		c := &cur{b: b, p: p, e: len(b), o: &out{}}
		s.gSmall(sec6F97, c)
		if c.bad || c.p != c.e {
			t.Fatal("decal not read exactly")
		}
		wantLevels(t, "decal", spanLevels(len(b), c.o), p+4, map[[2]int]level{{32, 44}: tc.want, {44, 56}: tc.want})
	}
}

// H-491: Y6S1 List 0 extension slots repeat until a kn 0.
func TestSoundV4ExtensionList(t *testing.T) {
	var b bytes.Buffer
	b.Write([]byte{0x01, 0x00, 0x02, 0x00}) // mask = list 0, n = 2
	for i := 0; i < 2; i++ {
		rec := make([]byte, 37)
		binary.LittleEndian.PutUint64(rec, 0xF0063E5F)
		b.Write(rec)
		if i == 0 {
			b.Write([]byte{1, 0x0F})                // kn 1, kind
			b.Write(bytes.Repeat([]byte{0x42}, 38)) // event id, distance, duration...
		}
		b.WriteByte(0) // list end
	}
	s := newScanner(b.Bytes())
	c := &cur{b: b.Bytes(), e: b.Len(), o: &out{}}
	s.gD354(c, "test")
	if c.bad || c.p != c.e {
		t.Fatal("not read exactly")
	}
	lv := spanLevels(b.Len(), c.o)
	if l := lv[4+37]; l != structLevel {
		t.Errorf("kn level %v", l)
	}
	if l := lv[4+37+2]; l != levelProbable {
		t.Errorf("event id level %v", l)
	}
}
