package main

import (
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
