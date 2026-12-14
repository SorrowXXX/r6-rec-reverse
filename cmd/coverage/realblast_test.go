package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// realBlastPayload builds a RealBlast update with one group per entry of
// holes; each group carries that many 40-byte holes.
func realBlastPayload(holes ...int) []byte {
	var b bytes.Buffer
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], 0xFE857360)
	b.Write(tmp[:])
	b.WriteByte(0)
	binary.LittleEndian.PutUint32(tmp[:], uint32(len(holes)))
	b.Write(tmp[:])
	for _, n := range holes {
		var grp [101]byte
		grp[0] = 1
		binary.LittleEndian.PutUint64(grp[49:57], 0x001234567890)
		for i, v := range [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1} {
			binary.LittleEndian.PutUint32(grp[65+i*4:], math.Float32bits(v))
		}
		b.Write(grp[:])
		b.Write(make([]byte, 4))
		binary.LittleEndian.PutUint32(tmp[:], uint32(n))
		b.Write(tmp[:])
		for k := 0; k < n; k++ {
			var hole [40]byte
			for i, v := range []float32{1.5, 2.0, 1.0, 1.0, 1.0} {
				binary.LittleEndian.PutUint32(hole[i*4:], math.Float32bits(v))
			}
			binary.LittleEndian.PutUint32(hole[36:], math.Float32bits(0.5))
			b.Write(hole[:])
		}
	}
	return b.Bytes()
}

// TestMarkRealBlastGroups checks that every group is walked once, including a
// group with no hole, and that the hole bytes are scored decoded.
func TestMarkRealBlastGroups(t *testing.T) {
	for _, holes := range [][]int{{1}, {0, 1}, {2, 0, 3}, {1, 1}} {
		pay := realBlastPayload(holes...)
		c := &cur{b: pay, e: len(pay), o: &out{}}
		if !markRealBlast(c, 0, len(pay)) {
			t.Fatalf("holes %v: not read", holes)
		}
		if c.p != len(pay) {
			t.Fatalf("holes %v: stopped at %d of %d", holes, c.p, len(pay))
		}
		want := 0
		for _, n := range holes {
			want += 2 + 2*n
		}
		if len(c.o.spans) != want {
			t.Fatalf("holes %v: %d spans, want %d", holes, len(c.o.spans), want)
		}
		for _, sp := range c.o.spans {
			if sp.l != levelDecoded {
				t.Fatalf("holes %v: span %d..%d at level %v, want decoded", holes, sp.a, sp.z, sp.l)
			}
		}
	}
	// A wrong hole count must not be accepted.
	pay := realBlastPayload(1, 1)
	c := &cur{b: pay[:len(pay)-40], e: len(pay) - 40, o: &out{}}
	if markRealBlast(c, 0, len(pay)-40) {
		t.Fatal("truncated update accepted")
	}
}
