package main

import "encoding/binary"

// FX instance liveness (H-573). A pre-pass replays the FXChannel in file order
// (prelude block, then entries): List 0 creates an effect and List 1 ends it
// (H-338); List 7 kind 1 creates an instance and kind 2 destroys it (H-327).
// It records which records name a live effect or instance, so the grammar can
// mark those ids decoded. List 1-6 ids count only in the 36 B List 0 era
// (Y11S1+), where the relation was measured against a control.
type fxLive struct {
	alive map[int]bool // record offset -> id names a live effect / instance
}

// walkFX walks one FX payload in era 0 (1-byte mask, 36 B List 0), 1 (1-byte
// mask, 24 B), 2 (2-byte mask, 24 B) or 3 (headerless Y8S1), as g3D6A tries
// them; f gets each record's list and offsets.
func walkFX(b []byte, p, e int, era int, f func(list, a, z int)) (int, bool) {
	le := binary.LittleEndian
	order := d3d6aOrder[:]
	stride := 36
	mask := 0xFF
	switch era {
	case 0, 1:
		if p >= e {
			return p, false
		}
		mask = int(b[p])
		p++
		if era == 1 {
			stride = 24
		}
	case 2:
		if p+2 > e {
			return p, false
		}
		mask = int(le.Uint16(b[p:]))
		p += 2
		if mask&^0xFF != 0 {
			return p, false
		}
		stride = 24
	case 3:
		order = []int{0, 2, 3, 4, 5, 1, 6}
		stride = 24
	}
	for _, i := range order {
		if mask>>uint(i)&1 == 0 {
			continue
		}
		if p+4 > e {
			return p, false
		}
		n := int(le.Uint32(b[p:]))
		p += 4
		if n > 65536 {
			return p, false
		}
		for k := 0; k < n; k++ {
			a := p
			switch i {
			case 0:
				p += stride
			case 1:
				p += 7
			case 2, 3:
				p += 12
			case 4, 5:
				p += 24
			case 6:
				if p+12 > e {
					return p, false
				}
				kk := int(le.Uint32(b[p+8:]))
				if kk > (e-p)/16 {
					return p, false
				}
				p += 12 + 16*kk
			case 7:
				if p >= e {
					return p, false
				}
				sz, ok := d3d6aB7Kinds[b[p]]
				if !ok {
					return p, false
				}
				p += sz
			}
			if p > e {
				return p, false
			}
			if f != nil {
				f(i, a, p)
			}
		}
	}
	return p, true
}

// fxEra returns the first era in which the payload reads exactly, or -1.
func fxEra(b []byte, p, e int) int {
	for era := 0; era < 4; era++ {
		if q, ok := walkFX(b, p, e, era, nil); ok && q == e {
			return era
		}
	}
	return -1
}

func (s *scanner) collectFXLive() {
	var payloads [][2]int
	for _, bl := range s.blocks {
		if bl.n > 0 {
			payloads = append(payloads, [2]int{bl.off, bl.off + bl.n})
		}
	}
	found := false
	for _, sc := range s.secs {
		if sc.hash != sec3D6A {
			continue
		}
		found = true
		for _, en := range sc.entries {
			if en[2] > 0 {
				payloads = append(payloads, [2]int{en[0] + 12, en[0] + 12 + en[2]})
			}
		}
	}
	if !found {
		return
	}
	// List 1-6 ids count only when every List 0 record of the file reads in
	// the 36 B era (a payload without List 0 reads the same in eras 0 and 1).
	eras := make([]int, len(payloads))
	l0In36, l0Other := 0, 0
	for i, pl := range payloads {
		eras[i] = fxEra(s.b, pl[0], pl[1])
		if eras[i] < 0 {
			continue
		}
		walkFX(s.b, pl[0], pl[1], eras[i], func(list, a, z int) {
			if list == 0 && eras[i] == 0 {
				l0In36++
			} else if list == 0 {
				l0Other++
			}
		})
	}
	era36 := l0In36 > 0 && l0Other == 0
	le := binary.LittleEndian
	lv := &fxLive{alive: map[int]bool{}}
	effects, instances := map[uint32]bool{}, map[uint32]bool{}
	for i, pl := range payloads {
		era := eras[i]
		if era < 0 {
			continue
		}
		var ends, destroys []uint32
		walkFX(s.b, pl[0], pl[1], era, func(list, a, z int) {
			switch list {
			case 0:
				if era36 {
					effects[le.Uint32(s.b[a+16:])] = true
				}
			case 7:
				id := le.Uint32(s.b[a+1:])
				switch s.b[a] {
				case 1:
					instances[id] = true
				case 2:
					lv.alive[a] = instances[id]
					destroys = append(destroys, id)
				case 3:
					lv.alive[a] = instances[id]
				}
			default:
				if era36 {
					id := le.Uint32(s.b[a:])
					lv.alive[a] = effects[id]
					if list == 1 {
						ends = append(ends, id)
					}
				}
			}
		})
		for _, id := range ends {
			delete(effects, id)
		}
		for _, id := range destroys {
			delete(instances, id)
		}
	}
	s.fx = lv
}

// fxIDLevel is the level of the effect / instance id of the record at a.
func (s *scanner) fxIDLevel(a int) level {
	if s.fx != nil && s.fx.alive[a] {
		return levelDecoded
	}
	return levelProbable
}

// fxTargetLevel is the level of a List 7 kind 3 target or kind 1 carrier:
// decoded when it is a Sound game object with a closed sound (H-572, H-573)
// or a spawned entity (H-576).
func (s *scanner) fxTargetLevel(ref uint64) level {
	if s.snd != nil && (s.snd.refs[ref] || s.snd.spawned[ref]) {
		return levelDecoded
	}
	return levelProbable
}

// fxEntityLevel is the level of a List 0 owner or entity B: decoded when it
// is a spawned entity (H-576).
func (s *scanner) fxEntityLevel(ref uint64) level {
	if s.snd != nil && s.snd.spawned[ref] {
		return levelDecoded
	}
	return levelProbable
}
