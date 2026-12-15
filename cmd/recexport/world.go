package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// World tables: objects in the world, shots, holes, effects, pings, ammunition,
// posture. All of it is probable in the registry.

type vec [3]float64

func toVec(p [3]float32) vec { return vec{float64(p[0]), float64(p[1]), float64(p[2])} }

func (v vec) cells() []string {
	return []string{num(roundTo(v[0], 100)), num(roundTo(v[1], 100)), num(roundTo(v[2], 100))}
}

// place is the position, empty for the point where unused objects wait.
func (v vec) place() []string {
	if v[2] < reserveZ {
		return []string{"", "", ""}
	}
	return v.cells()
}

func (v vec) dist(w vec) float64 {
	return math.Sqrt((v[0]-w[0])*(v[0]-w[0]) + (v[1]-w[1])*(v[1]-w[1]) + (v[2]-w[2])*(v[2]-w[2]))
}

// rotate applies a quaternion (x, y, z, w).
func rotate(q [4]float32, p [3]float32) vec {
	x, y, z, w := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	a, b, c := float64(p[0]), float64(p[1]), float64(p[2])
	tx, ty, tz := 2*(y*c-z*b), 2*(z*a-x*c), 2*(x*b-y*a)
	return vec{a + w*tx + y*tz - z*ty, b + w*ty + z*tx - x*tz, c + w*tz + x*ty - y*tx}
}

// yawX is the direction of the local +X axis (the width of walls and barricades).
func yawX(q [4]float32) float64 {
	v := rotate(q, [3]float32{1, 0, 0})
	return roundTo(math.Atan2(v[1], v[0])*180/math.Pi, 10)
}

const (
	// Objects that are not in play wait at (0, 0, -100) or below. An attached
	// object has a position relative to what carries it, near (0, 0, 0).
	reserveZ = -50
	// The game writes the trace of a bullet again at every frame, with the same
	// direction, until the next one (H-1910). The same direction after a longer
	// silence is another bullet.
	sameShot = 0.1
	// The origin of a shot is at the eyes: 1.3 m from the player position
	// (median), less than 2.2 m in 99.9 % of 14 088 Y11S3 shots.
	shooterRadius = 2.5
	// The first second carries the original damage of the map.
	originalDamage = 1.0
)

// Object states.
const (
	inReserve = "reserve"
	isHeld    = "attached"
	inWorld   = "world"
	isBroken  = "broken"
)

// entity is an entity during the walk.
type entity struct {
	label   string // objects.csv, "" for the entities of the map
	uid     uint64
	class   uint32
	base    format.SpawnHeader
	free    bool // created without a parent: its positions are world positions
	held    bool
	broken  bool
	pos     vec
	hasPos  bool
	quat    [4]float32
	placed  string
	word    int
	lastRay float64    // time of the last trace
	lastDir [3]float32 // its direction
	row     []string   // last state, position included
	key     string     // state and placed of the last row written
	bin     int
	pending bool
	owner   string
	panel   string // panels.csv, for the entities of the map
	mapCam  *mapCamera
	from    float64 // creation and removal times
	to      float64
	weapon  *weaponTrack // a weapon in hand, equipment.go
	view    bool         // has a camera that a player can look through
	poses   []pose       // place and orientation over time, for a view
}

// pose is the place and orientation of an entity from time t.
type pose struct {
	t    float64
	pos  vec
	quat [4]float32
}

// poseAt returns the last pose at or before t.
func (e *entity) poseAt(t float64) (pose, bool) {
	i := sort.Search(len(e.poses), func(i int) bool { return e.poses[i].t > t })
	if i == 0 {
		return pose{}, false
	}
	return e.poses[i-1], true
}

func (e *entity) state() string {
	switch {
	case e.broken:
		return isBroken
	case e.held:
		return isHeld
	case !e.hasPos || e.pos[2] < reserveZ:
		return inReserve
	}
	return inWorld
}

// A camera of the map has no content id and the single component CompObservable
// (the one a player can look through): 417 of 417 Y11S1 and 188 of 188 Y11S3
// map entities that a living player watched. One of them per round is not a
// camera of the map but the free camera of the spectator: it moves in rounds
// recorded by a spectator (Y11S3, up to 57 m from its start), nobody watches it,
// and only it lacks the model id below in its updates (79 of 79 Y11S1 rounds,
// 47 of 47 Y11S3 rounds). Same count and same positions in every round of a map.
const cameraModelID uint64 = 0x5E717ABA7C

type mapCamera struct {
	label  string // CAM1…, set after the walk
	real   bool   // an update carries cameraModelID
	states [][2]any
}

func isMapCamera(h format.SpawnHeader) bool {
	return h.ArchetypeUID == 0 && len(h.Components) == 1 && h.Components[0] == format.CompObservable
}

// cameraState reads the state byte of a map camera update: 0xC0 and 0x00 are a
// camera in working order (0x00 while someone looks through it), 0x40 a destroyed
// camera. 0x40 comes less than 1.5 s after a shot or an impact less than 1 m from
// the camera 329 times out of 336 (Y11S1) and 211 of 238 (Y11S3), never in the
// preparation phase. Other values (2 updates in 126 rounds) are not read.
func cameraState(pay []byte) (string, bool) {
	if len(pay) < 8 || pay[4]&0x80 == 0 || pay[5] != 0x08 || pay[6] != 0 {
		return "", false
	}
	switch pay[7] {
	case 0xC0, 0x00:
		return inWorld, true
	case 0x40:
		return isBroken, true
	}
	return "", false
}

// isPanelRemoved reports the update that removes a whole barricade: a single 0xFE group.
func isPanelRemoved(p []byte) bool {
	fe := []byte{1, 0, 0, 0, 0xFE}
	if len(p) == 10 && (p[4] == 0x20 || p[4] == 0x40) {
		return bytes.Equal(p[5:], fe)
	}
	return len(p) == 13 && (p[4] == 0xA0 || p[4] == 0xC0) && p[5] == 8 && bytes.Equal(p[8:], fe)
}

func (b *builder) world(hz float64) {
	byPawn := map[uint64]*player{}
	for _, p := range b.players {
		if p.pawn != 0 {
			byPawn[p.pawn] = p
		}
	}
	b.bodyFrames = map[string][]bodyFrame{}
	deadAt := b.outAt()
	add := func(name string, row ...string) { b.table(name, row) }
	// The updates of an object hold the account of the player who placed, threw or
	// drives it. Its place depends on the components. Without the defuser, it changed
	// for 7 objects in 126 rounds: 4 drones captured by Mozzie, with a Pest less than
	// 1 m away, and 3 Banshees taken by Brava.
	var firstByte [256]bool
	for _, p := range b.players {
		if p.account != 0 {
			firstByte[byte(p.account)] = true
		}
	}
	findOwner := func(pay []byte) string {
		for k := 5; k+8 <= len(pay); k++ {
			if firstByte[pay[k]] {
				if v := binary.LittleEndian.Uint64(pay[k:]); v != 0 && b.labelOf(v) != "" {
					return b.labelOf(v)
				}
			}
		}
		return ""
	}
	// panelOf labels a fixed part of the map and writes it once.
	panels := 0
	panelOf := func(e *entity) string {
		if e.panel == "" {
			panels++
			// Not "M1": a team can have a name such as M1.
			e.panel = fmt.Sprintf("MAP%d", panels)
			n := rotate(e.base.Quat, [3]float32{0, 1, 0})
			add("panels.csv", append(append([]string{e.panel}, toVec(e.base.Pos).cells()...), num(roundTo(n[0], 1000)), num(roundTo(n[1], 1000)), num(roundTo(n[2], 1000)))...)
		}
		return e.panel
	}
	live := map[uint64]*entity{}
	history := map[uint64][]*entity{} // a reference can be used again
	var all []*entity
	playerPos := map[string]vec{}
	posture := map[string]string{}
	actions := map[string]string{}
	mode := map[*player][2]uint32{} // weapon class and fire mode of the player block
	created := 0
	// The character of each player's pawn: Skopós's second body has the same
	// character and the player class, and is no pawn.
	characters := map[uint64][]string{}

	flush := func(e *entity) {
		if e.pending {
			add("object_states.csv", e.row...)
			e.pending = false
		}
	}
	// track writes a row at each change of state, and at most hz rows per second
	// for a move.
	track := func(e *entity, t float64) {
		if e.label == "" || !e.free {
			return
		}
		st := e.state()
		key := st + e.placed
		if e.key == "" && st != inWorld {
			return // never in the world yet
		}
		xyz, yaw := []string{"", "", ""}, ""
		if st == inWorld || st == isBroken && e.hasPos {
			xyz, yaw = e.pos.cells(), num(yawX(e.quat))
		}
		row := append([]string{num(t), e.label, st, e.placed}, append(xyz, yaw)...)
		bin := int(t * hz)
		if e.pending && (key != e.key || hz == 0 || bin != e.bin) {
			flush(e)
		}
		if key != e.key {
			e.key = key
			add("object_states.csv", row...)
			e.row, e.bin = row, bin
			return
		}
		if e.row != nil && fmt.Sprint(row[2:]) == fmt.Sprint(e.row[2:]) {
			return
		}
		e.row, e.bin, e.pending = row, bin, true
	}

	format.WalkEntities(b.r.Data, b.f, func(r format.EntityRecord) {
		t, ok := b.seconds(r.Tick)
		if !ok {
			return
		}
		e := live[r.Ref]
		switch r.Kind {
		case 0x61, 0x62:
			h, ok := format.DecodeSpawnHeader(r.Payload, 0)
			if !ok {
				return
			}
			e = &entity{uid: h.ArchetypeUID, base: h, free: r.Payload[44] == 0, word: -1, lastRay: -1, from: t, to: math.Inf(1)}
			if n := len(h.Components); n > 0 {
				e.class = h.Components[n-1]
			}
			for _, c := range h.Components {
				e.view = e.view || c == format.CompObservable
			}
			if h.HasQuat {
				e.quat = h.Quat
			}
			e.pos, e.hasPos = toVec(h.Pos), h.HasPos && h.Pos != [3]float32{}
			if e.view {
				e.poses = append(e.poses, pose{t, e.pos, e.quat})
			}
			live[r.Ref] = e
			history[r.Ref] = append(history[r.Ref], e)
			all = append(all, e)
			if isMapCamera(h) {
				e.mapCam = &mapCamera{states: [][2]any{{t, inWorld}}}
			}
			if p := byPawn[r.Ref]; p != nil {
				playerPos[p.label] = e.pos
				characters[e.uid] = append(characters[e.uid], p.label)
				return
			}
			if a, ok := format.DecodeWeaponAttachments(r.Payload); ok {
				for _, c := range []uint64{a.WeaponSkinUID, a.AttachmentFinishUID, a.CharmUID} {
					if c != 0 {
						b.cosmeticIDs[c] = true
					}
				}
			}
			if contentID(e.uid) != "" {
				// Same order as objects().
				created++
				e.label = fmt.Sprintf("O%d", created)
				if format.IsWeaponChain(h.Components) {
					w := &weaponTrack{label: e.label, ref: r.Ref, uid: e.uid, from: t, state: -1, intervals: map[float32]int{}, modes: map[[2]uint32]int{}}
					w.att, w.hasAtt = format.DecodeWeaponAttachments(r.Payload)
					e.weapon = w
					b.weapons = append(b.weapons, w)
				}
			}
			track(e, t)
			return
		case 0x63:
			if e != nil {
				flush(e)
				e.to = t
				delete(live, r.Ref)
			}
			return
		}
		if r.Kind != 0x60 || len(r.Payload) < 6 || e == nil {
			return
		}
		if c := e.mapCam; c != nil {
			if !c.real {
				var id [8]byte
				binary.LittleEndian.PutUint64(id[:], cameraModelID)
				c.real = bytes.Contains(r.Payload, id[:])
			}
			if st, ok := cameraState(r.Payload); ok && st != c.states[len(c.states)-1][1] {
				c.states = append(c.states, [2]any{t, st})
			}
		}
		x, okX := format.DecodeEntityTransform(r.Payload)
		if p := byPawn[r.Ref]; p != nil {
			if okX && x.HasPos {
				playerPos[p.label] = toVec(x.Pos)
			}
			if okX && x.HasQuat {
				fs := b.bodyFrames[p.label]
				if f := frameOf(x.Quat); len(fs) == 0 || fs[len(fs)-1].frame != f {
					b.bodyFrames[p.label] = append(fs, bodyFrame{t, f})
				}
			}
			blob, _, hasBlob := format.DetectAnimBlob(r.Payload)
			var st *format.PlayerStates
			if hasBlob {
				if s, ok := format.DecodePlayerStates(blob); ok {
					st = &s
				}
			}
			if a, ok := format.FindActorPosture(r.Payload); ok {
				row := []string{p.label, stanceName(a.Stance), strconv.Itoa(a.Lean), strconv.FormatBool(a.ADSBlend > 0.5), a.GaitName(), a.LocoName()}
				row = append(row, postureStates(st)...)
				if k := fmt.Sprint(row); posture[p.label] != k {
					posture[p.label] = k
					add("posture.csv", append([]string{num(t)}, row...)...)
				}
				b.recordRappel(p.label, t, a.LocoName(), blob)
			}
			if hasBlob {
				b.recordHit(p.label, t, blob)
				pp, has := playerPos[p.label]
				b.recordMelee(p.label, t, blob, pp, has, false)
				if has {
					out, gone := deadAt[p.label]
					if !gone {
						out = math.Inf(1)
					}
					b.recordMoves(p.label, t, blob, pp, out)
				}
				if a, ok := format.DecodePlayerActions(blob); ok {
					b.logAction(p.label, t, a)
					if a.WeaponClass != 0 {
						mode[p] = [2]uint32{a.WeaponClass, a.FireMode}
					}
					row := append(actionRow(p.label, a), actionStates(st)...)
					if k := fmt.Sprint(row); actions[p.label] != k {
						actions[p.label] = k
						add("actions.csv", append([]string{num(t)}, row...)...)
					}
				} else if a, ok := format.DecodeY11S1PlayerActions(blob); ok {
					b.logAction(p.label, t, a) // reload type only (H-743)
				}
			}
			return
		}
		if e.class == format.ClassPlayerHash {
			if c := characters[e.uid]; len(c) == 1 {
				if blob, _, ok := format.DetectAnimBlob(r.Payload); ok {
					pos, has := e.pos, e.hasPos
					if okX && x.HasPos {
						pos, has = toVec(x.Pos), true
					}
					b.recordMelee(c[0], t, blob, pos, has, true)
				}
			}
		}
		if okX {
			if x.Attach {
				e.held = true
			} else if x.Detach {
				e.held = false
			}
			if x.HasQuat {
				e.quat = x.Quat
			}
			if x.HasPos && !e.held && x.Pos != [3]float32{} {
				e.pos, e.hasPos = toVec(x.Pos), true
			}
			if e.view && (x.HasQuat || x.HasPos) {
				e.poses = append(e.poses, pose{t, e.pos, e.quat})
			}
			if x.HasFlag {
				e.placed = strconv.FormatBool(x.Flag == 1)
			}
			if e.uid == 0 && x.HasWord && int(x.Word) != e.word {
				e.word = int(x.Word)
				add("map_states.csv", append(append([]string{num(t)}, toVec(e.base.Pos).cells()...), num(yawX(e.base.Quat)), strconv.Itoa(e.word), panelOf(e))...)
			}
		}
		_, barricade := format.BarricadeArchetypeWidths[e.uid]
		if barricade && t > originalDamage && isPanelRemoved(r.Payload) {
			e.broken = true
		}
		if e.uid == format.RappelRopeArchetype && e.label != "" {
			b.readRope(t, e.label, r.Payload)
		}
		if e.uid == format.DefuserArchetype && e.free && e.label != "" {
			u := defuserUpdate{t: t, object: e.label, carrier: findOwner(r.Payload)}
			if okX {
				u.detach, u.hasPos, u.pos, u.flag = x.Detach, x.HasPos, toVec(x.Pos), x.HasFlag && x.Flag == 1
			}
			if u.carrier != "" || u.detach || u.hasPos {
				b.defuserLog = append(b.defuserLog, u)
			}
		}
		if e.label != "" && e.uid != format.DefuserArchetype {
			if l := findOwner(r.Payload); l != "" && l != e.owner {
				e.owner = l
				add("owners.csv", num(t), e.label, l)
			}
		}
		if e.weapon != nil {
			b.weaponUpdate(e.weapon, t, r.Payload, e.base.Components, byPawn, mode)
		}
		if e.class == format.ClassWeapon {
			for _, ray := range format.DecodeBulletRays(r.Payload) {
				o := toVec(ray.Origin)
				if o[2] < reserveZ {
					continue // a weapon that is not in play
				}
				again := e.lastRay >= 0 && ray.Dir == e.lastDir && t-e.lastRay < sameShot
				e.lastRay, e.lastDir = t, ray.Dir
				if again {
					continue
				}
				end := o
				for i := range end {
					end[i] += float64(ray.DistM) * float64(ray.Dir[i])
				}
				who, best := "", shooterRadius
				for l, p := range playerPos {
					if d, dead := deadAt[l]; dead && t > d+0.3 {
						continue
					}
					if d := o.dist(p); d < best {
						who, best = l, d
					}
				}
				if e.weapon == nil && e.owner != "" {
					who = e.owner // a Shock Drone, an Evil Eye: the player is elsewhere (H-1919)
				}
				if e.weapon != nil && e.weapon.holder != nil && who != "" {
					// Two players side by side: the one who holds the weapon (H-1919).
					l := e.weapon.holder.label
					d, dead := deadAt[l]
					if p, ok := playerPos[l]; ok && o.dist(p) < shooterRadius && !(dead && t > d+0.3) {
						who = l
					}
				}
				row := append(append([]string{num(t), who, e.label}, o.cells()...), end.cells()...)
				add("shots.csv", append(row, b.shotCells(e.weapon, e.uid, who, ray)...)...)
			}
		}
		if t > originalDamage {
			on := ""
			switch {
			case e.uid == 0:
				on = "map"
			case barricade:
				on = "barricade"
			case format.ReinforcementArchetypes[e.uid]:
				on = "reinforcement"
			}
			if on != "" {
				// The positions are local to the entity (H-402).
				q, at := e.quat, e.pos
				if e.uid == 0 {
					q, at = e.base.Quat, toVec(e.base.Pos)
				}
				u, _ := format.DecodeRealBlast(r.Payload)
				hs := u.Holes
				panel := ""
				if e.uid == 0 && (len(hs) > 0 || u.Collapsed) {
					panel = panelOf(e)
				}
				if u.Collapsed {
					// A part of the panel or the whole object falls (H-1668).
					where := at
					if e.uid == 0 {
						where = toVec(e.base.Pos)
					}
					add("collapses.csv", append([]string{num(t), on, e.label, panel}, where.cells()...)...)
					if barricade {
						// The barricade falls, also when the update has holes too.
						e.broken = true
					}
				}
				for _, h := range hs {
					p, d := rotate(q, h.Pos), rotate(q, h.Dir)
					for i := range p {
						p[i] += at[i]
					}
					add("holes.csv", append(append(append([]string{num(t)}, p.cells()...), d.cells()...), on, e.label, contentID(h.SrcUID), panel)...)
					who, by := "", ""
					if p := byPawn[h.SourceRef]; p != nil {
						who = p.label
					} else if hs := history[h.SourceRef]; len(hs) > 0 && hs[len(hs)-1].label != "" {
						// The grenade or charge can leave the world just before.
						s := hs[len(hs)-1]
						who, by = s.owner, s.label
					}
					b.holeExtra = append(b.holeExtra, []string{who, by, strconv.FormatUint(uint64(h.HoleType), 10), num(roundTo(float64(h.Scale), 1000)), num(float64(h.RBFlag))})
				}
			}
		}
		track(e, t)
	})
	for _, e := range all {
		flush(e)
		if e.owner != "" {
			i, _ := strconv.Atoi(e.label[1:])
			b.objectRows[i-1].owner = e.owner
		}
	}
	cams := 0
	for _, e := range all {
		c := e.mapCam
		if c == nil || !c.real {
			continue
		}
		cams++
		c.label = fmt.Sprintf("CAM%d", cams)
		b.objectRows = append(b.objectRows, objectRow{t: c.states[0][0].(float64), label: c.label, kind: "map_camera"})
		where := append(toVec(e.base.Pos).cells(), num(yawX(e.base.Quat)))
		for _, s := range c.states {
			add("object_states.csv", append([]string{num(s[0].(float64)), c.label, s[1].(string), "true"}, where...)...)
		}
	}
	b.watching(history, byPawn, deadAt, hz)
	kinds := map[string]string{}
	for i := range b.objectRows {
		kinds[b.objectRows[i].label] = b.objectRows[i].kind
	}
	b.scans(func(ref uint64, t float64) (string, string) {
		if p := byPawn[ref]; p != nil {
			return p.label, "player"
		}
		for _, e := range history[ref] {
			if t >= e.from && t <= e.to {
				return e.label, kinds[e.label]
			}
		}
		return "", ""
	})
	b.tools(func(ref uint64, t float64) string {
		for _, e := range history[ref] {
			if t >= e.from-0.5 && t <= e.to+0.5 {
				if e.mapCam != nil && e.mapCam.label != "" {
					return e.mapCam.label
				}
				return e.label
			}
		}
		return ""
	})
}

// pingChannels names the team that sees a ping (H-1928).
var pingChannels = map[uint32]string{3: "attack", 4: "defense", 5: "all"}

func stanceName(s int) string {
	names := []string{"standing", "crouching", "prone", "rappel", "dbno"}
	if s < 0 || s >= len(names) {
		return ""
	}
	return names[s]
}

// watching adds the camera or drone a living player looks at (H-326), and
// where he looks through it (H-1934): a row at each change of object, and at
// each change of direction, at most hz rows per second and per player.
func (b *builder) watching(history map[uint64][]*entity, byPawn map[uint64]*player, deadAt map[string]float64, hz float64) {
	last := map[string]string{}
	lastRow := map[string][]string{}
	cur := map[string]uint64{}
	type pending struct {
		row []string
		bin int
	}
	waiting := map[string]*pending{}
	flush := func(l string) {
		if w := waiting[l]; w != nil {
			b.table("watching.csv", w.row)
			delete(waiting, l)
		}
	}
	// hold keeps the last direction of each bin of 1/hz s.
	hold := func(l string, t float64, row []string) {
		bin := int(t * hz)
		if w := waiting[l]; w != nil && (hz == 0 || bin != w.bin) {
			flush(l)
		}
		waiting[l] = &pending{row, bin}
	}
	// at returns the entity that the player looks at, nil if none.
	at := func(l string, ref uint64, t float64) *entity {
		if d, dead := deadAt[l]; byPawn[ref] != nil || dead && t > d {
			return nil
		}
		var found *entity
		for _, e := range history[ref] {
			if t >= e.from-0.5 && t <= e.to+0.5 {
				found = e
			}
		}
		return found
	}
	angles := map[string][2]float32{} // last angles of each player
	since := map[string]float64{}     // time of his last element
	lastView := map[string]string{}
	viewOf := func(e *entity, t float64, a [2]float32) []string {
		if yaw, pitch, ok := e.viewAt(t, a); ok {
			b.info.Confidence["watching.yaw_pitch"] = probable // H-1934
			return []string{num(roundTo(yaw, 10)), num(roundTo(pitch, 10))}
		}
		return []string{"", ""}
	}
	// turn adds a row when the direction changes because the object turns: a
	// drone turns when the player turns, with the same angles.
	turn := func(l string, from, to float64) {
		a, ok := angles[l]
		r := lastRow[l]
		if !ok || r == nil || r[0] == "" || r[1] != "" {
			return
		}
		e := at(l, cur[l], from)
		if e == nil || e.mapCam != nil {
			return
		}
		i := sort.Search(len(e.poses), func(i int) bool { return e.poses[i].t > from })
		for ; i < len(e.poses) && e.poses[i].t < to; i++ {
			t := e.poses[i].t
			if at(l, cur[l], t) != e {
				return
			}
			if v := viewOf(e, t, a); v[0] != "" && fmt.Sprint(v) != lastView[l] {
				lastView[l] = fmt.Sprint(v)
				hold(l, t, append(append([]string{num(t), l}, r...), v...))
			}
		}
	}
	for _, c := range b.ctrl {
		l := b.labelOf(c.AccountID)
		if c.Tick < 0 || l == "" || !c.HasObserved() && !c.HasFloats {
			continue
		}
		t, ok := b.seconds(c.Tick)
		if !ok {
			continue
		}
		turn(l, since[l], t)
		since[l] = t
		if c.HasObserved() {
			if c.Observed != cur[l] {
				delete(angles, l)
			}
			cur[l] = c.Observed
		}
		e := at(l, cur[l], t)
		view := []string{"", ""}
		if c.HasFloats {
			angles[l] = c.Floats
			if e != nil {
				view = viewOf(e, t, c.Floats)
			}
		}
		if !c.HasObserved() {
			// A new direction for the same object.
			if r := lastRow[l]; view[0] != "" && r != nil && r[0]+r[1] != "" && fmt.Sprint(view) != lastView[l] {
				lastView[l] = fmt.Sprint(view)
				hold(l, t, append(append([]string{num(t), l}, r...), view...))
			}
			continue
		}
		row := []string{"", "", "", ""}
		if e != nil {
			row = []string{e.label, "", "", ""}
			if e.mapCam != nil && e.mapCam.label != "" {
				row[0] = e.mapCam.label
			}
			if e.label == "" {
				copy(row[1:], toVec(e.base.Pos).cells())
			}
		}
		if k := fmt.Sprint(row); k != last[l] && (last[l] != "" || row[0]+row[1] != "") {
			flush(l)
			last[l], lastRow[l] = k, row
			lastView[l] = fmt.Sprint(view)
			b.table("watching.csv", append(append([]string{num(t), l}, row...), view...))
		} else if view[0] != "" && k == last[l] && row[0]+row[1] != "" && fmt.Sprint(view) != lastView[l] {
			lastView[l] = fmt.Sprint(view)
			hold(l, t, append(append([]string{num(t), l}, row...), view...))
		}
	}
	var ls []string
	for l := range lastRow {
		ls = append(ls, l)
	}
	sort.Strings(ls)
	for _, l := range ls {
		turn(l, since[l], math.Inf(1))
		flush(l)
	}
	rows := b.worldRows["watching.csv"]
	sort.SliceStable(rows, func(i, j int) bool {
		a, _ := strconv.ParseFloat(rows[i][0], 64)
		c, _ := strconv.ParseFloat(rows[j][0], 64)
		return a < c
	})
}

// viewAt is the direction in which a player looks through the camera of e,
// from the two angles of his controller (radians): the yaw and the pitch of
// the camera at rest, plus the two angles (H-1934). The camera looks along the
// +Y axis of a camera of the map, a drone or a character, along +Z for the
// other cameras (Black Eye, Evil Eye, Bulletproof Camera...). A camera that
// looks straight down takes its yaw from its -Y axis. Left out: Echo's Yokai,
// and a camera that looks straight up, which do not match the pings.
func (e *entity) viewAt(t float64, a [2]float32) (yaw, pitch float64, ok bool) {
	name := format.GadgetArchetypes[e.uid].Name
	if name == "" {
		name = uidName(e.uid, contentTypes...) // as objects.csv
	}
	if !e.view || name == "Yokai" {
		return 0, 0, false
	}
	q := e.base.Quat
	if e.mapCam == nil {
		p, ok := e.poseAt(t)
		if !ok {
			return 0, 0, false
		}
		q = p.quat
	}
	if q == [4]float32{} {
		return 0, 0, false
	}
	front, side := [3]float32{0, 0, 1}, [3]float32{0, -1, 0}
	if e.mapCam != nil || slices.Contains(e.base.Components, format.CompDriven) || slices.Contains(e.base.Components, format.ClassPlayer) {
		front, side = [3]float32{0, 1, 0}, [3]float32{-1, 0, 0}
	}
	n := rotate(q, front)
	switch {
	case n[2] > 0.999 && front[2] == 1:
		return 0, 0, false
	case math.Abs(n[2]) > 0.999:
		v := rotate(q, side)
		yaw = math.Atan2(v[1], v[0])
	default:
		yaw = math.Atan2(n[1], n[0])
	}
	pitch = math.Asin(math.Max(-1, math.Min(1, n[2]))) + float64(a[1])
	yaw = math.Mod(yaw+float64(a[0])+3*math.Pi, 2*math.Pi) - math.Pi
	return yaw * 180 / math.Pi, pitch * 180 / math.Pi, true
}

// effectKinds names the effects whose asset matches a known event on Y11S1
// rounds. It is a deduction, not a name read in the file.
var effectKinds = map[uint64]string{
	0x2D0283DA:   "frag",
	0x9163F39F:   "stun",
	0x94C0C2C86:  "impact",
	0x64A0CF417:  "smoke",
	0x3409CC27C9: "fire",
	0x453DE44DE3: "gas",
	0x585C924FEE: "swarm",
	0x4449DADF5D: "laser",
	0x6820563DD9: "e_heal",          // Doc's E-HEAL Monitor heals a player, Y11S4 (H-1710)
	0x6A56DEF4FE: "kona_heal",       // Kóna Station, Y11S4: the heal of a player (H-1712)
	0x6BCEA51E17: "kona_protection", // Kóna Station, Y11S4: 1.5 s without stun or concussion (H-1712)
}

func (b *builder) effects() {
	fx, unreadable := format.Effects(b.r.Data, b.f)
	if unreadable > 0 {
		b.warn("%d parts of the effect list are not readable: effects can be missing", unreadable)
	}
	for i, e := range fx {
		t, ok := b.seconds(e.Tick)
		if !ok {
			continue
		}
		end, xyz := "", []string{"", "", ""}
		if e.EndTick >= 0 {
			if s, ok := b.seconds(e.EndTick); ok {
				end = num(s)
			}
		}
		if e.HasPos {
			xyz = toVec(e.Pos).place()
		}
		label := fmt.Sprintf("E%d", i+1)
		b.table("effects.csv", append([]string{num(t), end, label, contentID(e.AssetID), effectKinds[e.AssetID]}, xyz...))
		for _, p := range e.Points {
			if t, ok := b.seconds(p.Tick); ok {
				b.table("effect_points.csv", append([]string{num(t), label}, toVec(p.Pos).cells()...))
			}
		}
	}
}

// decalKinds names the decal types (H-1662) from what is near them on 126
// Y11S1 and Y11S3 rounds: 2 is a bullet hole (49 % less than 0.3 m from the end
// of a shot), 3 blood (65 % less than 4 m from a player who loses health 0 to
// 0.5 s before, 9 % for type 2), 6 a trail of blood (on the floor, 88 % less
// than 1 m from a downed player). Types 88, 92, 93 and 104 are not named.
var decalKinds = map[uint32]string{2: "bullet", 3: "blood", 6: "blood_trail"}

// surfaceOf names the surface of a mark from its normal: floor when it points
// up, ceiling when it points down, else wall; empty when it is not a unit vector.
func surfaceOf(n vec) string {
	l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	switch {
	case math.Abs(l-1) > 0.01:
		return ""
	case n[2] > 0.7:
		return "floor"
	case n[2] < -0.7:
		return "ceiling"
	}
	return "wall"
}

func (b *builder) pingsAndImpacts() {
	byPawn := map[uint64]string{}
	for _, p := range b.players {
		if p.pawn != 0 {
			byPawn[p.pawn] = p.label
		}
	}
	bad := 0
	if s := b.f.Section(format.MarkerChannel); s != nil {
		type key struct {
			owner uint64
			pos   [3]float32
		}
		seen := map[key]bool{}
		marked := map[uint64][]int{} // marked entity -> rows of pings.csv
		cleared := map[uint64][]float64{}
		for _, en := range s.Entries {
			if en.Len == 0 {
				continue
			}
			m, err := format.DecodeMarkerChannel(b.r.Data[en.Off : en.Off+en.Len])
			t, ok := b.seconds(en.Tick)
			if err != nil || !ok {
				bad++
				continue
			}
			for _, p := range m.Pings { // the list is sent again at each change
				if p.Flag != 0 && p.TargetRef != 0 && p.Cleared {
					cleared[p.TargetRef] = append(cleared[p.TargetRef], t)
				}
				if k := (key{p.OwnerID, p.Pos}); !p.Cleared && !seen[k] {
					seen[k] = true
					target := ""
					if p.Flag != 0 {
						target = byPawn[p.TargetRef]
						if target != "" {
							marked[p.TargetRef] = append(marked[p.TargetRef], len(b.worldRows["pings.csv"]))
						}
					}
					what := format.MarkerTargetObjects[p.TargetObjectID]
					if what == "" && p.TargetObjectID != 0 {
						what = strconv.FormatUint(p.TargetObjectID, 10)
					}
					row := append(append([]string{num(t), b.labelOf(p.OwnerID), p.KindName()}, toVec(p.Pos).cells()...), target, "")
					b.table("pings.csv", append(row, pingChannels[p.Channel], what))
				}
			}
		}
		// A mark on a player is removed by a record of the same entity at (0, 0, 0)
		// (H-1663).
		rows := b.worldRows["pings.csv"]
		for ref, idx := range marked {
			for _, i := range idx {
				t := fnum(rows[i][0])
				for _, c := range cleared[ref] {
					if c >= t {
						rows[i][7] = num(c)
						break
					}
				}
			}
		}
	}
	if s := b.f.Section(format.DecalChannel); s != nil {
		for _, en := range s.Entries {
			if en.Len == 0 {
				continue
			}
			d, err := format.DecodeDecalChannel(b.r.Data[en.Off : en.Off+en.Len])
			t, ok := b.seconds(en.Tick)
			if err != nil || !ok {
				bad++
				continue
			}
			if t <= originalDamage {
				continue
			}
			for _, x := range d.Decals {
				n := toVec(x.Normal)
				row := append(append([]string{num(t)}, toVec(x.Pos).cells()...), byPawn[x.SurfaceUID], strconv.FormatUint(uint64(x.DecalType), 10), decalKinds[x.DecalType])
				b.table("impacts.csv", append(append(row, num(roundTo(n[0], 1000)), num(roundTo(n[1], 1000)), num(roundTo(n[2], 1000))), surfaceOf(n)))
			}
		}
	}
	if bad > 0 {
		b.warn("%d parts of the ping and impact lists are not readable", bad)
	}
}

func (b *builder) inventory() {
	account := map[uint64]uint64{}
	var order []uint64
	for i := range b.ops {
		if op := &b.ops[i]; op.IsSet() && op.Hash == format.PropAccountID && account[op.Obj] == 0 {
			account[op.Obj], _ = op.U64()
			order = append(order, op.Obj)
		}
	}
	count := func(v int) string {
		if v < 0 {
			return ""
		}
		return strconv.Itoa(v)
	}
	inv := format.Inventories(b.ops)
	gauges := format.AbilityGauges(b.ops)
	slots := map[int]string{2: "primary_weapon", 3: "secondary_weapon", 4: "gadget_launcher"}
	found := 0
	for _, vm := range order {
		l := b.labelOf(account[vm])
		for _, g := range gauges[vm] {
			if t, ok := b.seconds(g.Tick); ok && l != "" {
				b.table("gauges.csv", []string{num(t), l, g.Name, strconv.Itoa(g.Percent)})
			}
		}
		v, ok := inv[vm]
		if !ok || l == "" {
			continue
		}
		found++
		p := b.playerByLabel(l)
		for _, s := range v.Stocks {
			slot := p.slotName(s.Slot)
			if p != nil {
				p.noteStart(slot, s)
			}
			if t, ok := b.seconds(s.Tick); ok {
				b.table("inventory.csv", []string{num(t), l, slot, count(s.Count), count(s.Reserve), count(s.Max)})
			}
		}
		for _, r := range v.Reloads {
			t0, ok0 := b.seconds(r.StartTick)
			t1, ok1 := b.seconds(r.EndTick)
			if ok0 && ok1 {
				slot := p.slotName(r.Slot)
				b.table("reloads.csv", append([]string{num(t0), num(t1), l, slot}, b.reloadCells(p, slot, r, v.Stocks)...))
			}
		}
		for _, e := range v.Equipped {
			if t, ok := b.seconds(e.Tick); ok {
				b.table("equipped.csv", []string{num(t), l, p.slotName(slots[e.Slot]), strconv.Itoa(e.Slot)})
			}
		}
	}
	if found == 0 {
		b.warn("no ammunition found")
	}
}

// worldHeaders lists the tables of this file. Each one is written even if empty.
var worldHeaders = map[string][]string{
	"object_states.csv":    {"t", "object", "state", "placed", "x", "y", "z", "yaw"},
	"shots.csv":            {"t", "player", "weapon_object", "x", "y", "z", "end_x", "end_y", "end_z", "dir_x", "dir_y", "dir_z", "range", "weapon_id", "weapon", "slot"},
	"holes.csv":            {"t", "x", "y", "z", "dir_x", "dir_y", "dir_z", "on", "object", "source_id", "panel", "hit", "source", "player", "by", "type", "scale", "flag"},
	"hits.csv":             {"hit", "t", "x", "y", "z", "dir_x", "dir_y", "dir_z", "surface", "through", "cause", "holes", "width", "on", "object", "source", "player"},
	"owners.csv":           {"t", "object", "player"},
	"panels.csv":           {"panel", "x", "y", "z", "normal_x", "normal_y", "normal_z"},
	"map_states.csv":       {"t", "x", "y", "z", "yaw", "state", "panel"},
	"posture.csv":          {"t", "player", "stance", "lean", "ads", "gait", "movement", "ladder", "crawling"},
	"actions.csv":          {"t", "player", "action", "phase", "item_id", "item", "ability_ammo", "ability_charge", "tablet"},
	"watching.csv":         {"t", "player", "object", "x", "y", "z", "yaw", "pitch"},
	"effects.csv":          {"t", "t_end", "effect", "effect_id", "kind", "x", "y", "z", "object", "player", "name", "operator", "operator_player"},
	"effect_points.csv":    {"t", "effect", "x", "y", "z"},
	"pings.csv":            {"t", "player", "kind", "x", "y", "z", "target", "t_cleared", "channel", "target_object", "object"},
	"impacts.csv":          {"t", "x", "y", "z", "target", "type_code", "kind", "normal_x", "normal_y", "normal_z", "surface"},
	"inventory.csv":        {"t", "player", "slot", "count", "reserve", "max"},
	"gauges.csv":           {"t", "player", "gauge", "percent"},
	"reloads.csv":          {"t", "t_end", "player", "slot", "before", "after", "magazine", "refilled", "weapon_id", "weapon", "type"},
	"equipped.csv":         {"t", "player", "slot", "slot_code"},
	"weapons.csv":          weaponHeader,
	"weapon_states.csv":    {"t", "player", "weapon_object", "state", "code"},
	"defuser_carriers.csv": {"t", "t_end", "player", "end", "x", "y", "z", "rest_x", "rest_y", "rest_z"},
	"rappels.csv":          {"t", "t_end", "player", "rope", "anchor_x", "anchor_y", "anchor_z", "outward_x", "outward_y", "min_z", "max_z", "head_down_s", "end", "rope_distance"},
	"blasts.csv":           {"t", "effect", "gadget", "destroys", "player", "player_by", "x", "y", "z", "surface", "hits"},
	"collapses.csv":        {"t", "on", "object", "panel", "x", "y", "z"},
	"openings.csv":         {"opening", "hit", "t", "t_end", "x", "y", "z", "holes", "floor", "width", "height", "area", "bottom", "top", "class", "crossed"},
	"crossings.csv":        {"t", "player", "hit", "x", "y", "z", "rise", "stance", "way"},
	"defuser_actions.csv":  {"t", "t_end", "player", "action", "result", "seconds_left", "x", "y", "z"},
	"moves.csv":            {"t", "t_end", "clock", "player", "kind", "dz", "x", "y", "z", "end_x", "end_y", "end_z", "room"},
	"player_effects.csv":   {"t", "t_end", "clock", "player", "effect", "duration", "source", "object", "by", "x", "y", "z", "room", "status_code", "count"},
	"map_hazards.csv":      {"t", "t_end", "clock", "kind", "player", "x", "y", "z", "room", "players"},
	"reinforcements.csv":   {"t", "t_end", "clock", "player", "on", "result", "x", "y", "z", "room", "object", "left"},
	"melee.csv": {"t", "clock", "player", "kind", "t_hit", "x", "y", "z", "yaw", "pitch",
		"target", "target_player", "object", "hit", "hit_x", "hit_y", "hit_z", "holes", "through"},
}

// table adds a row to a table of worldHeaders.
func (b *builder) table(name string, row []string) {
	if b.worldRows == nil {
		b.worldRows = map[string][][]string{}
	}
	b.worldRows[name] = append(b.worldRows[name], row)
}

func (b *builder) worldConfidence() {
	for name := range worldHeaders {
		rows := b.worldRows[name]
		if worldHeaders[name][0] == "t" {
			sort.SliceStable(rows, func(i, j int) bool {
				x, _ := strconv.ParseFloat(rows[i][0], 64)
				y, _ := strconv.ParseFloat(rows[j][0], 64)
				return x < y
			})
		}
		if len(b.worldRows[name]) > 0 {
			b.info.Confidence[name[:len(name)-len(".csv")]] = probable
		}
	}
}

// actionRow is one actions.csv row without the time: what the player is doing
// with an item (H-420, H-422, H-447), named through format.ItemNames (H-448).
func actionRow(player string, a format.PlayerActions) []string {
	action := map[uint32]string{0: "none", 1: "throw", 7: "drone", 8: "deploy", 11: "ability"}[a.ItemCategory]
	if action == "" {
		action = strconv.Itoa(int(a.ItemCategory))
	}
	phase := map[uint32]string{0: "", 1: "take_out", 2: "hold", 3: "release", 12: "placing", 13: "put_away"}[a.ItemPhase]
	if phase == "" && a.ItemPhase != 0 {
		phase = strconv.Itoa(int(a.ItemPhase))
	}
	id := ""
	if a.ItemID != 0 {
		id = strconv.Itoa(int(a.ItemID))
	}
	name := format.ItemNames[a.ItemID].Name
	if name == "" {
		name = abilityItems[a.ItemID]
	}
	return []string{player, action, phase, id, name}
}

// postureStates gives the ladder and crawling columns of posture.csv from the
// Y11S3 and Y11S4 player blocks (H-1304, H-1333, H-1702); empty for other
// seasons.
//   - ladder: mounting, climbing, still or sliding; empty when the player is not
//     on a ladder;
//   - crawling: while the player is down (DBNO), true when he crawls, false
//     when he lies still; empty otherwise.
func postureStates(s *format.PlayerStates) []string {
	if s == nil {
		return []string{"", ""}
	}
	ladder := ""
	switch s.Ladder {
	case format.LadderNone, format.LadderLeft:
	case format.LadderMounting:
		ladder = "mounting"
	case format.LadderClimbing:
		ladder = "climbing"
	case format.LadderStill:
		ladder = "still"
	case format.LadderSliding:
		ladder = "sliding"
	default:
		ladder = strconv.Itoa(int(s.Ladder))
	}
	crawling := ""
	if s.Locomotion == 7 {
		switch s.DBNOMoving {
		case 3:
			crawling = "true"
		case 4:
			crawling = "false"
		}
	}
	return []string{ladder, crawling}
}

// actionStates gives the ability columns of actions.csv from the Y11S3 player
// block (H-1300 to H-1302); empty for other seasons.
//   - ability_ammo: Zofia and Capitão, primary or secondary ammunition of the
//     ability; empty before the first change in the round and for the others;
//   - ability_charge: true during the action that follows the use of an
//     ability charge (Blackbeard's shield, Oryx's dash), about 2.4 s;
//   - tablet: true for 0.5 s when Dokkaebi takes out her tablet.
func actionStates(s *format.PlayerStates) []string {
	if s == nil {
		return []string{"", "", ""}
	}
	ammo := ""
	switch s.AbilityAmmo {
	case format.AbilityAmmoNotChanged:
	case 0:
		ammo = "primary"
	case 1:
		ammo = "secondary"
	default:
		ammo = strconv.FormatUint(uint64(s.AbilityAmmo), 10)
	}
	return []string{ammo, strconv.FormatBool(s.ChargeEpisode != 0), strconv.FormatBool(s.Tablet)}
}
