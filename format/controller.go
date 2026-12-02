package format

// ControllerElem is one element of a ControllerChannel payload.
//
// Two bit layouts exist across seasons (H-326 for Y11S1; H-333 for Y11S4,
// where the 1-byte f&0x40 field was removed and bits above f&0x20 shifted
// right by one):
//
// Y11S1 layout (validated 100.000 % of entries on 79 rounds):
//
//	[id64 account][u8 f][u8 g]
//	+ [u8]                        if f&0x08
//	+ [u8]                        if f&0x10
//	+ [u8 h]                      if f&0x20
//	+ 1 byte                      if f&0x40
//	+ ref8 observed entity        if f&0x80
//	+ 2 x f32                     if g&0x08
//	+ ref8 player entity (pawn)   if g&0x02
//	+ id64 spectated account      if g&0x04
//	+ [u32 n][n x (id64, u8)]     if g&0x10
//
// Y11S4 layout (100.000 % of entries on 11 rounds):
//
//	[id64 account][u8 f][u8 g]
//	+ [u8]                        if f&0x08
//	+ [u8]                        if f&0x10
//	+ [u8 h]                      if f&0x20
//	+ ref8 observed entity        if f&0x40
//	+ 2 x f32                     if g&0x04
//	+ ref8 player entity (pawn)   if g&0x01
//	+ id64 spectated account      if g&0x02
//	+ [u32 n][n x (id64, u8)]     if g&0x08
type ControllerElem struct {
	Tick             int // -1 for the prelude block
	AccountID        uint64
	F, G             byte
	Observed         uint64 // entity observed by this player (f&0x80 Y11S1 / f&0x40 Y11S4)
	Pawn             uint64 // entity ref of the player's pawn (g&0x02 Y11S1 / g&0x01 Y11S4)
	SpectatedAccount uint64 // spectated player's account id64 when dead (g&0x04 Y11S1 / g&0x02 Y11S4)
	hasPawn          bool
	hasSpectated     bool
}

// HasPawn reports whether the element carries the pawn reference.
func (e *ControllerElem) HasPawn() bool { return e.hasPawn }

// HasSpectated reports whether the element carries a spectated account id64.
func (e *ControllerElem) HasSpectated() bool { return e.hasSpectated }

// parseController reads one payload [u8 n] n x element; exact or rejected.
// When y11s4 is false it uses the Y11S1 bit layout (H-326); when true it uses
// the Y11S4 shifted layout (H-333).
func parseController(b []byte, p, e, tick int, y11s4 bool, out []ControllerElem) ([]ControllerElem, bool) {
	n0 := len(out)
	c := &cursor{b: b, p: p, e: e}
	n := c.u8()
	for i := 0; i < n && !c.bad; i++ {
		el := ControllerElem{Tick: tick}
		el.AccountID = c.u64()
		el.F = byte(c.u8())
		el.G = byte(c.u8())
		if el.F&0x08 != 0 {
			c.u8()
		}
		if el.F&0x10 != 0 {
			c.u8()
		}
		if el.F&0x20 != 0 {
			c.u8()
		}
		if !y11s4 {
			if el.F&0x40 != 0 {
				c.u8()
			}
			if el.F&0x80 != 0 {
				el.Observed = c.u64()
			}
			if el.G&0x08 != 0 {
				c.bytes(8)
			}
			if el.G&0x02 != 0 {
				el.Pawn = c.u64()
				el.hasPawn = true
			}
			if el.G&0x04 != 0 {
				el.SpectatedAccount = c.u64()
				el.hasSpectated = true
			}
			if el.G&0x10 != 0 {
				cnt := int(c.u32())
				if c.bad || cnt < 0 || cnt > (e-c.p)/9 {
					c.bad = true
					break
				}
				c.bytes(9 * cnt)
			}
		} else {
			if el.F&0x80 != 0 || el.G&0xF0 != 0 {
				c.bad = true
				break
			}
			if el.F&0x40 != 0 {
				el.Observed = c.u64()
			}
			if el.G&0x04 != 0 {
				c.bytes(8)
			}
			if el.G&0x01 != 0 {
				el.Pawn = c.u64()
				el.hasPawn = true
			}
			if el.G&0x02 != 0 {
				el.SpectatedAccount = c.u64()
				el.hasSpectated = true
			}
			if el.G&0x08 != 0 {
				cnt := int(c.u32())
				if c.bad || cnt < 0 || cnt > (e-c.p)/9 {
					c.bad = true
					break
				}
				c.bytes(9 * cnt)
			}
		}
		if !c.bad {
			out = append(out, el)
		}
	}
	if c.bad || c.p != e {
		return out[:n0], false
	}
	return out, true
}

// detectControllerY11S4 scores both layouts on the section entries and returns
// true when the Y11S4 shifted layout reads strictly more entries exactly.
func detectControllerY11S4(b []byte, sc *Section) bool {
	var ok1, ok4 int
	var tmp []ControllerElem
	for _, en := range sc.Entries {
		if en.Len == 0 {
			continue
		}
		if _, ok := parseController(b, en.Off, en.Off+en.Len, en.Tick, false, tmp[:0]); ok {
			ok1++
		}
		if _, ok := parseController(b, en.Off, en.Off+en.Len, en.Tick, true, tmp[:0]); ok {
			ok4++
		}
	}
	return ok4 > ok1
}

// ControllerElems returns the ControllerChannel elements of the prelude block
// (Tick = -1) and of every section entry that reads exactly. It automatically
// selects the Y11S1 (H-326) or Y11S4 (H-333) bit layout for the file.
func ControllerElems(b []byte, f *File) []ControllerElem {
	sc := f.Section(ControllerChannel)
	if sc == nil {
		return nil
	}
	y11s4 := detectControllerY11S4(b, sc)
	var out []ControllerElem
	for _, bl := range f.Blocks {
		if bl.Len == 0 {
			continue
		}
		out, _ = parseController(b, bl.Off, bl.Off+bl.Len, preludeTick, y11s4, out)
	}
	for _, en := range sc.Entries {
		if en.Len == 0 {
			continue
		}
		out, _ = parseController(b, en.Off, en.Off+en.Len, en.Tick, y11s4, out)
	}
	return out
}
