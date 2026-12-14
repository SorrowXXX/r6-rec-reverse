package main

import (
	"encoding/binary"
	"fmt"
	"math/rand"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// level is how well a byte is understood. Levels only ever go up.
type level uint8

const (
	levelUnknown level = iota // nothing known
	levelFramed               // structure / boundaries known, meaning not
	// levelConstant: the bytes hold the one value they hold on every record of
	// the sample (fixed for all files, or fixed per round / entity class where
	// the grammar says so), and the grammar checked that value on this record.
	// The meaning is "unused / reserved as far as the replays show": the byte
	// is accounted for, not understood (H-600).
	levelConstant
	levelProbable // meaning guessed from value patterns
	levelDecoded  // meaning confirmed against ground truth
	numLevels     = int(levelDecoded) + 1
)

var levelNames = [...]string{"unknown", "framed", "constant", "probable", "decoded"}

func (l level) String() string { return levelNames[l] }

// Region of the decompressed replay: the prelude, or one section (named by its
// hash), or "unframed" when the file model does not apply.
type Region struct {
	Name  string `json:"name"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// recordRef is one entity record [ref u64][size u32][archetype u32][body] of
// section 0xE3C4A520 (or of its prelude block).
type recordRef struct {
	off, end int
	key      string
	parsed   bool // body read to its last byte by the record grammar
}

type tlvHit struct {
	hash   uint32
	length int // value length; -1 for reference operations (0x1A/0x1B/0x1E)
	value  []byte
	region string
}

// grammarStat counts how many entries of a section (or prelude blocks) a
// grammar reads exactly, to the last byte.
type grammarStat struct {
	Entries   int   `json:"entries"`
	EntriesOK int   `json:"entriesOK"`
	Bytes     int64 `json:"bytes"`
	BytesOK   int64 `json:"bytesOK"`
}

type section struct {
	hash     uint32
	off, end int
	entries  [][3]int // entry header offset, tick, payload length
}

type preludeBlock struct {
	off, n int
	owner  string // section hash the block was attributed to, "" if none
}

type scanner struct {
	b       []byte
	lv      []level
	regions []Region
	records []recordRef
	tlvs    []tlvHit
	stats   map[string]*grammarStat // by section name (+ "prelude blocks")
	classes map[uint64]int          // entity ref -> SPAWN size (entity class)
	// classHash: entity ref -> last hash of the SPAWN class chain
	classHash    map[uint64]uint32
	spawnChain   map[uint64][]uint32 // entity ref -> ordered SPAWN component chain
	spawnAsset   map[uint64]uint64   // entity ref -> SPAWN archetype UID
	spawnParent  map[uint64]uint64   // entity ref -> SPAWN parent ref
	secs         []section
	blocks       []preludeBlock
	preludeKinds []uint32                // deterministic channel hash per prelude block from V7/V8 Track Directory
	hud          *hudGraph               // HUDChannel object graph (H-569), nil before the pre-pass
	snd          *soundKeys              // SoundChannel List 7 keys (H-572), nil before the pre-pass
	fx           *fxLive                 // FXChannel live ids (H-573), nil before the pre-pass
	decalFX      map[int]uint8           // DecalChannel records seen by the FXChannel (H-578)
	hasTimeTable bool                    // true when entry ticks are calibrated by the V7/V8 Frame Time Table
	ctrlLayout   format.ControllerLayout // file-wide ControllerChannel layout (Y11S1, Y11S3, or Y11S4)
	updEra       format.UpdateEra        // file-wide FC-UPDATE group layout (H-451)
	tlLayout     int                     // file-wide TimelineChannel layout (0=auto, 1=Y11S3+ typed, 2=Y11S2 5-list, 3=Y11S1 57/41 B)
	framed       bool
	shuffle      bool // control: shuffle entry payloads before reading them
	maxPrelude   int  // prelude blocks to try (0 = 40); set for container views
	view         bool // the bytes are a container view (containerView), not file bytes
	// secClasses, when aligned with secs, gives the entity class of each
	// V4 entity stream section (container views, see containerView).
	secClasses []uint32
	codeVer    int                 // header code (0 if unknown)
	places     *soundPlaces        // sound positions and directions that another channel proves
	roundFirst map[roundKey]uint64 // values seen first in this round (takeRoundConst)
	preY10     []format.PreY10Era  // pre-Y9S2 update layouts to try (nil from Y9S2 on)
	hudV4      *format.HudStateV4  // V4 HUD tree after the records read so far (gHud)
}

func newScanner(b []byte) *scanner {
	return &scanner{
		b:           b,
		lv:          make([]level, len(b)),
		stats:       map[string]*grammarStat{},
		classes:     map[uint64]int{},
		classHash:   map[uint64]uint32{},
		spawnChain:  map[uint64][]uint32{},
		spawnAsset:  map[uint64]uint64{},
		spawnParent: map[uint64]uint64{},
		roundFirst:  map[roundKey]uint64{},
	}
}

// isPlayerRef reports whether ref is a player pawn. Some deployed objects (e.g.
// Flores drones) end their chain with the same hash: they have no player
// component (0xDDA8C5A6).
func (s *scanner) isPlayerRef(ref uint64) bool {
	if chain := s.spawnChain[ref]; len(chain) > 0 {
		for _, h := range chain {
			if h == 0xDDA8C5A6 {
				return s.classHash[ref] == classPlayerHash
			}
		}
		return false
	}
	cls := s.classes[ref]
	return cls == classPlayer || cls == classPlayerY11S4
}

func (s *scanner) isDroneRef(ref uint64) bool {
	return s.classHash[ref] == classDroneHash
}

func (s *scanner) mark(a, z int, l level) {
	if a < 0 {
		a = 0
	}
	if z > len(s.b) {
		z = len(s.b)
	}
	for i := a; i < z; i++ {
		if s.lv[i] < l {
			s.lv[i] = l
		}
	}
}

func (s *scanner) u32(i int) uint32 { return binary.LittleEndian.Uint32(s.b[i:]) }

func (s *scanner) regionAt(off int) string {
	for _, r := range s.regions {
		if off >= r.Start && off < r.End {
			return r.Name
		}
	}
	return "?"
}

func secName(h uint32) string { return fmt.Sprintf("0x%08X", h) }

func (s *scanner) stat(name string) *grammarStat {
	st := s.stats[name]
	if st == nil {
		st = &grammarStat{}
		s.stats[name] = st
	}
	return st
}

// ---- Parsing cursor --------------------------------------------------------

type span struct {
	a, z int
	l    level
}

// out collects what a grammar produces; it is applied only when the grammar
// reads its input exactly (commit), so a failed parse leaves no marks.
type out struct {
	spans   []span
	tlvs    []tlvHit
	records []recordRef
	cen     []censusSpan // framed reads, for -census
	// first is the scanner's table of values seen first in this round (file)
	// for the fields that hold one value per round; pend holds the values
	// this entry saw first, added to the table when the entry is committed.
	first map[roundKey]uint64
	pend  []roundVal
}

func (o *out) reset() {
	o.spans, o.tlvs, o.records = o.spans[:0], o.tlvs[:0], o.records[:0]
	o.cen, o.pend = o.cen[:0], o.pend[:0]
}

// roundKey names a field that holds one value per round and class: class is
// the block or component hash (or any id the grammar gives the class), off the
// field offset in it.
type roundKey struct {
	class uint64
	off   int
}

type roundVal struct {
	k roundKey
	v uint64
}

type cur struct {
	b    []byte
	p, e int
	bad  bool
	o    *out
	era  format.UpdateEra // FC-UPDATE group layout of the file (H-451)
	// cls is the entity class of the record being read (its SPAWN asset id,
	// or its class hash when it has none; 0 outside entity records). cenSub
	// splits one read site of the census by a tag the grammar sets.
	cls    uint64
	cenSub uint32
	// listKey / listItem: key of the list being read and index of its item
	// (H-612); listKey 0 when the list key holds no b byte.
	listKey  uint64
	listItem int
	// listX / listA: X and a of the list key being read (Y10S3+, H-610).
	listX, listA int
	// listsChecked: the file is of a season where the list frame flag and
	// the Gun3rd position were checked (H-760, H-761); it also gates the
	// pass entity-4 rules, validated on Y11S1 and Y11S3.
	listsChecked bool
	// code is the header code of the file (0 if unknown).
	code int
	// listItems: type, hash and payload offset of the items of the list
	// being read, for the rules that need the whole list (pass entity-4).
	listItems []listItemAt
	// ref is the entity ref of the record being read (0 outside records).
	ref uint64
	// chain is the SPAWN component chain of the entity being updated, set
	// by gUpdateECS (nil before).
	chain []uint32
}

// listItemAt is one item of the list being read: type, hash and the offset of
// its payload.
type listItemAt struct {
	t   byte
	h   uint32
	pay int
}

func (c *cur) need(n int) bool {
	if c.bad || n < 0 || c.p+n > c.e {
		c.bad = true
		return false
	}
	return true
}

func (c *cur) u8() int {
	if !c.need(1) {
		return 0
	}
	if censusOn {
		c.site(1)
	}
	v := c.b[c.p]
	c.p++
	return int(v)
}

func (c *cur) u16() int {
	if !c.need(2) {
		return 0
	}
	if censusOn {
		c.site(2)
	}
	v := binary.LittleEndian.Uint16(c.b[c.p:])
	c.p += 2
	return int(v)
}

func (c *cur) u32() uint32 {
	if !c.need(4) {
		return 0
	}
	if censusOn {
		c.site(4)
	}
	v := binary.LittleEndian.Uint32(c.b[c.p:])
	c.p += 4
	return v
}

func (c *cur) u64() uint64 {
	if !c.need(8) {
		return 0
	}
	if censusOn {
		c.site(8)
	}
	v := binary.LittleEndian.Uint64(c.b[c.p:])
	c.p += 8
	return v
}

// take marks the next n bytes at level l and advances.
func (c *cur) take(n int, l level) {
	if !c.need(n) {
		return
	}
	if l > levelFramed {
		c.o.spans = append(c.o.spans, span{c.p, c.p + n, l})
	} else if censusOn {
		c.site(n)
	}
	c.p += n
}

// takeConst advances over len(want) bytes. They are constant when they equal
// want on this record, the value the sample always shows there (H-600); any
// other value leaves them framed.
func (c *cur) takeConst(want ...byte) {
	n := len(want)
	if !c.need(n) {
		return
	}
	if string(c.b[c.p:c.p+n]) == string(want) {
		c.o.spans = append(c.o.spans, span{c.p, c.p + n, levelConstant})
	} else if censusOn {
		c.site(n)
	}
	c.p += n
}

// takeZero is takeConst for n zero bytes.
func (c *cur) takeZero(n int) {
	if !c.need(n) {
		return
	}
	for i := 0; i < n; i++ {
		if c.b[c.p+i] != 0 {
			if censusOn {
				c.site(n)
			}
			c.p += n
			return
		}
	}
	c.o.spans = append(c.o.spans, span{c.p, c.p + n, levelConstant})
	c.p += n
}

// takeConstU32 is takeConst for one little-endian u32.
func (c *cur) takeConstU32(v uint32) {
	c.takeConst(byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
}

// constAt marks [a, a+len(want)) constant when the bytes equal want (fields
// already read, or inside a block taken as framed).
func (c *cur) constAt(a int, want ...byte) {
	if c.bad || a < 0 || a+len(want) > c.e {
		return
	}
	if string(c.b[a:a+len(want)]) == string(want) {
		c.o.spans = append(c.o.spans, span{a, a + len(want), levelConstant})
	}
}

// takeRoundConst advances over n <= 8 bytes of a field that holds one value
// per round for its class (key k). They are constant when they equal the value
// the field had on the first record of this round that was read exactly
// (H-600); a later different value leaves them framed.
func (c *cur) takeRoundConst(k roundKey, n int) {
	if !c.need(n) {
		return
	}
	if c.roundConstAt(k, c.p, n) {
		c.o.spans = append(c.o.spans, span{c.p, c.p + n, levelConstant})
	} else if censusOn {
		c.site(n)
	}
	c.p += n
}

// roundConstAt reports whether the n <= 8 bytes at a equal the value seen
// first in this round for key k (and records the value if it is the first).
func (c *cur) roundConstAt(k roundKey, a, n int) bool {
	if n <= 0 || n > 8 || a < 0 || a+n > c.e {
		return false
	}
	var v uint64
	for i := 0; i < n; i++ {
		v |= uint64(c.b[a+i]) << (8 * uint(i))
	}
	if w, ok := c.o.first[k]; ok {
		return w == v
	}
	for _, pv := range c.o.pend {
		if pv.k == k {
			return pv.v == v
		}
	}
	c.o.pend = append(c.o.pend, roundVal{k, v})
	return true
}

// pawnOpKey tags the operator of a pawn in the round table ("OP"): the
// Operators tag value (category 0x039758B9) of its P-packet (H-614).
const pawnOpKey = -0x4F50

// setPawnOp records v as the operator of the pawn being read, unless the round
// already holds one.
func (c *cur) setPawnOp(v uint32) {
	if c.ref == 0 {
		return
	}
	if _, ok := c.pawnOp(); !ok {
		c.o.pend = append(c.o.pend, roundVal{roundKey{c.ref, pawnOpKey}, uint64(v)})
	}
}

// pawnOp returns the operator of the pawn being read, if a P-packet of this
// round named it.
func (c *cur) pawnOp() (uint32, bool) {
	k := roundKey{c.ref, pawnOpKey}
	if w, ok := c.o.first[k]; ok {
		return uint32(w), true
	}
	for _, pv := range c.o.pend {
		if pv.k == k {
			return uint32(pv.v), true
		}
	}
	return 0, false
}

// markBack marks [a, c.p) at level l (fields already read).
func (c *cur) markBack(a int, l level) {
	if !c.bad && l > levelFramed {
		c.o.spans = append(c.o.spans, span{a, c.p, l})
	}
}

// markAt marks [a, z) at level l (fields already read).
func (c *cur) markAt(a, z int, l level) {
	if !c.bad && l > levelFramed {
		c.o.spans = append(c.o.spans, span{a, z, l})
	}
}

// relevel changes the level of the field [a, z) already read. Levels only go up
// when spans overlap, so a field that turns out to be constant needs it.
func (c *cur) relevel(a, z int, l level) {
	for i := len(c.o.spans) - 1; i >= 0; i-- {
		if sp := &c.o.spans[i]; sp.a == a && sp.z == z {
			sp.l = l
			return
		}
	}
}

// structLevel is the level of the structural words of a record body: counts,
// lengths, presence masks and type tags whose value is checked by reading the
// record exactly to its last byte (H-452).
const structLevel = levelDecoded

type savePoint struct{ p, ns, nt, nr, nc, np int }

func (c *cur) save() savePoint {
	return savePoint{c.p, len(c.o.spans), len(c.o.tlvs), len(c.o.records), len(c.o.cen), len(c.o.pend)}
}

func (c *cur) restore(sp savePoint) {
	c.p, c.bad = sp.p, false
	c.o.spans, c.o.tlvs, c.o.records = c.o.spans[:sp.ns], c.o.tlvs[:sp.nt], c.o.records[:sp.nr]
	c.o.cen, c.o.pend = c.o.cen[:sp.nc], c.o.pend[:sp.np]
}

// try runs alternatives until one succeeds (and, if exact, ends at c.e).
func (c *cur) try(exact bool, fns ...func()) bool {
	sp := c.save()
	for _, f := range fns {
		f()
		if !c.bad && (!exact || c.p == c.e) {
			return true
		}
		c.restore(sp)
	}
	c.bad = true
	return false
}

func (s *scanner) commit(o *out) {
	for _, sp := range o.spans {
		s.mark(sp.a, sp.z, sp.l)
	}
	s.tlvs = append(s.tlvs, o.tlvs...)
	s.records = append(s.records, o.records...)
	for _, pv := range o.pend {
		if _, ok := s.roundFirst[pv.k]; !ok {
			s.roundFirst[pv.k] = pv.v
		}
	}
	if censusOn {
		theCensus.add(s, o.cen)
	}
}

// ---- File model (H-300a) -----------------------------------------------------

// frameFile finds the prelude block count x such that the prelude reads as x
// blocks [len u32][u32 0][payload], then u32 0 and (N, x, 0), and the sections
// read exactly to the end of the file.
func (s *scanner) frameFile() bool {
	n := len(s.b)
	maxX := 40
	if s.maxPrelude > 0 {
		maxX = s.maxPrelude
	}
	for x := 1; x <= maxX; x++ {
		p := 0
		var blocks []preludeBlock
		ok := true
		for i := 0; i < x; i++ {
			if p+8 > n || s.u32(p+4) != 0 {
				ok = false
				break
			}
			l := int(s.u32(p))
			if p+8+l > n {
				ok = false
				break
			}
			blocks = append(blocks, preludeBlock{off: p + 8, n: l})
			p += 8 + l
		}
		if !ok || p+16 > n || s.u32(p) != 0 || int(s.u32(p+8)) != x || s.u32(p+12) != 0 {
			continue
		}
		secs, ok := s.walkSections(p + 16)
		if !ok {
			continue
		}
		s.blocks, s.secs = blocks, secs
		// Marks: block headers, trailer, section and entry headers are framed.
		q := 0
		for _, bl := range blocks {
			s.mark(q, bl.off+bl.n, levelFramed)
			q = bl.off + bl.n
		}
		s.mark(q, p+16, levelFramed)
		s.regions = append(s.regions, Region{"prelude", 0, p + 16})
		for _, sc := range secs {
			s.mark(sc.off, sc.end, levelFramed)
			for _, en := range sc.entries {
				// Entry headers are not shuffled by -shuffle, so ticks remain
				// levelProbable in both modes for an identical scoring rule.
				s.mark(en[0], en[0]+4, levelProbable)
			}
			s.regions = append(s.regions, Region{secName(sc.hash), sc.off, sc.end})
		}
		s.scoreFraming(p)
		return true
	}
	return false
}

// scoreFraming scores the words of the file framing (H-300a) once the file
// reads as blocks, trailer at p and sections to its last byte (H-602):
//
//   - block length, block count, section kind, entry count and entry length
//     decide how many bytes follow and which grammar reads them; the walk ends
//     exactly on the last byte of the file (structLevel, H-452 rule);
//   - the zero words the walk checks, the zero word after each entry length
//     and the high byte of the two open section header words are constant
//     (checked here, H-600);
//   - the trailer word N is the tick of the last entry of the file.
//
// A container view (Y6S1 to Y8S2) writes these words itself, with zero in
// the open ones: there they are constant by construction (view).
func (s *scanner) scoreFraming(p int) {
	zero := func(a, n int) {
		for i := a; i < a+n; i++ {
			if s.b[i] != 0 {
				return
			}
		}
		s.mark(a, a+n, levelConstant)
	}
	for _, bl := range s.blocks {
		s.mark(bl.off-8, bl.off-4, structLevel) // block length
		zero(bl.off-4, 4)
	}
	zero(p, 4)
	s.mark(p+8, p+12, structLevel) // block count
	zero(p+12, 4)
	last := -1
	for _, sc := range s.secs {
		if s.grammarFor(sc.hash) != nil {
			s.mark(sc.off, sc.off+4, structLevel) // channel kind
		}
		if s.view {
			zero(sc.off+4, 8)
		} else {
			zero(sc.off+7, 1)
			zero(sc.off+11, 1)
		}
		zero(sc.off+12, 1)
		s.mark(sc.off+13, sc.off+17, structLevel) // entry count
		zero(sc.off+17, 4)
		for _, en := range sc.entries {
			s.mark(en[0]+4, en[0]+8, structLevel) // payload length
			zero(en[0]+8, 4)
			if en[1] > last {
				last = en[1]
			}
		}
	}
	switch n := int(s.u32(p + 4)); {
	case s.view && n == len(s.blocks):
		s.mark(p+4, p+8, levelConstant) // written by the view
	case !s.view && n == last:
		s.mark(p+4, p+8, levelProbable) // N: last tick of the round
	}
}

func (s *scanner) walkSections(p int) ([]section, bool) {
	n := len(s.b)
	var secs []section
	for p < n {
		if p+21 > n || s.b[p+12] != 0 || s.u32(p+17) != 0 {
			return nil, false
		}
		cnt := int(s.u32(p + 13))
		sc := section{hash: s.u32(p), off: p}
		q := p + 21
		for i := 0; i < cnt; i++ {
			if q+12 > n {
				return nil, false
			}
			l := int(s.u32(q + 4))
			if q+12+l > n || l < 0 {
				return nil, false
			}
			sc.entries = append(sc.entries, [3]int{q, int(s.u32(q)), l})
			q += 12 + l
		}
		sc.end = q
		secs = append(secs, sc)
		p = q
	}
	return secs, len(secs) > 0
}

// ---- Driver ------------------------------------------------------------------

type grammar func(c *cur, region string)

func (s *scanner) grammarFor(h uint32) grammar {
	switch h {
	case secRecords:
		return s.gRecords
	case secProps:
		return s.gHud
	case secD354:
		return s.gD354
	case sec3D6A:
		return s.g3D6A
	case sec35C4:
		return s.g35C4
	case sec6F97, sec832D, secF43A, secC1C2, sec6742, sec1C78:
		return func(c *cur, _ string) { s.gSmall(h, c) }
	case secEntityV4:
		return func(c *cur, _ string) { s.gEntityV4(c, 0) }
	}
	return nil
}

func (s *scanner) shufflePayloads() {
	rng := rand.New(rand.NewSource(20261201))
	shuf := func(a, z int) {
		for i := z - 1; i > a; i-- {
			j := a + rng.Intn(i-a+1)
			s.b[i], s.b[j] = s.b[j], s.b[i]
		}
	}
	for _, bl := range s.blocks {
		shuf(bl.off, bl.off+bl.n)
	}
	for _, sc := range s.secs {
		for _, en := range sc.entries {
			shuf(en[0]+12, en[0]+12+en[2])
		}
	}
}

func (s *scanner) run() {
	if !s.frameFile() {
		s.regions = []Region{{"unframed", 0, len(s.b)}}
		return
	}
	s.framed = true
	if censusSites {
		s.censusFraming()
	}
	if s.shuffle {
		s.shufflePayloads()
	}
	s.detectControllerLayout()
	s.detectUpdateEra()
	s.detectTimelineLayout()
	s.collectHUDGraph()
	s.collectSoundKeys()
	s.collectSoundPlaces()
	s.collectFXLive()
	s.collectDecalFX()
	present := map[uint32]bool{}
	for _, sc := range s.secs {
		present[sc.hash] = true
	}
	o := out{first: s.roundFirst}
	// Prelude: one block per section (H-300a); each block is read by the
	// grammar of its section (H-300b, probable). When V7/V8 Track Directory
	// metadata is present, preludeKinds gives the channel deterministically.
	pst := s.stat("prelude blocks")
	for i, bl := range s.blocks {
		if bl.n == 0 {
			continue
		}
		pst.Entries++
		pst.Bytes += int64(bl.n)
		var owner uint32
		hits := 0
		if len(s.preludeKinds) == len(s.blocks) && s.preludeKinds[i] != 0 && s.grammarFor(s.preludeKinds[i]) != nil {
			owner, hits = s.preludeKinds[i], 1
		} else {
			for _, h := range []uint32{secRecords, secProps, secD354, sec3D6A, sec35C4, sec6F97, sec832D, secF43A, secC1C2, sec1C78} {
				if !present[h] {
					continue
				}
				if h == secRecords {
					if _, ok := s.recordsFrame(bl.off, bl.off+bl.n); ok {
						owner, hits = h, hits+1
					}
					continue
				}
				o.reset()
				c := &cur{b: s.b, p: bl.off, e: bl.off + bl.n, o: &o}
				s.grammarFor(h)(c, "prelude")
				if !c.bad && c.p == c.e {
					owner, hits = h, hits+1
				}
			}
		}
		if hits != 1 {
			continue
		}
		o.reset()
		c := &cur{b: s.b, p: bl.off, e: bl.off + bl.n, o: &o}
		if owner == secRecords {
			s.gRecords(c, "prelude")
		} else {
			s.grammarFor(owner)(c, "prelude")
		}
		if !c.bad && c.p == c.e {
			s.commit(&o)
			s.blocks[i].owner = secName(owner)
			pst.EntriesOK++
			pst.BytesOK += int64(bl.n)
		}
	}
	for i, sc := range s.secs {
		g := s.grammarFor(sc.hash)
		if g == nil {
			continue
		}
		if sc.hash == secEntityV4 && len(s.secClasses) == len(s.secs) {
			cls := s.secClasses[i]
			g = func(c *cur, _ string) { s.gEntityV4(c, cls) }
		}
		name := secName(sc.hash)
		st := s.stat(name)
		for _, en := range sc.entries {
			if en[2] == 0 {
				continue // start / end markers
			}
			st.Entries++
			st.Bytes += int64(en[2])
			o.reset()
			c := &cur{b: s.b, p: en[0] + 12, e: en[0] + 12 + en[2], o: &o}
			g(c, name)
			if !c.bad && c.p == c.e {
				s.commit(&o)
				st.EntriesOK++
				st.BytesOK += int64(en[2])
			}
		}
	}
	s.markObjectUIDs()
}

// markObjectUIDs marks as probable every 8-byte little-endian value of a
// payload that is a named object UID (format.LookupUID) of at least 2^33 (H-1100).
// The value designates that object; the role of the field is not known, hence
// "probable". UIDs of the form [u32][u32 1] (< 2^33) are left out: they cannot
// be told apart from a 32-bit value followed by a 1.
func (s *scanner) markObjectUIDs() {
	scan := func(a, z int) {
		for i := a; i+8 <= z; i++ {
			if s.b[i+7] != 0 || s.b[i+6] != 0 || (s.b[i+5] == 0 && s.b[i+4] < 2) {
				continue
			}
			if s.lv[i] >= levelProbable && s.lv[i+7] >= levelProbable {
				continue
			}
			if _, ok := format.LookupUID(binary.LittleEndian.Uint64(s.b[i:])); ok {
				s.mark(i, i+8, levelProbable)
				i += 7
			}
		}
	}
	for _, bl := range s.blocks {
		scan(bl.off, bl.off+bl.n)
	}
	for _, sc := range s.secs {
		for _, en := range sc.entries {
			scan(en[0]+12, en[0]+12+en[2])
		}
	}
}

func hexPreview(b []byte, max int) string {
	if len(b) > max {
		b = b[:max]
	}
	return fmt.Sprintf("% x", b)
}
