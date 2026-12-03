package format

import (
	"encoding/binary"
	"testing"
)

func TestDecodeY11S4PlayerActions(t *testing.T) {
	blob := make([]byte, 726)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(blob[4+off:], v) }
	binary.LittleEndian.PutUint32(blob, 0x1DA01F18)
	for i, off := range []int{72, 84, 68, 64, 100, 112, 652, 608, 428, 612, 36, 176, 96} {
		put(off, uint32(1000+i))
	}
	put(564, 0xABCDEF01) // only the low byte counts

	a, ok := DecodeY11S4PlayerActions(blob)
	if !ok {
		t.Fatal("block rejected")
	}
	want := PlayerActions{
		ItemCategory: 1000, ItemPhase: 1001, ItemID: 1002, PickupID: 1003,
		ObservationPhase: 1004, Hands: 1005, ReloadPhase: 1006, ShotPhase: 1007,
		WeaponClass: 1008, FireMode: 1009, RappelState: 1010, RappelPhase: 1011,
		Locomotion: 1012, HasRappelled: true,
	}
	if a != want {
		t.Fatalf("got %+v\nwant %+v", a, want)
	}
	if b, ok := DecodePlayerActions(blob); !ok || b != a {
		t.Fatal("DecodePlayerActions must accept the Y11S4 block")
	}

	put(564, 0xABCDEF00)
	if a, _ = DecodeY11S4PlayerActions(blob); a.HasRappelled {
		t.Fatal("HasRappelled must ignore the 3 upper bytes")
	}

	// (category 8, phase 12, item 213) is a plant, as in Y11S3.
	put(72, 8)
	put(84, 12)
	put(68, ItemDefuser)
	if a, _ = DecodeY11S4PlayerActions(blob); !a.Planting() {
		t.Fatalf("plant not recognised: %+v", a)
	}

	if _, ok = DecodeY11S4PlayerActions(blob[:725]); ok {
		t.Fatal("short block accepted")
	}
	y11s3 := make([]byte, 722)
	binary.LittleEndian.PutUint32(y11s3, 0x2405010A)
	if _, ok = DecodeY11S4PlayerActions(y11s3); ok {
		t.Fatal("Y11S3 block accepted")
	}
	if _, ok = DecodePlayerActions(y11s3); !ok {
		t.Fatal("DecodePlayerActions must accept the Y11S3 block")
	}
}
