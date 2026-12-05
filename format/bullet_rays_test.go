package format_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
)

// rayValue builds one tag 0x06 value of total size sz (46 before Y11S3,
// 62 from Y11S3): u16, origin, 1.0, unit direction, 0, longer distance,
// impact distance, u32, padding.
func rayValue(sz int, origin, dir [3]float32, da, db float32) []byte {
	v := make([]byte, sz)
	put := func(off int, f float32) { binary.LittleEndian.PutUint32(v[off:], math.Float32bits(f)) }
	for i, c := range origin {
		put(2+i*4, c)
	}
	put(14, 1.0)
	for i, c := range dir {
		put(18+i*4, c)
	}
	put(34, da)
	put(38, db)
	return v
}

func dGroup(tags ...[]byte) []byte {
	var b bytes.Buffer
	b.WriteByte(byte(len(tags)))
	for _, t := range tags {
		b.Write(t)
	}
	return b.Bytes()
}

func tagVal(tag byte, val []byte) []byte { return append([]byte{tag}, val...) }

func TestDecodeBulletRaysInDGroup(t *testing.T) {
	ray := tagVal(0x06, rayValue(46, [3]float32{5, 6, 1.5}, [3]float32{1, 0, 0}, 21, 18.5))

	// A plain group: short tag 0x02, the trace, tag 0x03.
	g := dGroup(tagVal(0x02, []byte{0x01, 0x00}), ray, tagVal(0x03, []byte{0x10, 0x00}))
	rays := format.DecodeBulletRaysInDGroup(g, 0)
	if len(rays) != 1 || rays[0].DistM != 18.5 || rays[0].Wide66 || rays[0].Origin != [3]float32{5, 6, 1.5} {
		t.Fatalf("plain group = %+v", rays)
	}

	// Ray-like bytes inside another tag's value are not a trace: the
	// pattern scan reports such sequences, the tag walk must not.
	fake := tagVal(0x09, []byte{0x06, 0x00, 0x00, 0xAA, 0xBB, 0xCC, 0xDD, 0x11, 0x22, 0x33})
	if rays := format.DecodeBulletRaysInDGroup(dGroup(fake, ray), 0); len(rays) != 1 {
		t.Fatalf("embedded fake = %+v", rays)
	}

	// Long forms keep the walk aligned: tag 0x02 with second byte 0x10
	// carries 4 extra id64, tag 0x0A with u32 == 8 carries 8 extra bytes.
	long02 := tagVal(0x02, append([]byte{0x00, 0x10}, make([]byte, 32)...))
	long0A := make([]byte, 14+8)
	binary.LittleEndian.PutUint32(long0A[2:], 8)
	if rays := format.DecodeBulletRaysInDGroup(dGroup(long02, tagVal(0x0A, long0A), ray), 0); len(rays) != 1 {
		t.Fatalf("long forms = %+v", rays)
	}

	// An unknown tag stops the walk; traces after it are not read.
	if rays := format.DecodeBulletRaysInDGroup(dGroup(tagVal(0x7F, []byte{0, 0}), ray), 0); len(rays) != 0 {
		t.Fatalf("unknown tag first = %+v", rays)
	}
	if rays := format.DecodeBulletRaysInDGroup(dGroup(ray, tagVal(0x7F, []byte{0, 0})), 0); len(rays) != 1 {
		t.Fatalf("unknown tag last = %+v", rays)
	}

	// Y11S4: the 62-byte form is wide by size alone, even as the last
	// tag of the group with nothing following it.
	ray62 := tagVal(0x06, rayValue(62, [3]float32{5, 6, 1.5}, [3]float32{0, 1, 0}, 30, 12))
	rays = format.DecodeBulletRaysInDGroup(dGroup(ray62, ray62), format.CodeY11S4)
	if len(rays) != 2 || !rays[0].Wide66 || !rays[1].Wide66 || rays[1].DistM != 12 {
		t.Fatalf("y11s4 wide = %+v", rays)
	}
	// The same bytes read with pre-Y11S4 sizes must not yield the
	// second trace (the walk desyncs and stops instead of guessing).
	if rays := format.DecodeBulletRaysInDGroup(dGroup(ray62, ray62), 0); len(rays) > 1 {
		t.Fatalf("y11s4 bytes with old sizes = %+v", rays)
	}
}

// The wide sizes start in Y11S3, tags 0x07 and 0x08 are walked over, tag
// 0x0A has the same 0x1000 long form as tag 0x02, and the two distances
// are returned as RangeM and ImpactM.
func TestDecodeBulletRaysInDGroupY11S3AndTags(t *testing.T) {
	ray62 := tagVal(0x06, rayValue(62, [3]float32{5, 6, 1.5}, [3]float32{0, 1, 0}, 30, 12))
	t07 := tagVal(0x07, make([]byte, 18))
	t08 := tagVal(0x08, make([]byte, 6))
	long0A := make([]byte, 14+32+8)
	binary.LittleEndian.PutUint16(long0A, 0x1000)
	binary.LittleEndian.PutUint32(long0A[34:], 8)
	g := dGroup(t07, t08, tagVal(0x0A, long0A), ray62)
	rays := format.DecodeBulletRaysInDGroup(g, format.CodeY11S3)
	if len(rays) != 1 || !rays[0].Wide66 || rays[0].RangeM != 30 || rays[0].ImpactM != 12 || rays[0].DistM != 12 {
		t.Fatalf("Y11S3 group = %+v", rays)
	}
	// With the older sizes the walk loses its place after the first wide
	// trace, so the second one is not read.
	two := dGroup(ray62, ray62)
	if rays := format.DecodeBulletRaysInDGroup(two, format.CodeY11S3); len(rays) != 2 {
		t.Fatalf("Y11S3 sizes = %+v", rays)
	}
	if rays := format.DecodeBulletRaysInDGroup(two, format.CodeY11S3-1); len(rays) != 1 {
		t.Fatalf("pre-Y11S3 sizes = %+v", rays)
	}
}
