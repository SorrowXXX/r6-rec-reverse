package main

import (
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
