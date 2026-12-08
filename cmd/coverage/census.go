package main

import (
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"sort"
)

// Census of the bytes a grammar reads without giving them a meaning (-census).
//
// Every read of the cursor that leaves its bytes framed is a site: the code
// line of the read, or the (hash, size) of a P-packet block. For each byte
// offset of a site the census keeps how many records had it, its first value
// and whether it ever changed, over all files and inside each file. The
// constant tables of the grammars (consts_blocks.go, H-600) are written from
// this output: a byte may be scored constant only if the census shows one
// value on every record of the sample.

// censusOn is set by -census and -consts: the cursor then records the block
// bodies it reads; censusSites (-census) adds every framed read by code line.
var censusOn, censusSites bool

type censusKey struct {
	pc  uintptr // call site of the read (0 for a block site)
	sub uint64  // block hash << 32 | block size; for a code site, the cursor's cenSub
}

type censusSpan struct {
	a, z int
	key  censusKey
	cls  uint64 // entity class of the record (0 outside entity records)
}

// censusClassKey names the bytes of one site read on the entities of one
// class inside one file.
type censusClassKey struct {
	key censusKey
	cls uint64
}

type censusClassFirst struct {
	seen  []bool
	first []byte
}

type censusStat struct {
	n          uint32
	open       uint32 // records where the byte is still framed
	first      byte
	varies     bool
	file       int32
	files      int32
	fileFirst  byte
	fileVaries bool // changed inside at least one file
	clsVaries  bool // changed inside at least one (file, entity class)
	clsGroups  int32
	vals       [4]byte
	cnts       [4]uint32
	nv         uint8
}

type census struct {
	sites map[censusKey][]censusStat
	file  int32
	// byClass holds the first value per (site, entity class) of the current
	// file; clsFile is the file it belongs to.
	byClass map[censusClassKey]*censusClassFirst
	clsFile int32
}

// censusNames names the census keys that are not block hashes.
var censusNames = map[uint32]string{}

var theCensus = &census{sites: map[censusKey][]censusStat{}, clsFile: -1}

const censusMaxOff = 4096

// site records that the next n bytes at the cursor are read by the caller's
// caller (skip frames above the cursor method).
func (c *cur) site(n int) {
	if !censusSites || c.bad || n <= 0 || c.o == nil || c.p+n > c.e {
		return
	}
	var pcs [1]uintptr
	if runtime.Callers(3, pcs[:]) == 0 {
		return
	}
	c.o.cen = append(c.o.cen, censusSpan{c.p, c.p + n, censusKey{pc: pcs[0], sub: uint64(c.cenSub)}, c.cls})
}

// siteBlock records the next n bytes as the body of block hash h.
func (c *cur) siteBlock(h uint32, n int) {
	if c.bad || n <= 0 || c.o == nil || c.p+n > c.e {
		return
	}
	c.o.cen = append(c.o.cen, censusSpan{c.p, c.p + n, censusKey{sub: uint64(h)<<32 | uint64(uint32(n))}, c.cls})
}

// Census keys of the file framing (H-300a): the ASCII tags "FBLK" (prelude
// block header), "FTRL" (prelude trailer), "FSEC" (section header) and "FENT"
// (entry header).
const (
	cenBlockHdr = 0x46424C4B
	cenTrailer  = 0x4654524C
	cenSecHdr   = 0x46534543
	cenEntryHdr = 0x46454E54
)

// censusFraming records the headers of the prelude blocks, sections and
// entries of a framed file.
func (s *scanner) censusFraming() {
	var sp []censusSpan
	key := func(h uint32, n int) censusKey { return censusKey{sub: uint64(h)<<32 | uint64(uint32(n))} }
	q := 0
	for _, bl := range s.blocks {
		sp = append(sp, censusSpan{bl.off - 8, bl.off, key(cenBlockHdr, 8), 0})
		q = bl.off + bl.n
	}
	sp = append(sp, censusSpan{q, q + 16, key(cenTrailer, 16), 0})
	for _, sc := range s.secs {
		sp = append(sp, censusSpan{sc.off, sc.off + 21, key(cenSecHdr, 21), 0})
		for _, en := range sc.entries {
			sp = append(sp, censusSpan{en[0], en[0] + 12, key(cenEntryHdr, 12), 0})
		}
	}
	theCensus.add(s, sp)
}

// add counts the bytes of the committed spans that no grammar gave a meaning.
func (cs *census) add(s *scanner, spans []censusSpan) {
	if cs.clsFile != cs.file || cs.byClass == nil {
		cs.byClass, cs.clsFile = map[censusClassKey]*censusClassFirst{}, cs.file
	}
	for _, sp := range spans {
		n := sp.z - sp.a
		if n > censusMaxOff {
			n = censusMaxOff
		}
		var cf *censusClassFirst
		if sp.cls != 0 {
			ck := censusClassKey{sp.key, sp.cls}
			cf = cs.byClass[ck]
			if cf == nil {
				cf = &censusClassFirst{}
				cs.byClass[ck] = cf
			}
			if len(cf.seen) < n {
				cf.seen = append(cf.seen, make([]bool, n-len(cf.seen))...)
				cf.first = append(cf.first, make([]byte, n-len(cf.first))...)
			}
		}
		st := cs.sites[sp.key]
		if len(st) < n {
			st = append(st, make([]censusStat, n-len(st))...)
			cs.sites[sp.key] = st
		}
		for i := 0; i < n; i++ {
			if s.lv[sp.a+i] > levelConstant {
				continue
			}
			b := s.b[sp.a+i]
			t := &st[i]
			if t.n == 0 {
				t.first = b
				t.file = -1
			} else if b != t.first {
				t.varies = true
			}
			if t.file != cs.file {
				t.file, t.fileFirst = cs.file, b
				t.files++
			} else if b != t.fileFirst {
				t.fileVaries = true
			}
			if cf == nil {
				t.clsVaries = true // no class: not a per-class byte
			} else if !cf.seen[i] {
				cf.seen[i], cf.first[i] = true, b
				t.clsGroups++
			} else if b != cf.first[i] {
				t.clsVaries = true
			}
			t.n++
			if s.lv[sp.a+i] <= levelFramed {
				t.open++
			}
			k := 0
			for k < int(t.nv) && t.vals[k] != b {
				k++
			}
			if k < len(t.vals) {
				if k == int(t.nv) {
					t.vals[k] = b
					t.nv++
				}
				t.cnts[k]++
			}
		}
	}
}

// write prints the sites by the number of bytes left without a meaning.
func (cs *census) write(w io.Writer) {
	type row struct {
		key   censusKey
		bytes int64
	}
	var rows []row
	for k, st := range cs.sites {
		var n int64
		for i := range st {
			n += int64(st[i].n)
		}
		if n > 0 {
			rows = append(rows, row{k, n})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].bytes != rows[j].bytes {
			return rows[i].bytes > rows[j].bytes
		}
		if rows[i].key.sub != rows[j].key.sub {
			return rows[i].key.sub < rows[j].key.sub
		}
		return rows[i].key.pc < rows[j].key.pc
	})
	for _, r := range rows {
		st := cs.sites[r.key]
		var maxN uint32
		var files int32
		var cB, fB, vB, oB int64
		for i := range st {
			t := &st[i]
			oB += int64(t.open)
			if t.n > maxN {
				maxN = t.n
			}
			if t.files > files {
				files = t.files
			}
			switch {
			case t.n == 0:
			case !t.varies:
				cB += int64(t.n)
			case !t.fileVaries:
				fB += int64(t.n)
			default:
				vB += int64(t.n)
			}
		}
		if r.key.pc == 0 {
			fmt.Fprintf(w, "BLOCK %08X size %d", uint32(r.key.sub>>32), uint32(r.key.sub))
			if nm := censusNames[uint32(r.key.sub>>32)]; nm != "" {
				fmt.Fprintf(w, " (%s)", nm)
			}
		} else {
			fn := runtime.FuncForPC(r.key.pc - 1)
			file, line := fn.FileLine(r.key.pc - 1)
			fmt.Fprintf(w, "SITE %s:%d %s", filepath.Base(file), line, filepath.Ext(fn.Name()))
			if r.key.sub != 0 {
				fmt.Fprintf(w, " sub %#x", r.key.sub)
			}
		}
		fmt.Fprintf(w, "  bytes %d  records %d  files %d  constant %d  per-file %d  varying %d  open %d\n", r.bytes, maxN, files, cB, fB, vB, oB)
		// Runs of offsets of one kind: C constant (with the value), F constant
		// inside each file, V varying (with the most frequent values).
		for i := 0; i < len(st); {
			if st[i].n == 0 {
				i++
				continue
			}
			kind := censusKind(&st[i])
			j := i
			for j < len(st) && st[j].n != 0 && censusKind(&st[j]) == kind && (kind != 'V' || j == i) && st[j].open == st[i].open && j-i < 32 {
				j++
			}
			fmt.Fprintf(w, "  %c +%d", kind, i)
			if j-i > 1 {
				fmt.Fprintf(w, "..+%d", j-1)
			}
			fmt.Fprintf(w, " n=%d", st[i].n)
			if kind == 'V' && st[i].open != st[i].n {
				fmt.Fprintf(w, " open=%d", st[i].open)
			}
			switch kind {
			case 'C':
				var oo uint32
				for k := i; k < j; k++ {
					oo += st[k].open
				}
				if oo > 0 {
					fmt.Fprintf(w, " OPEN=%d", oo)
				}
				fmt.Fprintf(w, " =")
				for k := i; k < j; k++ {
					fmt.Fprintf(w, " %02x", st[k].first)
				}
			case 'V':
				t := &st[i]
				for k := 0; k < int(t.nv); k++ {
					fmt.Fprintf(w, " %02x:%d", t.vals[k], t.cnts[k])
				}
				var seen uint32
				for k := 0; k < int(t.nv); k++ {
					seen += t.cnts[k]
				}
				if seen < t.n {
					fmt.Fprintf(w, " other:%d", t.n-seen)
				}
				if !t.fileVaries {
					fmt.Fprintf(w, " (one value per file)")
				} else if !t.clsVaries {
					fmt.Fprintf(w, " (one value per class and file: %d groups)", t.clsGroups)
				}
			}
			fmt.Fprintln(w)
			i = j
		}
	}
}

func censusKind(t *censusStat) byte {
	switch {
	case !t.varies:
		return 'C'
	default:
		return 'V'
	}
}

// floatTopByte reports the top byte of an f32 of magnitude 2^-9 to 2^12
// (0x3B to 0x45, or the same with the sign bit).
func floatTopByte(b byte) bool {
	b &= 0x7F
	return b >= 0x3B && b <= 0x45
}

// constMinRecords is the least number of blocks of one (hash, size) in the
// sample for its never-changing bytes to enter the constant table.
const constMinRecords = 1000

// writeGo writes the constant table of the P-packet blocks (consts_blocks.go)
// from the census: per block, the runs of bytes that held one value on every
// block of the sample, and the runs that held one value inside every file
// (round) but not the same one in all of them.
func (cs *census) writeGo(w io.Writer, nFiles int) {
	var keys []censusKey
	for k, st := range cs.sites {
		if k.pc != 0 {
			continue
		}
		var maxN uint32
		for i := range st {
			if st[i].n > maxN {
				maxN = st[i].n
			}
		}
		if maxN >= constMinRecords {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].sub < keys[j].sub })
	fmt.Fprintf(w, "// Code generated by coverage -consts from a sample of %d files; DO NOT EDIT.\n\npackage main\n\n", nFiles)
	fmt.Fprintf(w, "// blockConsts lists, per P-packet block (hash, body size) with at least %d\n", constMinRecords)
	fmt.Fprintf(w, "// blocks in the sample, the bytes no grammar gives a meaning and that never\n")
	fmt.Fprintf(w, "// changed: runs holds the bytes with one value on every block of every file,\n")
	fmt.Fprintf(w, "// round the bytes with one value inside every file but not the same in all\n")
	fmt.Fprintf(w, "// files (H-600). Offsets are after the block hash.\n")
	fmt.Fprintf(w, "var blockConsts = map[blockKey]blockConstTable{\n")
	for _, k := range keys {
		st := cs.sites[k]
		var maxN uint32
		var files int32
		any := false
		for i := range st {
			if st[i].n > maxN {
				maxN, files = st[i].n, st[i].files
			}
			if st[i].n != 0 && (!st[i].varies || !st[i].fileVaries && st[i].files >= 2) {
				any = true
			}
		}
		if !any {
			continue
		}
		if nm := censusNames[uint32(k.sub>>32)]; nm != "" {
			fmt.Fprintf(w, "\t// %s\n", nm)
		}
		fmt.Fprintf(w, "\t{0x%08X, %d}: {records: %d, files: %d,\n", uint32(k.sub>>32), uint32(k.sub), maxN, files)
		fmt.Fprintf(w, "\t\truns: []constRun{\n")
		for i := 0; i < len(st); {
			if st[i].n == 0 || st[i].varies {
				i++
				continue
			}
			// The top byte of a varying f32 holds one value while the
			// number keeps its sign and magnitude: it is part of a live
			// value, not a constant, and stays out of the table.
			if i > 0 && st[i-1].n != 0 && st[i-1].varies && floatTopByte(st[i].first) {
				i++
				continue
			}
			j := i
			for j < len(st) && st[j].n != 0 && !st[j].varies {
				j++
			}
			fmt.Fprintf(w, "\t\t\t{%d, \"", i)
			for q := i; q < j; q++ {
				fmt.Fprintf(w, `\x%02x`, st[q].first)
			}
			fmt.Fprintf(w, "\"},\n")
			i = j
		}
		fmt.Fprintf(w, "\t\t},\n")
		first := true
		for i := 0; i < len(st); {
			if st[i].n == 0 || !st[i].varies || st[i].fileVaries || st[i].files < 2 {
				i++
				continue
			}
			j := i
			for j < len(st) && j-i < 8 && st[j].n != 0 && st[j].varies && !st[j].fileVaries && st[j].files >= 2 {
				j++
			}
			if first {
				fmt.Fprintf(w, "\t\tround: []roundRun{")
				first = false
			} else {
				fmt.Fprintf(w, ", ")
			}
			fmt.Fprintf(w, "{%d, %d}", i, j-i)
			i = j
		}
		if !first {
			fmt.Fprintf(w, "},\n")
		}
		fmt.Fprintf(w, "\t},\n")
	}
	fmt.Fprintf(w, "}\n")
}
