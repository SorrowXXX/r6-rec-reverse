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
	if s.lv[p+5] != structLevel {
		t.Fatalf("S byte level %v, want structure (H-492)", s.lv[p+5])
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

// playerPoseUpdateV4 is a player update of mask 0x08: a one-layer pose with
// one node [hash][hash][entity uid][u32 0][pos w=1][quat][FF slot][A][B].
func playerPoseUpdateV4() []byte {
	b := binary.LittleEndian.AppendUint32(nil, archWordUpdateV4)
	b = append(b, 0x08)
	b = append(b, 1, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1)
	b = binary.LittleEndian.AppendUint32(b, 0x092BA12D)
	b = binary.LittleEndian.AppendUint32(b, 0x092BA12D)
	b = binary.LittleEndian.AppendUint64(b, 0xF001B8EF)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = putF32s(b, 0.2, -0.3, 0.1, 1)
	b = putF32s(b, 0, 0.6, 0, 0.8)
	b = append(b, 0xFF, 0xFF, 0xFF, 0xFF)
	b = putF32s(b, 1, -1)
	return append(b, 0, 0)
}

// The pose node hashes, entity reference, position and quaternion of a
// player update are probable, as the layer key (H-613); the node
// tail constant.
func TestGEntityV4PlayerPose(t *testing.T) {
	d := playerPoseUpdateV4()
	var o out
	c := &cur{b: d, e: len(d), o: &o}
	(&scanner{}).gEntityV4(c, format.ClassPlayerV4)
	if c.bad || c.p != c.e {
		t.Fatal("player pose record not read")
	}
	lv := make([]level, len(d))
	for _, sp := range o.spans {
		for i := sp.a; i < sp.z; i++ {
			lv[i] = sp.l
		}
	}
	node := 5 + 12
	for _, tc := range []struct {
		off  int
		want level
	}{
		{5, levelProbable},          // layer count
		{6, levelProbable},          // layer X: layer key (H-613)
		{16, levelProbable},         // node count
		{node, levelProbable},       // node hash
		{node + 15, levelProbable},  // entity uid
		{node + 16, levelConstant},  // u32 0 (H-492)
		{node + 20, levelProbable},  // position
		{node + 51, levelProbable},  // quaternion
		{node + 52, levelConstant},  // slot: first node of its class (H-603)
		{node + 56, levelProbable},  // weight A (1)
		{len(d) - 1, levelConstant}, // F2 repeats F1 (H-492)
	} {
		if lv[tc.off] != tc.want {
			t.Fatalf("byte %d level %v, want %v", tc.off, lv[tc.off], tc.want)
		}
	}
}

// Shuffled player pose records are not read.
func TestContainerViewV4PlayerShuffle(t *testing.T) {
	c := &rec.Container{
		RegistryRows: []rec.RegistryRow{{Key: 1, Kind: secEntityV4, Payload: spawnV4(format.ClassPlayerV4)}},
		Blocks:       []rec.Block{{Streams: []rec.Stream{{Kind: secEntityV4, Key: 1}}}},
	}
	for i := 0; i < 20; i++ {
		c.Blocks[0].Streams[0].Records = append(c.Blocks[0].Streams[0].Records, rec.Record{Frame: uint32(i), Data: playerPoseUpdateV4()})
	}
	if st := scanV4(t, c, false).stats[secName(secEntityV4)]; st.EntriesOK != 20 {
		t.Fatalf("player records read: %d of %d", st.EntriesOK, st.Entries)
	}
	if st := scanV4(t, c, true).stats[secName(secEntityV4)]; st.EntriesOK > 1 {
		t.Fatalf("shuffled player records read: %d of %d", st.EntriesOK, st.Entries)
	}
}

// The event list of a player update: count probable, dt decoded, patches
// probable, the FF FF FF marker and the zero bytes constant.
func TestGEntityV4PlayerEvent(t *testing.T) {
	d := binary.LittleEndian.AppendUint32(nil, archWordUpdateV4)
	d = append(d, 0x28, 1)
	d = putF32s(d, 0.0186)
	d = append(d, 0xFF, 0xFF, 0xFF, 2, 0, 0x50, 0x58, 0xFF, 0x00, 0)
	d = append(d, playerPoseUpdateV4()[5:]...)
	var o out
	c := &cur{b: d, e: len(d), o: &o}
	(&scanner{}).gEntityV4(c, format.ClassPlayerV4)
	if c.bad || c.p != c.e {
		t.Fatal("player 0x28 record not read")
	}
	lv := make([]level, len(d))
	for _, sp := range o.spans {
		for i := sp.a; i < sp.z; i++ {
			lv[i] = sp.l
		}
	}
	for _, tc := range []struct {
		off  int
		want level
	}{{5, levelProbable}, {6, levelDecoded}, {10, levelConstant}, {13, levelProbable}, {14, levelConstant}, {15, levelProbable}, {18, levelProbable}, {19, levelConstant}} {
		if lv[tc.off] != tc.want {
			t.Fatalf("byte %d level %v, want %v", tc.off, lv[tc.off], tc.want)
		}
	}
}

// A node weight outside [0, 1] and other than -1 stays framed.
func TestGEntityV4PlayerWeightGate(t *testing.T) {
	d := playerPoseUpdateV4()
	a := 5 + 12 + 56
	binary.LittleEndian.PutUint32(d[a:], math.Float32bits(2))
	var o out
	c := &cur{b: d, e: len(d), o: &o}
	(&scanner{}).gEntityV4(c, format.ClassPlayerV4)
	if c.bad || c.p != c.e {
		t.Fatal("record not read")
	}
	for _, sp := range o.spans {
		if sp.a <= a && a < sp.z {
			t.Fatalf("weight 2 marked %v", sp.l)
		}
		if sp.a <= a+4 && a+4 < sp.z && sp.l != levelProbable {
			t.Fatalf("weight B marked %v", sp.l)
		}
	}
}

// H-492: the [a][b] presence flags of a player head (A form) are structure;
// the facing quaternion stays probable.
func TestPlayerHeadFlagsV4(t *testing.T) {
	d := binary.LittleEndian.AppendUint32(nil, archWordUpdateV4)
	d = append(d, 0x40, 0x00, 0x00) // mask 0x40, a = 0, b = 0
	d = putF32s(d, 0, 0, 0.6, 0.8)  // facing
	d = putF32s(d, 1, 0.5)          // f1, f2
	d = append(d, 0, 0)             // u16
	d = putF32s(d, 0)               // trailer f32
	d = append(d, 0, 0, 0, 0, 0)    // trailer u32, u8
	var o out
	c := &cur{b: d, e: len(d), o: &o}
	(&scanner{}).gEntityV4(c, format.ClassPlayerV4)
	if c.bad || c.p != c.e {
		t.Fatal("head record not read")
	}
	lv := spanLevels(len(d), &o)
	if lv[5] != structLevel || lv[6] != structLevel {
		t.Errorf("flag levels %v %v", lv[5], lv[6])
	}
	if lv[7] != levelProbable {
		t.Errorf("quaternion level %v", lv[7])
	}
}
