package main

import (
	"encoding/binary"
	"sort"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// containerView rebuilds a file in the prelude + sections layout (H-300a) from
// the container streams, for replays whose decompressed data does not follow
// that layout (Dissect V4 and V7, before Y8S4). Prelude blocks are the stream
// openings of the registry; sections are the merged timed records of each
// channel kind. The rebuilt bytes add only framing, so the channel grammars
// read the same payloads they would read in a modern file.
//
// The V4 entity kind (secEntityV4) holds one stream per entity and its update
// grammar depends on the entity class, so each of its streams gets its own
// section. classes is aligned with the sections of the view: the class of a
// V4 entity stream (format.EntityClassV4 of its registry baseline), else 0.
func containerView(c *rec.Container) (view []byte, kinds, classes []uint32) {
	if c == nil {
		return nil, nil, nil
	}
	put32 := func(b []byte, v uint32) []byte { return binary.LittleEndian.AppendUint32(b, v) }
	var b []byte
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

	section := func(h uint32, recs []rec.Record) {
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
	merged := c.MergeStreams()
	hashes := make([]uint32, 0, len(merged))
	for h, recs := range merged {
		if len(recs) > 0 {
			hashes = append(hashes, h)
		}
	}
	sort.Slice(hashes, func(i, j int) bool { return hashes[i] < hashes[j] })
	for _, h := range hashes {
		if h != secEntityV4 {
			section(h, merged[h])
			classes = append(classes, 0)
			continue
		}
		baseline := map[uint64][]byte{}
		for _, rr := range c.RegistryRows {
			if rr.Kind == secEntityV4 {
				baseline[rr.Key] = rr.Payload
			}
		}
		for _, st := range c.Streams() {
			if st.Kind == secEntityV4 && len(st.Records) > 0 {
				section(h, st.Records)
				classes = append(classes, format.EntityClassV4(baseline[st.Key]))
			}
		}
	}
	return b, kinds, classes
}
