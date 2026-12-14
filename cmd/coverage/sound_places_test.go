package main

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

const (
	testPawn   = uint64(0xF000000000000001)
	testWeapon = uint64(0xF000000000000002)
)

// testSoundWorld is a pawn standing at (10, 20, 3), facing +Y, his weapon in
// hand, aiming along +Y. One update is 8 ticks.
func testSoundWorld() *soundWorld {
	id := [4]float32{0, 0, 0, 1}
	return &soundWorld{
		step:    8,
		spawns:  map[uint64]*format.EntitySpawn{testPawn: {Class: format.ClassPlayer}, testWeapon: {Class: format.ClassWeapon}},
		players: []uint64{testPawn}, weapons: []uint64{testWeapon}, isPawn: map[uint64]bool{testPawn: true},
		pos:    map[uint64]track[vec3]{testPawn: {{0, vec3{10, 20, 3}}}},
		quat:   map[uint64]track[[4]float32]{testPawn: {{0, id}}},
		axis:   map[uint64]track[vec3]{testPawn: {{0, vec3{0, 1, 0}}}},
		aim:    map[uint64]track[vec3]{testPawn: {{0, vec3{0, 1, 0}}}},
		state:  map[uint64]track[bodyState]{testPawn: {{0, bodyState{}}}},
		hands:  map[uint64]track[uint32]{testPawn: {{0, 1}}},
		mounts: map[uint64]track[mount]{testWeapon: {{0, mount{testPawn, 1}}}},
	}
}

// soundBytes writes records of 60 bytes: a List 0 start (carrier +40, category
// +48) or a vector at +8.
func soundBytes(recs ...func(b []byte)) []byte {
	b := make([]byte, 60*len(recs))
	for i, f := range recs {
		f(b[60*i:])
	}
	return b
}

func start(carrier uint64, category uint32) func([]byte) {
	return func(b []byte) {
		binary.LittleEndian.PutUint64(b[40:], carrier)
		binary.LittleEndian.PutUint32(b[48:], category)
	}
}

func at8(x, y, z float32) func([]byte) {
	return func(b []byte) {
		for i, v := range []float32{x, y, z} {
			binary.LittleEndian.PutUint32(b[8+4*i:], math.Float32bits(v))
		}
	}
}

func TestPlacePooledWeapon(t *testing.T) {
	const tick = 100
	group := func(g soundGroup) []*soundGroup { g.tick = tick; return []*soundGroup{&g} }
	hand := at8(10.09, 20.17, 4.15) // in-hand anchor of a standing pawn
	for _, c := range []struct {
		name     string
		b        []byte
		switches []uint32
		world    func(*soundWorld)
		pos, dir soundRule
	}{
		{"aim", soundBytes(start(testWeapon, 1), hand, at8(0.1, 0.99, 0.05)), nil, nil, soundWeapon, soundAim},
		{"aim off by 20 degrees", soundBytes(start(testWeapon, 1), hand, at8(0.34, 0.94, 0.05)), nil, nil, soundWeapon, soundNone},
		{"flat heading", soundBytes(start(testWeapon, 1), hand, at8(0, 1, 0)), nil, nil, soundWeapon, soundHeading},
		{"one metre away", soundBytes(start(testWeapon, 1), at8(11.09, 20.17, 4.15), at8(0, 1, 0)), nil, nil, soundNone, soundNone},
		{"stowed weapon", soundBytes(start(testWeapon, 1), at8(10.07, 20.01, 4.03), at8(0, 0.99, 0.05)), nil,
			func(w *soundWorld) { w.mounts[testWeapon][0].v.slot = 2 }, soundWeapon, soundNone},
		{"reloading", soundBytes(start(testWeapon, 1), hand, at8(0, 0.99, 0.05)), nil,
			func(w *soundWorld) { w.hands[testPawn][0].v = 2 }, soundWeapon, soundNone},
		{"reload ended 4 updates ago", soundBytes(start(testWeapon, 1), hand, at8(0, 0.99, 0.05)), nil,
			func(w *soundWorld) { w.hands[testPawn] = track[uint32]{{0, 2}, {tick - 32, 1}} }, soundWeapon, soundNone},
		{"dead pawn", soundBytes(start(testWeapon, 1), hand, at8(0, 1, 0)), nil,
			func(w *soundWorld) { w.state[testPawn][0].v.loco = 6 }, soundNone, soundNone},
		{"body", soundBytes(start(testPawn, 4), at8(9.96, 19.78, 3.87), at8(0, 1, 0)), nil, nil, soundBody, soundHeading},
		{"body, no aim", soundBytes(start(testPawn, 4), at8(9.96, 19.78, 3.87), at8(0, 0.99, 0.05)), nil, nil, soundBody, soundNone},
		{"surface sound", soundBytes(start(0, 0), at8(9.96, 19.78, 3.87), at8(0, 1, 0)), []uint32{switchSurface}, nil, soundNone, soundNone},
		{"effect", soundBytes(start(0, 10), at8(50, 50, 1), at8(0, 1, 0)), nil,
			func(w *soundWorld) { w.effects = track[vec3]{{tick - 200, vec3{50, 50, 1.2}}} }, soundEffect, soundNone},
		{"effect too old", soundBytes(start(0, 10), at8(50, 50, 1), at8(0, 1, 0)), nil,
			func(w *soundWorld) { w.effects = track[vec3]{{tick - 240, vec3{50, 50, 1.2}}} }, soundNone, soundNone},
	} {
		w := testSoundWorld()
		if c.world != nil {
			c.world(w)
		}
		s := &scanner{b: c.b, places: &soundPlaces{pos: map[int]soundRule{}, dir: map[int]soundRule{}}}
		s.placePooled(w, group(soundGroup{starts: []int{0}, pos: 60, dir: 120, switches: c.switches}))
		if got := s.places.pos[60]; got != c.pos {
			t.Errorf("%s: position rule %d, want %d", c.name, got, c.pos)
		}
		if got := s.places.dir[120]; got != c.dir {
			t.Errorf("%s: direction rule %d, want %d", c.name, got, c.dir)
		}
	}
}

func TestPlacePooledRecycled(t *testing.T) {
	// A body parameter on the object ends its link to the weapon.
	s := &scanner{b: soundBytes(start(testWeapon, 1), at8(10.09, 20.17, 4.15), at8(9.96, 19.78, 3.87)),
		places: &soundPlaces{pos: map[int]soundRule{}, dir: map[int]soundRule{}}}
	s.placePooled(testSoundWorld(), []*soundGroup{
		{tick: 100, starts: []int{0}, pos: 60, dir: -1},
		{tick: 108, pos: 120, dir: -1, params: []uint32{0xA644FE30}},
	})
	if s.places.pos[60] != soundWeapon || s.places.pos[120] != soundBody {
		t.Errorf("rules = %v, want weapon then body", s.places.pos)
	}
}

func TestWeaponMount(t *testing.T) {
	isPawn := map[uint64]bool{testPawn: true}
	pay := make([]byte, 60)
	pay[4] = 0x40
	binary.LittleEndian.PutUint64(pay[9:], testPawn)
	binary.LittleEndian.PutUint64(pay[17:], testWeapon)
	binary.LittleEndian.PutUint32(pay[25:], 0x8E904DC4)
	if m, ok := weaponMount(pay, testWeapon, isPawn); !ok || m != (mount{testPawn, 3}) {
		t.Errorf("mount = %v %v, want slot 3 of the pawn", m, ok)
	}
	if _, ok := weaponMount(pay, testWeapon+1, isPawn); ok {
		t.Error("mount read for another weapon")
	}
	pay[4] = 0
	if _, ok := weaponMount(pay, testWeapon, isPawn); ok {
		t.Error("mount read without its group flag")
	}
}

func TestBetween(t *testing.T) {
	l := track[vec3]{{10, vec3{0, 0, 0}}, {20, vec3{1, 0, 0}}, {200, vec3{5, 0, 0}}}
	for _, c := range []struct {
		tick int
		x    float64
	}{{0, 0}, {15, 0.5}, {20, 1}, {100, 1}, {300, 5}} {
		if v, ok := between(l, c.tick); !ok || math.Abs(v[0]-c.x) > 1e-9 {
			t.Errorf("between(%d) = %v, want %v", c.tick, v[0], c.x)
		}
	}
}
