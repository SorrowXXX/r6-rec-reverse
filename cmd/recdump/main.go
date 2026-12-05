// recdump: decompress a .rec replay and print its layout (prelude blocks and
// channels). With -o it also writes the decompressed stream, for xxd or
// scripts.
//
// Usage:
//
//	recdump [-o out.bin] <file.rec>
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

func main() {
	out := flag.String("o", "", "write the decompressed stream to this file")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: recdump [-o out.bin] <file.rec>")
		os.Exit(1)
	}
	r, err := rec.Open(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *out != "" {
		if err := os.WriteFile(*out, r.Data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	fmt.Printf("version   %s (code %s)\n", r.Header.GameVersion(), r.Header.Get("code"))
	fmt.Printf("worldid   %s   gamemodeid %s   round %s\n", r.Header.Get("worldid"), r.Header.Get("gamemodeid"), r.Header.Get("roundnumber"))
	fmt.Printf("layout    chunked=%v   %d bytes decompressed\n", r.Chunked, len(r.Data))
	if r.Container != nil {
		fmt.Printf("container Dissect v%d   frames %d..%d (%d ticks, %.3fs)\n",
			r.Container.Version, r.Container.FirstFrame, r.Container.LastFrame,
			len(r.Container.FrameTimes), r.Container.DurationSeconds())
	}

	f, ok := format.Frame(r.Data)
	if !ok {
		if r.Container != nil {
			// The container fallback is the whole layout of a
			// pre-Y10 file. On a file at or past the u32 switch
			// the sections model should have framed, so a Frame
			// failure there means the file is corrupt or drifted:
			// print the streams with neutral wording and keep
			// the non-zero exit.
			// V4 headers carry the code in the "version" pair
			// and have no "code" pair.
			codeStr := r.Header.Get("code")
			if codeStr == "" {
				codeStr = r.Header.Get("version")
			}
			code, _ := strconv.Atoi(codeStr)
			preY10 := code > 0 && code < codeFirstU32
			printContainerSummary(os.Stdout, r, preY10)
			if preY10 {
				return
			}
			os.Exit(2)
		}
		fmt.Println("frame     the prelude + channels model does not read this file exactly")
		os.Exit(2)
	}
	fmt.Printf("prelude   %d blocks\n\n", len(f.Blocks))
	fmt.Printf("%-12s %-22s %10s %12s %7s\n", "hash", "channel", "entries", "bytes", "share")
	for _, s := range f.Sections {
		name := format.SectionName(s.Hash)
		if name == "" {
			name = "?"
		}
		size := s.End - s.Off
		fmt.Printf("0x%08X   %-22s %10d %12d %6.1f%%\n", s.Hash, name, len(s.Entries), size, 100*float64(size)/float64(len(r.Data)))
	}
}

// streamSummary is one channel of a container replay whose stream
// does not follow the prelude + sections model (the V7 containers
// of Y8-Y9): the merged stream table is all the layout there is.
type streamSummary struct {
	Hash     uint32
	Entries  int
	Bytes    int
	Records  int // EntityChannel records framed exactly
	Kinds    map[byte]int
	Unframed int // EntityChannel entries that frame in neither layout
}

// containerSummary merges the container's streams per channel and,
// for the EntityChannel, frames every entry exactly (either record
// layout) and counts the records by kind.
func containerSummary(r *rec.Replay) []streamSummary {
	merged := r.Container.MergeStreams()
	hashes := make([]uint32, 0, len(merged))
	for h := range merged {
		hashes = append(hashes, h)
	}
	sort.Slice(hashes, func(i, j int) bool { return hashes[i] < hashes[j] })
	out := make([]streamSummary, 0, len(hashes))
	for _, h := range hashes {
		s := streamSummary{Hash: h, Kinds: map[byte]int{}}
		for _, e := range merged[h] {
			s.Entries++
			s.Bytes += len(e.Data)
			if h != format.EntityChannel || len(e.Data) == 0 {
				continue
			}
			recs, ok := format.EntityRecordsInEntryAuto(e.Data, int(e.Frame))
			if !ok {
				s.Unframed++
				continue
			}
			for _, er := range recs {
				s.Records++
				s.Kinds[er.Kind]++
			}
		}
		out = append(out, s)
	}
	return out
}

// codeFirstU32 is the first header code measured with the u32
// EntityChannel record layout (format's codeFirstU32, a Y9S2 beta
// build). Below it, a container whose streams Frame cannot read is
// a pre-Y10 file; at or above it, the same failure is an error.
const codeFirstU32 = 8365666

func printContainerSummary(w io.Writer, r *rec.Replay, preY10 bool) {
	rows := containerSummary(r)
	total := 0
	for _, s := range rows {
		total += s.Bytes
	}
	fmt.Fprintln(w, "frame     the prelude + channels model does not read this file exactly;")
	if preY10 {
		fmt.Fprintln(w, "          the container streams are the whole layout (pre-Y10 file)")
	} else {
		fmt.Fprintln(w, "          the container streams are the whole layout")
	}
	fmt.Fprintf(w, "%-12s %-22s %10s %12s %7s\n", "hash", "channel", "entries", "bytes", "share")
	for _, s := range rows {
		name := format.SectionName(s.Hash)
		if name == "" {
			name = "?"
		}
		share := 0.0
		if total > 0 {
			share = 100 * float64(s.Bytes) / float64(total)
		}
		fmt.Fprintf(w, "0x%08X   %-22s %10d %12d %6.1f%%\n", s.Hash, name, s.Entries, s.Bytes, share)
		if s.Hash == format.EntityChannel {
			fmt.Fprintf(w, "entity records %d framed exactly (spawn %d, spawn-object %d, update %d, destroy %d), %d entries unframed\n",
				s.Records, s.Kinds[0x61], s.Kinds[0x62], s.Kinds[0x60], s.Kinds[0x63], s.Unframed)
		}
	}
}
