package format_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
)

// buildFXSpawnsY8S1 assembles a synthetic pre-Y8S2 FXChannel payload:
// lists 0, 2, 3, 4, 5, 1, 6 in that order, every count present.
func buildFXSpawnsY8S1() []byte {
	var b bytes.Buffer
	var tmp [8]byte
	u32 := func(v uint32) {
		binary.LittleEndian.PutUint32(tmp[:4], v)
		b.Write(tmp[:4])
	}
	u64 := func(v uint64) {
		binary.LittleEndian.PutUint64(tmp[:8], v)
		b.Write(tmp[:8])
	}
	f32 := func(v float32) { u32(math.Float32bits(v)) }

	// List 0: two spawns (24 B each).
	u32(2)
	u32(0x11111111)
	u32(6)
	u64(0x00000037625C4120)
	u32(100) // event counter / instance id
	u32(1)
	u32(0x22222222)
	u32(0)
	u64(0)
	u32(101)
	u32(0)
	// List 2: one 12 B record.
	u32(1)
	u32(7)
	u32(8)
	u32(9)
	// List 3: two 12 B records.
	u32(2)
	for i := 0; i < 6; i++ {
		u32(uint32(i))
	}
	// List 4: two world-position records (24 B each); the second
	// names an instance this payload did not spawn.
	u32(2)
	u32(100)
	u32(format.VFXWorldPosHash)
	f32(1.5)
	f32(-2.5)
	f32(3.5)
	f32(1)
	u32(999)
	u32(format.VFXWorldPosHash)
	f32(4)
	f32(5)
	f32(6)
	f32(1)
	// List 5: one 24 B record.
	u32(1)
	for i := 0; i < 6; i++ {
		u32(0)
	}
	// List 1: three 7 B records.
	u32(3)
	for i := 0; i < 21; i++ {
		b.WriteByte(0)
	}
	// List 6: empty.
	u32(0)
	return b.Bytes()
}

func TestDecodeFXSpawnsVersionedY8S1(t *testing.T) {
	payload := buildFXSpawnsY8S1()
	got, err := format.DecodeFXSpawnsVersioned(payload, format.CodeY8S2-1)
	if err != nil {
		t.Fatalf("DecodeFXSpawnsVersioned Y8S1: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d spawns, want 2", len(got))
	}
	sp := got[0]
	if sp.Hash != 0x11111111 || sp.SubHash != 6 || sp.EntityA != 0x00000037625C4120 || sp.InstanceID != 100 {
		t.Fatalf("spawn 0 = %+v", sp)
	}
	if !sp.HasPos || sp.Pos != [3]float32{1.5, -2.5, 3.5} {
		t.Fatalf("spawn 0 position = %v %v", sp.HasPos, sp.Pos)
	}
	if got[1].Hash != 0x22222222 || got[1].InstanceID != 101 || got[1].HasPos {
		t.Fatalf("spawn 1 = %+v", got[1])
	}
}

func TestDecodeFXSpawnsVersionedY8S1Exactness(t *testing.T) {
	payload := buildFXSpawnsY8S1()
	if _, err := format.DecodeFXSpawnsVersioned(payload[:len(payload)-1], format.CodeY8S2-1); err == nil {
		t.Fatal("truncated Y8S1 payload decoded")
	}
	extra := append(append([]byte{}, payload...), 0)
	if _, err := format.DecodeFXSpawnsVersioned(extra, format.CodeY8S2-1); err == nil {
		t.Fatal("Y8S1 payload with a trailing byte decoded")
	}
	// The current (masked) layout must not decode on the Y8S1 path.
	cur := rectest.EncodeFXSpawns([]format.FXSpawn{{Hash: 1, InstanceID: 2}})
	if _, err := format.DecodeFXSpawnsVersioned(cur, format.CodeY8S2-1); err == nil {
		t.Fatal("masked-layout payload decoded on the Y8S1 path")
	}
	// DecodeFXSpawns also recognises the headerless layout by its
	// shape (H-505), and must agree with the versioned Y8S1 path.
	want, err := format.DecodeFXSpawnsVersioned(payload, format.CodeY8S2-1)
	if err != nil {
		t.Fatalf("Y8S1 path: %v", err)
	}
	for _, code := range []int{0, format.CodeY8S2} {
		got, err := format.DecodeFXSpawnsVersioned(payload, code)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("codeVer %d: got %+v, %v; want %+v", code, got, err, want)
		}
	}
}
