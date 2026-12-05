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

// censusOn is set by -census; the cursor then records its framed reads.
var censusOn bool

type censusKey struct {
	pc  uintptr // call site of the read (0 for a block site)
	sub uint64  // block hash << 32 | block size (0 for a code site)
}

type censusSpan struct {
	a, z int
	key  censusKey
}

type censusStat struct {
	n          uint32
	first      byte
	varies     bool
	file       int32
	files      int32
	fileFirst  byte
	fileVaries bool // changed inside at least one file
	vals       [4]byte
	cnts       [4]uint32
	nv         uint8
}

type census struct {
	sites map[censusKey][]censusStat
	file  int32
}

var theCensus = &census{sites: map[censusKey][]censusStat{}}

const censusMaxOff = 4096

// site records that the next n bytes at the cursor are read by the caller's
// caller (skip frames above the cursor method).
func (c *cur) site(n int) {
	if c.bad || n <= 0 || c.o == nil || c.p+n > c.e {
		return
	}
	var pcs [1]uintptr
	if runtime.Callers(3, pcs[:]) == 0 {
		return
	}
	c.o.cen = append(c.o.cen, censusSpan{c.p, c.p + n, censusKey{pc: pcs[0]}})
}

// siteBlock records the next n bytes as the body of block hash h.
func (c *cur) siteBlock(h uint32, n int) {
	if c.bad || n <= 0 || c.o == nil || c.p+n > c.e {
		return
	}
	c.o.cen = append(c.o.cen, censusSpan{c.p, c.p + n, censusKey{sub: uint64(h)<<32 | uint64(uint32(n))}})
}

// add counts the bytes of the committed spans that no grammar gave a meaning.
func (cs *census) add(s *scanner, spans []censusSpan) {
	for _, sp := range spans {
		n := sp.z - sp.a
		if n > censusMaxOff {
			n = censusMaxOff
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
			t.n++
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
		var cB, fB, vB int64
		for i := range st {
			t := &st[i]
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
		} else {
			fn := runtime.FuncForPC(r.key.pc - 1)
			file, line := fn.FileLine(r.key.pc - 1)
			fmt.Fprintf(w, "SITE %s:%d %s", filepath.Base(file), line, filepath.Ext(fn.Name()))
		}
		fmt.Fprintf(w, "  bytes %d  records %d  files %d  constant %d  per-file %d  varying %d\n", r.bytes, maxN, files, cB, fB, vB)
		// Runs of offsets of one kind: C constant (with the value), F constant
		// inside each file, V varying (with the most frequent values).
		for i := 0; i < len(st); {
			if st[i].n == 0 {
				i++
				continue
			}
			kind := censusKind(&st[i])
			j := i
			for j < len(st) && st[j].n != 0 && censusKind(&st[j]) == kind && (kind != 'V' || j == i) && j-i < 32 {
				j++
			}
			fmt.Fprintf(w, "  %c +%d", kind, i)
			if j-i > 1 {
				fmt.Fprintf(w, "..+%d", j-1)
			}
			fmt.Fprintf(w, " n=%d", st[i].n)
			switch kind {
			case 'C':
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
