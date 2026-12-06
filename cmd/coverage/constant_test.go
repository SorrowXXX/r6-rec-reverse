package main

import (
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
)

// A constant word is scored constant when it holds its value, and stays
// framed when it does not (H-600).
func TestTakeConst(t *testing.T) {
	b := []byte{
		0x00, 0x00, 0x80, 0x3F, // f32 1.0: matches
		0x00, 0x00, 0x00, 0x40, // f32 2.0: does not
		0, 0, 0, // zeros: match
		0, 1, 0, // not all zero
	}
	c := &cur{b: b, e: len(b), o: &out{}}
	c.takeConstU32(0x3F800000)
	c.takeConstU32(0x3F800000)
	c.takeZero(3)
	c.takeZero(3)
	if c.bad || c.p != len(b) {
		t.Fatalf("cursor at %d bad %v", c.p, c.bad)
	}
	lv := spanLevels(len(b), c.o)
	want := map[[2]int]level{{0, 4}: levelConstant, {4, 8}: levelUnknown, {8, 11}: levelConstant, {11, 14}: levelUnknown}
	wantLevels(t, "takeConst", lv, 0, want)

	// constAt marks a field inside bytes already read.
	c = &cur{b: b, e: len(b), o: &out{}}
	c.take(len(b), levelFramed)
	c.constAt(0, 0x00, 0x00, 0x80, 0x3F)
	c.constAt(4, 0x00, 0x00, 0x80, 0x3F)
	wantLevels(t, "constAt", spanLevels(len(b), c.o), 0, map[[2]int]level{{0, 4}: levelConstant, {4, 14}: levelUnknown})
}

// A field that holds one value per round is constant while it equals the
// value seen first in the round; the first value counts only once its entry
// is committed.
func TestTakeRoundConst(t *testing.T) {
	k := roundKey{class: 0x1A0F3C42, off: 0x238}
	read := func(s *scanner, o *out, b []byte) []level {
		o.reset()
		c := &cur{b: b, e: len(b), o: o}
		c.takeRoundConst(k, 4)
		c.takeRoundConst(k, 4)
		if c.bad || c.p != len(b) {
			t.Fatalf("cursor at %d bad %v", c.p, c.bad)
		}
		return spanLevels(len(b), c.o)
	}
	s := newScanner(make([]byte, 8))
	o := &out{first: s.roundFirst}
	// First entry: 7 then 9. The first value of the round is 7.
	lv := read(s, o, []byte{7, 0, 0, 0, 9, 0, 0, 0})
	wantLevels(t, "first entry", lv, 0, map[[2]int]level{{0, 4}: levelConstant, {4, 8}: levelUnknown})
	s.commit(o)
	if s.roundFirst[k] != 7 {
		t.Fatalf("round value %d, want 7", s.roundFirst[k])
	}
	// Later entry of the same round: 9 does not match, 7 does.
	lv = read(s, o, []byte{9, 0, 0, 0, 7, 0, 0, 0})
	wantLevels(t, "later entry", lv, 0, map[[2]int]level{{0, 4}: levelUnknown, {4, 8}: levelConstant})

	// An entry that is not committed leaves no round value behind.
	s2 := newScanner(make([]byte, 8))
	o2 := &out{first: s2.roundFirst}
	read(s2, o2, []byte{5, 0, 0, 0, 5, 0, 0, 0})
	lv = read(s2, o2, []byte{6, 0, 0, 0, 6, 0, 0, 0})
	wantLevels(t, "uncommitted", lv, 0, map[[2]int]level{{0, 8}: levelConstant})
}

// The report math: understood = decoded + probable is not changed by the
// constant level; accounted adds the constant bytes only.
func TestAccountedMath(t *testing.T) {
	var c levelCounts
	c[levelUnknown], c[levelFramed], c[levelConstant], c[levelProbable], c[levelDecoded] = 1, 9, 40, 20, 30
	if c.total() != 100 || c.understood() != 50 || c.accounted() != 90 || c.notAccounted() != 10 {
		t.Fatalf("total %d understood %d accounted %d left %d", c.total(), c.understood(), c.accounted(), c.notAccounted())
	}
	line := pct(c)
	for _, w := range []string{"decoded  30.0%", "probable  20.0%", "constant  40.0%", "framed   9.0%", "unknown   1.0%", "understood  50.0%", "accounted  90.00%"} {
		if !strings.Contains(line, w) {
			t.Errorf("report line %q lacks %q", line, w)
		}
	}
	js, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]int64
	if err := json.Unmarshal(js, &m); err != nil {
		t.Fatal(err)
	}
	for k, w := range map[string]int64{"unknown": 1, "framed": 9, "constant": 40, "probable": 20, "decoded": 30, "understood": 50, "accounted": 90, "total": 100} {
		if m[k] != w {
			t.Errorf("JSON %s = %d, want %d", k, m[k], w)
		}
	}
	// 100.00 is printed only when every byte is accounted for.
	var d levelCounts
	d[levelDecoded], d[levelFramed] = 999999, 1
	if got := floorPct(d.accounted(), d.total()); got >= 100 {
		t.Errorf("floorPct = %v with one framed byte", got)
	}
	d[levelFramed] = 0
	if got := floorPct(d.accounted(), d.total()); got != 100 {
		t.Errorf("floorPct = %v with nothing left", got)
	}
}

// Levels keep their order of strength: a byte marked constant and probable
// is probable; constant never lowers a decoded byte.
func TestConstantOrder(t *testing.T) {
	if !(levelUnknown < levelFramed && levelFramed < levelConstant && levelConstant < levelProbable && levelProbable < levelDecoded) {
		t.Fatal("level order")
	}
	s := newScanner(make([]byte, 3))
	s.mark(0, 3, levelConstant)
	s.mark(1, 2, levelProbable)
	s.mark(2, 3, levelDecoded)
	s.mark(0, 3, levelConstant)
	if s.lv[0] != levelConstant || s.lv[1] != levelProbable || s.lv[2] != levelDecoded {
		t.Fatalf("levels %v", s.lv)
	}
}

// A table byte of a P-packet block is constant when the block holds the
// table value there and stays framed when it does not (H-600); a per-round
// byte follows the first block of the round.
func TestBlockConsts(t *testing.T) {
	const h, sz = 0x1DA01F18, 722 // Y11S4 player block
	tab, ok := blockConsts[blockKey{h, sz}]
	if !ok || len(tab.runs) == 0 {
		t.Fatal("no constant table for the Y11S4 player block")
	}
	body := make([]byte, sz)
	for i := range body {
		body[i] = 0x5A // no table value is 0x5A at every offset
	}
	n := 0
	for _, r := range tab.runs {
		copy(body[r.off:], r.val)
		n += len(r.val)
	}
	levels := func(b []byte) []level {
		c := &cur{b: b, e: len(b), o: &out{}}
		scorePBlock(c, h, len(b)+4)
		if c.bad || c.p != len(b) {
			t.Fatalf("block not read: at %d bad %v", c.p, c.bad)
		}
		return spanLevels(len(b), c.o)
	}
	lv := levels(body)
	got := 0
	for _, l := range lv {
		if l == levelConstant {
			got++
		}
	}
	if got != n {
		t.Fatalf("%d constant bytes, want the %d of the table", got, n)
	}
	// One byte off its value: that byte stays framed, its neighbours do not.
	r := tab.runs[0]
	if len(r.val) < 3 {
		t.Fatalf("first run too short: %d", len(r.val))
	}
	bad := append([]byte(nil), body...)
	bad[r.off+1] ^= 0xFF
	lv = levels(bad)
	if lv[r.off] != levelConstant || lv[r.off+1] != levelUnknown || lv[r.off+2] != levelConstant {
		t.Fatalf("levels around the changed byte: %v %v %v", lv[r.off], lv[r.off+1], lv[r.off+2])
	}
	// The same bytes under another block size have no table.
	c := &cur{b: body[:sz-4], e: sz - 4, o: &out{}}
	scorePBlock(c, h, sz)
	for _, l := range spanLevels(sz-4, c.o) {
		if l == levelConstant {
			t.Fatal("constant byte in a block of another size")
		}
	}
}

// The measured table holds the words H-531 lists for the Y7S4-Y8S2 player
// block, and its per-round words follow the round.
func TestBlockConstsPreY10(t *testing.T) {
	const h, sz = 0x1A0F3C42, 960
	tab, ok := blockConsts[blockKey{h, sz}]
	if !ok {
		t.Fatal("no constant table for 0x1A0F3C42")
	}
	at := func(off int) (uint32, bool) {
		for _, r := range tab.runs {
			if off >= r.off && off+4 <= r.off+len(r.val) {
				v := r.val[off-r.off:]
				return uint32(v[0]) | uint32(v[1])<<8 | uint32(v[2])<<16 | uint32(v[3])<<24, true
			}
		}
		return 0, false
	}
	for off, want := range map[int]uint32{0x008: 0, 0x0F8: 0x8ABB37F1, 0x114: 0x98C11363, 0x1D0: 0x7C2DB2EC, 0x2A8: 0x40751EB8, 0x374: 0x3FC00000} {
		if v, ok := at(off); !ok || v != want {
			t.Errorf("+%#x: %#x (in table %v), want %#x", off, v, ok, want)
		}
	}
	if len(tab.round) == 0 {
		t.Fatal("no per-round bytes")
	}
	rr := tab.round[0]
	s := newScanner(nil)
	o := &out{first: s.roundFirst}
	read := func(v byte) level {
		o.reset()
		body := make([]byte, sz)
		body[rr.off] = v
		c := &cur{b: body, e: sz, o: o}
		scorePBlock(c, h, sz+4)
		return spanLevels(sz, c.o)[rr.off]
	}
	if l := read(7); l != levelConstant {
		t.Fatalf("first block of the round: %v", l)
	}
	s.commit(o)
	if l := read(8); l != levelUnknown {
		t.Fatalf("another value in the same round: %v, want framed", l)
	}
	if l := read(7); l != levelConstant {
		t.Fatalf("the round value again: %v", l)
	}
}

// TestScoreFraming: the words of the file framing (H-602). Lengths and
// counts are structure, the checked zero words constant, a non-zero word in
// their place stays framed, and N is probable only as the last tick.
func TestScoreFraming(t *testing.T) {
	le := binary.LittleEndian
	build := func(n, third uint32) []byte {
		var b []byte
		b = le.AppendUint32(b, 2) // block length
		b = le.AppendUint32(b, 0)
		b = append(b, 0xAA, 0xBB)
		b = le.AppendUint32(b, 0)
		b = le.AppendUint32(b, n) // N
		b = le.AppendUint32(b, 1) // block count
		b = le.AppendUint32(b, 0)
		b = le.AppendUint32(b, 0x12345678)                      // a kind with no grammar
		b = append(b, 0x11, 0x22, 0x33, 0, 0x44, 0x55, 0x66, 0) // two open words, high byte 0
		b = append(b, 0)
		b = le.AppendUint32(b, 2) // entry count
		b = le.AppendUint32(b, 0)
		b = le.AppendUint32(b, 5) // tick
		b = le.AppendUint32(b, 1) // length
		b = le.AppendUint32(b, 0)
		b = append(b, 0xCC)
		b = le.AppendUint32(b, 7) // tick
		b = le.AppendUint32(b, 0) // length
		b = le.AppendUint32(b, third)
		return b
	}
	s := newScanner(build(7, 9))
	if !s.frameFile() {
		t.Fatal("not framed")
	}
	sec := 10 + 16
	en := sec + 21
	for _, tc := range []struct {
		off  int
		want level
	}{
		{0, structLevel},       // block length
		{4, levelConstant},     // u32 0
		{8, levelFramed},       // block payload
		{10, levelConstant},    // trailer u32 0
		{14, levelProbable},    // N = last tick
		{18, structLevel},      // block count
		{22, levelConstant},    // trailer u32 0
		{sec, levelFramed},     // kind without a grammar
		{sec + 4, levelFramed}, // open word
		{sec + 7, levelConstant},
		{sec + 8, levelFramed},
		{sec + 11, levelConstant},
		{sec + 12, levelConstant},
		{sec + 13, structLevel}, // entry count
		{sec + 17, levelConstant},
		{en, levelProbable},     // tick
		{en + 4, structLevel},   // length
		{en + 8, levelConstant}, // u32 0
		{en + 12, levelFramed},  // payload
		{en + 13 + 4, structLevel},
		{en + 13 + 8, levelFramed}, // third word 9: not the constant
	} {
		if s.lv[tc.off] != tc.want {
			t.Errorf("byte %d level %s, want %s", tc.off, levelNames[s.lv[tc.off]], levelNames[tc.want])
		}
	}
	// N that is not the last tick stays framed.
	s = newScanner(build(8, 0))
	if !s.frameFile() {
		t.Fatal("not framed")
	}
	if s.lv[14] != levelFramed {
		t.Errorf("N level %s, want framed", levelNames[s.lv[14]])
	}
	if s.lv[en+13+8] != levelConstant {
		t.Errorf("third word level %s, want constant", levelNames[s.lv[en+13+8]])
	}
}
