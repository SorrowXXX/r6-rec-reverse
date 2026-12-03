package format

import "encoding/binary"

// EntityRecord is one record of an EntityChannel entry (H-001):
//
//	record = [ref u64][size u32][archetype u32 0xFE8573xx][body: size-4 bytes]
//
// Payload is the archetype + body slice the per-record decoders of this
// package take (DecodeSpawnHeader, DecodeBulletRays, ...); Body is the
// body alone. Both are sub-slices of the decompressed stream.
type EntityRecord struct {
	Ref       uint64
	Size      int // the record's size field: archetype + body
	Archetype uint32
	Tick      int
	Off       int // offset of the record in the decompressed stream (-1 when built from a lone entry payload)
	Payload   []byte
	Body      []byte
}

// EntityRecords returns every record of the file's EntityChannel section,
// in file order. An entry whose payload does not frame exactly
// ([u16 n] + n records reading to the last byte) is skipped, never
// half-read. The prelude blocks are not included: their order varies and
// they are not attributed to a section (H-300b).
func EntityRecords(b []byte, f *File) []EntityRecord {
	sec := f.Section(EntityChannel)
	if sec == nil {
		return nil
	}
	var out []EntityRecord
	for _, e := range sec.Entries {
		if e.Off+e.Len > len(b) {
			continue
		}
		recs, ok := EntityRecordsInEntry(b[e.Off:e.Off+e.Len], e.Tick)
		if !ok {
			continue
		}
		for i := range recs {
			recs[i].Off = e.Off + 2 + recordOffset(recs, i)
		}
		out = append(out, recs...)
	}
	return out
}

// recordOffset is the offset of record i inside its entry payload: the
// 2-byte count plus the (12 + size) stride of every preceding record.
func recordOffset(recs []EntityRecord, i int) int {
	off := 0
	for j := 0; j < i; j++ {
		off += 12 + recs[j].Size
	}
	return off
}

// EntityRecordsInEntry frames one EntityChannel entry payload exactly.
// ok is false when the payload does not read to its last byte.
func EntityRecordsInEntry(payload []byte, tick int) (recs []EntityRecord, ok bool) {
	if len(payload) < 2 {
		return nil, false
	}
	n := int(binary.LittleEndian.Uint16(payload))
	q := 2
	for q+16 <= len(payload) {
		size := int(binary.LittleEndian.Uint32(payload[q+8:]))
		arch := binary.LittleEndian.Uint32(payload[q+12:])
		if arch&0xFFFFFF00 != 0xFE857300 || size < 4 || q+12+size > len(payload) {
			return nil, false
		}
		recs = append(recs, EntityRecord{
			Ref:       binary.LittleEndian.Uint64(payload[q:]),
			Size:      size,
			Archetype: arch,
			Tick:      tick,
			Off:       -1,
			Payload:   payload[q+12 : q+12+size],
			Body:      payload[q+16 : q+12+size],
		})
		q += 12 + size
	}
	if q != len(payload) || len(recs) != n {
		return nil, false
	}
	return recs, true
}
