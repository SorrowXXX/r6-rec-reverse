package format_test

import (
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

func TestPrepLife(t *testing.T) {
	const life, start = 7, 1000
	set := func(tick int, hash, v uint32) format.Op {
		return format.Op{Tick: tick, Obj: life, Code: format.OpSet, Hash: hash, Val: binary.LittleEndian.AppendUint32(nil, v)}
	}
	state := func(tick int, health, max, st uint32) []format.Op {
		return []format.Op{set(tick, format.PropHealth, health), set(tick, format.PropMaxHealth, max), set(tick, format.PropPlayerLifeState, st)}
	}
	for _, c := range []struct {
		name string
		ops  []format.Op
		want [][3]int // tick, health, state
	}{
		{"hit in the preparation", append(state(-1, 125, 125, 0), set(300, format.PropHealth, 86), set(1200, format.PropHealth, 40)), [][3]int{{0, 125, 0}, {300, 86, 0}}},
		{"hit, then healed", append(state(-1, 110, 110, 0), set(300, format.PropHealth, 70), set(500, format.PropHealth, 110)), [][3]int{{0, 110, 0}, {300, 70, 0}, {500, 110, 0}}},
		{"reset to a smaller maximum", append(state(-1, 125, 125, 0), state(950, 110, 110, 0)...), nil},
		{"reset through 0", append(append(state(-1, 60, 110, 0), set(940, format.PropHealth, 0), set(940, format.PropPlayerLifeState, format.LifeWounded)), state(945, 110, 110, 0)...), nil},
		{"leftover boost", append(state(-1, 111, 100, 1), set(950, format.PropHealth, 100)), nil},
		{"hit in the action phase", append(state(-1, 125, 125, 0), set(1200, format.PropHealth, 86)), nil},
	} {
		var got [][3]int
		for _, s := range format.PrepLife(c.ops, life, start) {
			got = append(got, [3]int{s.Tick, s.Health, s.State})
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
