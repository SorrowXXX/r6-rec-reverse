package main

import (
	"encoding/binary"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// Sound object keys (H-572). List 7 `[ref8][u32 AkPlayingID]` closes the List 0
// sound with the same key (H-330, H-560). A pre-pass collects every List 7 key
// of the file; the grammar then marks as decoded the List 0 emitter ref of a
// sound that a List 7 record closes, and the object id of a List 1-4 record
// whose object has a closed sound in the file.
type soundKeys struct {
	pairs   map[soundKey]bool
	refs    map[uint64]bool
	spawned map[uint64]bool // EntityChannel SPAWN refs (H-575)
}

type soundKey struct {
	ref uint64
	id  uint32
}

// soundEras are the List 0 prefix, slot count and List 5 / List 6 record sizes
// of the gD354 eras, in the grammar's order.
var soundEras = [][4]int{{56, 2, 11, 8}, {53, 2, 8, 4}, {37, 1, 8, 4}}

// soundList7 returns the List 7 keys of one Sound payload, or false when the
// payload does not read exactly in any era.
func soundList7(b []byte, p, e int) ([]soundKey, bool) {
	for _, era := range soundEras {
		if keys, ok := soundList7Era(b, p, e, era); ok {
			return keys, true
		}
	}
	return nil, false
}

func soundList7Era(b []byte, p, e int, era [4]int) ([]soundKey, bool) {
	le := binary.LittleEndian
	var keys []soundKey
	ok := walkSound(b, p, e, era, func(list, a int) {
		if list == 7 {
			keys = append(keys, soundKey{le.Uint64(b[a:]), le.Uint32(b[a+8:])})
		}
	})
	if !ok {
		return nil, false
	}
	return keys, true
}

// walkSound walks one Sound payload in one era and gives f the list and the
// offset of each record. It returns false as soon as the payload does not read,
// so f can see records of a payload that is refused later.
func walkSound(b []byte, p, e int, era [4]int, f func(list, a int)) bool {
	le := binary.LittleEndian
	if p+2 > e {
		return false
	}
	mask := int(le.Uint16(b[p:]))
	p += 2
	if mask&0xFF00 != 0 {
		return false
	}
	for i := 0; i < 8; i++ {
		if mask>>uint(i)&1 == 0 {
			continue
		}
		if p+2 > e {
			return false
		}
		n := int(le.Uint16(b[p:]))
		p += 2
		for k := 0; k < n; k++ {
			a := p
			switch i {
			case 0:
				p += era[0]
				for j := 0; j < era[1]; j++ {
					if p >= e || b[p] > 1 {
						return false
					}
					p++
					if b[p-1] == 1 {
						if p >= e {
							return false
						}
						p++
						if b[p-1] != 0xFF {
							p += 38
						}
					}
				}
			case 5:
				p += era[2]
			case 6:
				p += era[3]
			case 7:
				p += 12
			default:
				p += d354Size[i]
			}
			if p > e {
				return false
			}
			f(i, a)
		}
	}
	return p == e
}

// collectSoundKeys runs the pre-pass over the SoundChannel entries and the
// prelude blocks that read as Sound payloads.
func (s *scanner) collectSoundKeys() {
	k := &soundKeys{pairs: map[soundKey]bool{}, refs: map[uint64]bool{}}
	add := func(p, e int) {
		keys, ok := soundList7(s.b, p, e)
		if !ok {
			return
		}
		for _, x := range keys {
			k.pairs[x] = true
			k.refs[x.ref] = true
		}
	}
	found := false
	for _, sc := range s.secs {
		if sc.hash != secD354 {
			continue
		}
		found = true
		for _, en := range sc.entries {
			if en[2] > 0 {
				add(en[0]+12, en[0]+12+en[2])
			}
		}
	}
	if !found {
		return
	}
	for _, bl := range s.blocks {
		if bl.n > 0 {
			add(bl.off, bl.off+bl.n)
		}
	}
	k.spawned = s.spawnedRefs()
	s.snd = k
}

// soundEmitterLevel is the level of the List 0 emitter ref at c.p: decoded
// when a List 7 record closes this sound (ref and the AkPlayingID at +idOff,
// idOff < 0 when the era has no List 7), or when the ref is an entity spawned
// in the EntityChannel (H-575).
func (s *scanner) soundEmitterLevel(c *cur, idOff int) level {
	if s.snd == nil || c.p+8 > c.e {
		return levelProbable
	}
	ref := binary.LittleEndian.Uint64(c.b[c.p:])
	if s.snd.spawned[ref] {
		return levelDecoded
	}
	if idOff >= 0 && c.p+idOff+4 <= c.e && s.snd.pairs[soundKey{ref, binary.LittleEndian.Uint32(c.b[c.p+idOff:])}] {
		return levelDecoded
	}
	return levelProbable
}

// soundObjectLevel is the level of a List 1-4 object id: decoded when the
// object has a sound closed by List 7 in the file, or is a spawned entity.
func (s *scanner) soundObjectLevel(id uint64) level {
	if s.snd != nil && (s.snd.refs[id] || s.snd.spawned[id]) {
		return levelDecoded
	}
	return levelProbable
}

// spawnedRefs collects the refs of the SPAWN records (archetypes 0x61 and
// 0x62) of the EntityChannel entries and of the prelude blocks that frame as
// entity records.
func (s *scanner) spawnedRefs() map[uint64]bool {
	m := map[uint64]bool{}
	visit := func(p, e int) {
		offs, hdrLen, ok := s.recordsFrameSized(p, e)
		if !ok {
			return
		}
		for _, q := range offs {
			if a := s.b[q+hdrLen]; a == 0x61 || a == 0x62 {
				m[binary.LittleEndian.Uint64(s.b[q:])] = true
			}
		}
	}
	for _, bl := range s.blocks {
		if bl.n > 0 {
			visit(bl.off, bl.off+bl.n)
		}
	}
	for _, sc := range s.secs {
		if sc.hash != secRecords {
			continue
		}
		for _, en := range sc.entries {
			if en[2] > 0 {
				visit(en[0]+12, en[0]+12+en[2])
			}
		}
	}
	return m
}

// markSoundStartY11S4 marks the words of a Y11S4 sound start at p that have a
// checked meaning: the sound id for the known sounds (H-1799, H-1800), the
// entity that carries the sound when it was spawned (H-1796), and the category
// 1 (sound of a weapon) or 4 (sound of a player) (H-1797).
func (s *scanner) markSoundStartY11S4(c *cur, p int) {
	if c.bad || s.codeVer < format.CodeY11S4 || s.snd == nil {
		return
	}
	le := binary.LittleEndian
	if soundIDsY11S4[le.Uint64(c.b[p+12:])] != "" {
		c.markAt(p+12, p+20, levelDecoded)
	}
	if s.snd.spawned[le.Uint64(c.b[p+40:])] {
		c.markAt(p+40, p+48, levelDecoded)
	}
	if v := le.Uint32(c.b[p+48:]); v == 1 || v == 4 {
		c.markAt(p+48, p+52, levelDecoded)
	}
}
