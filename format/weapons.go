package format

import "encoding/binary"

// Components of a weapon in hand (H-500 dispatch, H-1630). The chain of its
// SPAWN ends with ClassWeapon; before it come only these components.
const (
	compAux12   uint32 = 0xF7D56BD9 // 12-byte group (same hash as CompHeld)
	compLists   uint32 = 0x24A9CE56 // lists group
	compPacket  uint32 = 0xB2133B51 // P packet: the weapon animation block
	weaponMaxCh        = 7          // bits 0x40 to 0x01 of the update mask
)

// WeaponCycle is one tag 0x0A value of a weapon D group (H-1631):
// [u16 flags][4 x u64 when flags & 0x1000][u32 code][u32][f32 seconds].
// Code 0 comes once per round fired; Seconds is then the time between two
// rounds of the weapon (60 / rate of fire).
type WeaponCycle struct {
	Code    uint32
	Seconds float32
}

// WeaponUpdate is what one update of a weapon in hand says.
type WeaponUpdate struct {
	HasState bool
	State    uint32 // state of the weapon animation block (DecodeWeaponAnimState)
	Rays     []BulletRay
	Cycles   []WeaponCycle
}

// IsWeaponChain reports whether a SPAWN component chain is the one of a weapon
// in hand whose updates DecodeWeaponUpdate can read: ClassWeapon last, and
// before it only the 12-byte, lists and packet components.
func IsWeaponChain(chain []uint32) bool {
	n := len(chain)
	if n < 2 || n > weaponMaxCh || chain[n-1] != ClassWeapon {
		return false
	}
	for _, c := range chain[:n-1] {
		if c != compAux12 && c != compLists && c != compPacket {
			return false
		}
	}
	return true
}

// DecodeWeaponUpdate reads a 0x60 update payload (starting at the archetype
// 0xFE857360) of an entity whose chain passes IsWeaponChain. Every group must
// frame and the D group must end the payload exactly; the D group is tried
// with the Y11S3+ tag sizes first, then with the older ones.
func DecodeWeaponUpdate(pay []byte, chain []uint32) (WeaponUpdate, bool) {
	var u WeaponUpdate
	if len(pay) < 5 || binary.LittleEndian.Uint32(pay) != 0xFE857360 {
		return u, false
	}
	m := pay[4]
	n := len(chain)
	allowed := byte(0x80) | byte((1<<n-1)<<(7-n))
	if m&^allowed != 0 {
		return u, false
	}
	p, ok := 5, true
	if m&0x80 != 0 {
		if _, _, _, _, p, ok = parseTransformGroup(pay, p); !ok {
			return u, false
		}
	}
	for i, c := range chain {
		if m&(1<<(6-i)) == 0 {
			continue
		}
		switch c {
		case compAux12:
			p += 12
			ok = p <= len(pay)
		case compLists:
			p, ok = skipListsGroup(pay, p)
		case compPacket:
			var blob []byte
			blob, p, ok = parsePacketGroup(pay, p)
			if ok && len(blob) > 0 {
				if s, ok2 := DecodeWeaponAnimState(blob); ok2 {
					u.HasState, u.State = true, s.State
				}
			}
		case ClassWeapon:
			d := pay[p:]
			if !readWeaponD(d, weaponDTagSizesWide, &u) && !readWeaponD(d, weaponDTagSizes, &u) {
				return u, false
			}
			p = len(pay)
		}
		if !ok {
			return u, false
		}
	}
	return u, p == len(pay)
}

// readWeaponD walks a D group [u8 n] n x ([u8 tag][value]) and keeps the traces
// and cycles. It fails, leaving u unchanged, when a tag is unknown or the
// group does not end exactly at the end of d.
func readWeaponD(d []byte, sizes map[byte]int, u *WeaponUpdate) bool {
	if len(d) < 1 {
		return false
	}
	var rays []BulletRay
	var cycles []WeaponCycle
	n, p := int(d[0]), 1
	for i := 0; i < n; i++ {
		if p >= len(d) {
			return false
		}
		tag := d[p]
		sz, known := sizes[tag]
		if !known {
			return false
		}
		v := p + 1
		long := false
		if (tag == 0x02 || tag == 0x0A) && v+2 <= len(d) && binary.LittleEndian.Uint16(d[v:])&0x1000 != 0 {
			sz += 32
			long = true
		}
		if tag == 0x0A {
			if c := v + sz - 12; c+4 <= len(d) && binary.LittleEndian.Uint32(d[c:]) == 8 {
				sz += 8
			}
		}
		if v+sz > len(d) {
			return false
		}
		switch tag {
		case 0x06:
			if r, ok := parseBulletRayValue(d[v : v+sz]); ok {
				r.Wide66 = sz == 62
				rays = append(rays, r)
			}
		case 0x0A:
			c := v + 2
			if long {
				c += 32
			}
			cycles = append(cycles, WeaponCycle{binary.LittleEndian.Uint32(d[c:]), f32(d, c+8)})
		}
		p = v + sz
	}
	if p != len(d) {
		return false
	}
	u.Rays, u.Cycles = rays, cycles
	return true
}
