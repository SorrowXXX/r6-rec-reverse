package main

// Constant bytes of the P-packet blocks (H-600). The table itself
// (consts_blocks.go) is written by `coverage -consts` from the census of a
// sample; this file scores a block against it.

type blockKey struct {
	hash uint32
	size int // body size, after the block hash
}

// constRun is a run of bytes at off that held val on every block of the sample.
type constRun struct {
	off int
	val string
}

// roundRun is a run of n <= 8 bytes at off that held one value inside every
// file (round) of the sample.
type roundRun struct{ off, n int }

type blockConstTable struct {
	records, files int // sample: blocks and files they came from
	runs           []constRun
	round          []roundRun
}

// scoreBlockConsts marks the bytes of the block body at start (hash h, size
// sz) that hold their constant value on this block: the value of the table,
// or for a per-round run the value of the first block of this round. A byte
// that differs stays framed; a byte a grammar gave a meaning keeps it.
func scoreBlockConsts(c *cur, h uint32, start, sz int) {
	t, ok := blockConsts[blockKey{h, sz}]
	if !ok || c.bad || start < 0 || start+sz > len(c.b) {
		return
	}
	for _, r := range t.runs {
		a := -1
		for i := 0; i <= len(r.val); i++ {
			if i < len(r.val) && c.b[start+r.off+i] == r.val[i] {
				if a < 0 {
					a = i
				}
				continue
			}
			if a >= 0 {
				c.o.spans = append(c.o.spans, span{start + r.off + a, start + r.off + i, levelConstant})
				a = -1
			}
		}
	}
	class := uint64(h)<<32 | uint64(uint32(sz))
	for _, r := range t.round {
		if c.roundConstAt(roundKey{class, r.off}, start+r.off, r.n) {
			c.o.spans = append(c.o.spans, span{start + r.off, start + r.off + r.n, levelConstant})
		}
	}
}

// opTagCategory is the P-packet tag category "Operators": its value names the
// pawn's operator (H-614).
const opTagCategory = 0x039758B9

type opZeroRun struct {
	off, n int
	ops    map[uint32]bool
}

func opSetOf(v ...uint32) map[uint32]bool {
	m := make(map[uint32]bool, len(v))
	for _, x := range v {
		m[x] = true
	}
	return m
}

// scoreOpZero marks constant the opZero bytes of a block that are 0 while the
// pawn's operator is one of the run's set (H-614).
func scoreOpZero(c *cur, h uint32, start, sz int) {
	t, ok := opZero[blockKey{h, sz}]
	if !ok {
		return
	}
	op, ok := c.pawnOp()
	if !ok {
		return
	}
	for _, r := range t {
		if !r.ops[op] {
			continue
		}
		for i := start + r.off; i < start+r.off+r.n; i++ {
			if c.b[i] == 0 {
				c.o.spans = append(c.o.spans, span{i, i + 1, levelConstant})
			}
		}
	}
}
