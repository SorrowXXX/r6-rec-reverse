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
	"os"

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
	if r.ContainerErr != nil {
		fmt.Printf("container did not parse (%v); legacy layout used, no frame time table\n", r.ContainerErr)
	}

	f, ok := format.Frame(r.Data)
	if !ok {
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
