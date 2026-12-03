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

	hdr int // record header width: 12 (u32 size) or 10 (u16 size)
}

// EntityRecords returns every record of the file's EntityChannel
// section, in file order, in the current (Y11, u32 size) layout. An
// entry whose payload does not frame exactly ([u16 n] + n records
// reading to the last byte) is skipped, never half-read. The prelude
// blocks are not included: their order varies and they are not
// attributed to a section (H-300b).
func EntityRecords(b []byte, f *File) []EntityRecord {
	return entityRecords(b, f, false)
}

// EntityRecordsU16 is EntityRecords in the pre-Y10 (u16 size) layout;
// see EntityRecordsInEntryU16 for the measured basis.
func EntityRecordsU16(b []byte, f *File) []EntityRecord {
	return entityRecords(b, f, true)
}

// EntityRecordsAuto returns the records of every entry that frames
// exactly in either known layout (u32 tried first, per entry).
func EntityRecordsAuto(b []byte, f *File) []EntityRecord {
	sec := f.Section(EntityChannel)
	if sec == nil {
		return nil
	}
	var out []EntityRecord
	for _, e := range sec.Entries {
		if e.Off+e.Len > len(b) {
			continue
		}
		recs, ok := EntityRecordsInEntryAuto(b[e.Off:e.Off+e.Len], e.Tick)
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

func entityRecords(b []byte, f *File, u16Size bool) []EntityRecord {
	sec := f.Section(EntityChannel)
	if sec == nil {
		return nil
	}
	var out []EntityRecord
	for _, e := range sec.Entries {
		if e.Off+e.Len > len(b) {
			continue
		}
		recs, ok := entityRecordsInEntry(b[e.Off:e.Off+e.Len], e.Tick, u16Size)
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

// recordOffset is the offset of record i inside its entry payload:
// the (header + size) stride of every preceding record.
func recordOffset(recs []EntityRecord, i int) int {
	off := 0
	for j := 0; j < i; j++ {
		off += recs[j].hdr + recs[j].Size
	}
	return off
}

// EntityRecordsInEntry frames one EntityChannel entry payload exactly,
// in the current (Y11) layout with a u32 size field. ok is false when
// the payload does not read to its last byte.
func EntityRecordsInEntry(payload []byte, tick int) (recs []EntityRecord, ok bool) {
	return entityRecordsInEntry(payload, tick, false)
}

// EntityRecordsInEntryU16 frames one EntityChannel entry payload in the
// pre-Y10 layout, whose record header carries a u16 size field:
//
//	record = [ref u64][size u16][archetype u32 0xFE8573xx][body: size-4 bytes]
//
// Measured on real replays (the public r6-dissect test corpus): the
// u16 layout reads every EntityChannel stream entry exactly —
// 40,054/40,054 entries across the eight V7-container files (Y8S1,
// Y8S2) and 5,014/5,014 stream entries of the V8-container Y9S1 file,
// where the u32 layout reads none of them. On the Y9S1 file's section
// entries the same holds (5,014 exact; the 2 remaining entries are
// empty specials the container stream table also skips). The u32
// layout is the Y11 one (H-001); where exactly the width changed
// between Y9S1 (code 8211379) and Y11S1 is not yet measured.
func EntityRecordsInEntryU16(payload []byte, tick int) (recs []EntityRecord, ok bool) {
	return entityRecordsInEntry(payload, tick, true)
}

// EntityRecordsInEntryAuto frames one entry payload in whichever of
// the two known layouts reads it exactly, trying the current u32
// layout first. Exactness is the discriminator: a payload that frames
// under the wrong width does not read to its last byte.
func EntityRecordsInEntryAuto(payload []byte, tick int) (recs []EntityRecord, ok bool) {
	if recs, ok := EntityRecordsInEntry(payload, tick); ok {
		return recs, true
	}
	return EntityRecordsInEntryU16(payload, tick)
}

func entityRecordsInEntry(payload []byte, tick int, u16Size bool) (recs []EntityRecord, ok bool) {
	if len(payload) < 2 {
		return nil, false
	}
	hdr := 12 // [ref u64][size u32][archetype u32]
	if u16Size {
		hdr = 10 // [ref u64][size u16][archetype u32]
	}
	n := int(binary.LittleEndian.Uint16(payload))
	q := 2
	for q+hdr+4 <= len(payload) {
		var size int
		var arch uint32
		if u16Size {
			size = int(binary.LittleEndian.Uint16(payload[q+8:]))
			arch = binary.LittleEndian.Uint32(payload[q+10:])
		} else {
			size = int(binary.LittleEndian.Uint32(payload[q+8:]))
			arch = binary.LittleEndian.Uint32(payload[q+12:])
		}
		if arch&0xFFFFFF00 != 0xFE857300 || size < 4 || q+hdr+size > len(payload) {
			return nil, false
		}
		recs = append(recs, EntityRecord{
			Ref:       binary.LittleEndian.Uint64(payload[q:]),
			Size:      size,
			Archetype: arch,
			Tick:      tick,
			Off:       -1,
			Payload:   payload[q+hdr : q+hdr+size],
			Body:      payload[q+hdr+4 : q+hdr+size],
			hdr:       hdr,
		})
		q += hdr + size
	}
	if q != len(payload) || len(recs) != n {
		return nil, false
	}
	return recs, true
}
