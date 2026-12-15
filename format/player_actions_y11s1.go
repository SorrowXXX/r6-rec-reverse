package format

import "encoding/binary"

// Y11S1 player block 0x42D554AB (pass entity-1). Only the words validated on
// held-out rounds are read: the reload phase (H-743, H-746: 1 with an empty
// magazine, 2 otherwise) and the item being handled (H-711, H-712).
const y11s1PlayerBlockHash = 0x42D554AB

// DecodeY11S1PlayerActions reads the validated Y11S1 words of a player block as
// returned by DetectAnimBlob. The other fields stay 0. ok is false for any other
// block.
func DecodeY11S1PlayerActions(blob []byte) (a PlayerActions, ok bool) {
	if len(blob) < 4+0x288+4 || binary.LittleEndian.Uint32(blob) != y11s1PlayerBlockHash {
		return a, false
	}
	w := func(off int) uint32 { return binary.LittleEndian.Uint32(blob[4+off:]) }
	return PlayerActions{
		ItemPhase:   w(0x048),
		ItemID:      w(0x040),
		ReloadPhase: w(0x288),
	}, true
}
