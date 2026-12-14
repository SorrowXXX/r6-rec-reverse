// Package rectest provides synthetic Dissect container and channel encoders
// used only by unit tests. It lives under internal/ so the public packages
// remain strictly read-only.
package rectest

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"

	"github.com/klauspost/compress/zstd"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

var (
	v8Magic      = []byte("dissect\x00")
	cmprV002     = []byte("200VRPMC") // LE "CMPRV002"
	v4TrailerMag = []byte{0x49, 0xCC, 0xD5, 0x76, 0xF4, 0x05, 0x5A, 0x22}
)

// EncodeV8 serializes a synthetic rec.Container into a Dissect V8 buffer for
// unit tests (mode 1 single-chunk 200VRPMC zstd when compressed is true, mode 0
// direct uncompressed backing when false).
func EncodeV8(c *rec.Container, compressed bool) ([]byte, error) {
	if c == nil || len(c.FrameTimes) == 0 {
		return nil, errors.New("rectest: container requires at least one FrameTime")
	}
	var enc *zstd.Encoder
	if compressed {
		var err error
		enc, err = zstd.NewWriter(nil)
		if err != nil {
			return nil, err
		}
		defer enc.Close()
	}

	var buf bytes.Buffer
	wU32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		buf.Write(b[:])
	}
	wU64 := func(v uint64) {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], v)
		buf.Write(b[:])
	}
	wStr64 := func(s string) {
		wU64(uint64(len(s)))
		buf.WriteString(s)
	}

	buf.Write(v8Magic)
	wU32(8)
	label := c.Label
	if label == "" {
		label = "UNKNOWN"
	}
	wStr64(label)
	wU32(c.FirstFrame)
	wU32(c.LastFrame)
	wU64(uint64(len(c.Header.Pairs)))
	for _, p := range c.Header.Pairs {
		wStr64(p.Key)
		wStr64(p.Value)
	}
	wU64(c.OpaqueHeaderValue)

	// Frame Time Table.
	wU32(uint32(len(c.FrameTimes)))
	for _, ft := range c.FrameTimes {
		wU32(ft.Frame)
		wU64(math.Float64bits(ft.Seconds))
	}

	// Auxiliary table.
	wU32(uint32(len(c.AuxRows)))
	for _, a := range c.AuxRows {
		wU32(a.F0)
		wU64(a.F1)
		wU64(a.F2)
	}

	writeDir := func(ids []uint32, payloads [][]byte) {
		wU32(uint32(len(ids)))
		encoded := make([][]byte, len(ids))
		for i, raw := range payloads {
			encoded[i] = encodeV8Backing(raw, enc)
		}
		dataOff := uint64(buf.Len()) + uint64(len(ids))*36
		for i, id := range ids {
			sz := uint64(len(encoded[i]))
			wU32(id)
			wU64(dataOff)
			wU64(sz)
			wU64(sz)
			wU32(0)
			wU32(0)
			dataOff += sz
		}
		for _, eb := range encoded {
			buf.Write(eb)
		}
	}

	// History section.
	wU32(uint32(len(c.HistoryRows)))
	histIDs := make([]uint32, len(c.HistoryRows))
	histPays := make([][]byte, len(c.HistoryRows))
	for i, h := range c.HistoryRows {
		wU64(h.Key)
		wU32(h.Kind)
		wU32(h.FirstFrame)
		wU32(h.LastFrame)
		wU32(h.BackingID)
		histIDs[i] = h.BackingID
		histPays[i] = wrapBasePayload(h.Payload)
	}
	writeDir(histIDs, histPays)

	// Registry baseline section.
	wU32(uint32(len(c.RegistryRows)))
	regIDs := make([]uint32, len(c.RegistryRows))
	regPays := make([][]byte, len(c.RegistryRows))
	for i, rr := range c.RegistryRows {
		wU64(rr.Key)
		wU32(rr.Kind)
		wU32(rr.FirstFrame)
		wU32(rr.LastFrame)
		buf.WriteByte(rr.Flag)
		wU32(rr.BackingID)
		regIDs[i] = rr.BackingID
		regPays[i] = wrapBasePayload(rr.Payload)
	}
	writeDir(regIDs, regPays)

	// Timed blocks section.
	wU64(uint64(len(c.Blocks)))
	blkIDs := make([]uint32, len(c.Blocks))
	blkPays := make([][]byte, len(c.Blocks))
	for i, bl := range c.Blocks {
		wU32(bl.BlockKey)
		wU32(bl.BackingID)
		blkIDs[i] = bl.BackingID
		blkPays[i] = encodeBlockPayload(bl)
	}
	writeDir(blkIDs, blkPays)

	return buf.Bytes(), nil
}

// EncodeV4 serializes a synthetic rec.Container into a Dissect V4 buffer
// for unit tests: the decompressed blob (header, (seconds, frame) time
// table, auxiliary table, 29-byte registry rows, opening payloads, block
// table and block payloads with 4-byte stream prefixes) is split into
// 256 KiB zstd frames followed by the V4 trailer frame table.
func EncodeV4(c *rec.Container) ([]byte, error) {
	if c == nil || len(c.FrameTimes) == 0 {
		return nil, errors.New("rectest: container requires at least one FrameTime")
	}
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		return nil, err
	}
	defer enc.Close()

	var blob bytes.Buffer
	wU32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		blob.Write(b[:])
	}
	wU64 := func(v uint64) {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], v)
		blob.Write(b[:])
	}
	wStr64 := func(s string) {
		wU64(uint64(len(s)))
		blob.WriteString(s)
	}

	blob.Write(v8Magic)
	wU32(4)
	label := c.Label
	if label == "" {
		label = "Unofficial_4.4.2"
	}
	wStr64(label)
	wU32(c.FirstFrame)
	wU32(c.LastFrame)
	wU64(uint64(len(c.Header.Pairs)))
	for _, p := range c.Header.Pairs {
		wStr64(p.Key)
		wStr64(p.Value)
	}

	// Frame Time Table: u64 count, (seconds, frame) entries.
	wU64(uint64(len(c.FrameTimes)))
	for _, ft := range c.FrameTimes {
		wU64(math.Float64bits(ft.Seconds))
		wU32(ft.Frame)
	}

	// Auxiliary table.
	wU32(uint32(len(c.AuxRows)))
	for _, a := range c.AuxRows {
		wU32(a.F0)
		wU64(a.F1)
		wU64(a.F2)
	}

	// Channel registry: 29-byte rows with the 0xFFFFFFFF prefix.
	wU32(uint32(len(c.RegistryRows)))
	for _, rr := range c.RegistryRows {
		wU64(rr.Key)
		wU32(0xFFFFFFFF)
		wU32(rr.Kind)
		wU32(rr.FirstFrame)
		wU32(rr.LastFrame)
		blob.WriteByte(rr.Flag)
		wU32(rr.BackingID)
	}

	// Opening payloads, in registry order.
	wU32(uint32(len(c.RegistryRows)))
	for _, rr := range c.RegistryRows {
		pay := wrapBasePayload(rr.Payload)
		wU32(uint32(len(pay)))
		wU32(rr.BackingID)
		blob.Write(pay)
	}

	// Timed blocks: table, then payloads in table order.
	wU64(uint64(len(c.Blocks)))
	for _, bl := range c.Blocks {
		wU32(bl.BlockKey)
		wU32(bl.BackingID)
	}
	wU32(uint32(len(c.Blocks)))
	for _, bl := range c.Blocks {
		pay := encodeBlockPayloadV4(bl)
		wU32(uint32(len(pay)))
		wU32(bl.BackingID)
		blob.Write(pay)
	}

	// Split the blob into 256 KiB zstd frames and append the trailer:
	// frame count, (compressed, uncompressed) size pairs, table offset,
	// trailer magic.
	data := blob.Bytes()
	var out bytes.Buffer
	type sizePair struct{ compressed, uncompressed uint32 }
	var pairs []sizePair
	for off := 0; off < len(data); off += 256 << 10 {
		end := off + (256 << 10)
		if end > len(data) {
			end = len(data)
		}
		packed := enc.EncodeAll(data[off:end], nil)
		out.Write(packed)
		pairs = append(pairs, sizePair{uint32(len(packed)), uint32(end - off)})
	}
	tableOff := uint64(out.Len())
	var tmp [8]byte
	binary.LittleEndian.PutUint32(tmp[:4], uint32(len(pairs)))
	out.Write(tmp[:4])
	for _, p := range pairs {
		binary.LittleEndian.PutUint32(tmp[:4], p.compressed)
		out.Write(tmp[:4])
		binary.LittleEndian.PutUint32(tmp[:4], p.uncompressed)
		out.Write(tmp[:4])
	}
	binary.LittleEndian.PutUint64(tmp[:8], tableOff)
	out.Write(tmp[:8])
	out.Write(v4TrailerMag)
	return out.Bytes(), nil
}

func encodeBlockPayloadV4(bl rec.Block) []byte {
	var buf bytes.Buffer
	var tmp [8]byte
	binary.LittleEndian.PutUint32(tmp[:4], bl.FirstFrame)
	buf.Write(tmp[:4])
	binary.LittleEndian.PutUint32(tmp[:4], bl.LastFrame)
	buf.Write(tmp[:4])
	binary.LittleEndian.PutUint64(tmp[:8], uint64(len(bl.Streams)))
	buf.Write(tmp[:8])
	for _, st := range bl.Streams {
		binary.LittleEndian.PutUint32(tmp[:4], 0xFFFFFFFF) // stream prefix
		buf.Write(tmp[:4])
		binary.LittleEndian.PutUint32(tmp[:4], st.Kind)
		buf.Write(tmp[:4])
		binary.LittleEndian.PutUint64(tmp[:8], st.Key)
		buf.Write(tmp[:8])
		buf.WriteByte(st.Flag)
		binary.LittleEndian.PutUint64(tmp[:8], uint64(len(st.Records)))
		buf.Write(tmp[:8])
		for _, r := range st.Records {
			binary.LittleEndian.PutUint32(tmp[:4], r.Frame)
			buf.Write(tmp[:4])
			binary.LittleEndian.PutUint64(tmp[:8], uint64(len(r.Data)))
			buf.Write(tmp[:8])
			buf.Write(r.Data)
		}
	}
	return buf.Bytes()
}

func wrapBasePayload(payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	binary.LittleEndian.PutUint64(out[:8], uint64(len(payload)))
	copy(out[8:], payload)
	return out
}

func encodeBlockPayload(bl rec.Block) []byte {
	var buf bytes.Buffer
	var tmp [8]byte
	binary.LittleEndian.PutUint32(tmp[:4], bl.FirstFrame)
	buf.Write(tmp[:4])
	binary.LittleEndian.PutUint32(tmp[:4], bl.LastFrame)
	buf.Write(tmp[:4])
	binary.LittleEndian.PutUint64(tmp[:8], uint64(len(bl.Streams)))
	buf.Write(tmp[:8])
	for _, st := range bl.Streams {
		binary.LittleEndian.PutUint32(tmp[:4], st.Kind)
		buf.Write(tmp[:4])
		binary.LittleEndian.PutUint64(tmp[:8], st.Key)
		buf.Write(tmp[:8])
		buf.WriteByte(st.Flag)
		binary.LittleEndian.PutUint64(tmp[:8], uint64(len(st.Records)))
		buf.Write(tmp[:8])
		for _, r := range st.Records {
			binary.LittleEndian.PutUint32(tmp[:4], r.Frame)
			buf.Write(tmp[:4])
			binary.LittleEndian.PutUint64(tmp[:8], uint64(len(r.Data)))
			buf.Write(tmp[:8])
			buf.Write(r.Data)
		}
	}
	return buf.Bytes()
}

func encodeV8Backing(raw []byte, enc *zstd.Encoder) []byte {
	if enc == nil || len(raw) == 0 {
		out := make([]byte, 4+len(raw))
		binary.LittleEndian.PutUint32(out[:4], 0)
		copy(out[4:], raw)
		return out
	}
	packed := enc.EncodeAll(raw, nil)
	out := make([]byte, 4+16+len(packed))
	binary.LittleEndian.PutUint32(out[:4], 1)
	copy(out[4:12], cmprV002)
	binary.LittleEndian.PutUint32(out[12:16], uint32(len(raw)))
	binary.LittleEndian.PutUint32(out[16:20], uint32(len(packed)))
	copy(out[20:], packed)
	return out
}

// EncodeWorldChannel encodes a WorldFrame into wire bytes for tests.
func EncodeWorldChannel(w format.WorldFrame) []byte {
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

// EncodeTimelineY11S3 encodes Y11S3+ tagged-union TimelineChannel events for tests.
func EncodeTimelineY11S3(events []format.TimelineEventY11S3) ([]byte, error) {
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
	wSeat := func(s format.TimelineSeat) {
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
			return nil, errors.New("rectest: unknown Y11S3 timeline event kind")
		}
	}
	return out, nil
}

// EncodeDecalChannel encodes a DecalFrame into wire bytes for tests.
func EncodeDecalChannel(f format.DecalFrame) []byte {
	out := make([]byte, 0, 4+len(f.Decals)*82+4+len(f.FreezeZones)*29)
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], uint32(len(f.Decals)))
	out = append(out, tmp[:]...)
	for _, d := range f.Decals {
		var r [82]byte
		binary.LittleEndian.PutUint64(r[0:8], d.SurfaceUID)
		binary.LittleEndian.PutUint32(r[12:16], d.DecalType)
		binary.LittleEndian.PutUint32(r[32:36], math.Float32bits(d.Pos[0]))
		binary.LittleEndian.PutUint32(r[36:40], math.Float32bits(d.Pos[1]))
		binary.LittleEndian.PutUint32(r[40:44], math.Float32bits(d.Pos[2]))
		out = append(out, r[:]...)
	}
	binary.LittleEndian.PutUint32(tmp[:], uint32(len(f.FreezeZones)))
	out = append(out, tmp[:]...)
	for _, z := range f.FreezeZones {
		var r [29]byte
		r[0] = 1
		binary.LittleEndian.PutUint32(r[13:17], math.Float32bits(z[0]))
		binary.LittleEndian.PutUint32(r[17:21], math.Float32bits(z[1]))
		binary.LittleEndian.PutUint32(r[21:25], math.Float32bits(z[2]))
		out = append(out, r[:]...)
	}
	return out
}

// EncodeMarkerChannel encodes MarkerPing records in the compact 55-byte format for tests.
func EncodeMarkerChannel(pings []format.MarkerPing) []byte {
	out := make([]byte, 0, 4+len(pings)*55)
	var tmp [2]byte
	binary.LittleEndian.PutUint16(tmp[:], uint16(len(pings)))
	out = append(out, tmp[:]...)
	for _, m := range pings {
		var r [55]byte
		binary.LittleEndian.PutUint32(r[0:4], math.Float32bits(m.Pos[0]))
		binary.LittleEndian.PutUint32(r[4:8], math.Float32bits(m.Pos[1]))
		binary.LittleEndian.PutUint32(r[8:12], math.Float32bits(m.Pos[2]))
		binary.LittleEndian.PutUint32(r[12:16], math.Float32bits(1.0))
		id := m.OwnerID
		if m.Flag != 0 {
			id = m.TargetRef
		}
		binary.LittleEndian.PutUint64(r[16:24], id)
		binary.LittleEndian.PutUint32(r[32:36], m.Flag)
		binary.LittleEndian.PutUint32(r[36:40], m.Channel)
		binary.LittleEndian.PutUint32(r[48:52], m.KindCode)
		if m.Cleared {
			r[52] = 1
		}
		out = append(out, r[:]...)
	}
	out = append(out, 0, 0)
	return out
}

// EncodeFXSpawns encodes FXSpawn records in Y10S4+ 36-byte format (bits 0 and 4) for tests.
func EncodeFXSpawns(spawns []format.FXSpawn) []byte {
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
			wU32(format.VFXWorldPosHash)
			wU32(math.Float32bits(s.Pos[0]))
			wU32(math.Float32bits(s.Pos[1]))
			wU32(math.Float32bits(s.Pos[2]))
			wU32(math.Float32bits(1.0))
		}
	}
	return out
}

// EncodeSoundChannel encodes list-0 events, list-1 positions, list-3 switches and list-7 ends for tests.
func EncodeSoundChannel(f format.SoundFrame) []byte {
	var fl uint16
	if len(f.Events) > 0 {
		fl |= 0x0001
	}
	if len(f.Positions) > 0 {
		fl |= 0x0002
	}
	if len(f.Switches) > 0 {
		fl |= 0x0008
	}
	if len(f.Stops) > 0 {
		fl |= 0x0080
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
			var r [24]byte
			binary.LittleEndian.PutUint64(r[0:8], pos.SoundObj)
			binary.LittleEndian.PutUint32(r[8:12], math.Float32bits(pos.Pos[0]))
			binary.LittleEndian.PutUint32(r[12:16], math.Float32bits(pos.Pos[1]))
			binary.LittleEndian.PutUint32(r[16:20], math.Float32bits(pos.Pos[2]))
			out = append(out, r[:]...)
		}
	}
	if len(f.Switches) > 0 {
		out = binary.LittleEndian.AppendUint16(out, uint16(len(f.Switches)))
		for _, s := range f.Switches {
			out = binary.LittleEndian.AppendUint64(out, s.SoundObj)
			out = binary.LittleEndian.AppendUint32(out, s.Group)
			out = binary.LittleEndian.AppendUint32(out, s.Value)
		}
	}
	if len(f.Stops) > 0 {
		binary.LittleEndian.PutUint16(tmp[:2], uint16(len(f.Stops)))
		out = append(out, tmp[:2]...)
		for _, st := range f.Stops {
			var r [12]byte
			binary.LittleEndian.PutUint64(r[0:8], st.SoundObj)
			binary.LittleEndian.PutUint16(r[8:10], st.KeyA)
			binary.LittleEndian.PutUint16(r[10:12], st.Seq)
			out = append(out, r[:]...)
		}
	}
	return out
}
