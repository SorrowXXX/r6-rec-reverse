package format

import (
	"encoding/binary"
	"math"
	"testing"
)

// TestControllerFloats reads the two angles of an element in each layout (H-1934).
func TestControllerFloats(t *testing.T) {
	elem := func(f, g byte, extra ...byte) []byte {
		b := []byte{1}
		b = binary.LittleEndian.AppendUint64(b, 0x1122334455667788)
		b = append(b, f, g)
		return append(b, extra...)
	}
	two := binary.LittleEndian.AppendUint32(nil, math.Float32bits(0.5))
	two = binary.LittleEndian.AppendUint32(two, math.Float32bits(-0.175))
	for _, c := range []struct {
		layout ControllerLayout
		b      []byte
	}{
		{ControllerLayoutY11S1, elem(0, 0x08, two...)},
		{ControllerLayoutY11S3, elem(0, 0x10, two...)},
		{ControllerLayoutY11S4, elem(0, 0x04, two...)},
	} {
		els, ok := ParseControllerLayout(c.b, 7, c.layout)
		if !ok || len(els) != 1 || !els[0].HasFloats || els[0].Floats != [2]float32{0.5, -0.175} {
			t.Errorf("%v: %v %+v", c.layout, ok, els)
		}
	}
	if els, ok := ParseControllerLayout(elem(0, 0), 7, ControllerLayoutY11S4); !ok || els[0].HasFloats {
		t.Errorf("no floats: %v %+v", ok, els)
	}
}
