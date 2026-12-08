package format

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// HUD tree of Dissect V4 (Y6S1), section 0x0BDD8FA9.
//
// The payload has the modern envelope, [u8 4] then 4 x [u32 len][body], but
// each body is an object tree, not an operation list. Channel 0 is the match
// view model, channel 1 the killfeed root, channel 3 the round info root;
// channel 2 is always empty.
//
// The registry row (prelude block) holds the full tree of each channel; every
// timed record is a delta that walks the whole tree again.
//
// Full object:  [u64 mask][u64 id] fields of the set bits, in bit order.
// Bit 0 is the id. Fields are values (fixed width, or S = [u64 len][bytes]),
// references (R) and arrays (AR of objects, AV8 of u64). An array uses one
// header bit, then one bit per element: its first field bit after the
// header is header+1+count, so field bits after an array move with its
// length.
//
// R, set:   01 = cleared (field absent) | 00 [u32 class] (class 0 = null,
//           else a full object).
// AR, set:  [u32 count], then per element: 00 [u32 class] object (class 0 =
//           null) | 01 [u64 id] = a reference to an object owned elsewhere.
//
// Delta of an object: [u64 mask]. Mask bit 0 means the object is written
// again in full ([u64 id], same id, then the set fields; its children are
// dropped). Otherwise set fields are written as above, and the unset ones are
// walked: a present R writes 00 and, unless it is null, the child's delta; an
// absent R writes nothing. Unset array elements are walked: an owned object
// writes 00 and its delta, a reference writes 01. A reference whose target
// is no longer owned in the tree writes 00 and the target's delta.
// Unset value fields write nothing.

// HudKindV4 is the type of one field.
type HudKindV4 uint8

const (
	HudV1  HudKindV4 = iota + 1 // 1-byte value
	HudV4                       // 4-byte value
	HudV8                       // 8-byte value
	HudS                        // [u64 len][len bytes]
	HudR                        // reference to a child object
	HudAR                       // array of child objects or references
	HudAV8                      // array of u64 values
	HudU                        // field seen set nowhere: width unknown
)

// HudRootV4 is the pseudo class of the channel root objects (channel 0, 1, 3).
func HudRootV4(channel int) uint32 { return uint32(channel) }

// HudSchemaV4 gives the fields of each class, in bit order (bit 1 first).
// Built from the ten Y6S1 rounds: with it every registry row and every timed
// record of the HUD section is read to its last byte. Fields that are never
// set in a timed record are only constrained by the width sum of the full
// objects; their split is the Y8S1 field order.
var HudSchemaV4 = map[uint32][]HudKindV4{}

var hudSchemaV4Src = map[uint32]string{
	0: "R R R S S R 8 8 4 AR AR", // match view model
	1: "8 AR",                    // killfeed root
	3: "S S S 4 4 4 4 4 4 4 4 1 4 1 1",

	0x210073FA: "S 1 1 4",
	0x12C6B1D2: "S 4 4 AR 4 AV8 AV8 AV8 R", // team: players at bit 4
	0x97E85927: "R R R R 8 S 8 1 8 4 R R S R 4 R 1 8",
	0x3FC6980C: "4 4 4 4 4 4",
	0x7BB59F57: "R R R R R R 4 4 1 1 1 1 1 1 1",
	0x0A69449F: "1 R R 4 R 1 4 4 1 4 1 1 1 S 4 1 1 R 4 4 1 1 4 4 1 1 1 1",
	0xE02BAA0E: "1 R R 4 R R R 4 1 1 1 4 4 1 1",
	0x0BE199AF: "4 4 4 4 8 1 4 4 1 1 1 1 1 R 1",
	0xF68158C4: "1 1 4 4",
	0x8BB448C3: "1 1 4",
	0x67DE8278: "R",
	0x2E4E2674: "8 8",
	0xFAF85FEC: "8 8",
	0x85CC855F: "",
	0xA191A518: "4 4 4 4 4",
	0x6412514C: "S 4 1 4",
	0x4F3DD833: "1 1 1 1",
	0x22778671: "8 8 1 8 1 S 8 R",
	0x69642CED: "S 4",
	0x426A31A4: "S 4 S 4 4 4",
	0x133A205E: "8 R",
	0xF36B21B2: "4 1 4 S S",
	0x55261262: "AR",
	0xC4EB30B4: "8 R 4 1",
	0x9D137314: "1 1 1 4 1",
	0x50541AD7: "4 S 1",
	0x8849C2B6: "1 1 1",
	0xA9A2B4C9: "1 1 1 4",
	0xF63E74A4: "1 1 4 1",
	0x9C6CD029: "8 R 4 1",
	0x47699D2B: "4 S S 4 S 4 4 1 8 1 4 4 4 1 U 1", // killfeed item
}

func init() {
	for cls, src := range hudSchemaV4Src {
		HudSchemaV4[cls] = ParseHudKindsV4(src)
	}
}

// ParseHudKindsV4 reads a space-separated field list (1, 4, 8, S, R, AR,
// AV8, U).
func ParseHudKindsV4(src string) []HudKindV4 {
	var out []HudKindV4
	for _, f := range strings.Fields(src) {
		k := map[string]HudKindV4{"1": HudV1, "4": HudV4, "8": HudV8, "S": HudS, "R": HudR,
			"AR": HudAR, "AV8": HudAV8, "U": HudU}[f]
		if k == 0 {
			panic("hud_v4: bad kind " + f)
		}
		out = append(out, k)
	}
	return out
}

// HudNodeV4 is one object of the tree.
type HudNodeV4 struct {
	Class uint32
	ID    uint64
	Kids  map[int]*HudNodeV4 // present R fields by field index; nil = null
	Arr   map[int][]HudElemV4
}

// HudElemV4 is one array element: an owned object, a null, a reference by
// id, or (AV8) a value.
type HudElemV4 struct {
	Node *HudNodeV4
	Ref  uint64 // non-zero: reference to the object with this id
}

// HudSpanKindV4 classifies the bytes the decoder reads.
type HudSpanKindV4 uint8

const (
	HudSpanStruct HudSpanKindV4 = iota + 1 // masks, tags, counts, string lengths, channel lengths
	HudSpanClass                           // class of a new object
	HudSpanID                              // object id, reference id
	HudSpanString                          // string bytes
	HudSpanValue                           // fixed-width values
)

// HudStateV4 is the tree of the four channels.
type HudStateV4 struct {
	Schema map[uint32][]HudKindV4
	Roots  [4]*HudNodeV4
	reg    map[uint64]*HudNodeV4
}

// HudSpanFn receives [a, z) offsets in the payload and their kind.
type HudSpanFn func(a, z int, k HudSpanKindV4)

type hudErr struct {
	what string
	at   int
}

func (e hudErr) Error() string { return fmt.Sprintf("hud v4: %s at %d", e.what, e.at) }

type hudUndo struct {
	n    *HudNodeV4
	arr  bool
	fi   int
	had  bool
	kid  *HudNodeV4
	elem []HudElemV4
}

type hudWalker struct {
	st    *HudStateV4
	b     []byte
	p, e  int
	span  HudSpanFn
	undo  []hudUndo
	fresh []uint64 // ids registered by this walk
	err   error
}

func (w *hudWalker) fail(what string) {
	if w.err == nil {
		w.err = hudErr{what, w.p}
	}
}

func (w *hudWalker) emit(a, z int, k HudSpanKindV4) {
	if w.span != nil && w.err == nil && z > a {
		w.span(a, z, k)
	}
}

func (w *hudWalker) need(n int) bool {
	if w.err != nil {
		return false
	}
	if n < 0 || w.p+n > w.e {
		w.fail("eof")
		return false
	}
	return true
}

func (w *hudWalker) u8() int {
	if !w.need(1) {
		return 0
	}
	w.p++
	w.emit(w.p-1, w.p, HudSpanStruct)
	return int(w.b[w.p-1])
}

func (w *hudWalker) u32(k HudSpanKindV4) uint32 {
	if !w.need(4) {
		return 0
	}
	w.p += 4
	w.emit(w.p-4, w.p, k)
	return binary.LittleEndian.Uint32(w.b[w.p-4:])
}

func (w *hudWalker) u64(k HudSpanKindV4) uint64 {
	if !w.need(8) {
		return 0
	}
	w.p += 8
	w.emit(w.p-8, w.p, k)
	return binary.LittleEndian.Uint64(w.b[w.p-8:])
}

func (w *hudWalker) value(k HudKindV4) {
	n := 0
	switch k {
	case HudV1:
		n = 1
	case HudV4:
		n = 4
	case HudV8, HudAV8:
		n = 8
	case HudS:
		l := w.u64(HudSpanStruct)
		if l > 4096 {
			w.fail("string length")
			return
		}
		if w.need(int(l)) {
			w.p += int(l)
			w.emit(w.p-int(l), w.p, HudSpanString)
		}
		return
	default:
		w.fail("unknown field width")
		return
	}
	if w.need(n) {
		w.p += n
		w.emit(w.p-n, w.p, HudSpanValue)
	}
}

func (w *hudWalker) setKid(n *HudNodeV4, fi int, kid *HudNodeV4, present bool) {
	old, had := n.Kids[fi]
	w.undo = append(w.undo, hudUndo{n: n, fi: fi, had: had, kid: old})
	if present {
		n.Kids[fi] = kid
	} else {
		delete(n.Kids, fi)
	}
}

func (w *hudWalker) setArr(n *HudNodeV4, fi int, a []HudElemV4, present bool) {
	old, had := n.Arr[fi]
	w.undo = append(w.undo, hudUndo{n: n, arr: true, fi: fi, had: had, elem: old})
	if present {
		n.Arr[fi] = a
	} else {
		delete(n.Arr, fi)
	}
}

func (w *hudWalker) rollback() {
	for i := len(w.undo) - 1; i >= 0; i-- {
		u := w.undo[i]
		switch {
		case u.arr && u.had:
			u.n.Arr[u.fi] = u.elem
		case u.arr:
			delete(u.n.Arr, u.fi)
		case u.had:
			u.n.Kids[u.fi] = u.kid
		default:
			delete(u.n.Kids, u.fi)
		}
	}
	for _, id := range w.fresh {
		delete(w.st.reg, id)
	}
	w.undo, w.fresh = nil, nil
}

// newObj reads [u32 class] and, for a non-zero class, a full object.
func (w *hudWalker) newObj() *HudNodeV4 {
	cls := w.u32(HudSpanClass)
	if w.err != nil || cls == 0 {
		return nil
	}
	if _, ok := w.st.Schema[cls]; !ok {
		w.fail(fmt.Sprintf("unknown class %08X", cls))
		return nil
	}
	return w.full(cls, w.u64(HudSpanStruct), nil)
}

// full reads the id and fields of an object whose mask was just read. into,
// when not nil, is the object written again in place.
func (w *hudWalker) full(cls uint32, mask uint64, into *HudNodeV4) *HudNodeV4 {
	if mask&1 == 0 {
		w.fail("full object without id bit")
		return nil
	}
	id := w.u64(HudSpanID)
	if w.err != nil {
		return nil
	}
	if id == 0 || id>>32 != 0 {
		w.fail("object id")
		return nil
	}
	n := into
	if n == nil {
		n = &HudNodeV4{Class: cls, ID: id, Kids: map[int]*HudNodeV4{}, Arr: map[int][]HudElemV4{}}
		if _, ok := w.st.reg[id]; !ok {
			w.fresh = append(w.fresh, id)
		}
		w.st.reg[id] = n
	} else if id != n.ID {
		w.fail("object written again with another id")
		return nil
	}
	w.fields(n, mask, true)
	return n
}

func (w *hudWalker) elemFull(k HudKindV4) HudElemV4 {
	if k == HudAV8 {
		w.value(HudV8)
		return HudElemV4{}
	}
	switch w.u8() {
	case 0:
		return HudElemV4{Node: w.newObj()}
	case 1:
		id := w.u64(HudSpanID)
		if w.err == nil && (id == 0 || id>>32 != 0) {
			w.fail("reference id")
		}
		return HudElemV4{Ref: id}
	}
	w.fail("element tag")
	return HudElemV4{}
}

func (w *hudWalker) elemWalk(k HudKindV4, el HudElemV4) {
	if k == HudAV8 {
		return
	}
	t := w.u8()
	if w.err != nil {
		return
	}
	switch {
	case el.Node != nil && t == 0:
		w.delta(el.Node)
	case el.Ref != 0 && t == 1:
	case el.Ref != 0 && t == 0 && w.st.reg[el.Ref] != nil:
		w.delta(w.st.reg[el.Ref]) // target no longer owned elsewhere
	case el.Node == nil && el.Ref == 0 && t == 1:
		// null element
	default:
		w.fail("element walk tag")
	}
}

func (w *hudWalker) fields(n *HudNodeV4, mask uint64, isFull bool) {
	kinds, ok := w.st.Schema[n.Class]
	if !ok {
		w.fail(fmt.Sprintf("unknown class %08X", n.Class))
		return
	}
	b := uint(1)
	for fi, k := range kinds {
		if w.err != nil {
			return
		}
		if k == HudAR || k == HudAV8 {
			hb := b
			old := n.Arr[fi]
			set := hudBit(mask, hb)
			c := 0
			switch {
			case set:
				c = int(w.u32(HudSpanStruct))
				if c > 4096 {
					w.fail("array count")
					return
				}
			case !isFull:
				c = len(old)
			}
			out := make([]HudElemV4, 0, c)
			for i := 0; i < c && w.err == nil; i++ {
				dirty := hudBit(mask, hb+1+uint(i))
				if dirty {
					out = append(out, w.elemFull(k))
					continue
				}
				if i >= len(old) {
					w.fail("new array element without its bit")
					return
				}
				w.elemWalk(k, old[i])
				out = append(out, old[i])
			}
			if set || c > 0 {
				w.setArr(n, fi, out, true)
			}
			b = hb + 1 + uint(c)
			continue
		}
		if hudBit(mask, b) {
			if k == HudR {
				switch w.u8() {
				case 1:
					w.setKid(n, fi, nil, false)
				case 0:
					kid := w.newObj()
					w.setKid(n, fi, kid, true)
				default:
					w.fail("reference tag")
				}
			} else {
				w.value(k)
			}
		} else if !isFull && k == HudR {
			if kid, present := n.Kids[fi]; present {
				if w.u8() != 0 {
					w.fail("walk tag")
				} else if kid != nil {
					w.delta(kid)
				}
			}
		}
		b++
	}
	if w.err == nil && b < 64 && mask>>b != 0 {
		w.fail("mask bits past the last field")
	}
}

func (w *hudWalker) delta(n *HudNodeV4) {
	mask := w.u64(HudSpanStruct)
	if w.err != nil {
		return
	}
	if mask&1 == 1 {
		for fi := range n.Kids {
			w.setKid(n, fi, nil, false)
		}
		for fi := range n.Arr {
			w.setArr(n, fi, nil, false)
		}
		w.full(n.Class, mask, n)
		return
	}
	w.fields(n, mask, false)
}

// hudBit reports mask bit i; bits past 63 are clear.
func hudBit(mask uint64, i uint) bool { return i < 64 && mask>>i&1 == 1 }

// hudChannels splits the envelope into its four channel bodies.
func hudChannels(b []byte) (bodies [4][2]int, ok bool) {
	if len(b) < 1 || b[0] != 4 {
		return bodies, false
	}
	p := 1
	for i := 0; i < 4; i++ {
		if p+4 > len(b) {
			return bodies, false
		}
		l := int(binary.LittleEndian.Uint32(b[p:]))
		p += 4
		if l < 0 || p+l > len(b) {
			return bodies, false
		}
		bodies[i] = [2]int{p, p + l}
		p += l
	}
	return bodies, p == len(b)
}

// ParseHudSnapshotV4 reads the registry row of the HUD section: the full tree
// of each non-empty channel. span, if not nil, receives every byte read.
func ParseHudSnapshotV4(b []byte, span HudSpanFn) (*HudStateV4, error) {
	return parseHudSnapshotV4(b, HudSchemaV4, span)
}

func parseHudSnapshotV4(b []byte, schema map[uint32][]HudKindV4, span HudSpanFn) (*HudStateV4, error) {
	bodies, ok := hudChannels(b)
	if !ok {
		return nil, hudErr{"envelope", 0}
	}
	st := &HudStateV4{Schema: schema, reg: map[uint64]*HudNodeV4{}}
	w := &hudWalker{st: st, b: b, span: span}
	w.emit(0, 1, HudSpanStruct)
	for ch, bd := range bodies {
		w.emit(bd[0]-4, bd[0], HudSpanStruct)
		if bd[0] == bd[1] {
			continue
		}
		w.p, w.e = bd[0], bd[1]
		mask := w.u64(HudSpanStruct)
		root := w.full(HudRootV4(ch), mask, nil)
		if w.err == nil && w.p != w.e {
			w.fail("trailing bytes")
		}
		if w.err != nil {
			return nil, w.err
		}
		st.Roots[ch] = root
	}
	return st, nil
}

// Apply reads one timed record and updates the tree. On error the tree is
// left as it was.
func (st *HudStateV4) Apply(b []byte, span HudSpanFn) error {
	bodies, ok := hudChannels(b)
	if !ok {
		return hudErr{"envelope", 0}
	}
	var spans [][3]int
	collect := func(a, z int, k HudSpanKindV4) { spans = append(spans, [3]int{a, z, int(k)}) }
	if span == nil {
		collect = nil
	}
	w := &hudWalker{st: st, b: b, span: collect}
	w.emit(0, 1, HudSpanStruct)
	for ch, bd := range bodies {
		w.emit(bd[0]-4, bd[0], HudSpanStruct)
		if bd[0] == bd[1] {
			continue
		}
		if st.Roots[ch] == nil {
			w.rollback()
			return hudErr{"channel without a tree", bd[0]}
		}
		w.p, w.e = bd[0], bd[1]
		w.delta(st.Roots[ch])
		if w.err == nil && w.p != w.e {
			w.fail("trailing bytes")
		}
		if w.err != nil {
			err := w.err
			w.rollback()
			return err
		}
	}
	for _, s := range spans {
		span(s[0], s[1], HudSpanKindV4(s[2]))
	}
	return nil
}

// Lookup returns the object with this id, or nil.
func (st *HudStateV4) Lookup(id uint64) *HudNodeV4 { return st.reg[id] }
