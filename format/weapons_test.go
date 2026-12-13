package format

import (
	"encoding/binary"
	"math"
	"testing"
)

// TestDecodeWeaponUpdate reads a D group (bit 0x08 for a 4-component chain)
func TestDecodeWeaponUpdate(t *testing.T) {
	chain := []uint32{compAux12, compLists, compPacket, ClassWeapon}
	if !IsWeaponChain(chain) || IsWeaponChain([]uint32{0xAB88D908, ClassWeapon}) || IsWeaponChain([]uint32{ClassWeapon}) {
		t.Fatal("IsWeaponChain")
	}
	le := binary.LittleEndian
	pay := le.AppendUint32(nil, 0xFE857360)
	pay = append(pay, 0x08) // D group only
	// D group: 2 tags, a cycle (code 0, 0.08 s) and a wide trace.
	pay = append(pay, 2)
	pay = append(pay, 0x0A, 0, 0)
	pay = le.AppendUint32(pay, 0)
	pay = le.AppendUint32(pay, 0)
	pay = le.AppendUint32(pay, math.Float32bits(0.08))
	pay = append(pay, 0x06, 0, 0)
	for _, f := range []float32{1, 2, 3, 1, 0, 1, 0, 0, 20, 12} {
		pay = le.AppendUint32(pay, math.Float32bits(f))
	}
	pay = le.AppendUint32(pay, 0)
	pay = append(pay, make([]byte, 16)...) // Y11S3+ padding: 62-byte value
	u, ok := DecodeWeaponUpdate(pay, chain)
	if !ok {
		t.Fatal("not decoded")
	}
	if len(u.Cycles) != 1 || u.Cycles[0].Code != 0 || math.Abs(float64(u.Cycles[0].Seconds)-0.08) > 1e-6 {
		t.Errorf("cycles %+v", u.Cycles)
	}
	if len(u.Rays) != 1 || !u.Rays[0].Wide66 || u.Rays[0].DistM != 12 || u.Rays[0].Dir != [3]float32{0, 1, 0} {
		t.Errorf("rays %+v", u.Rays)
	}
	if _, ok := DecodeWeaponUpdate(pay[:len(pay)-1], chain); ok {
		t.Error("a short D group must fail")
	}
	bad := append([]byte{}, pay...)
	bad[4] = 0x02 // bit of no component of a 4-component chain
	if _, ok := DecodeWeaponUpdate(bad, chain); ok {
		t.Error("unknown mask bit must fail")
	}
}
