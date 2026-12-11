package format

import "encoding/binary"

// States read in the Y11S3 player block 0x2405010A (entity pass 6, H-1300 to
// H-1333 in data/HYPOTHESES.md). Validated blind on 357 Y11S3 rounds of 28
// matches in five game builds; the offsets are the same in the five builds.
// Other seasons use other offsets: their blocks give ok = false.

// Ladder states of PlayerStates.Ladder (H-1304). 2 and 5 are rarer states
// whose meaning is only probable.
const (
	LadderNone     uint32 = 0 // no ladder yet in the round
	LadderMounting uint32 = 1 // first state of every climb, about 0.4 s
	LadderLeft     uint32 = 6 // ladder left, kept until the next one
	LadderClimbing uint32 = 7 // moving up or down on the ladder
)

// AbilityAmmoNotChanged is the value of PlayerStates.AbilityAmmo before any
// change of ammunition in the round, and for operators with one ammunition.
const AbilityAmmoNotChanged uint32 = 0xC2C7460E

// PlayerStates holds the Y11S3 player block words of pass 6.
type PlayerStates struct {
	AbilityAmmo   uint32 // +0x27C: Zofia and Capitão: 0 primary, 1 secondary, AbilityAmmoNotChanged (H-1300)
	Tablet        bool   // +0x298 byte 0: Dokkaebi's tablet, 0.5 s pulse when it is taken out (H-1301)
	ChargeEpisode uint32 // +0x1A8: 0 until an ability charge is used; non-zero during the action that follows (Blackbeard, Oryx) (H-1302)
	Ladder        uint32 // +0x0A0: see the Ladder constants (H-1304)
	DBNOMoving    uint32 // +0x0A8: while Locomotion is 7 (DBNO): 3 crawling, 4 still (H-1333)
	Locomotion    uint32 // +0x03C, as in PlayerActions
}

// DecodeY11S3PlayerStates reads the pass 6 states from a player block as
// returned by DetectAnimBlob. ok is false for any other block.
func DecodeY11S3PlayerStates(blob []byte) (s PlayerStates, ok bool) {
	if len(blob) != y11s3PlayerBlockLen || binary.LittleEndian.Uint32(blob) != y11s3PlayerBlockHash {
		return s, false
	}
	w := func(off int) uint32 { return binary.LittleEndian.Uint32(blob[4+off:]) } // offsets after the hash
	return PlayerStates{
		AbilityAmmo:   w(0x27C),
		Tablet:        blob[4+0x298] == 1,
		ChargeEpisode: w(0x1A8),
		Ladder:        w(0x0A0),
		DBNOMoving:    w(0x0A8),
		Locomotion:    w(0x03C),
	}, true
}
