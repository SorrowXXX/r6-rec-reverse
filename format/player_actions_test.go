package format

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestDecodeY11S3PlayerActions(t *testing.T) {
	blob := make([]byte, 722)
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(blob[4+off:], v) }
	binary.LittleEndian.PutUint32(blob, 0x2405010A)
	for i, off := range []int{64, 68, 72, 96, 104, 112, 648, 604, 128, 428, 608, 32, 176, 60, 200} {
		put(off, uint32(1000+i))
	}
	put(584, math.Float32bits(2.4))
	put(48, math.Float32bits(-90))
	put(520, 0xABCDEF01) // only the low byte counts

	a, ok := DecodeY11S3PlayerActions(blob)
	if !ok {
		t.Fatal("block rejected")
	}
	want := PlayerActions{
		ItemCategory: 1000, ItemPhase: 1001, ItemID: 1002, PickupID: 1003,
		ObservationPhase: 1004, Hands: 1005, ReloadPhase: 1006, ShotPhase: 1007,
		SwapPhase: 1008, WeaponClass: 1009, FireMode: 1010, RappelState: 1011,
		RappelPhase: 1012, Locomotion: 1013, ReviveRole: 1014,
		ActionDuration: 2.4, MoveDir: -90, HasRappelled: true,
	}
	if a != want {
		t.Fatalf("got %+v\nwant %+v", a, want)
	}

	put(520, 0xABCDEF00)
	if a, _ = DecodeY11S3PlayerActions(blob); a.HasRappelled {
		t.Fatal("HasRappelled must ignore the 3 upper bytes")
	}

	put(64, 8)
	put(68, 12)
	put(72, ItemDefuser)
	if a, _ = DecodeY11S3PlayerActions(blob); !a.Planting() || a.Disabling() {
		t.Fatalf("plant not recognised: %+v", a)
	}
	put(72, ItemReinforcement)
	if a, _ = DecodeY11S3PlayerActions(blob); a.Planting() {
		t.Fatal("a reinforcement is not a plant")
	}
	put(60, 1)
	put(96, ItemDefuser)
	if a, _ = DecodeY11S3PlayerActions(blob); !a.Disabling() {
		t.Fatal("disable not recognised")
	}

	if _, ok = DecodeY11S3PlayerActions(blob[:721]); ok {
		t.Fatal("short block accepted")
	}
	if _, ok = DecodeY11S3PlayerActions(nil); ok {
		t.Fatal("empty block accepted")
	}
	binary.LittleEndian.PutUint32(blob, 0x42D554AB) // Y11S1 block
	if _, ok = DecodeY11S3PlayerActions(blob); ok {
		t.Fatal("block of another season accepted")
	}
}

func TestY11S3PlayerTables(t *testing.T) {
	if len(OperatorSpawnAssets) != 70 {
		t.Fatalf("%d operators", len(OperatorSpawnAssets))
	}
	known := map[string]bool{}
	for _, n := range Operators {
		known[n] = true
	}
	seen := map[string]bool{}
	for a, n := range OperatorSpawnAssets {
		if !known[n] || seen[n] {
			t.Errorf("asset 0x%X: operator %q unknown or listed twice", a, n)
		}
		seen[n] = true
	}
}
