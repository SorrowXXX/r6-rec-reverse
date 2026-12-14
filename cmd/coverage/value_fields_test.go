package main

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// TestMarkValueFields: a value-conditional word is decoded only for the
// values in its set (pass entity-1).
func TestMarkValueFields(t *testing.T) {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[0:], 6) // in {6, 7}
	binary.LittleEndian.PutUint32(b[4:], 0) // not in {6, 7}
	binary.LittleEndian.PutUint32(b[8:], 4) // in {4}
	c := &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, -1, []valueField{
		{Off: 0, Vals: []uint32{6, 7}, Name: "a"},
		{Off: 4, Vals: []uint32{6, 7}, Name: "b"},
		{Off: 8, Vals: []uint32{4}, Name: "c"},
	})
	if len(c.o.spans) != 2 {
		t.Fatalf("spans = %v, want 2", c.o.spans)
	}
	for i, want := range []span{{0, 4, levelDecoded}, {8, 12, levelDecoded}} {
		if c.o.spans[i] != want {
			t.Errorf("span %d = %v, want %v", i, c.o.spans[i], want)
		}
	}
}

// TestValueFieldTables: every value-conditional word sits inside its block
// and on a word that the static table also labels or leaves framed.
func TestValueFieldTables(t *testing.T) {
	for _, tc := range []struct {
		name string
		fs   []valueField
		size int
	}{
		{"Y11S1", playerBlockValueFields, 717},
		{"Y11S3", playerBlockValueFieldsY11S3, 718},
		{"Y11S4", playerBlockValueFieldsY11S4, 722},
		{"Y11S4 bytes", playerBlockBytesY11S4, 722},
	} {
		seen := map[int]bool{}
		for _, f := range tc.fs {
			kinds := 0
			if len(f.Vals) > 0 {
				kinds++
			}
			if f.NonZero {
				kinds++
			}
			if f.Any {
				kinds++
			}
			if f.Min > 0 {
				kinds++
			}
			if kinds == 0 && len(f.ValsIfZero) > 0 {
				kinds++
			}
			if f.Off < 4 || f.Off+4 > tc.size || kinds != 1 {
				t.Errorf("%s: bad field %+v", tc.name, f)
			}
			if len(f.ValsIfZero) > 0 && (f.ZeroAt < 4 || f.ZeroAt >= tc.size || f.ZeroAt == f.Off) {
				t.Errorf("%s: bad ZeroAt %+v", tc.name, f)
			}
			if seen[f.Off] {
				t.Errorf("%s: duplicate offset %#x", tc.name, f.Off)
			}
			seen[f.Off] = true
		}
	}
}

// TestListsCheckedCode: the Lists L frame flag and Gun3rd position are
// decoded only in the seasons where they were checked (H-760, H-761).
func TestListsCheckedCode(t *testing.T) {
	for _, tc := range []struct {
		code int
		want bool
	}{
		{9636829, true},               // Y11S1
		{9966156, true},               // Y11S3
		{format.CodeY11S2 + 1, false}, // Y11S2
		{format.CodeY11S4, false},     // Y11S4
		{format.CodeY10S1, false},
		{0, false},
	} {
		if got := listsCheckedCode(tc.code); got != tc.want {
			t.Errorf("listsCheckedCode(%d) = %v, want %v", tc.code, got, tc.want)
		}
	}
}

// TestMarkValueFieldsNonZero: a NonZero field is decoded for any value but 0.
func TestMarkValueFieldsNonZero(t *testing.T) {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b[4:], 0x3F000000)
	c := &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, -1, []valueField{{Off: 0, NonZero: true}, {Off: 4, NonZero: true}})
	if len(c.o.spans) != 1 || c.o.spans[0] != (span{4, 8, levelDecoded}) {
		t.Fatalf("spans = %v, want [{4 8 decoded}]", c.o.spans)
	}
}

// TestMarkWeaponTuple: the 6 x u64 of a weapon block are decoded when at
// least one byte is set (H-860), and left alone when all zero (H-747).
func TestMarkWeaponTuple(t *testing.T) {
	b := make([]byte, 60)
	c := &cur{b: b, e: len(b), o: &out{}}
	markWeaponTuple(c, 4)
	if len(c.o.spans) != 0 {
		t.Fatalf("all-zero tuple marked: %v", c.o.spans)
	}
	b[4+47] = 1
	markWeaponTuple(c, 4)
	if len(c.o.spans) != 1 || c.o.spans[0] != (span{4, 52, levelDecoded}) {
		t.Fatalf("spans = %v, want [{4 52 decoded}]", c.o.spans)
	}
}

// TestMarkValueFieldsLoco: Any fields are decoded for every value, and
// LocoIn / LocoNot fields only when the locomotion word matches (pass
// entity-3, H-900..H-906).
func TestMarkValueFieldsLoco(t *testing.T) {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[0:], 5)          // loco
	binary.LittleEndian.PutUint32(b[4:], 0x3F000000) // any value
	fs := []valueField{
		{Off: 4, Any: true, LocoIn: []uint32{0}},
		{Off: 8, Any: true, LocoNot: []uint32{6}},
		{Off: 12, Vals: []uint32{0}, LocoNot: []uint32{5}},
	}
	c := &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, 0, fs)
	if len(c.o.spans) != 1 || c.o.spans[0] != (span{8, 12, levelDecoded}) {
		t.Fatalf("loco 5: spans = %v, want [{8 12 decoded}]", c.o.spans)
	}
	binary.LittleEndian.PutUint32(b[0:], 0)
	c = &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, 0, fs)
	if len(c.o.spans) != 3 {
		t.Fatalf("loco 0: spans = %v, want 3", c.o.spans)
	}
	c = &cur{b: b, e: len(b), o: &out{}}
	markValueFields(c, 0, -1, fs)
	if len(c.o.spans) != 0 {
		t.Fatalf("no loco word: spans = %v, want none", c.o.spans)
	}
}

// TestMarkValueFieldsIfZero: ValsIfZero values are decoded only when the
// byte at ZeroAt is 0; Vals stay unconditional (pass entity-4, H-1043).
func TestMarkValueFieldsIfZero(t *testing.T) {
	fs := []valueField{{Off: 4, Vals: []uint32{f32One}, ValsIfZero: []uint32{0}, ZeroAt: 0}}
	for _, tc := range []struct {
		name   string
		shield byte
		v      uint32
		want   int
	}{
		{"1.0, no shield", 0, f32One, 1},
		{"1.0, shield", 1, f32One, 1},
		{"0.0, no shield", 0, 0, 1},
		{"0.0, shield", 1, 0, 0},
		{"0.5, no shield", 0, f32Half, 0},
	} {
		b := make([]byte, 8)
		b[0] = tc.shield
		binary.LittleEndian.PutUint32(b[4:], tc.v)
		c := &cur{b: b, e: len(b), o: &out{}}
		markValueFields(c, 0, -1, fs)
		if len(c.o.spans) != tc.want || (tc.want == 1 && c.o.spans[0] != (span{4, 8, levelDecoded})) {
			t.Errorf("%s: spans = %v, want %d decoded", tc.name, c.o.spans, tc.want)
		}
	}
}

// TestPass4PlayerWords: the pass entity-4 player words sit at the offsets
// the validator checked in both seasons, H-1043 keyed on the shield byte.
func TestPass4PlayerWords(t *testing.T) {
	find := func(fs []valueField, off int) *valueField {
		for i := range fs {
			if fs[i].Off == off {
				return &fs[i]
			}
		}
		return nil
	}
	for _, tc := range []struct {
		name               string
		fs                 []valueField
		stance, hurt, cam  int
		dead, shield, item int
	}{
		{"Y11S1", playerBlockValueFields, 0x0E8, 0x1F8, 0x12C, 0x254, 0x0BC, 0x044},
		{"Y11S3", playerBlockValueFieldsY11S3, 0x0F4, 0x1F0, 0x134, 0x258, 0x090, 0x040},
	} {
		if f := find(tc.fs, tc.stance); f == nil || !f.Any {
			t.Errorf("%s: H-1040 stance blend missing", tc.name)
		}
		if f := find(tc.fs, tc.hurt); f == nil || len(f.Vals) != 2 || !inU32(f32Half, f.Vals) || !inU32(f32One, f.Vals) {
			t.Errorf("%s: H-1041 missing", tc.name)
		}
		if f := find(tc.fs, tc.cam); f == nil || len(f.Vals) != 2 {
			t.Errorf("%s: H-1042 missing", tc.name)
		}
		if f := find(tc.fs, tc.dead); f == nil || f.ZeroAt != tc.shield || len(f.Vals) != 1 || f.Vals[0] != f32One {
			t.Errorf("%s: H-1043 missing", tc.name)
		}
		if f := find(tc.fs, tc.shield); f == nil || !f.Byte {
			t.Errorf("%s: H-1043 shield byte is not the H-982 byte", tc.name)
		}
		if f := find(tc.fs, tc.item); f == nil || len(f.Vals) != 1 || f.Vals[0] != 7 {
			t.Errorf("%s: H-1045 missing", tc.name)
		}
	}
}

// TestPass5PlayerWords: the pass entity-5 player words at the offsets the
// validator checked in both seasons (H-1225..H-1227).
func TestPass5PlayerWords(t *testing.T) {
	for _, tc := range []struct {
		name               string
		fs                 []valueField
		swap, vault, flags int
	}{
		{"Y11S1", playerBlockValueFields, 0x0AC, 0x0A0, 0x234},
		{"Y11S3", playerBlockValueFieldsY11S3, 0x080, 0x078, 0x234},
	} {
		want := map[int][]uint32{tc.swap: {0, 1, 2}, tc.vault: {0, 1, 2, 3}, tc.flags: {0, 1}}
		for off, vals := range want {
			found := false
			for _, f := range tc.fs {
				if f.Off == off {
					found = len(f.Vals) == len(vals)
					for _, v := range vals {
						found = found && inU32(v, f.Vals)
					}
				}
			}
			if !found {
				t.Errorf("%s +%#x: want values %v", tc.name, off, vals)
			}
		}
	}
}

// TestWeaponBlockY11S3Zero: the Y11S3 weapon block +0x00C is constant when
// 0 (H-1202); a Y11S4 file keeps the probable duration label.
func TestWeaponBlockY11S3Zero(t *testing.T) {
	b := make([]byte, 4+88)
	binary.LittleEndian.PutUint32(b[4:], 32)    // n1
	binary.LittleEndian.PutUint32(b[4+36:], 48) // n2
	for _, tc := range []struct {
		code int
		v    uint32
		want level
	}{
		{9966156, 0, levelConstant},
		{9966156, 7, levelUnknown},
		{10100000, 0, levelProbable},
	} {
		binary.LittleEndian.PutUint32(b[4+12:], tc.v)
		c := &cur{b: b, p: 4, e: len(b), o: &out{}, code: tc.code}
		scorePBlock(c, weaponBlockHashY11S4, 92)
		if c.bad {
			t.Fatal("block not read")
		}
		lv := spanLevels(len(b), c.o)
		if lv[4+12] != tc.want {
			t.Errorf("code %d value %d: +0x00C %v, want %v", tc.code, tc.v, lv[4+12], tc.want)
		}
	}
}

// TestPass5RopeWords: on a Y11S1 player block, the rope words of pass
// entity-5 (H-1250..H-1253): non-zero distance and angle decoded, the
// deployed flag byte decoded with its three fixed bytes constant, the
// rappel state decoded for -1, 1 and 2 but not for 3.
func TestPass5RopeWords(t *testing.T) {
	b := make([]byte, 4+717)
	s := 4
	binary.LittleEndian.PutUint32(b[s:], 693)
	binary.LittleEndian.PutUint32(b[s+4+693:], 16)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[s+off:], v) }
	put(0x220, math.Float32bits(1.32))
	put(0x230, math.Float32bits(-12.5))
	put(0x1EC, 0xAF3A9D01)
	put(0x210, 0xFFFFFF01)
	for _, tc := range []struct {
		state uint32
		want  level
	}{{0xFFFFFFFF, levelDecoded}, {2, levelDecoded}, {1, levelDecoded}, {3, levelProbable}} {
		put(0x1C8, tc.state)
		c := &cur{b: b, p: s, e: len(b), o: &out{}}
		scorePBlock(c, playerBlockHash, 721)
		if c.bad {
			t.Fatal("block not read")
		}
		lv := spanLevels(len(b), c.o)
		wantLevels(t, "rope words", lv, s, map[[2]int]level{
			{0x220, 0x224}: levelDecoded, {0x230, 0x234}: levelDecoded,
			{0x1EC, 0x1ED}: levelDecoded, {0x1ED, 0x1F0}: levelConstant,
			{0x210, 0x211}: levelDecoded, {0x211, 0x214}: levelConstant,
			{0x1C8, 0x1CC}: tc.want,
		})
	}
}

// TestWeaponPass5: the weapon block rules of pass entity-5 (H-1200,
// H-1201): the duration word is decoded for the nominal states only, the
// zero tuple is decoded unless the weapon model is a clipless one, and in
// Y11S3 the words +0x008 and +0x010 are constant 0.
func TestWeaponPass5(t *testing.T) {
	for _, tc := range []struct {
		name          string
		hash          uint32
		size, n1      int
		code          int
		cls           uint64
		state         uint32
		dur, tuple    int
		wantDur, want level
	}{
		{"S1 fire", weaponBlockHash, 72, 16, 9636829, 0x651F0E8749, 5, 8, 24, levelDecoded, levelDecoded},
		{"S1 state 7, clipless", weaponBlockHash, 72, 16, 9636829, 0x37802D1E9C, 7, 8, 24, levelProbable, levelProbable},
		{"S1 old season", weaponBlockHash, 72, 16, 9000000, 0x651F0E8749, 5, 8, 24, levelProbable, levelProbable},
		{"S3 state 33", weaponBlockHashY11S4, 88, 32, 9966156, 0x6A0F4309FB, 33, 20, 40, levelDecoded, levelDecoded},
		{"S3 reload, clipless", weaponBlockHashY11S4, 88, 32, 9966156, 0x65DAE478EB, 2, 20, 40, levelUnknown, levelProbable},
		{"S4", weaponBlockHashY11S4, 88, 32, 10100000, 0x6A0F4309FB, 5, 20, 40, levelUnknown, levelDecoded},
		{"S4 clipless", weaponBlockHashY11S4, 88, 32, 10100000, 455090540491, 5, 20, 40, levelUnknown, levelProbable},
		{"S4 duration", weaponBlockHashY11S4, 88, 32, 10100000, 0x6A0F4309FB, 5, 12, 40, levelDecoded, levelDecoded},
		{"S4 duration, state 7", weaponBlockHashY11S4, 88, 32, 10100000, 0x6A0F4309FB, 7, 12, 40, levelProbable, levelDecoded},
	} {
		b := make([]byte, 4+tc.size)
		s := 4
		binary.LittleEndian.PutUint32(b[s:], uint32(tc.n1))
		binary.LittleEndian.PutUint32(b[s+4+tc.n1:], 48)
		binary.LittleEndian.PutUint32(b[s+4:], tc.state)
		binary.LittleEndian.PutUint32(b[s+tc.dur:], math.Float32bits(0.1))
		c := &cur{b: b, p: s, e: len(b), o: &out{}, code: tc.code, cls: tc.cls, listsChecked: listsCheckedCode(tc.code)}
		scorePBlock(c, tc.hash, tc.size+4)
		if c.bad {
			t.Fatalf("%s: block not read", tc.name)
		}
		lv := spanLevels(len(b), c.o)
		if lv[s+tc.dur] != tc.wantDur {
			t.Errorf("%s: duration %v, want %v", tc.name, lv[s+tc.dur], tc.wantDur)
		}
		if lv[s+tc.tuple] != tc.want || lv[s+tc.tuple+47] != tc.want {
			t.Errorf("%s: zero tuple %v, want %v", tc.name, lv[s+tc.tuple], tc.want)
		}
		if tc.code == 9966156 {
			for _, o := range []int{8, 12, 16} {
				if lv[s+o] != levelConstant {
					t.Errorf("%s: +%d %v, want constant", tc.name, o, lv[s+o])
				}
			}
		}
	}
}

// TestCameraSlotNames: the camera tail slots of H-1276 are decoded for the
// listed values only; the zero triple of slots 5..7 only in Y11S3.
func TestCameraSlotNames(t *testing.T) {
	tail := func(vals [9]uint64) []byte {
		b := make([]byte, 104)
		for i, v := range vals {
			binary.LittleEndian.PutUint64(b[8*i:], v)
		}
		return b
	}
	slotLv := func(b []byte, code int) [9]level {
		c := &cur{b: b, e: len(b), o: &out{}, code: code, listsChecked: listsCheckedCode(code)}
		gCameraTail(c)
		if c.bad {
			t.Fatal("tail not read")
		}
		lv := spanLevels(len(b), c.o)
		var r [9]level
		for i := range r {
			r[i] = lv[8*i]
		}
		return r
	}
	named := [9]uint64{7, 7, camFXHoneyCombSupport, camFXHoneyComb, camGFXValkyrieDigital,
		camFXJammerInsideArea, camFXJammerWarningArea, camFXDeadScreen, camFXDeadScreen}
	for _, code := range []int{9636829, 9966156} {
		got := slotLv(tail(named), code)
		for i := 2; i < 9; i++ {
			if got[i] != levelDecoded {
				t.Errorf("code %d named slot %d: %v", code, i, got[i])
			}
		}
	}
	other := [9]uint64{7, 7, 0, 0, 0x5C2304EB5F, 0, 0, 0, 0}
	for _, tc := range []struct {
		code int
		want [9]level
	}{
		{9636829, [9]level{2: levelUnknown, 3: levelUnknown, 4: levelUnknown, 5: levelUnknown, 6: levelUnknown, 7: levelUnknown, 8: levelDecoded}},
		{9966156, [9]level{2: levelUnknown, 3: levelUnknown, 4: levelUnknown, 5: levelDecoded, 6: levelDecoded, 7: levelDecoded, 8: levelDecoded}},
		{10100000, [9]level{2: levelUnknown, 3: levelUnknown, 4: levelUnknown, 5: levelUnknown, 6: levelUnknown, 7: levelUnknown, 8: levelUnknown}},
	} {
		got := slotLv(tail(other), tc.code)
		for i := 2; i < 9; i++ {
			// Slots not decoded keep the round-constant level of gCameraSlots.
			if (got[i] == levelDecoded) != (tc.want[i] == levelDecoded) {
				t.Errorf("code %d other slot %d: %v, want %v", tc.code, i, got[i], tc.want[i])
			}
		}
	}
}

// y11s3Player returns a Y11S3 player block (hash 0x2405010A, 718 B after the
// hash) preceded by 4 bytes, and the offset of the body; put writes a u32 at
// an offset after the hash.
func y11s3Player(fill byte) (b []byte, s int, put func(off int, v uint32)) {
	b = make([]byte, 4+718)
	for i := range b {
		b[i] = fill
	}
	s = 4
	binary.LittleEndian.PutUint32(b[s:], 694)
	binary.LittleEndian.PutUint32(b[s+4+694:], 16)
	put = func(off int, v uint32) { binary.LittleEndian.PutUint32(b[s+off:], v) }
	return
}

// y11s3Levels reads the block with the header code and returns the level of
// every byte.
func y11s3Levels(t *testing.T, b []byte, code int) []level {
	t.Helper()
	c := &cur{b: b, p: 4, e: len(b), o: &out{}, code: code, listsChecked: listsCheckedCode(code)}
	scorePBlock(c, playerBlockHashY11S3, 722)
	if c.bad {
		t.Fatal("block not read")
	}
	return spanLevels(len(b), c.o)
}

// TestPass6PlayerWords: the whole-word values of pass entity-6
// (H-1300..H-1307, H-1330, H-1331) are decoded for the listed values only.
func TestPass6PlayerWords(t *testing.T) {
	for _, tc := range []struct {
		name     string
		off      int
		yes, not []uint32
	}{
		{"H-1300", 0x27C, []uint32{0xC2C7460E, 1, 0}, []uint32{2, 0x3F800000}},
		{"H-1302", 0x1A8, []uint32{0, 1, 2, 4, 6, 7, 9, 10}, []uint32{3, 5, 8, 11}},
		{"H-1304", 0x0A0, []uint32{0, 1, 6, 7}, []uint32{2, 3, 4, 5}},
		{"H-1305", 0x1FC, []uint32{0, 1}, []uint32{2, 0xFFFFFFFF}},
		{"H-1306", 0x140, []uint32{0}, []uint32{1, 0x41200000}},
		{"H-1307", 0x13C, []uint32{0}, []uint32{1, 3, 4, 6}},
		{"H-1330", 0x0D0, []uint32{0, 1}, []uint32{2, 0xC6493518}},
		{"H-1331", 0x0E0, []uint32{0}, []uint32{1, 0x3F800000}},
	} {
		for _, v := range tc.yes {
			b, s, put := y11s3Player(0)
			put(tc.off, v)
			if lv := y11s3Levels(t, b, 9966156); lv[s+tc.off] != levelDecoded || lv[s+tc.off+3] != levelDecoded {
				t.Errorf("%s value %#x: level %v, want decoded", tc.name, v, lv[s+tc.off])
			}
		}
		for _, v := range tc.not {
			b, s, put := y11s3Player(0)
			put(tc.off, v)
			if lv := y11s3Levels(t, b, 9966156); lv[s+tc.off] == levelDecoded {
				t.Errorf("%s value %#x: decoded, want not", tc.name, v)
			}
		}
	}
}

// TestPass6TabletByte: H-1301 decodes byte 0 of +0x298 for 0 and 1; the three
// upper bytes stay framed.
func TestPass6TabletByte(t *testing.T) {
	for _, tc := range []struct {
		v    uint32
		want level
	}{{0, levelDecoded}, {1, levelDecoded}, {2, levelUnknown}, {0x10000, levelDecoded}} {
		b, s, put := y11s3Player(0)
		put(0x298, tc.v)
		lv := y11s3Levels(t, b, 9966156)
		if lv[s+0x298] != tc.want && !(tc.v == 0x10000 && lv[s+0x298] == levelDecoded) {
			t.Errorf("value %#x: byte 0 %v, want %v", tc.v, lv[s+0x298], tc.want)
		}
		for i := 1; i < 4; i++ {
			if lv[s+0x298+i] > levelFramed {
				t.Errorf("value %#x: byte %d %v, want at most framed", tc.v, i, lv[s+0x298+i])
			}
		}
	}
}

// TestPass6DBNOPosture: H-1333 decodes 3 and 4 of +0x0A8 and +0x0C8 only
// while the locomotion word is 7 (DBNO); 0 stays decoded in any state.
func TestPass6DBNOPosture(t *testing.T) {
	for _, tc := range []struct {
		loco, v uint32
		want    bool
	}{
		{7, 3, true}, {7, 4, true}, {7, 0, true}, {7, 5, false},
		{14, 3, false}, {14, 4, false}, {14, 0, true}, {6, 3, false}, {0, 4, false},
	} {
		for _, off := range []int{0x0A8, 0x0C8} {
			b, s, put := y11s3Player(0)
			put(60, tc.loco)
			put(off, tc.v)
			lv := y11s3Levels(t, b, 9966156)
			if got := lv[s+off] == levelDecoded; got != tc.want {
				t.Errorf("loco %d +%#x value %d: decoded %v, want %v", tc.loco, off, tc.v, got, tc.want)
			}
		}
	}
}

// TestWeaponBlockY11S3Pass6: in Y11S3 the weapon block +0x01C is the retained
// reload duration, decoded when 0 (H-1340) and probable otherwise; +0x018
// only copies the player word (H-1360), so it is probable; +0x020 is left
// framed. In Y11S4 +0x01C is decoded for 0 (H-1742).
func TestWeaponBlockY11S3Pass6(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		code                   int
		v1C                    uint32
		want18, want1C, want20 level
	}{
		{"Y11S3 zero", 9966156, 0, levelProbable, levelDecoded, levelUnknown},
		{"Y11S3 reload duration", 9879602, 0x40400000, levelProbable, levelProbable, levelUnknown},
		{"Y11S4 zero", 10100000, 0, levelDecoded, levelDecoded, levelProbable},
		{"Y11S4 value", 10100000, 0x40400000, levelDecoded, levelProbable, levelProbable},
	} {
		b := make([]byte, 4+88)
		binary.LittleEndian.PutUint32(b[4:], 32)
		binary.LittleEndian.PutUint32(b[4+36:], 48)
		binary.LittleEndian.PutUint32(b[4+24:], math.Float32bits(0.5))
		binary.LittleEndian.PutUint32(b[4+28:], tc.v1C)
		binary.LittleEndian.PutUint32(b[4+32:], math.Float32bits(2.5))
		c := &cur{b: b, p: 4, e: len(b), o: &out{}, code: tc.code, listsChecked: listsCheckedCode(tc.code)}
		scorePBlock(c, weaponBlockHashY11S4, 92)
		if c.bad {
			t.Fatalf("%s: block not read", tc.name)
		}
		lv := spanLevels(len(b), c.o)
		for _, w := range []struct {
			off  int
			want level
		}{{24, tc.want18}, {28, tc.want1C}, {32, tc.want20}} {
			if lv[4+w.off] != w.want || lv[4+w.off+3] != w.want {
				t.Errorf("%s: +%#x %v, want %v", tc.name, w.off, lv[4+w.off], w.want)
			}
		}
	}
}

// TestPass6WeaponProgress: H-1360, the weapon action progress word of the
// player block: +0x280 up to build 9918362, +0x284 from 9950954, the one
// holding a normal float in between; 0 decoded when not dead, non-zero
// decoded in hands 4 and 9, probable in the other hands, framed when dead.
func TestPass6WeaponProgress(t *testing.T) {
	prog := math.Float32bits(0.4)
	for _, tc := range []struct {
		name      string
		code      int
		at, other int
	}{
		{"9879602", 9879602, 0x280, 0x284},
		{"9883691", 9883691, 0x280, 0x284},
		{"9918362", 9918362, 0x280, 0x284},
		{"9950954", 9950954, 0x284, 0x280},
		{"9966156", 9966156, 0x284, 0x280},
	} {
		for _, st := range []struct {
			name        string
			loco, hands uint32
			v           uint32
			want        level
		}{
			{"zero", 0, 1, 0, levelDecoded},
			{"zero in reload", 0, 2, 0, levelDecoded},
			{"swap", 0, 4, prog, levelDecoded},
			{"pump", 12, 9, prog, levelDecoded},
			{"reload", 0, 2, prog, levelProbable},
			{"rest", 7, 1, prog, levelProbable},
			{"dead zero", 6, 1, 0, levelUnknown},
			{"dead", 6, 4, prog, levelUnknown},
		} {
			b, s, put := y11s3Player(0)
			put(60, st.loco)
			put(112, st.hands)
			put(tc.at, st.v)
			// The other word holds 1 (Kali, old builds): never the progress.
			put(tc.other, 1)
			lv := y11s3Levels(t, b, tc.code)
			if lv[s+tc.at] != st.want || lv[s+tc.at+3] != st.want {
				t.Errorf("%s %s: progress %v, want %v", tc.name, st.name, lv[s+tc.at], st.want)
			}
			if lv[s+tc.other] > levelFramed {
				t.Errorf("%s %s: other word %v, want at most framed", tc.name, st.name, lv[s+tc.other])
			}
		}
	}
	// A build between the two: the word with a normal float is the progress;
	// when the block does not single one out the former level stays.
	for _, tc := range []struct {
		name       string
		w280, w284 uint32
		off        int // progress offset, or 0 when ambiguous
		want       level
	}{
		{"old layout", prog, 0, 0x280, levelDecoded},
		{"new layout", 0, prog, 0x284, levelDecoded},
		{"new layout, Kali", 1, prog, 0x284, levelDecoded},
		{"both zero", 0, 0, 0, levelProbable},
		{"both normal", prog, prog, 0, levelProbable},
	} {
		for _, code := range []int{9930000, 0} {
			b, s, put := y11s3Player(0)
			put(112, 4)
			put(0x280, tc.w280)
			put(0x284, tc.w284)
			lv := y11s3Levels(t, b, code)
			if tc.off != 0 {
				if lv[s+tc.off] != tc.want {
					t.Errorf("code %d %s: progress %v, want %v", code, tc.name, lv[s+tc.off], tc.want)
				}
				other := 0x280 + 0x284 - tc.off
				if lv[s+other] > levelFramed {
					t.Errorf("code %d %s: other word %v", code, tc.name, lv[s+other])
				}
			} else if lv[s+0x284] != levelProbable || lv[s+0x280] > levelFramed {
				t.Errorf("code %d %s: former level not kept (%v, %v)", code, tc.name, lv[s+0x280], lv[s+0x284])
			}
		}
	}
}

// TestPass6PaddingAndConstants: H-1361 and H-1364 bytes are framed whatever
// they hold, never constant nor decoded; H-1363 bytes are constant at their
// value; H-1362 is probable for 0 and 1.
func TestPass6PaddingAndConstants(t *testing.T) {
	var padding []int
	for _, r := range [][2]int{{0x015, 0x018}, {0x055, 0x058}, {0x05D, 0x060}, {0x091, 0x094}, {0x099, 0x09C},
		{0x0AD, 0x0B0}, {0x0D9, 0x0DC}, {0x0E9, 0x0EC}, {0x12D, 0x130}, {0x161, 0x164}, {0x18D, 0x190},
		{0x1CD, 0x1D0}, {0x1DE, 0x1E0}, {0x201, 0x204}, {0x20A, 0x20C}, {0x215, 0x218}, {0x0AC, 0x0AD}} {
		for i := r[0]; i < r[1]; i++ {
			padding = append(padding, i)
		}
	}
	for _, fill := range []byte{0x00, 0x01, 0xFF, 0xA5} {
		b, s, _ := y11s3Player(fill)
		for _, code := range []int{9879602, 9966156} {
			lv := y11s3Levels(t, b, code)
			for _, i := range padding {
				if lv[s+i] > levelFramed {
					t.Errorf("fill %#x code %d: +%#x level %v, want at most framed", fill, code, i, lv[s+i])
				}
			}
		}
	}
	b, s, put := y11s3Player(0xA5)
	put(0x014, 0)
	put(0x0D8, 0)
	put(0x1CC, 0)
	put(0x0E8, 1)
	put(0x1DC, 0)
	lv := y11s3Levels(t, b, 9966156)
	for _, off := range []int{0x014, 0x0D8, 0x1CC, 0x0E8, 0x1DC, 0x1DD} {
		if lv[s+off] != levelConstant {
			t.Errorf("+%#x level %v, want constant", off, lv[s+off])
		}
	}
	// A different value is not constant.
	put(0x014, 1)
	put(0x0E8, 0)
	put(0x1DC, 0x100)
	lv = y11s3Levels(t, b, 9966156)
	for _, off := range []int{0x014, 0x0E8, 0x1DD} {
		if lv[s+off] == levelConstant {
			t.Errorf("+%#x constant with another value", off)
		}
	}
	for _, tc := range []struct {
		v    byte
		want level
	}{{0, levelProbable}, {1, levelProbable}, {2, levelUnknown}} {
		b, s, _ := y11s3Player(0)
		b[s+0x12C] = tc.v
		if lv := y11s3Levels(t, b, 9966156); lv[s+0x12C] != tc.want {
			t.Errorf("H-1362 byte %d: %v, want %v", tc.v, lv[s+0x12C], tc.want)
		}
	}
}

// TestY11S4PlayerWords: on a Y11S4 player block, the words of H-1720 to H-1779
// are decoded for the values that were checked, and under their conditions.
func TestY11S4PlayerWords(t *testing.T) {
	type word struct {
		off int
		v   uint32
	}
	f32 := math.Float32bits
	for _, tc := range []struct {
		name string
		set  []word
		off  int
		want level
	}{
		{"twist on foot", []word{{0x100, f32(12.5)}}, 0x100, levelDecoded},
		{"twist on a rope", []word{{0x100, f32(12.5)}, {0x060, 12}}, 0x100, levelProbable},
		{"speed on foot", []word{{0x148, f32(2.1)}}, 0x148, levelDecoded},
		{"speed while dead", []word{{0x148, f32(2.1)}, {0x060, 6}}, 0x148, levelProbable},
		{"reload", []word{{0x070, 2}}, 0x070, levelDecoded},
		{"shot in the hands word", []word{{0x070, 3}}, 0x070, levelProbable},
		{"drone in hand", []word{{0x044, 300}}, 0x044, levelDecoded},
		{"item without a checked name", []word{{0x044, 207}}, 0x044, levelProbable},
		{"direction on foot", []word{{0x034, f32(-90)}}, 0x034, levelDecoded},
		{"no mounted gadget", nil, 0x2A0, levelDecoded},
		{"mounted gadget not taken out yet", []word{{0x07C, 4}}, 0x2A0, levelProbable},
		{"mounted gadget of another kind", []word{{0x07C, 4}}, 0x04C, levelProbable},
		{"rope state before a rope", nil, 0x1E4, levelDecoded},
		{"rope state 0 after a rope", []word{{0x1F0, 1}}, 0x1E4, levelProbable},
		{"rope state off", []word{{0x1F0, 1}, {0x1E4, 0xFFFFFFFF}}, 0x1E4, levelDecoded},
		{"hit", []word{{0x208, f32(0.5)}}, 0x208, levelDecoded},
		{"hit, shield", []word{{0x208, f32(0.5)}, {0x09C, 1}}, 0x208, levelProbable},
		{"knife used", []word{{0x268, f32(0.23333333)}}, 0x268, levelDecoded},
		{"knife not used", []word{{0x26C, f32(0.7)}}, 0x26C, levelDecoded},
	} {
		b := make([]byte, 4+722)
		s := 4
		binary.LittleEndian.PutUint32(b[s:], 698)
		binary.LittleEndian.PutUint32(b[s+4+698:], 16)
		for _, w := range tc.set {
			binary.LittleEndian.PutUint32(b[s+w.off:], w.v)
		}
		c := &cur{b: b, p: s, e: len(b), o: &out{}}
		scorePBlock(c, playerBlockHashY11S4, 726)
		if c.bad {
			t.Fatal("block not read")
		}
		if lv := spanLevels(len(b), c.o); lv[s+tc.off] != tc.want {
			t.Errorf("%s: +%#x %v, want %v", tc.name, tc.off, lv[s+tc.off], tc.want)
		}
	}
}

// TestPlacedAndFallenWordsY11S4: the words of the last fall and of the last
// object placed (H-1880 to H-1887). A zero that is only frequent is decoded
// with the word that proves it.
func TestPlacedAndFallenWordsY11S4(t *testing.T) {
	const (
		fallen, height           = 0x18C, 0x190
		support, up, dist        = 0x174, 0x17C, 0x180
		progress, duration, quad = 0x16C, 0x0D8, 0x22C
	)
	f := math.Float32bits
	for _, tc := range []struct {
		name  string
		words map[int]uint32
		off   int
		want  bool
	}{
		{"no fall", nil, height, true},
		{"height 0 after a fall", map[int]uint32{fallen: 1}, height, false},
		{"fall of 2.3 m", map[int]uint32{fallen: 1, height: f(2.3)}, height, true},
		{"0.3 m", map[int]uint32{fallen: 1, height: f(0.3)}, height, false},
		{"not a number", map[int]uint32{fallen: 1, height: 0x7FC00000}, height, false},
		{"has fallen", map[int]uint32{fallen: 1}, fallen, false},
		{"nothing placed, height", nil, up, true},
		{"placed, height 0, low byte of the distance 0", map[int]uint32{dist: f(0.5)}, up, false},
		{"placed at 1.2 m", map[int]uint32{dist: f(0.01), up: f(1.2)}, up, false},
		{"distance", map[int]uint32{dist: f(0.01)}, dist, true},
		{"wall or none", nil, support, true},
		{"ground", map[int]uint32{support: 1}, support, false},
		{"phase at its end", map[int]uint32{progress: f(1)}, progress, true},
		{"phase cut short", map[int]uint32{progress: f(0.5)}, progress, false},
		{"4.5 s", map[int]uint32{duration: f(4.5)}, duration, true},
		{"1.13 s", map[int]uint32{duration: f(1.13)}, duration, true},
		{"7.0 s, too few rounds", map[int]uint32{duration: f(7)}, duration, false},
		{"aim to the left in a vault", map[int]uint32{0x060: 4}, quad, true},
		{"the same on foot", nil, quad, false},
	} {
		b := make([]byte, 722)
		for off, v := range tc.words {
			binary.LittleEndian.PutUint32(b[off:], v)
		}
		c := &cur{b: b, e: len(b), o: &out{}}
		markValueFields(c, 0, 0x060, playerBlockValueFieldsY11S4)
		got := false
		for _, sp := range c.o.spans {
			got = got || sp == span{tc.off, tc.off + 4, levelDecoded}
		}
		if got != tc.want {
			t.Errorf("%s: +%#x decoded = %v, want %v", tc.name, tc.off, got, tc.want)
		}
	}
}
