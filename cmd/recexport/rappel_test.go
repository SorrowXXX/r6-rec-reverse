package main

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestFrameOf(t *testing.T) {
	s := float32(math.Sqrt2 / 2)
	for _, c := range []struct {
		q    [4]float32
		want int
	}{
		{[4]float32{0, 0, 0, 1}, 0},  // upright
		{[4]float32{0, 0, s, s}, 0},  // upright, turned
		{[4]float32{s, 0, 0, s}, 1},  // on a wall, head up
		{[4]float32{-s, 0, 0, s}, 2}, // on a wall, head down
	} {
		if got := frameOf(c.q); got != c.want {
			t.Errorf("frameOf(%v) = %d, want %d", c.q, got, c.want)
		}
	}
}

func TestSurfaceOf(t *testing.T) {
	for _, c := range []struct {
		n    vec
		want string
	}{{vec{0, 0, 1}, "floor"}, {vec{0, 0, -1}, "ceiling"}, {vec{1, 0, 0}, "wall"}, {vec{0, 0, 0}, ""}} {
		if got := surfaceOf(c.n); got != c.want {
			t.Errorf("surfaceOf(%v) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestHeadDown(t *testing.T) {
	frames := []bodyFrame{{1, 0}, {10, 2}, {14, 1}, {20, 2}, {26, 0}, {40, 2}}
	for _, c := range []struct{ t, end, want float64 }{
		{9, 15, 4},  // turned and back during the stay
		{12, 15, 2}, // already head down when he takes the rope
		{12, 22, 4}, // two stretches
		{21, 24, 3}, // head down all along
		{27, 30, 0}, // upright
		{39, 45, 5}, // still head down at the end
		{39, -1, 0}, // end not known
		{21, -1, 5}, // end not known, but he turned back
		{0.5, 5, 0}, // before the first turn
	} {
		if got := headDown(frames, c.t, c.end); got != c.want {
			t.Errorf("headDown(%v, %v) = %v, want %v", c.t, c.end, got, c.want)
		}
	}
}

// ropeBlob is a Y11S4 player block with this rope phase.
func ropeBlob(phase uint32) []byte {
	b := make([]byte, 600)
	binary.LittleEndian.PutUint32(b, 0x1DA01F18)
	binary.LittleEndian.PutUint32(b[4+0x0B0:], phase)
	return b
}

func TestRecordRappel(t *testing.T) {
	type update struct {
		t        float64
		movement string
		phase    uint32
	}
	type stay struct {
		t, end float64
		window bool
	}
	for _, c := range []struct {
		name string
		ups  []update
		want []stay
	}{
		{"a phone on the rope does not end the stay",
			[]update{{1, "ground", 9}, {2, "rappel", 3}, {3, "phone", 1}, {8, "rappel", 3}, {9, "rappel", 5}, {10, "ground", 9}},
			[]stay{{2, 10, false}}},
		{"a phone on the ground is not a stay",
			[]update{{1, "phone", 9}, {2, "ground", 9}}, nil},
		{"a phone taken off the rope ends the stay",
			[]update{{1, "rappel", 3}, {2, "phone", 9}}, []stay{{1, 2, false}}},
		{"a swing in",
			[]update{{1, "rappel", 4}, {2, "rappel", 6}, {4.4, "rappel", 15}, {5, "ground", 9}, {7, "rappel", 1}},
			[]stay{{1, 5, true}, {7, -1, false}}},
		{"a death with the phone in hand",
			[]update{{1, "rappel", 1}, {2, "phone", 1}, {3, "dead", 1}}, []stay{{1, 3, false}}},
	} {
		b := &builder{}
		for _, u := range c.ups {
			b.recordRappel("P1", u.t, u.movement, ropeBlob(u.phase))
		}
		if len(b.ropeStays) != len(c.want) {
			t.Errorf("%s: %d stays, want %d", c.name, len(b.ropeStays), len(c.want))
			continue
		}
		for i, w := range c.want {
			if s := b.ropeStays[i]; s.t != w.t || s.end != w.end || s.window != w.window || !s.phased {
				t.Errorf("%s: %+v, want %+v", c.name, *s, w)
			}
		}
	}
	// A season without a known phase: the phone ends the stay, as before.
	b := &builder{}
	for _, u := range []update{{1, "rappel", 0}, {2, "phone", 0}, {3, "rappel", 0}} {
		b.recordRappel("P1", u.t, u.movement, nil)
	}
	if len(b.ropeStays) != 2 || b.ropeStays[0].end != 2 || b.ropeStays[0].phased {
		t.Errorf("no phase: %d stays", len(b.ropeStays))
	}
}

// The end of a stay: the rope hangs at x = 0, the building is on the side x < 0.
func TestRappelEnd(t *testing.T) {
	for _, c := range []struct {
		name           string
		x, z           float64 // player 1 s after the end
		window, phased bool
		want           string
	}{
		{"over the edge", -1, 6, false, true, "top"},
		{"swing in", -1, 2, true, true, "window"},
		{"swing onto a balcony", 0.5, 2, true, true, "window"},
		{"lets go", 0.5, 0, false, true, "released"},
		{"lets go under the roof edge", -0.5, 0, false, true, "released"},
		{"no phase, inside lower", -1, 2, false, false, "window"},
	} {
		b := &builder{round: &round{info: roundInfo{Confidence: map[string]string{}}}}
		b.ropeStays = []*ropeStay{{player: "P1", t: 1, end: 5, window: c.window, phased: c.phased}}
		b.ropeLog = []ropeSample{{t: 2, rope: "O1", anchor: vec{-1, 0, 6}, lip: vec{0, 0, 6}, harness: vec{0, 0, 3}, ok: [3]bool{true, true, true}}}
		b.positions = []posRow{{label: "P1", t: 1, z: 3}, {label: "P1", t: 6, x: c.x, z: c.z}}
		b.rappels()
		rows := b.worldRows["rappels.csv"]
		if len(rows) != 1 {
			t.Fatalf("%s: %d rows", c.name, len(rows))
		}
		if got := rows[0][12]; got != c.want {
			t.Errorf("%s: end %q, want %q", c.name, got, c.want)
		}
	}
}
