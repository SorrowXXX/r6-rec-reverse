package main

import (
	"encoding/binary"
	"sort"

	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// containerView rebuilds a file in the prelude + sections layout (H-300a) from
// the container streams, for replays whose decompressed data does not follow
// that layout (Dissect V4 and V7, before Y8S4). Prelude blocks are the stream
// openings of the registry; sections are the merged timed records of each
// channel kind. The rebuilt bytes add only framing, so the channel grammars
// read the same payloads they would read in a modern file.
func containerView(c *rec.Container) ([]byte, []uint32) {
	if c == nil {
		return nil, nil
	}
	put32 := func(b []byte, v uint32) []byte { return binary.LittleEndian.AppendUint32(b, v) }
	var b []byte
	var kinds []uint32
	for _, rr := range c.RegistryRows {
		b = put32(b, uint32(len(rr.Payload)))
		b = put32(b, 0)
		b = append(b, rr.Payload...)
		kinds = append(kinds, rr.Kind)
	}
	if len(kinds) == 0 {
		b = put32(put32(b, 0), 0)
		kinds = []uint32{0}
	}
	b = put32(b, 0)
	b = put32(b, uint32(len(kinds)))
	b = put32(b, uint32(len(kinds)))
	b = put32(b, 0)

	merged := c.MergeStreams()
	hashes := make([]uint32, 0, len(merged))
	for h, recs := range merged {
		if len(recs) > 0 {
			hashes = append(hashes, h)
		}
	}
	sort.Slice(hashes, func(i, j int) bool { return hashes[i] < hashes[j] })
	for _, h := range hashes {
		recs := merged[h]
		b = put32(b, h)
		b = append(b, make([]byte, 8)...)
		b = append(b, 0)
		b = put32(b, uint32(len(recs)))
		b = put32(b, 0)
		for _, r := range recs {
			b = put32(b, r.Frame)
			b = put32(b, uint32(len(r.Data)))
			b = put32(b, 0)
			b = append(b, r.Data...)
		}
	}
	return b, kinds
}
