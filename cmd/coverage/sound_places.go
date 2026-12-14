package main

import (
	"encoding/binary"
	"math"
	"sort"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Where a sound is and where it points (SoundChannel List 1 `+8` position and
// List 2 `+8` direction). A pre-pass reads the other channels and keeps the
// records that agree with them, one record at a time:
//
//   - a pooled sound object sits on the weapon or on the body of a player, at a
//     fixed offset of his pawn for each posture and weapon slot (H-1820..1822),
//     or on an effect of the FXChannel (H-1823);
//   - its direction is the heading of the body (H-1825) or, for a weapon in hand
//     that is ready to fire, the aim (H-1826, H-1827);
//   - the sound of a free entity is at the entity, with its axis (H-1834, H-1835).
//
// The others stay probable, the direction of a map object included: that it
// points to the listener (H-1831) was rejected on Y11S4. The time unit is the update: the median gap between
// two SoundChannel entries. Ticks per second change from one season to the next.
type soundPlaces struct {
	pos, dir map[int]soundRule // record offset -> rule that proves it
}

type soundRule uint8

const (
	soundNone       soundRule = iota
	soundWeapon               // H-1820
	soundBody                 // H-1821
	soundWeaponFree           // H-1822
	soundEffect               // H-1823
	soundHeading              // H-1825
	soundAim                  // H-1826
	soundAimFree              // H-1827
	soundEntity               // H-1834
	soundEntityAxis           // H-1835
)

const (
	soundAnchorDist = 0.5 // m, weapon and body anchors
	soundPointDist  = 0.3 // m, effects and entities
	soundAxisDeg    = 3   // body heading, entity axis
	soundAimDeg     = 10
	soundLerpGap    = 60 // ticks between two samples that can be interpolated
)

// Switch and parameters that tell what a pooled object is.
const switchSurface = 0x5AE9D507

var (
	soundBodyParams   = map[uint32]bool{0xA644FE30: true, 0x1F68B577: true, 0x51E1C244: true}
	soundWeaponParams = map[uint32]bool{0x475BB68B: true, 0x1C53D90C: true, 0xB1EE8E2C: true, 0x33502672: true, 0xF634093A: true}
)

// weaponSlots are the attachment points of a weapon on its player: 1 in hand,
// 2 to 6 stowed (H-1837, H-1838).
var weaponSlots = map[uint32]int{
	0x02325860: 1, 0x6FA387E3: 2, 0x8E904DC4: 3, 0xFB24C4BB: 4, 0x88BE4F87: 5, 0x41712CC8: 6,
}

type vec3 [3]float64

func (a vec3) sub(b vec3) vec3    { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec3) add(b vec3) vec3    { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec3) dot(b vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec3) norm() float64      { return math.Sqrt(a.dot(a)) }

func lerp3(a, b vec3, f float64) vec3 {
	return vec3{a[0] + f*(b[0]-a[0]), a[1] + f*(b[1]-a[1]), a[2] + f*(b[2]-a[2])}
}

// degrees is the angle between two vectors, 180 when one of them is zero.
func degrees(a, b vec3) float64 {
	n := a.norm() * b.norm()
	if n == 0 || math.IsNaN(n) {
		return 180
	}
	return math.Acos(math.Max(-1, math.Min(1, a.dot(b)/n))) * 180 / math.Pi
}

// rotate turns v by the unit quaternion q (x, y, z, w).
func rotate(q [4]float32, v vec3) vec3 {
	x, y, z, w := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	c := vec3{y*v[2] - z*v[1], z*v[0] - x*v[2], x*v[1] - y*v[0]}
	d := vec3{y*c[2] - z*c[1], z*c[0] - x*c[2], x*c[1] - y*c[0]}
	return vec3{v[0] + 2*(w*c[0]+d[0]), v[1] + 2*(w*c[1]+d[1]), v[2] + 2*(w*c[2]+d[2])}
}

// timed is a value written at a tick; a track keeps them in order.
type timed[T any] struct {
	tick int
	v    T
}
type track[T any] []timed[T]

// last is the index of the last value written at or before tick, -1 if none.
func (l track[T]) last(tick int) int {
	return sort.Search(len(l), func(i int) bool { return l[i].tick > tick }) - 1
}

func (l track[T]) at(tick int) (v T, ok bool) {
	if i := l.last(tick); i >= 0 {
		return l[i].v, true
	}
	return v, false
}

// between interpolates a vector track; before the first value it gives it.
func between(l track[vec3], tick int) (vec3, bool) {
	if len(l) == 0 {
		return vec3{}, false
	}
	i := l.last(tick)
	if i < 0 {
		return l[0].v, true
	}
	if i+1 < len(l) {
		if gap := l[i+1].tick - l[i].tick; gap > 0 && gap <= soundLerpGap {
			return lerp3(l[i].v, l[i+1].v, float64(tick-l[i].tick)/float64(gap)), true
		}
	}
	return l[i].v, true
}

type mount struct {
	player uint64
	slot   int
}

type bodyState struct{ loco, stance, gait int }

// soundWorld is what the other channels say of the pawns and the entities.
type soundWorld struct {
	step    int // one update, in ticks
	spawns  map[uint64]*format.EntitySpawn
	players []uint64
	weapons []uint64
	isPawn  map[uint64]bool
	pos     map[uint64]track[vec3]
	quat    map[uint64]track[[4]float32]
	axis    map[uint64]track[vec3] // +Y of quat
	aim     map[uint64]track[vec3]
	state   map[uint64]track[bodyState]
	hands   map[uint64]track[uint32] // player block +0x070
	mounts  map[uint64]track[mount]
	effects track[vec3]
}

// anchors are the offsets (right, forward, up) in metres from the pawn to a
// sound, by posture and weapon slot; 0 is the body.
var anchors = map[[2]int]map[int]vec3{
	{0, 0}:   {0: {-0.04, -0.22, 0.87}, 1: {0.09, 0.17, 1.15}, 2: {0.07, 0.01, 1.03}, 3: {0.18, -0.24, 0.77}, 4: {0.08, 0.06, 1.05}, 5: {0.17, -0.22, 0.75}},
	{0, 1}:   {0: {-0.04, -0.37, 0.53}, 1: {0.09, 0.07, 0.78}, 2: {0.07, -0.10, 0.70}, 3: {0.18, -0.35, 0.45}, 4: {0.08, 0, 0.70}, 5: {0.17, -0.35, 0.45}},
	{0, 2}:   {0: {-0.06, -0.30, 0.34}, 1: {0.08, 0.19, 0.34}},
	{12, -1}: {0: {-0.06, -0.52, 0.61}, 1: {0.06, -0.16, 0.56}, 2: {0.05, -0.33, 0.62}, 3: {0.15, -0.56, 0.51}},
	{4, -1}:  {0: {-0.02, -0.38, 0.56}, 1: {0.08, 0.14, 0.80}},
}

func anchorKey(st bodyState) [2]int {
	if st.loco == 0 {
		return [2]int{0, st.stance}
	}
	return [2]int{st.loco, -1}
}

// anchor is where a sound of the player is expected: slot 0 for his body.
func (w *soundWorld) anchor(player uint64, slot, tick int) (vec3, bool) {
	st, ok := w.state[player].at(tick)
	if !ok {
		return vec3{}, false
	}
	off, ok := anchors[anchorKey(st)][slot]
	if !ok {
		return vec3{}, false
	}
	p, ok := between(w.pos[player], tick-w.step/4)
	q, ok2 := w.quat[player].at(tick)
	if !ok || !ok2 {
		return vec3{}, false
	}
	return p.add(rotate(q, off)), true
}

// weaponDist is the distance from p to the place of the weapon on its player.
func (w *soundWorld) weaponDist(weapon uint64, p vec3, tick int) (uint64, float64) {
	m, ok := w.mounts[weapon].at(tick)
	if !ok || m.slot == 0 {
		return 0, math.Inf(1)
	}
	a, ok := w.anchor(m.player, m.slot, tick)
	if !ok {
		return 0, math.Inf(1)
	}
	return m.player, p.sub(a).norm()
}

func (w *soundWorld) nearestWeapon(p vec3, tick int) (player, weapon uint64) {
	best := soundAnchorDist
	for _, x := range w.weapons {
		if s := w.spawns[x]; s.Removed && s.EndTick < tick {
			continue
		}
		if pl, d := w.weaponDist(x, p, tick); d < best {
			player, weapon, best = pl, x, d
		}
	}
	return player, weapon
}

func (w *soundWorld) nearestBody(p vec3, tick int) uint64 {
	best, player := soundAnchorDist, uint64(0)
	for _, pl := range w.players {
		if a, ok := w.anchor(pl, 0, tick); ok {
			if d := p.sub(a).norm(); d < best {
				player, best = pl, d
			}
		}
	}
	return player
}

func (w *soundWorld) nearEffect(p vec3, tick int) bool {
	lo, hi := tick-28*w.step, tick+3*w.step
	for i := w.effects.last(lo - 1); i < len(w.effects); i++ {
		if i < 0 {
			continue
		}
		if w.effects[i].tick > hi {
			return false
		}
		if w.effects[i].tick >= lo && p.sub(w.effects[i].v).norm() < soundPointDist {
			return true
		}
	}
	return false
}

// along reports whether v is within deg of the direction track, one update
// early or late. flat compares the headings only.
func (w *soundWorld) along(l track[vec3], v vec3, tick int, deg float64, flat bool) bool {
	for k := -4; k <= 4; k++ {
		d, ok := between(l, tick+k*w.step/4)
		if !ok {
			return false
		}
		if flat {
			d[2] = 0
		}
		if degrees(v, d) < deg {
			return true
		}
	}
	return false
}

// ready reports whether the player holds his weapon ready to fire, now and for
// the last eight updates: on foot, not sprinting, hands at rest, firing or
// working the action (H-1726).
func (w *soundWorld) ready(player uint64, tick int) bool {
	for k := 0; k <= 8; k++ {
		t := tick - k*w.step
		st, ok := w.state[player].at(t)
		h, ok2 := w.hands[player].at(t)
		if !ok || !ok2 || st.loco != 0 || st.gait == 4 || h != 1 && h != 3 && h != 9 {
			return false
		}
	}
	return true
}

// weaponMount reads the place of a weapon on a player in an update of the
// weapon: [u64 player][u64 weapon][4 x u32], the first one the slot (H-1837).
func weaponMount(pay []byte, ref uint64, isPawn map[uint64]bool) (mount, bool) {
	le := binary.LittleEndian
	if len(pay) < 40 || pay[4]&0x40 == 0 {
		return mount{}, false
	}
	for k := 5; k <= 80 && k+32 <= len(pay); k++ {
		if le.Uint64(pay[k+8:]) == ref && isPawn[le.Uint64(pay[k:])] {
			return mount{le.Uint64(pay[k:]), weaponSlots[le.Uint32(pay[k+16:])]}, true
		}
	}
	return mount{}, false
}

func (s *scanner) soundWorld(f *format.File) *soundWorld {
	w := &soundWorld{
		step: s.soundStep(), spawns: map[uint64]*format.EntitySpawn{}, isPawn: map[uint64]bool{},
		pos: map[uint64]track[vec3]{}, quat: map[uint64]track[[4]float32]{}, axis: map[uint64]track[vec3]{},
		aim: map[uint64]track[vec3]{}, state: map[uint64]track[bodyState]{}, hands: map[uint64]track[uint32]{},
		mounts: map[uint64]track[mount]{},
	}
	spawns := format.EntitySpawns(s.b, f)
	for i := range spawns {
		sp := &spawns[i]
		w.spawns[sp.Ref] = sp
	}
	for i := range spawns {
		sp := &spawns[i]
		if sp.Class != format.ClassPlayer || w.isPawn[sp.Ref] {
			continue
		}
		for _, c := range sp.Components {
			if c == 0xDDA8C5A6 {
				w.isPawn[sp.Ref] = true
				w.players = append(w.players, sp.Ref)
				break
			}
		}
	}
	for ref, l := range format.EntityMovement(s.b, f, nil) {
		for _, m := range l {
			if m.HasPos {
				w.pos[ref] = append(w.pos[ref], timed[vec3]{m.Tick, vec3{float64(m.Pos[0]), float64(m.Pos[1]), float64(m.Pos[2])}})
			}
			if m.HasQuat {
				w.quat[ref] = append(w.quat[ref], timed[[4]float32]{m.Tick, m.Quat})
				w.axis[ref] = append(w.axis[ref], timed[vec3]{m.Tick, rotate(m.Quat, vec3{0, 1, 0})})
			}
			if m.HasAim {
				w.aim[ref] = append(w.aim[ref], timed[vec3]{m.Tick, rotate(m.Aim.Quat, vec3{0, 1, 0})})
			}
		}
	}
	for ref, l := range format.PlayerMovement(s.b, f) {
		for _, m := range l {
			if m.HasPosture {
				w.state[ref] = append(w.state[ref], timed[bodyState]{m.Tick, bodyState{int(m.Posture.Loco), int(m.Posture.Stance), int(m.Posture.Gait)}})
			}
		}
	}
	format.WalkEntities(s.b, f, func(e format.EntityRecord) {
		sp := w.spawns[e.Ref]
		if e.Kind != 0x60 || sp == nil {
			return
		}
		if w.isPawn[e.Ref] {
			if b, _, ok := format.DetectAnimBlob(e.Payload); ok && len(b) >= 0x78 {
				w.hands[e.Ref] = append(w.hands[e.Ref], timed[uint32]{e.Tick, binary.LittleEndian.Uint32(b[0x74:])})
			}
			return
		}
		if sp.Class != format.ClassWeapon {
			return
		}
		if m, ok := weaponMount(e.Payload, e.Ref, w.isPawn); ok {
			if w.mounts[e.Ref] == nil {
				w.weapons = append(w.weapons, e.Ref)
			}
			w.mounts[e.Ref] = append(w.mounts[e.Ref], timed[mount]{e.Tick, m})
		}
	})
	for _, sc := range s.secs {
		if sc.hash != sec3D6A {
			continue
		}
		for _, en := range sc.entries {
			p, e := en[0]+12, en[0]+12+en[2]
			if en[2] == 0 {
				continue
			}
			if era := fxEra(s.b, p, e); era >= 0 {
				walkFX(s.b, p, e, era, func(list, a, _ int) {
					if list == 4 && binary.LittleEndian.Uint32(s.b[a+4:]) == format.VFXWorldPosHash {
						w.effects = append(w.effects, timed[vec3]{en[1], s.vec(a + 8)})
					}
				})
			}
		}
	}
	return w
}

func (s *scanner) vec(p int) vec3 {
	f := func(i int) float64 {
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(s.b[i:])))
	}
	return vec3{f(p), f(p + 4), f(p + 8)}
}

// soundStep is the median gap in ticks between two SoundChannel entries.
func (s *scanner) soundStep() int {
	var gaps []int
	prev := -1
	for _, sc := range s.secs {
		if sc.hash != secD354 {
			continue
		}
		for _, en := range sc.entries {
			if en[2] == 0 {
				continue
			}
			if prev >= 0 && en[1] > prev {
				gaps = append(gaps, en[1]-prev)
			}
			prev = en[1]
		}
	}
	if len(gaps) == 0 {
		return 0
	}
	sort.Ints(gaps)
	return gaps[len(gaps)/2]
}

// soundGroup is what one SoundChannel entry writes on one object.
type soundGroup struct {
	tick     int
	starts   []int
	pos, dir int // record offsets, -1 when absent
	switches []uint32
	params   []uint32
}

// collectSoundPlaces runs the pre-pass. The rules were checked on Y11S3 and
// Y11S4 only.
func (s *scanner) collectSoundPlaces() {
	if s.codeVer < format.CodeY11S3 {
		return
	}
	f, ok := format.Frame(s.b)
	if !ok {
		return
	}
	le := binary.LittleEndian
	groups := map[uint64][]*soundGroup{}
	var ids []uint64
	visit := func(p, e, tick int) {
		walkSound(s.b, p, e, soundEras[0], func(list, a int) {
			if list > 4 {
				return
			}
			id := le.Uint64(s.b[a:])
			l := groups[id]
			if len(l) == 0 {
				ids = append(ids, id)
			}
			if len(l) == 0 || l[len(l)-1].tick != tick {
				l = append(l, &soundGroup{tick: tick, pos: -1, dir: -1})
				groups[id] = l
			}
			g := l[len(l)-1]
			switch list {
			case 0:
				g.starts = append(g.starts, a)
			case 1:
				g.pos = a
			case 2:
				g.dir = a
			case 3:
				g.switches = append(g.switches, le.Uint32(s.b[a+8:]))
			case 4:
				g.params = append(g.params, le.Uint32(s.b[a+8:]))
			}
		})
	}
	for _, bl := range s.blocks {
		if bl.n > 0 {
			if _, ok := soundList7Era(s.b, bl.off, bl.off+bl.n, soundEras[0]); ok {
				visit(bl.off, bl.off+bl.n, -1)
			}
		}
	}
	for _, sc := range s.secs {
		if sc.hash != secD354 {
			continue
		}
		for _, en := range sc.entries {
			if en[2] > 0 {
				if _, ok := soundList7Era(s.b, en[0]+12, en[0]+12+en[2], soundEras[0]); ok {
					visit(en[0]+12, en[0]+12+en[2], en[1])
				}
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	w := s.soundWorld(f)
	if w.step == 0 {
		return
	}
	s.places = &soundPlaces{pos: map[int]soundRule{}, dir: map[int]soundRule{}}
	for _, id := range ids {
		sp := w.spawns[id]
		switch {
		case w.isPawn[id]: // decoded by the grammar (H-336)
		case sp != nil:
			if !sp.Attached {
				s.placeEntity(w, id, groups[id])
			}
		case id>>40 != 0:
			s.placePooled(w, groups[id])
		}
	}
}

// placePooled follows one pooled object. The engine recycles it: its last sound
// and its parameters tell whether it is on a weapon, a body or an effect now.
func (s *scanner) placePooled(w *soundWorld, l []*soundGroup) {
	le := binary.LittleEndian
	var weapon, player, on uint64 // linked weapon; player and weapon of the last position
	onWeapon, linked := false, false
	for _, g := range l {
		for _, a := range g.starts {
			weapon = 0
			if c := le.Uint64(s.b[a+40:]); w.spawns[c] != nil && w.spawns[c].Class == format.ClassWeapon {
				weapon = c
			}
		}
		surface, reset := false, len(g.switches) > 0
		for _, h := range g.switches {
			surface = surface || h == switchSurface
		}
		for _, h := range g.params {
			reset = reset || soundBodyParams[h]
		}
		if reset {
			weapon, onWeapon = 0, false
		}
		for _, h := range g.params {
			onWeapon = onWeapon || soundWeaponParams[h]
		}
		if g.tick < 0 {
			continue
		}
		if g.pos >= 0 {
			p := s.vec(g.pos + 8)
			player, on, linked = 0, 0, false
			switch {
			case weapon != 0:
				if pl, d := w.weaponDist(weapon, p, g.tick); d < soundAnchorDist {
					player, on, linked = pl, weapon, true
					s.places.pos[g.pos] = soundWeapon
				}
			case surface:
			case len(g.starts) > 0 && le.Uint32(s.b[g.starts[0]+48:]) == 10 && le.Uint64(s.b[g.starts[0]+40:]) == 0:
				if w.nearEffect(p, g.tick) {
					s.places.pos[g.pos] = soundEffect
				}
			case onWeapon:
				if player, on = w.nearestWeapon(p, g.tick); player != 0 {
					s.places.pos[g.pos] = soundWeaponFree
				}
			default:
				if player = w.nearestBody(p, g.tick); player != 0 {
					s.places.pos[g.pos] = soundBody
				}
			}
		}
		if g.dir < 0 || player == 0 {
			continue
		}
		v := s.vec(g.dir + 8)
		if math.Abs(v[2]) < 1e-3 {
			if w.along(w.axis[player], v, g.tick, soundAxisDeg, true) {
				s.places.dir[g.dir] = soundHeading
			}
			continue
		}
		if m, ok := w.mounts[on].at(g.tick); on == 0 || !ok || m.slot != 1 || !w.ready(player, g.tick) {
			continue
		}
		if w.along(w.aim[player], v, g.tick, soundAimDeg, false) {
			if linked {
				s.places.dir[g.dir] = soundAim
			} else {
				s.places.dir[g.dir] = soundAimFree
			}
		}
	}
}

func (s *scanner) placeEntity(w *soundWorld, id uint64, l []*soundGroup) {
	for _, g := range l {
		if g.tick < 0 {
			continue
		}
		if g.pos >= 0 {
			p := s.vec(g.pos + 8)
			for k := -1; k <= 1; k++ {
				if q, ok := between(w.pos[id], g.tick+k*w.step); ok && p.sub(q).norm() < soundPointDist {
					s.places.pos[g.pos] = soundEntity
					break
				}
			}
		}
		if g.dir >= 0 && w.along(w.axis[id], s.vec(g.dir+8), g.tick, soundAxisDeg, false) {
			s.places.dir[g.dir] = soundEntityAxis
		}
	}
}

// soundPlaceLevel is the level of a List 1 position or a List 2 direction whose
// record starts at off.
func (s *scanner) soundPlaceLevel(list, off int) level {
	if s.places == nil {
		return levelProbable
	}
	m := s.places.pos
	if list == 2 {
		m = s.places.dir
	}
	if m[off] != soundNone {
		return levelDecoded
	}
	return levelProbable
}
