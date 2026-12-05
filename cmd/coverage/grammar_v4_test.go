package main

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

func putF32s(b []byte, vs ...float32) []byte {
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	return b
}

// spawnV4 builds a V4 registry baseline (format.DecodeSpawnV4 layout) whose
// last component is class.
func spawnV4(class uint32) []byte {
	b := binary.LittleEndian.AppendUint32(nil, 0xFE857361)
	b = binary.LittleEndian.AppendUint64(b, 0xF0010042) // uid
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, 7) // serial
	b = putF32s(b, 1, 2, 3, 1)                 // pos
	b = putF32s(b, 0, 0, 0, 1)                 // quat
	b = binary.LittleEndian.AppendUint32(b, 1) // flags
	b = binary.LittleEndian.AppendUint64(b, 0) // parent
	b = binary.LittleEndian.AppendUint32(b, 0) // n1
	b = binary.LittleEndian.AppendUint32(b, 1) // n2
	return binary.LittleEndian.AppendUint32(b, class)
}

// transformUpdateV4 is a transform-only V4 update: [archetype][M 0x80][S 3][pos][quat].
func transformUpdateV4() []byte {
	b := binary.LittleEndian.AppendUint32(nil, archWordUpdateV4)
	b = append(b, 0x80, 0x03)
	b = putF32s(b, 4, 5, 6, 0)
	return putF32s(b, 0, 0.6, 0, 0.8)
}

// polylineUpdateV4 is a polyline-class update [archetype][M 0x40][u32 1][16 B].
func polylineUpdateV4() []byte {
	b := binary.LittleEndian.AppendUint32(nil, archWordUpdateV4)
	b = append(b, 0x40)
	b = binary.LittleEndian.AppendUint32(b, 1)
	return putF32s(b, 1, 2, 3, 4)
}

func v4EntityContainer() *rec.Container {
	return &rec.Container{
		RegistryRows: []rec.RegistryRow{
			{Key: 1, Kind: secEntityV4, Payload: spawnV4(format.ClassMapObjectV4)},
			{Key: 2, Kind: secEntityV4, Payload: spawnV4(format.ClassPolylineV4)},
		},
		Blocks: []rec.Block{{Streams: []rec.Stream{
			{Kind: secEntityV4, Key: 1, Records: []rec.Record{
				{Frame: 0, Data: nil}, // container placeholder
				{Frame: 1, Data: transformUpdateV4()},
				{Frame: 2, Data: binary.LittleEndian.AppendUint32(nil, archWordDestroyV4)},
			}},
			{Kind: secEntityV4, Key: 2, Records: []rec.Record{{Frame: 0, Data: nil}, {Frame: 1, Data: polylineUpdateV4()}}},
		}}},
	}
}

func scanV4(t *testing.T, c *rec.Container, shuffle bool) *scanner {
	t.Helper()
	view, kinds, classes := containerView(c)
	s := newScanner(view)
	s.preludeKinds, s.maxPrelude, s.secClasses = kinds, len(kinds), classes
	s.shuffle = shuffle
	s.run()
	if !s.framed {
		t.Fatal("view does not follow the prelude + sections model")
	}
	return s
}

// Each V4 entity stream is its own section, read with its baseline's class:
// the polyline 0x40 group only frames under ClassPolylineV4.
func TestContainerViewV4EntityStreams(t *testing.T) {
	s := scanV4(t, v4EntityContainer(), false)
	if len(s.secs) != 2 || s.secs[0].hash != secEntityV4 || s.secs[1].hash != secEntityV4 {
		t.Fatalf("secs = %+v", s.secs)
	}
	if len(s.secClasses) != 2 || s.secClasses[0] != format.ClassMapObjectV4 || s.secClasses[1] != format.ClassPolylineV4 {
		t.Fatalf("secClasses = %x", s.secClasses)
	}
	st := s.stats[secName(secEntityV4)]
	if st == nil || st.Entries != 3 || st.EntriesOK != 3 {
		t.Fatalf("entity stats = %+v, want 3/3 exact", st)
	}
	if pst := s.stats["prelude blocks"]; pst.EntriesOK != 2 {
		t.Fatalf("prelude blocks = %+v, want both spawns read", pst)
	}
	// Transform update: archetype + mask + position + quaternion probable.
	en := s.secs[0].entries[0]
	p := en[0] + 12
	for i := p; i < p+5; i++ {
		if s.lv[i] != levelProbable {
			t.Fatalf("archetype/mask byte %d level %v", i-p, s.lv[i])
		}
	}
	if s.lv[p+5] != levelFramed {
		t.Fatalf("S byte level %v, want framed", s.lv[p+5])
	}
	for i := p + 6; i < p+38; i++ {
		if s.lv[i] != levelProbable {
			t.Fatalf("transform byte %d level %v, want probable", i-p, s.lv[i])
		}
	}
	// Polyline body: framed only.
	q := s.secs[1].entries[0][0] + 12
	if s.lv[q+5] != levelFramed || s.lv[q+12] != levelFramed {
		t.Fatalf("polyline body levels %v %v, want framed", s.lv[q+5], s.lv[q+12])
	}
}

// The same polyline record under the wrong class is not read.
func TestGEntityV4ClassMatters(t *testing.T) {
	d := polylineUpdateV4()
	for _, tc := range []struct {
		cls  uint32
		want bool
	}{{format.ClassPolylineV4, true}, {format.ClassPlayerV4, false}} {
		var o out
		c := &cur{b: d, p: 0, e: len(d), o: &o}
		(&scanner{}).gEntityV4(c, tc.cls)
		if got := !c.bad && c.p == c.e; got != tc.want {
			t.Fatalf("class %08X: read = %v, want %v", tc.cls, got, tc.want)
		}
	}
}

// A record that frames but carries a wrong archetype word, a non-unit
// quaternion or a non-zero position w is not marked probable.
func TestGEntityV4Gates(t *testing.T) {
	d := transformUpdateV4()
	d[1] = 0x00 // archetype word 0xFE850060
	var o out
	c := &cur{b: d, e: len(d), o: &o}
	(&scanner{}).gEntityV4(c, format.ClassMapObjectV4)
	if !c.bad {
		t.Fatal("wrong archetype word accepted")
	}

	d = transformUpdateV4()
	copy(d[18:22], []byte{0, 0, 0x80, 0x3F}) // pos w = 1
	copy(d[22:26], []byte{0, 0, 0x80, 0x3F}) // quat x = 1 -> norm 2
	o.reset()
	c = &cur{b: d, e: len(d), o: &o}
	(&scanner{}).gEntityV4(c, format.ClassMapObjectV4)
	if c.bad || c.p != c.e {
		t.Fatal("framed record rejected")
	}
	for _, sp := range o.spans {
		if sp.z > 6 {
			t.Fatalf("span %+v marked past the mask", sp)
		}
	}
}

// Shuffled payloads are not read by the V4 entity grammar.
func TestContainerViewV4ShuffleControl(t *testing.T) {
	c := v4EntityContainer()
	for i := 0; i < 20; i++ {
		c.Blocks[0].Streams[0].Records = append(c.Blocks[0].Streams[0].Records, rec.Record{Frame: uint32(3 + i), Data: transformUpdateV4()})
	}
	s := scanV4(t, c, true)
	st := s.stats[secName(secEntityV4)]
	if st.EntriesOK > 1 {
		t.Fatalf("shuffled entity records read: %d of %d", st.EntriesOK, st.Entries)
	}
}
