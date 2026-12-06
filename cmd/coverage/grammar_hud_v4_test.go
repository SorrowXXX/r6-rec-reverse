package main

import (
	"encoding/binary"
	"testing"
)

// hudV4Payload wraps a channel-3 body in the four-channel envelope.
func hudV4Payload(ch3 []byte) []byte {
	b := []byte{4}
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, 0)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(ch3)))
	return append(b, ch3...)
}

func TestGHudV4SnapshotThenDelta(t *testing.T) {
	le := binary.LittleEndian
	// Channel-3 root (first field S): mask = id + bit 1, id 5, "ab".
	snap := le.AppendUint64(nil, 3)
	snap = le.AppendUint64(snap, 5)
	snap = le.AppendUint64(snap, 2)
	snap = append(snap, 'a', 'b')
	// Delta: bit 4 (fourth field, 4 bytes).
	delta := le.AppendUint32(le.AppendUint64(nil, 1<<4), 0x01020304)

	s := newScanner(nil)
	var o out
	read := func(p []byte, region string) bool {
		o.reset()
		s.b = p
		c := &cur{b: p, e: len(p), o: &o}
		s.gHud(c, region)
		return !c.bad && c.p == c.e
	}
	if read(hudV4Payload(delta), "HUDChannel") {
		t.Fatal("delta read without a snapshot")
	}
	if !read(hudV4Payload(snap), "prelude") {
		t.Fatal("snapshot not read")
	}
	p := hudV4Payload(delta)
	if !read(p, "HUDChannel") {
		t.Fatal("delta not read")
	}
	lv := make([]level, len(p))
	for _, sp := range o.spans {
		for i := sp.a; i < sp.z; i++ {
			lv[i] = sp.l
		}
	}
	// Envelope and mask are structure; the 4-byte value stays framed.
	for i := 0; i < len(p)-4; i++ {
		if lv[i] != structLevel {
			t.Fatalf("byte %d level %v", i, lv[i])
		}
	}
	for i := len(p) - 4; i < len(p); i++ {
		if lv[i] != levelUnknown {
			t.Fatalf("value byte %d marked %v", i, lv[i])
		}
	}
	// A shuffled delta does not read against the tree.
	bad := append([]byte(nil), p...)
	bad[len(bad)-12], bad[len(bad)-1] = bad[len(bad)-1], bad[len(bad)-12]
	if read(bad, "HUDChannel") {
		t.Error("shuffled delta read")
	}
}
