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
