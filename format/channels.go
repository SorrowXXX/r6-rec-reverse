package format

import (
	"encoding/binary"
	"errors"
	"math"
)

const (
	maxAuxItems     = 4096
	maxWorldCoordM  = 10000.0
	VFXWorldPosHash = uint32(0x31B59556) // FXChannel bit-4 world-position parameter hash
	BloodVFXHash    = uint32(0x58416DD5) // FXChannel blood impact cue hash
)

// BombVFXHashes are FXChannel bit-0 hashes associated with bomb site / defuser cues.
var BombVFXHashes = map[uint32]bool{
	0x4E2F8676: true,
	0x72914AC1: true,
	0xCCB026FB: true,
	0xCCB3AC25: true,
}

func validWorldPos(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0) &&
		math.Abs(float64(x)) <= maxWorldCoordM &&
		math.Abs(float64(y)) <= maxWorldCoordM &&
		math.Abs(float64(z)) <= maxWorldCoordM
}

func f32(b []byte, off int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(b[off:]))
}

// ============================================================================
// WorldChannel (0x1C78F6E3) — Round Phase Mask & Duration Timer
// ============================================================================

// WorldFrame is one decoded WorldChannel payload:
//
//	[u8 flags] (bits 0x07 only)
//	+ [u32 duration_ms]  if flags&0x01
//	+ [u8  round_index]  if flags&0x02 (0-based round index matching header roundnumber)
//	+ [u16 phase_mask]   if flags&0x04
type WorldFrame struct {
	HasDuration   bool
	DurationMs    uint32
	HasRoundIndex bool
	RoundIndex    byte
	HasPhaseMask  bool
	PhaseMask     uint16
}

// PhaseName returns the round phase label for PhaseMask, or "" if absent/unknown.
func (w WorldFrame) PhaseName() string {
	if !w.HasPhaseMask {
		return ""
	}
	switch w.PhaseMask {
	case 0x0001:
		return "pre_prep"
	case 0x0004:
		return "prep"
	case 0x0008:
		return "action"
	case 0x0010:
		return "round_end"
	case 0x0020:
		return "end_cam"
	case 0x0040:
		return "post_round"
	default:
		return ""
	}
}

// DecodeWorldChannel decodes one exact WorldChannel payload.
func DecodeWorldChannel(b []byte) (WorldFrame, error) {
	if len(b) == 0 {
		return WorldFrame{}, errShort
	}
	fl := b[0]
	if fl&^0x07 != 0 {
		return WorldFrame{}, errors.New("world: invalid flags")
	}
	p := 1
	var out WorldFrame
	if fl&0x01 != 0 {
		if p+4 > len(b) {
			return WorldFrame{}, errShort
		}
		out.HasDuration = true
		out.DurationMs = binary.LittleEndian.Uint32(b[p:])
		p += 4
	}
	if fl&0x02 != 0 {
		if p+1 > len(b) {
			return WorldFrame{}, errShort
		}
		out.HasRoundIndex = true
		out.RoundIndex = b[p]
		p++
	}
	if fl&0x04 != 0 {
		if p+2 > len(b) {
			return WorldFrame{}, errShort
		}
		out.HasPhaseMask = true
		out.PhaseMask = binary.LittleEndian.Uint16(b[p:])
		p += 2
	}
	if p != len(b) {
		return WorldFrame{}, errShort
	}
	return out, nil
}

// EncodeWorldChannel encodes a WorldFrame back into wire bytes.
func EncodeWorldChannel(w WorldFrame) []byte {
	var fl byte
	if w.HasDuration {
		fl |= 0x01
	}
	if w.HasRoundIndex {
		fl |= 0x02
	}
	if w.HasPhaseMask {
		fl |= 0x04
	}
	out := make([]byte, 0, 8)
	out = append(out, fl)
	var tmp [4]byte
	if w.HasDuration {
		binary.LittleEndian.PutUint32(tmp[:4], w.DurationMs)
		out = append(out, tmp[:4]...)
	}
	if w.HasRoundIndex {
		out = append(out, w.RoundIndex)
	}
	if w.HasPhaseMask {
		binary.LittleEndian.PutUint16(tmp[:2], w.PhaseMask)
		out = append(out, tmp[:2]...)
	}
	return out
}

// ============================================================================
// TimelineChannel (0x832DE4EE) — Combat & Objective Timeline (Y11S1 & Y11S3+)
// ============================================================================

// TimelineKillY11S1 is one fixed-width record from Y11S1 (57 B) or compact (41 B)
// TimelineChannel entries: [u32 tick][u32 kind][u64 source][u64 killer][u64 victim]
// (+ 2 x u64 in 57 B form)[u64 weapon][u8 headshot].
type TimelineKillY11S1 struct {
	Tick     uint32
	Kind     uint32
	Source   uint64
	KillerID uint64
	VictimID uint64
	ExtraA   uint64
	ExtraB   uint64
	WeaponID uint64
	Headshot bool
}

// DecodeTimelineY11S1 decodes a Y11S1 (57 B/record) or compact (41 B/record) TimelineChannel payload.
func DecodeTimelineY11S1(b []byte) ([]TimelineKillY11S1, error) {
	if len(b) < 4 {
		return nil, errShort
	}
	n := int(binary.LittleEndian.Uint32(b[:4]))
	if n < 0 || n > maxAuxItems {
		return nil, errShort
	}
	var stride int
	switch {
	case len(b) == 4+57*n:
		stride = 57
	case len(b) == 4+41*n:
		stride = 41
	default:
		return nil, errShort
	}
	out := make([]TimelineKillY11S1, n)
	p := 4
	for i := 0; i < n; i++ {
		rec := TimelineKillY11S1{
			Tick:     binary.LittleEndian.Uint32(b[p:]),
			Kind:     binary.LittleEndian.Uint32(b[p+4:]),
			Source:   binary.LittleEndian.Uint64(b[p+8:]),
			KillerID: binary.LittleEndian.Uint64(b[p+16:]),
			VictimID: binary.LittleEndian.Uint64(b[p+24:]),
		}
		if stride == 57 {
			rec.ExtraA = binary.LittleEndian.Uint64(b[p+32:])
			rec.ExtraB = binary.LittleEndian.Uint64(b[p+40:])
			rec.WeaponID = binary.LittleEndian.Uint64(b[p+48:])
			rec.Headshot = b[p+56] != 0
		} else {
			rec.WeaponID = binary.LittleEndian.Uint64(b[p+32:])
			rec.Headshot = b[p+40] != 0
		}
		out[i] = rec
		p += stride
	}
	return out, nil
}

// TimelineSeat is the 20-byte participant tuple used in Y11S2+/Y11S3+ TimelineChannel events.
type TimelineSeat struct {
	PlayerID uint64
	ImageID  uint64
	Side     uint32
}

// TimelineEventY11S3 is one tagged-union event from Y11S3+ TimelineChannel entries.
// Kind tags: 1=Kill, 2=TeamKill, 3=Suicide, 5=Down, 7=Revive, 9=Phase, 10=Defuser.
type TimelineEventY11S3 struct {
	Kind       byte
	Tick       uint32
	WeaponID   uint64
	SourceID   uint64
	Actor      TimelineSeat
	Target     TimelineSeat
	Headshot   bool
	PhaseRaw   uint32
	ActionKind byte
}

// DecodeTimelineY11S3 decodes a Y11S3+ tagged-union TimelineChannel payload exactly.
func DecodeTimelineY11S3(b []byte) ([]TimelineEventY11S3, error) {
	c := &cursor{b: b, p: 0, e: len(b)}
	n := int(c.u32())
	if c.bad || n < 0 || n > maxAuxItems {
		return nil, errShort
	}
	readSeat := func() TimelineSeat {
		pid := c.u64()
		img := c.u64()
		side := c.u32()
		return TimelineSeat{PlayerID: pid, ImageID: img, Side: side}
	}
	out := make([]TimelineEventY11S3, 0, n)
	for i := 0; i < n && !c.bad; i++ {
		ev := TimelineEventY11S3{
			Kind: byte(c.u8()),
			Tick: c.u32(),
		}
		switch ev.Kind {
		case 1, 2:
			ev.WeaponID = c.u64()
			ev.SourceID = c.u64()
			ev.Actor = readSeat()
			ev.Target = readSeat()
			ev.Headshot = c.u8() != 0
		case 3:
			ev.WeaponID = c.u64()
			ev.SourceID = c.u64()
			ev.Target = readSeat()
		case 5, 7:
			ev.SourceID = c.u64()
			ev.Actor = readSeat()
			ev.Target = readSeat()
		case 9:
			ev.PhaseRaw = c.u32()
		case 10:
			ev.Actor = readSeat()
			ev.ActionKind = byte(c.u8())
		default:
			c.bad = true
		}
		if !c.bad {
			out = append(out, ev)
		}
	}
	if c.bad || c.p != c.e {
		return nil, errShort
	}
	return out, nil
}

// EncodeTimelineY11S3 encodes Y11S3+ tagged-union TimelineChannel events.
func EncodeTimelineY11S3(events []TimelineEventY11S3) ([]byte, error) {
	if len(events) > maxAuxItems {
		return nil, errors.New("timeline: too many events")
	}
	out := make([]byte, 0, 4+len(events)*64)
	var tmp [8]byte
	wU32 := func(v uint32) {
		binary.LittleEndian.PutUint32(tmp[:4], v)
		out = append(out, tmp[:4]...)
	}
	wU64 := func(v uint64) {
		binary.LittleEndian.PutUint64(tmp[:8], v)
		out = append(out, tmp[:8]...)
	}
	wSeat := func(s TimelineSeat) {
		wU64(s.PlayerID)
		wU64(s.ImageID)
		wU32(s.Side)
	}
	wU32(uint32(len(events)))
	for _, ev := range events {
		out = append(out, ev.Kind)
		wU32(ev.Tick)
		switch ev.Kind {
		case 1, 2:
			wU64(ev.WeaponID)
			wU64(ev.SourceID)
			wSeat(ev.Actor)
			wSeat(ev.Target)
			if ev.Headshot {
				out = append(out, 1)
			} else {
				out = append(out, 0)
			}
		case 3:
			wU64(ev.WeaponID)
			wU64(ev.SourceID)
			wSeat(ev.Target)
		case 5, 7:
			wU64(ev.SourceID)
			wSeat(ev.Actor)
			wSeat(ev.Target)
		case 9:
			wU32(ev.PhaseRaw)
		case 10:
			wSeat(ev.Actor)
			out = append(out, ev.ActionKind)
		default:
			return nil, errors.New("timeline: unknown Y11S3 event kind")
		}
	}
	return out, nil
}

// ============================================================================
// DecalChannel (0x6F97875F) — Impact Decals & Freeze Zones
// ============================================================================

// DecalRecord is one 82-byte impact decal in DecalChannel.
type DecalRecord struct {
	SurfaceUID uint64
	DecalType  uint32
	Pos        [3]float32
}

// DecalFrame holds the decals and optional trailing freeze-zone entries.
type DecalFrame struct {
	Decals      []DecalRecord
	FreezeZones [][3]float32
}

// DecodeDecalChannel decodes one exact DecalChannel payload:
//
//	[u32 n][n x 82 B] + optional ([u32 zcnt] + zcnt x (tag 1: 29 B | tag 0: 13 B))
func DecodeDecalChannel(b []byte) (DecalFrame, error) {
	if len(b) < 4 {
		return DecalFrame{}, errShort
	}
	n := int(binary.LittleEndian.Uint32(b[:4]))
	if n < 0 || n > maxAuxItems || 4+n*82 > len(b) {
		return DecalFrame{}, errShort
	}
	var out DecalFrame
	if n > 0 {
		out.Decals = make([]DecalRecord, 0, n)
	}
	for i := 0; i < n; i++ {
		base := 4 + i*82
		x, y, z := f32(b, base+32), f32(b, base+36), f32(b, base+40)
		if validWorldPos(x, y, z) {
			out.Decals = append(out.Decals, DecalRecord{
				SurfaceUID: binary.LittleEndian.Uint64(b[base:]),
				DecalType:  binary.LittleEndian.Uint32(b[base+12:]),
				Pos:        [3]float32{x, y, z},
			})
		}
	}
	p := 4 + n*82
	if p < len(b) {
		if p+4 > len(b) {
			return DecalFrame{}, errShort
		}
		zcnt := int(binary.LittleEndian.Uint32(b[p:]))
		p += 4
		if zcnt < 0 || zcnt > 32 {
			return DecalFrame{}, errShort
		}
		for i := 0; i < zcnt; i++ {
			if p >= len(b) {
				return DecalFrame{}, errShort
			}
			switch b[p] {
			case 1:
				if p+29 > len(b) {
					return DecalFrame{}, errShort
				}
				x, y, z := f32(b, p+13), f32(b, p+17), f32(b, p+21)
				if validWorldPos(x, y, z) {
					out.FreezeZones = append(out.FreezeZones, [3]float32{x, y, z})
				}
				p += 29
			case 0:
				if p+13 > len(b) {
					return DecalFrame{}, errShort
				}
				p += 13
			default:
				return DecalFrame{}, errShort
			}
		}
	}
	if p != len(b) {
		return DecalFrame{}, errShort
	}
	return out, nil
}

// EncodeDecalChannel encodes a DecalFrame into wire bytes.
func EncodeDecalChannel(f DecalFrame) []byte {
	out := make([]byte, 0, 4+len(f.Decals)*82+4+len(f.FreezeZones)*29)
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], uint32(len(f.Decals)))
	out = append(out, tmp[:]...)
	for _, d := range f.Decals {
		var rec [82]byte
		binary.LittleEndian.PutUint64(rec[0:8], d.SurfaceUID)
		binary.LittleEndian.PutUint32(rec[12:16], d.DecalType)
		binary.LittleEndian.PutUint32(rec[32:36], math.Float32bits(d.Pos[0]))
		binary.LittleEndian.PutUint32(rec[36:40], math.Float32bits(d.Pos[1]))
		binary.LittleEndian.PutUint32(rec[40:44], math.Float32bits(d.Pos[2]))
		out = append(out, rec[:]...)
	}
	binary.LittleEndian.PutUint32(tmp[:], uint32(len(f.FreezeZones)))
	out = append(out, tmp[:]...)
	for _, z := range f.FreezeZones {
		var rec [29]byte
		rec[0] = 1
		binary.LittleEndian.PutUint32(rec[13:17], math.Float32bits(z[0]))
		binary.LittleEndian.PutUint32(rec[17:21], math.Float32bits(z[1]))
		binary.LittleEndian.PutUint32(rec[21:25], math.Float32bits(z[2]))
		out = append(out, rec[:]...)
	}
	return out
}

// ============================================================================
// MarkerChannel (0xC1C2B926) — Tactical Pings (Yellow / Smart / Red)
// ============================================================================

// MarkerPing is one tactical ping from MarkerChannel.
type MarkerPing struct {
	Pos      [3]float32
	OwnerID  uint64
	Flag     uint32
	Channel  uint32
	KindCode uint32 // 6 = red, 1 = smart, other = yellow
	Cleared  bool
}

// KindName returns "red", "smart", or "yellow".
func (m MarkerPing) KindName() string {
	switch m.KindCode {
	case 6:
		return "red"
	case 1:
		return "smart"
	default:
		return "yellow"
	}
}

// MarkerFrame is one decoded MarkerChannel payload:
//
//	[u16 cnt1][cnt1 x (55 B | 112 B)][u16 cnt2][cnt2 x 42 B]
type MarkerFrame struct {
	Stride         int // 55 (compact) or 112 (extended)
	Pings          []MarkerPing
	SecondaryCount int
}

// DecodeMarkerChannel decodes one exact MarkerChannel payload.
func DecodeMarkerChannel(b []byte) (MarkerFrame, error) {
	if len(b) < 4 {
		return MarkerFrame{}, errShort
	}
	cnt1 := int(binary.LittleEndian.Uint16(b[:2]))
	for _, cfg := range [2][2]int{{55, 0}, {112, 48}} {
		sz, poff := cfg[0], cfg[1]
		o2 := 2 + cnt1*sz
		if o2+2 > len(b) {
			continue
		}
		cnt2 := int(binary.LittleEndian.Uint16(b[o2:]))
		if len(b)-(o2+2) != cnt2*42 {
			continue
		}
		pings := make([]MarkerPing, 0, cnt1)
		for k := 0; k < cnt1; k++ {
			it := 2 + k*sz + poff
			x, y, z := f32(b, it), f32(b, it+4), f32(b, it+8)
			if !validWorldPos(x, y, z) {
				continue
			}
			pings = append(pings, MarkerPing{
				Pos:      [3]float32{x, y, z},
				OwnerID:  binary.LittleEndian.Uint64(b[it+16:]),
				Flag:     binary.LittleEndian.Uint32(b[it+32:]),
				Channel:  binary.LittleEndian.Uint32(b[it+36:]),
				KindCode: binary.LittleEndian.Uint32(b[it+48:]),
				Cleared:  b[it+52] == 1,
			})
		}
		return MarkerFrame{Stride: sz, Pings: pings, SecondaryCount: cnt2}, nil
	}
	return MarkerFrame{}, errShort
}

// EncodeMarkerChannel encodes MarkerPing records in the compact 55-byte format.
func EncodeMarkerChannel(pings []MarkerPing) []byte {
	out := make([]byte, 0, 4+len(pings)*55)
	var tmp [2]byte
	binary.LittleEndian.PutUint16(tmp[:], uint16(len(pings)))
	out = append(out, tmp[:]...)
	for _, m := range pings {
		var rec [55]byte
		binary.LittleEndian.PutUint32(rec[0:4], math.Float32bits(m.Pos[0]))
		binary.LittleEndian.PutUint32(rec[4:8], math.Float32bits(m.Pos[1]))
		binary.LittleEndian.PutUint32(rec[8:12], math.Float32bits(m.Pos[2]))
		binary.LittleEndian.PutUint32(rec[12:16], math.Float32bits(1.0))
		binary.LittleEndian.PutUint64(rec[16:24], m.OwnerID)
		binary.LittleEndian.PutUint32(rec[32:36], m.Flag)
		binary.LittleEndian.PutUint32(rec[36:40], m.Channel)
		binary.LittleEndian.PutUint32(rec[48:52], m.KindCode)
		if m.Cleared {
			rec[52] = 1
		}
		out = append(out, rec[:]...)
	}
	out = append(out, 0, 0) // secondary count = 0
	return out
}

// ============================================================================
// FXChannel (0x3D6AEEF5) — Bit-0 VFX Spawns & Bit-4 World Positions
// ============================================================================

// FXSpawn is one decoded bit-0 VFX spawn record, optionally paired with its
// bit-4 world position (parameter 0x31B59556).
type FXSpawn struct {
	Hash       uint32
	SubHash    uint32
	EntityA    uint64
	InstanceID uint32
	EntityB    uint64 // populated in 36-byte stride (Y10S4+)
	HasPos     bool
	Pos        [3]float32
}

// DecodeFXSpawns decodes bit-0 VFX spawns and bit-4 0x31B59556 world positions
// from an FXChannel payload (supports 36 B Y10S4+ and 24 B Y8/Y9 strides,
// both 1-byte and 2-byte mask prefixes).
func DecodeFXSpawns(b []byte) ([]FXSpawn, error) {
	if len(b) == 0 {
		return nil, nil
	}
	for _, twoByte := range []bool{false, true} {
		for _, stride := range []int{36, 24} {
			if res, ok := decodeFXFlagged(b, twoByte, stride); ok {
				return res, nil
			}
		}
	}
	return nil, errShort
}

func decodeFXFlagged(b []byte, twoByte bool, stride int) ([]FXSpawn, bool) {
	var fl uint16
	var p int
	if twoByte {
		if len(b) < 2 {
			return nil, false
		}
		fl = binary.LittleEndian.Uint16(b[:2])
		p = 2
	} else {
		fl = uint16(b[0])
		p = 1
	}
	var spawns []FXSpawn
	instIdx := map[uint32]int{}
	if fl&0x01 != 0 {
		if p+4 > len(b) {
			return nil, false
		}
		cnt := int(binary.LittleEndian.Uint32(b[p:]))
		p += 4
		if cnt < 0 || cnt > maxAuxItems || cnt*stride > len(b)-p {
			return nil, false
		}
		spawns = make([]FXSpawn, 0, cnt)
		for i := 0; i < cnt; i++ {
			sp := FXSpawn{
				Hash:       binary.LittleEndian.Uint32(b[p:]),
				SubHash:    binary.LittleEndian.Uint32(b[p+4:]),
				EntityA:    binary.LittleEndian.Uint64(b[p+8:]),
				InstanceID: binary.LittleEndian.Uint32(b[p+16:]),
			}
			if stride == 36 {
				sp.EntityB = binary.LittleEndian.Uint64(b[p+24:])
			}
			instIdx[sp.InstanceID] = len(spawns)
			spawns = append(spawns, sp)
			p += stride
		}
	}
	for _, bit := range []uint16{0x04, 0x08} {
		if fl&bit != 0 {
			if p+4 > len(b) {
				return nil, false
			}
			n := int(binary.LittleEndian.Uint32(b[p:]))
			p += 4
			if n < 0 || n*12 > len(b)-p {
				return nil, false
			}
			p += n * 12
		}
	}
	if fl&0x10 != 0 {
		if p+4 > len(b) {
			return nil, false
		}
		n := int(binary.LittleEndian.Uint32(b[p:]))
		p += 4
		if n < 0 || n > maxAuxItems || n*24 > len(b)-p {
			return nil, false
		}
		for i := 0; i < n; i++ {
			inst := binary.LittleEndian.Uint32(b[p:])
			par := binary.LittleEndian.Uint32(b[p+4:])
			x, y, z := f32(b, p+8), f32(b, p+12), f32(b, p+16)
			if par == VFXWorldPosHash && validWorldPos(x, y, z) {
				if idx, ok := instIdx[inst]; ok {
					spawns[idx].HasPos = true
					spawns[idx].Pos = [3]float32{x, y, z}
				}
			}
			p += 24
		}
	}
	for _, cfg := range [2][2]int{{0x20, 24}, {0x02, 7}} {
		if fl&uint16(cfg[0]) != 0 {
			if p+4 > len(b) {
				return nil, false
			}
			n := int(binary.LittleEndian.Uint32(b[p:]))
			p += 4
			if n < 0 || n*cfg[1] > len(b)-p {
				return nil, false
			}
			p += n * cfg[1]
		}
	}
	if fl&0x40 != 0 {
		if p+4 > len(b) {
			return nil, false
		}
		n := int(binary.LittleEndian.Uint32(b[p:]))
		p += 4
		for i := 0; i < n; i++ {
			if p+12 > len(b) {
				return nil, false
			}
			vc := int(binary.LittleEndian.Uint32(b[p+8:]))
			p += 12
			if vc < 0 || vc*16 > len(b)-p {
				return nil, false
			}
			p += vc * 16
		}
	}
	if fl&0x80 != 0 {
		if p+4 > len(b) {
			return nil, false
		}
		n := int(binary.LittleEndian.Uint32(b[p:]))
		p += 4
		for i := 0; i < n; i++ {
			if p >= len(b) {
				return nil, false
			}
			var sz int
			switch b[p] {
			case 1:
				sz = 34
			case 2:
				sz = 6
			case 3:
				sz = 41
			default:
				return nil, false
			}
			if p+sz > len(b) {
				return nil, false
			}
			p += sz
		}
	}
	if p != len(b) {
		return nil, false
	}
	return spawns, true
}

// EncodeFXSpawns encodes FXSpawn records in Y10S4+ 36-byte format (bits 0 and 4).
func EncodeFXSpawns(spawns []FXSpawn) []byte {
	var fl byte
	if len(spawns) > 0 {
		fl |= 0x01
	}
	var posIdx []int
	for i := range spawns {
		if spawns[i].HasPos {
			posIdx = append(posIdx, i)
		}
	}
	if len(posIdx) > 0 {
		fl |= 0x10
	}
	out := make([]byte, 0, 1+4+len(spawns)*36+4+len(posIdx)*24)
	out = append(out, fl)
	var tmp [8]byte
	wU32 := func(v uint32) {
		binary.LittleEndian.PutUint32(tmp[:4], v)
		out = append(out, tmp[:4]...)
	}
	wU64 := func(v uint64) {
		binary.LittleEndian.PutUint64(tmp[:8], v)
		out = append(out, tmp[:8]...)
	}
	if len(spawns) > 0 {
		wU32(uint32(len(spawns)))
		for _, s := range spawns {
			wU32(s.Hash)
			wU32(s.SubHash)
			wU64(s.EntityA)
			wU32(s.InstanceID)
			wU32(0)
			wU64(s.EntityB)
			wU32(0)
		}
	}
	if len(posIdx) > 0 {
		wU32(uint32(len(posIdx)))
		for _, idx := range posIdx {
			s := spawns[idx]
			wU32(s.InstanceID)
			wU32(VFXWorldPosHash)
			wU32(math.Float32bits(s.Pos[0]))
			wU32(math.Float32bits(s.Pos[1]))
			wU32(math.Float32bits(s.Pos[2]))
			wU32(math.Float32bits(1.0))
		}
	}
	return out
}

// ============================================================================
// SoundChannel (0xD354FE63) — List-0 Wwise Events & List-1 3D Positions
// ============================================================================

// SoundEvent is one decoded SoundChannel list-0 record, including any inline
// 38-byte Wwise extension slots (3P and 1P event IDs + max audible distance).
type SoundEvent struct {
	SoundObj     uint64 // emitter ref (joined by List 1 positions and List 7 stop events)
	SoundUID     uint64 // Forge Sound-Notify / sound asset UID
	PosXY        [2]float32
	KeyA         uint16
	Seq          uint16
	CarrierRef   uint64
	Category     uint32
	WwiseEvent3P uint32  // first 38-byte extension slot +0
	WwiseEvent1P uint32  // second 38-byte extension slot +0
	MaxDistance  float32 // sqrt(max_dist_sq) from extension slot +8 (0 if absent/unlimited)
}

// SoundPosition is one decoded SoundChannel list-1 3D emitter position.
type SoundPosition struct {
	SoundObj uint64
	Pos      [3]float32
}

// SoundFrame holds list-0 sound start events and list-1 3D sound positions.
type SoundFrame struct {
	Events    []SoundEvent
	Positions []SoundPosition
}

// DecodeSoundChannel decodes list-0 sound starts (including 38-byte Wwise
// extension slots) and list-1 3D positions from a Y9S4+/Y11 SoundChannel payload.
func DecodeSoundChannel(b []byte) (SoundFrame, error) {
	if len(b) < 2 {
		return SoundFrame{}, errShort
	}
	fl := binary.LittleEndian.Uint16(b[:2])
	if fl&^0x00FF != 0 {
		return SoundFrame{}, errShort
	}
	cur := 2
	var out SoundFrame
	if fl&0x0001 != 0 {
		if cur+2 > len(b) {
			return SoundFrame{}, errShort
		}
		n := int(binary.LittleEndian.Uint16(b[cur:]))
		cur += 2
		out.Events = make([]SoundEvent, 0, n)
		for i := 0; i < n; i++ {
			if cur+56 > len(b) {
				return SoundFrame{}, errShort
			}
			ev := SoundEvent{
				SoundObj:   binary.LittleEndian.Uint64(b[cur:]),
				SoundUID:   binary.LittleEndian.Uint64(b[cur+12:]),
				PosXY:      [2]float32{f32(b, cur+28), f32(b, cur+32)},
				KeyA:       binary.LittleEndian.Uint16(b[cur+36:]),
				Seq:        binary.LittleEndian.Uint16(b[cur+38:]),
				CarrierRef: binary.LittleEndian.Uint64(b[cur+40:]),
				Category:   binary.LittleEndian.Uint32(b[cur+48:]),
			}
			cur += 56
			var wwise [2]uint32
			for slot := 0; slot < 2; slot++ {
				if cur >= len(b) {
					return SoundFrame{}, errShort
				}
				kn := int(b[cur])
				cur++
				for x := 0; x < kn; x++ {
					if cur >= len(b) {
						return SoundFrame{}, errShort
					}
					tag := b[cur]
					cur++
					if tag != 0xFF {
						if cur+38 > len(b) {
							return SoundFrame{}, errShort
						}
						if x == 0 {
							wwise[slot] = binary.LittleEndian.Uint32(b[cur:])
							distSq := f32(b, cur+8)
							if slot == 0 && distSq > 0 && distSq < 1e9 {
								ev.MaxDistance = float32(math.Sqrt(float64(distSq)))
							}
						}
						cur += 38
					}
				}
			}
			ev.WwiseEvent3P, ev.WwiseEvent1P = wwise[0], wwise[1]
			out.Events = append(out.Events, ev)
		}
	}
	if fl&0x0002 != 0 {
		if cur+2 > len(b) {
			return SoundFrame{}, errShort
		}
		n := int(binary.LittleEndian.Uint16(b[cur:]))
		cur += 2
		if cur+n*24 > len(b) {
			return SoundFrame{}, errShort
		}
		out.Positions = make([]SoundPosition, 0, n)
		for i := 0; i < n; i++ {
			sobj := binary.LittleEndian.Uint64(b[cur:])
			x, y, z := f32(b, cur+8), f32(b, cur+12), f32(b, cur+16)
			if validWorldPos(x, y, z) {
				out.Positions = append(out.Positions, SoundPosition{SoundObj: sobj, Pos: [3]float32{x, y, z}})
			}
			cur += 24
		}
	}
	// Validate remaining list lengths so malformed buffers are rejected cleanly.
	remSizes := [6]int{24, 16, 16, 11, 8, 12} // bits 2..7
	for bit := 2; bit < 8; bit++ {
		if fl&(1<<uint(bit)) == 0 {
			continue
		}
		if cur+2 > len(b) {
			return SoundFrame{}, errShort
		}
		n := int(binary.LittleEndian.Uint16(b[cur:]))
		cur += 2
		if cur+n*remSizes[bit-2] > len(b) {
			return SoundFrame{}, errShort
		}
		cur += n * remSizes[bit-2]
	}
	if cur != len(b) {
		return SoundFrame{}, errShort
	}
	return out, nil
}

// EncodeSoundChannel encodes list-0 events and list-1 positions into a Y9S4+/Y11 payload.
func EncodeSoundChannel(f SoundFrame) []byte {
	var fl uint16
	if len(f.Events) > 0 {
		fl |= 0x0001
	}
	if len(f.Positions) > 0 {
		fl |= 0x0002
	}
	out := make([]byte, 0, 2+len(f.Events)*140+len(f.Positions)*24)
	var tmp [8]byte
	binary.LittleEndian.PutUint16(tmp[:2], fl)
	out = append(out, tmp[:2]...)
	if len(f.Events) > 0 {
		binary.LittleEndian.PutUint16(tmp[:2], uint16(len(f.Events)))
		out = append(out, tmp[:2]...)
		for _, ev := range f.Events {
			var pref [56]byte
			binary.LittleEndian.PutUint64(pref[0:8], ev.SoundObj)
			binary.LittleEndian.PutUint64(pref[12:20], ev.SoundUID)
			binary.LittleEndian.PutUint64(pref[20:28], ev.SoundUID)
			binary.LittleEndian.PutUint32(pref[28:32], math.Float32bits(ev.PosXY[0]))
			binary.LittleEndian.PutUint32(pref[32:36], math.Float32bits(ev.PosXY[1]))
			binary.LittleEndian.PutUint16(pref[36:38], ev.KeyA)
			binary.LittleEndian.PutUint16(pref[38:40], ev.Seq)
			binary.LittleEndian.PutUint64(pref[40:48], ev.CarrierRef)
			binary.LittleEndian.PutUint32(pref[48:52], ev.Category)
			out = append(out, pref[:]...)
			for i, w := range [2]uint32{ev.WwiseEvent3P, ev.WwiseEvent1P} {
				if w == 0 {
					out = append(out, 0)
					continue
				}
				out = append(out, 1, 0)
				var slot [38]byte
				binary.LittleEndian.PutUint32(slot[0:4], w)
				if i == 0 && ev.MaxDistance > 0 {
					binary.LittleEndian.PutUint32(slot[8:12], math.Float32bits(ev.MaxDistance*ev.MaxDistance))
				}
				out = append(out, slot[:]...)
			}
		}
	}
	if len(f.Positions) > 0 {
		binary.LittleEndian.PutUint16(tmp[:2], uint16(len(f.Positions)))
		out = append(out, tmp[:2]...)
		for _, pos := range f.Positions {
			var rec [24]byte
			binary.LittleEndian.PutUint64(rec[0:8], pos.SoundObj)
			binary.LittleEndian.PutUint32(rec[8:12], math.Float32bits(pos.Pos[0]))
			binary.LittleEndian.PutUint32(rec[12:16], math.Float32bits(pos.Pos[1]))
			binary.LittleEndian.PutUint32(rec[16:20], math.Float32bits(pos.Pos[2]))
			out = append(out, rec[:]...)
		}
	}
	return out
}

// TimelineY11S2Frame holds the four sequential lists of the Y11S2 TimelineChannel format.
type TimelineY11S2Frame struct {
	Kills   []TimelineEventY11S3
	Downs   []TimelineEventY11S3
	Revives []TimelineEventY11S3
	Phases  []TimelineEventY11S3
}

// DecodeTimelineY11S2 decodes the Y11S2 multi-list TimelineChannel payload:
// kills (65 B each), downs (52 B each), revives (52 B each), phases (8 B each).
func DecodeTimelineY11S2(b []byte) (TimelineY11S2Frame, error) {
	c := &cursor{b: b, p: 0, e: len(b)}
	readSeat := func() TimelineSeat {
		pid := c.u64()
		img := c.u64()
		side := c.u32()
		return TimelineSeat{PlayerID: pid, ImageID: img, Side: side}
	}
	var out TimelineY11S2Frame
	nk := int(c.u32())
	if c.bad || nk < 0 || nk > maxAuxItems {
		return TimelineY11S2Frame{}, errShort
	}
	for i := 0; i < nk && !c.bad; i++ {
		tk := c.u32()
		kind := c.u32()
		actor := readSeat()
		target := readSeat()
		wep := c.u64()
		src := c.u64()
		hs := c.u8() != 0
		kTag := byte(1)
		if kind == 3 {
			kTag = 2 // teamkill
		}
		out.Kills = append(out.Kills, TimelineEventY11S3{
			Kind: kTag, Tick: tk, WeaponID: wep, SourceID: src, Actor: actor, Target: target, Headshot: hs,
		})
	}
	for _, dst := range [2]*[]TimelineEventY11S3{&out.Downs, &out.Revives} {
		n := int(c.u32())
		if c.bad || n < 0 || n > maxAuxItems {
			return TimelineY11S2Frame{}, errShort
		}
		kTag := byte(5)
		if dst == &out.Revives {
			kTag = 7
		}
		for i := 0; i < n && !c.bad; i++ {
			tk := c.u32()
			actor := readSeat()
			target := readSeat()
			src := c.u64()
			*dst = append(*dst, TimelineEventY11S3{Kind: kTag, Tick: tk, SourceID: src, Actor: actor, Target: target})
		}
	}
	np := int(c.u32())
	if c.bad || np < 0 || np > maxAuxItems {
		return TimelineY11S2Frame{}, errShort
	}
	for i := 0; i < np && !c.bad; i++ {
		tk := c.u32()
		ph := c.u32()
		out.Phases = append(out.Phases, TimelineEventY11S3{Kind: 9, Tick: tk, PhaseRaw: ph})
	}
	if c.bad || c.p != c.e {
		return TimelineY11S2Frame{}, errShort
	}
	return out, nil
}

// DecodeSoundChannelVersioned decodes list-0 sound starts and list-1 positions
// across pre-Y8S2 (37 B prefix, 1 slot), Y8S2-Y9S3 (53 B prefix, 2 slots), and
// Y9S4+/Y11 (56 B prefix, 2 slots).
func DecodeSoundChannelVersioned(b []byte, codeVer int) (SoundFrame, error) {
	if codeVer == 0 || codeVer >= CodeY9S4 {
		return DecodeSoundChannel(b)
	}
	prefixLen := 53
	nOpts := 2
	catOff := 48
	if codeVer < CodeY8S2 {
		prefixLen = 37
		nOpts = 1
		catOff = 32
	}
	if len(b) < 2 {
		return SoundFrame{}, errShort
	}
	fl := binary.LittleEndian.Uint16(b[:2])
	if fl&^0x00FF != 0 {
		return SoundFrame{}, errShort
	}
	cur := 2
	var out SoundFrame
	if fl&0x0001 != 0 {
		if cur+2 > len(b) {
			return SoundFrame{}, errShort
		}
		n := int(binary.LittleEndian.Uint16(b[cur:]))
		cur += 2
		out.Events = make([]SoundEvent, 0, n)
		for i := 0; i < n; i++ {
			if cur+prefixLen > len(b) {
				return SoundFrame{}, errShort
			}
			ev := SoundEvent{
				SoundObj: binary.LittleEndian.Uint64(b[cur:]),
				Category: binary.LittleEndian.Uint32(b[cur+catOff:]),
			}
			if prefixLen >= 53 {
				ev.SoundUID = binary.LittleEndian.Uint64(b[cur+12:])
			}
			cur += prefixLen
			var wwise [2]uint32
			for slot := 0; slot < nOpts; slot++ {
				if cur >= len(b) {
					return SoundFrame{}, errShort
				}
				kn := int(b[cur])
				cur++
				for x := 0; x < kn; x++ {
					if cur >= len(b) {
						return SoundFrame{}, errShort
					}
					tag := b[cur]
					cur++
					if tag != 0xFF {
						if cur+38 > len(b) {
							return SoundFrame{}, errShort
						}
						if x == 0 {
							wwise[slot] = binary.LittleEndian.Uint32(b[cur:])
							distSq := f32(b, cur+8)
							if slot == 0 && distSq > 0 && distSq < 1e9 {
								ev.MaxDistance = float32(math.Sqrt(float64(distSq)))
							}
						}
						cur += 38
					}
				}
			}
			ev.WwiseEvent3P, ev.WwiseEvent1P = wwise[0], wwise[1]
			out.Events = append(out.Events, ev)
		}
	}
	if fl&0x0002 != 0 {
		if cur+2 > len(b) {
			return SoundFrame{}, errShort
		}
		n := int(binary.LittleEndian.Uint16(b[cur:]))
		cur += 2
		if cur+n*24 > len(b) {
			return SoundFrame{}, errShort
		}
		out.Positions = make([]SoundPosition, 0, n)
		for i := 0; i < n; i++ {
			sobj := binary.LittleEndian.Uint64(b[cur:])
			x, y, z := f32(b, cur+8), f32(b, cur+12), f32(b, cur+16)
			if validWorldPos(x, y, z) {
				out.Positions = append(out.Positions, SoundPosition{SoundObj: sobj, Pos: [3]float32{x, y, z}})
			}
			cur += 24
		}
	}
	return out, nil
}
