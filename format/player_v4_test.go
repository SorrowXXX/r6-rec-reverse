package format

import (
	"encoding/binary"
	"math"
	"testing"
)

func appF32(b []byte, vs ...float32) []byte {
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	return b
}

// poseNodeV4Bytes builds one 64-byte pose node.
func poseNodeV4Bytes(node, sub uint32, ent uint64, pos [3]float32, quat [4]float32, slot byte, a, bb float32) []byte {
	b := binary.LittleEndian.AppendUint32(nil, node)
	b = binary.LittleEndian.AppendUint32(b, sub)
	b = binary.LittleEndian.AppendUint64(b, ent)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = appF32(b, pos[0], pos[1], pos[2], 1)
	b = appF32(b, quat[0], quat[1], quat[2], quat[3])
	b = append(b, slot, 0xFF, 0xFF, 0xFF)
	return appF32(b, a, bb)
}

// poseV4Bytes builds a two-layer pose group: a hand-target layer with two
// nodes (F1 = F2 = 1) and a one-node reference layer.
func poseV4Bytes() []byte {
	b := []byte{2}
	b = append(b, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2) // X 0, Y 0, Z 0, n 2
	b = append(b, poseNodeV4Bytes(0x58988870, 0xFFFFFFFF, 0, [3]float32{-0.35, 0.06, 0.09}, [4]float32{0.335, 0.648, 0.341, 0.593}, 0xFF, 1, -1)...)
	b = append(b, poseNodeV4Bytes(0x9B14362C, 0xFFFFFFFF, 0, [3]float32{0.21, -0.31, 0.06}, [4]float32{0.5, 0.5, 0.5, 0.5}, 0xFF, 1, -1)...)
	b = append(b, 1, 1)
	b = append(b, 2, 0, 0, 0, 1, 0, 2, 0, 0, 0, 1) // X 2, Y 1, Z 2, n 1
	b = append(b, poseNodeV4Bytes(0x02325860, 0xFFFFFFFF, 0xF001AE53, [3]float32{}, [4]float32{0, 0, 0, 1}, 0x0C, -1, -1)...)
	return append(b, 0, 0)
}

// eventV4Bytes is a one-entry event list with two (index, value) pairs.
func eventV4Bytes() []byte {
	b := []byte{1}
	b = appF32(b, 0.0186)
	b = append(b, 0xFF, 0xFF, 0xFF, 2, 0, 0x50, 0x58, 0xFF, 0x00, 0)
	return b
}

// playerE8V4 builds a mask-0xE8 player update: transform (quaternion only),
// A-form head with an entity uid (a = 0x64), event list, pose group.
func playerE8V4() []byte {
	b := binary.LittleEndian.AppendUint32(nil, 0xFE857360)
	b = append(b, 0xE8, 0x02)
	b = appF32(b, 0, 0, -0.726, 0.688)
	b = append(b, 0x64, 0x01)
	b = appF32(b, 0, 0, -0.675, 0.738, 1, 1)
	b = binary.LittleEndian.AppendUint16(b, 120)
	b = binary.LittleEndian.AppendUint64(b, 0xF001AE66)
	b = append(b, 0, 0, 0, 0, 5, 0, 0, 0, 0) // trailer
	b = append(b, eventV4Bytes()...)
	return append(b, poseV4Bytes()...)
}

func TestDecodePoseV4(t *testing.T) {
	p := poseV4Bytes()
	layers, n, ok := DecodePoseV4(p)
	if !ok || n != len(p) || len(layers) != 2 {
		t.Fatalf("ok=%v n=%d/%d layers=%d", ok, n, len(p), len(layers))
	}
	if len(layers[0].Nodes) != 2 || layers[0].F1 != 1 || layers[1].X != 2 || layers[1].Y != 1 || layers[1].Z != 2 {
		t.Fatalf("layers = %+v", layers)
	}
	nd := layers[1].Nodes[0]
	if nd.Node != 0x02325860 || nd.Entity != 0xF001AE53 || nd.Slot != 0x0C || nd.Quat[3] != 1 {
		t.Fatalf("node = %+v", nd)
	}
	if PoseLenV4(p[:len(p)-1]) >= 0 {
		t.Fatal("truncated pose accepted")
	}
	bad := append([]byte(nil), p...)
	putF32(bad, 12+36, 0.9) // first node quat x -> non-unit
	if PoseLenV4(bad) >= 0 {
		t.Fatal("non-unit node quaternion accepted")
	}
	bad = append([]byte(nil), p...)
	putF32(bad, 12+32, 0) // first node pos.w = 0
	if PoseLenV4(bad) >= 0 {
		t.Fatal("pos.w = 0 accepted")
	}
	bad = append([]byte(nil), p...)
	bad[12+54] = 0 // slot filler
	if PoseLenV4(bad) >= 0 {
		t.Fatal("slot filler != FF accepted")
	}
}

// The 78-byte "state block" is a one-layer pose.
func TestPoseV4StateBlock(t *testing.T) {
	b := []byte{1, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1}
	b = append(b, poseNodeV4Bytes(0x092BA12D, 0x092BA12D, 0xF001B8EF, [3]float32{}, [4]float32{0, 0, 0, 1}, 0xFF, 1, -1)...)
	b = append(b, 0, 0)
	if len(b) != 78 || PoseLenV4(b) != 78 || stateBlockLenV4(b) != 78 {
		t.Fatalf("len %d pose %d state %d", len(b), PoseLenV4(b), stateBlockLenV4(b))
	}
}

func TestDecodePlayerUpdateV4(t *testing.T) {
	d := playerE8V4()
	u, ok := DecodePlayerUpdateV4(d)
	if !ok {
		t.Fatal("E8 record not decoded")
	}
	if u.Transform != 5 || u.Head != 22 || u.HeadInfo.Form != PlayerHeadA || u.HeadInfo.Quat != 2 || u.HeadInfo.UID != 28 {
		t.Fatalf("u = %+v", u)
	}
	if u.Event != 22+45 || u.Pose != u.Event+len(eventV4Bytes()) || len(u.Layers) != 2 || u.End != len(d) {
		t.Fatalf("u = %+v", u)
	}
	if !FrameUpdateV4(ClassPlayerV4, d) {
		t.Fatal("FrameUpdateV4 rejects the record")
	}
	// One extra byte, a missing byte, a non-unit head quaternion.
	if _, ok := DecodePlayerUpdateV4(append(append([]byte(nil), d...), 0)); ok {
		t.Fatal("trailing byte accepted")
	}
	if _, ok := DecodePlayerUpdateV4(d[:len(d)-1]); ok {
		t.Fatal("short record accepted")
	}
	bad := append([]byte(nil), d...)
	putF32(bad, 24, 0.9)
	if _, ok := DecodePlayerUpdateV4(bad); ok {
		t.Fatal("non-unit head quaternion accepted")
	}
}

// Mask 0x68 with the item-list head [u8 n][items]: 03 10 00, 04 00 01 f32,
// and a type-06 item (position + quaternion).
func TestDecodePlayerUpdateV4ListHead(t *testing.T) {
	b := binary.LittleEndian.AppendUint32(nil, 0xFE857360)
	b = append(b, 0x68, 3, 0x03, 0x10, 0x00, 0x06, 0x00, 0x00)
	b = appF32(b, -5.9, -12.3, 3.3, 1, 0.473, 0.871, -0.133, 0, 4.26, 3.74)
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = append(b, 0x04, 0x00, 0x01)
	b = appF32(b, 1)
	b = append(b, eventV4Bytes()...)
	b = append(b, poseV4Bytes()...)
	u, ok := DecodePlayerUpdateV4(b)
	if !ok || u.HeadInfo.Form != PlayerHeadList || u.HeadInfo.Len != 1+3+51+7 || len(u.HeadInfo.Poses) != 1 || u.HeadInfo.Poses[0] != 4 {
		t.Fatalf("ok=%v u=%+v", ok, u)
	}
}

// Masks outside the grammar fall back to the older framing.
func TestDecodePlayerUpdateV4Rejects(t *testing.T) {
	d := playerE8V4()
	d[4] = 0xEC // bit 0x04
	if _, ok := DecodePlayerUpdateV4(d); ok {
		t.Fatal("mask bit 0x04 accepted")
	}
	b := binary.LittleEndian.AppendUint32(nil, 0xFE857360)
	b = append(b, 0x20)
	b = append(b, eventV4Bytes()...)
	if _, ok := DecodePlayerUpdateV4(b); ok {
		t.Fatal("event list in the 0x20 slot of mask 0x20 accepted")
	}
	// Mask 0x20 alone carries a pose group.
	b = append(binary.LittleEndian.AppendUint32(nil, 0xFE857360), 0x20)
	b = append(b, poseV4Bytes()...)
	if u, ok := DecodePlayerUpdateV4(b); !ok || u.Pose != 5 || u.Event != -1 {
		t.Fatalf("mask 0x20 pose: ok=%v u=%+v", ok, u)
	}
}

func TestDecodeEventListV4(t *testing.T) {
	b := eventV4Bytes()
	es, n, ok := DecodeEventListV4(b)
	if !ok || n != len(b) || len(es) != 1 || !es[0].Patch || es[0].Off != 1 || es[0].Count != 2 {
		t.Fatalf("ok=%v n=%d es=%+v", ok, n, es)
	}
	// Non-patch form: [f32 dt][FF][u16 3][3 B][00].
	a := []byte{1}
	a = appF32(a, 0.02)
	a = append(a, 0xFF, 3, 0, 9, 9, 9, 0)
	es, n, ok = DecodeEventListV4(a)
	if !ok || n != len(a) || es[0].Patch || es[0].Count != 3 {
		t.Fatalf("ok=%v n=%d es=%+v", ok, n, es)
	}
	if _, _, ok := DecodeEventListV4(b[:len(b)-1]); ok {
		t.Fatal("truncated event list accepted")
	}
}

// The 12-byte head [FFFFFFFF][uid] and a 0x10 group [FFFFFFFE][uid].
func TestDecodePlayerUpdateV4UIDGroups(t *testing.T) {
	b := append(binary.LittleEndian.AppendUint32(nil, 0xFE857360), 0xC0, 0x02)
	b = appF32(b, 0, 0, 0, 1)
	b = binary.LittleEndian.AppendUint32(b, 0xFFFFFFFF)
	b = binary.LittleEndian.AppendUint64(b, 0xF001B4E3)
	u, ok := DecodePlayerUpdateV4(b)
	if !ok || u.HeadInfo.Form != PlayerHeadUID || u.HeadInfo.UID != 4 {
		t.Fatalf("C0: ok=%v u=%+v", ok, u)
	}
	binary.LittleEndian.PutUint32(b[len(b)-8:], 0xF1000001) // not an entity uid
	if _, ok := DecodePlayerUpdateV4(b); ok {
		t.Fatal("C0 with a non-uid accepted")
	}
	d := append(binary.LittleEndian.AppendUint32(nil, 0xFE857360), 0x18)
	d = binary.LittleEndian.AppendUint32(d, 0xFFFFFFFE)
	d = binary.LittleEndian.AppendUint64(d, 0xF001AEC1)
	d = append(d, poseV4Bytes()...)
	if u, ok := DecodePlayerUpdateV4(d); !ok || u.Group10 != 5 || u.Pose != 17 {
		t.Fatalf("0x18: ok=%v u=%+v", ok, u)
	}
}

// TestPlayerHeadListV4Truncated: a list that ends inside a 0x0A item is
// refused, not read past its end (input found by fuzzing).
func TestPlayerHeadListV4Truncated(t *testing.T) {
	DecodePlayerUpdateV4([]byte("`000X \n00"))

	item := []byte{1, 0x0A, 0, 0, 0x08, 0, 0, 0x80, 0x3F, 1, 2, 3, 4, 5, 6, 7, 8}
	for n := range item {
		if _, ok := playerHeadListV4(item[:n:n]); ok {
			t.Errorf("list cut to %d of %d bytes accepted", n, len(item))
		}
	}
	if h, ok := playerHeadListV4(item); !ok || h.Len != len(item) {
		t.Errorf("whole list: ok = %v, length %d, want %d", ok, h.Len, len(item))
	}
}
