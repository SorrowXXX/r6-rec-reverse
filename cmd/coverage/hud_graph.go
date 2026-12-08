package main

import "encoding/binary"

// HUD object graph (H-569): the reference operations 0x1A / 0x1B / 0x1E of
// the HUDChannel link view-model objects. A pre-pass over the file collects
// the class every target ref is written with and the lot roots; the grammar
// then marks a receiver, target or class as decoded only when it agrees with
// that graph:
//
//   - a target ref always carries the same class, and a null ref class 0;
//   - an explicit receiver (0x23 / 0x1B) is a lot root or a target of some
//     reference operation of the file;
//   - a lot root always comes with the same lot class.
type hudGraph struct {
	cls      map[uint64]uint32 // target ref -> class
	clsBad   map[uint64]bool   // target refs seen with two classes
	rootCls  map[uint64]uint32 // lot root -> lot class
	rootBad  map[uint64]bool   // lot roots seen with two classes
	hasNulls bool
}

func newHUDGraph() *hudGraph {
	return &hudGraph{
		cls: map[uint64]uint32{}, clsBad: map[uint64]bool{},
		rootCls: map[uint64]uint32{}, rootBad: map[uint64]bool{},
	}
}

// hudLink is one reference or lot root read by hudWalk.
type hudLink struct {
	root bool // lot root (ref, cls = lot class) rather than a target
	ref  uint64
	cls  uint32
}

// addPayload walks one HUDChannel payload (or its prelude block) and adds its
// links, only if the payload reads exactly to its last byte.
func (g *hudGraph) addPayload(b []byte, p, e int) bool {
	var links []hudLink
	c := &cur{b: b, p: p, e: e, o: &out{}}
	k := c.u8()
	for i := 0; i < k && !c.bad; i++ {
		l := int(c.u32())
		if !c.need(l) {
			return false
		}
		end := c.p + l
		for c.p < end && !c.bad {
			switch c.u8() {
			case 0x18:
			case 0x19:
				c.u64()
			default:
				return false
			}
			root := c.u64()
			cls := c.u32()
			n := int(c.u32())
			links = append(links, hudLink{true, root, cls})
			for j := 0; j < n && !c.bad && c.p <= end; j++ {
				switch c.u8() {
				case 0x22:
					c.u32()
					c.take(c.u8(), levelFramed)
				case 0x23:
					c.u64()
					c.u32()
					c.take(c.u8(), levelFramed)
				case 0x26:
					c.u32()
					c.u32()
					c.take(c.u8(), levelFramed)
				case 0x1A:
					c.u32()
					links = append(links, hudLink{false, c.u64(), c.u32()})
				case 0x1B:
					c.u64()
					c.u32()
					links = append(links, hudLink{false, c.u64(), c.u32()})
				case 0x1E:
					c.u32()
					c.u32()
					links = append(links, hudLink{false, c.u64(), c.u32()})
				default:
					return false
				}
			}
		}
		if c.p != end {
			return false
		}
	}
	if c.bad || c.p != e {
		return false
	}
	for _, ln := range links {
		m, bad := g.cls, g.clsBad
		if ln.root {
			m, bad = g.rootCls, g.rootBad
		}
		if old, ok := m[ln.ref]; ok && old != ln.cls {
			bad[ln.ref] = true
		}
		m[ln.ref] = ln.cls
	}
	return true
}

// targetOK reports whether (ref, cls) agrees with the graph: a null ref with
// class 0, or a ref always written with this class.
func (g *hudGraph) targetOK(ref uint64, cls uint32) bool {
	if ref == 0 {
		return cls == 0
	}
	c, ok := g.cls[ref]
	return ok && c == cls && cls != 0 && !g.clsBad[ref]
}

// receiverOK reports whether ref is a known object: a lot root or a target
// with a single class.
func (g *hudGraph) receiverOK(ref uint64) bool {
	if _, ok := g.rootCls[ref]; ok && !g.rootBad[ref] {
		return true
	}
	c, ok := g.cls[ref]
	return ok && c != 0 && !g.clsBad[ref]
}

// rootOK reports whether a lot root always comes with this class.
func (g *hudGraph) rootOK(ref uint64, cls uint32) bool {
	c, ok := g.rootCls[ref]
	return ok && c == cls && !g.rootBad[ref]
}

// collectHUDGraph runs the pre-pass over the HUDChannel entries and the
// prelude blocks that read as HUD payloads.
func (s *scanner) collectHUDGraph() {
	g := newHUDGraph()
	found := false
	for _, sc := range s.secs {
		if sc.hash != secProps {
			continue
		}
		found = true
		for _, en := range sc.entries {
			if en[2] > 0 {
				g.addPayload(s.b, en[0]+12, en[0]+12+en[2])
			}
		}
	}
	if !found {
		return
	}
	for _, bl := range s.blocks {
		if bl.n > 0 {
			g.addPayload(s.b, bl.off, bl.off+bl.n)
		}
	}
	s.hud = g
}

// markOpGraph marks the opcode and value length of an operation that starts at
// start (structLevel), and its explicit receiver and its target + class when
// they agree with the object graph (H-569).
func (s *scanner) markOpGraph(c *cur, start, op int, hasLen bool) {
	if c.bad {
		return
	}
	le := binary.LittleEndian
	c.markAt(start, start+1, structLevel)
	recv := op == 0x23 || op == 0x1B
	hdr := 5 // opcode + hash
	if recv {
		hdr += 8
	}
	if op == 0x26 || op == 0x1E {
		hdr += 4 // array index
	}
	if hasLen {
		c.markAt(start+hdr, start+hdr+1, structLevel)
	}
	if s.hud == nil {
		return
	}
	if recv && s.hud.receiverOK(le.Uint64(c.b[start+1:])) {
		c.markAt(start+1, start+9, levelDecoded)
	}
	if !hasLen {
		if s.hud.targetOK(le.Uint64(c.b[start+hdr:]), le.Uint32(c.b[start+hdr+8:])) {
			c.markAt(start+hdr, start+hdr+12, levelDecoded)
		}
	}
}
