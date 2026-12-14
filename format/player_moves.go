package format

import "encoding/binary"

// Vaults, falls, effects and rappels read in the player block of Y11S1 to
// Y11S4. The words are the same in the four seasons, at other offsets (H-1226,
// H-1737, H-1880, H-1890, H-1905, H-1921).

// Values of PlayerMoves.Vault other than 0. VaultOver and VaultOver2 are both a
// vault over an obstacle: what sets them apart is not known.
const (
	VaultOver  uint32 = 1
	VaultOver2 uint32 = 2
	VaultUp    uint32 = 3 // up onto a ledge
)

// Values of PlayerMoves.Effect.
const (
	EffectNone       uint32 = 0
	EffectBlinded    uint32 = 24
	EffectGas        uint32 = 26
	EffectConcussion uint32 = 28
	EffectFire       uint32 = 35
)

// Values of PlayerMoves.RopePhase. The player hangs on the rope in the phases 1
// (still), 3 (moving), 4, 13 and 14.
const (
	RopeLeave  uint32 = 5 // leaves the rope: over the edge, or lets go
	RopeWindow uint32 = 6 // swings in, by a window or over the rail of a balcony, 2.4 s
	RopeNone   uint32 = 9 // not on a rope
)

// PlayerMoves holds these words for one update of a player.
type PlayerMoves struct {
	Vault         uint32  // 0 = no vault in progress
	FallHeight    float32 // height of the last fall in m, kept after the landing; 0 = none
	Effect        uint32  // effect the player is under, 0 = none
	EffectSeconds float32 // its duration when it starts; 0 for gas and fire, which last as long as the player is in them
	RopePhase     uint32  // RopeNone = not on a rope; it stays set when he looks at his phone
}

// playerMoveOffsets gives the offsets after the hash: vault, fall, effect, rope
// phase. The duration follows the effect.
var playerMoveOffsets = map[uint32][4]int{
	0x42D554AB: {0x0A0, 0x188, 0x1D0, 0x080}, // Y11S1
	0x93FD52AC: {0x0A4, 0x18C, 0x1D4, 0x04C}, // Y11S2
	0x2405010A: {0x078, 0x190, 0x1D4, 0x0B0}, // Y11S3
	0x1DA01F18: {0x080, 0x190, 0x1D8, 0x0B0}, // Y11S4
}

// DecodePlayerMoves reads a player block as returned by DetectAnimBlob. ok is
// false for the blocks of the other seasons.
func DecodePlayerMoves(blob []byte) (m PlayerMoves, ok bool) {
	if len(blob) < 4 {
		return m, false
	}
	o, known := playerMoveOffsets[binary.LittleEndian.Uint32(blob)]
	if !known || len(blob) < 4+o[2]+8 {
		return m, false
	}
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(blob[4+off:]) }
	return PlayerMoves{Vault: u(o[0]), FallHeight: f32(blob, 4+o[1]), Effect: u(o[2]), EffectSeconds: f32(blob, 4+o[2]+4), RopePhase: u(o[3])}, true
}
