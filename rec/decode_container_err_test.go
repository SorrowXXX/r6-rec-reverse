package rec_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

// A file that carries the V7 trailer magic but whose frame table is
// garbage is a corrupt container, not a legacy replay: Decode must fall
// back to the legacy path (the data still reads) and must say, via
// Replay.ContainerErr, that the container did not parse.
func TestDecodeCorruptContainerFallsBackWithDiagnostic(t *testing.T) {
	str64 := func(s string) []byte {
		return append([]byte{byte(len(s)), 0, 0, 0, 0, 0, 0, 0}, s...)
	}
	var plain bytes.Buffer
	plain.WriteString("dissect")
	plain.Write(make([]byte, 7))
	plain.WriteByte(1)
	plain.Write(make([]byte, 7))
	plain.Write(str64("version"))
	plain.Write(str64("Y10S1"))
	plain.Write(str64("teamscore1"))
	plain.Write(str64("0"))
	plain.Write([]byte{1, 2, 3})

	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatalf("zstd.NewWriter: %v", err)
	}
	raw := enc.EncodeAll(plain.Bytes(), nil)
	enc.Close()
	// Append a fake V7 frame table (one frame whose compressed size
	// points into the middle of the zstd stream, so the container parse
	// fails with a decompression error), the table offset and the V7
	// trailer magic, while the zstd stream itself stays a readable
	// legacy replay.
	tableOff := len(raw)
	var tail bytes.Buffer
	_ = binary.Write(&tail, binary.LittleEndian, uint32(1))  // nFrames
	_ = binary.Write(&tail, binary.LittleEndian, uint32(10)) // csz
	_ = binary.Write(&tail, binary.LittleEndian, uint32(0))  // usz
	_ = binary.Write(&tail, binary.LittleEndian, uint64(tableOff))
	tail.Write([]byte{0x6D, 0x88, 0x5F, 0xE5, 0xB7, 0x9C, 0xA3, 0x21})
	raw = append(raw, tail.Bytes()...)

	rep, err := rec.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if rep.Container != nil {
		t.Fatalf("Container = %+v, want nil on the legacy fallback", rep.Container)
	}
	if rep.ContainerErr == nil {
		t.Fatal("ContainerErr = nil, want the failed container parse reported")
	}
	if rep.Header.GameVersion() != "Y10S1" || !bytes.Equal(rep.Data, []byte{1, 2, 3}) {
		t.Fatalf("fallback replay = header %q, data %v", rep.Header.GameVersion(), rep.Data)
	}
}

// A plain legacy replay carries no container magic: ContainerErr must
// stay nil so the field only ever means "a container was there and did
// not parse".
func TestDecodePlainLegacyHasNoContainerErr(t *testing.T) {
	str64 := func(s string) []byte {
		return append([]byte{byte(len(s)), 0, 0, 0, 0, 0, 0, 0}, s...)
	}
	var plain bytes.Buffer
	plain.WriteString("dissect")
	plain.Write(make([]byte, 7))
	plain.WriteByte(1)
	plain.Write(make([]byte, 7))
	plain.Write(str64("teamscore1"))
	plain.Write(str64("0"))

	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatalf("zstd.NewWriter: %v", err)
	}
	raw := enc.EncodeAll(plain.Bytes(), nil)
	enc.Close()

	rep, err := rec.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if rep.ContainerErr != nil {
		t.Fatalf("ContainerErr = %v, want nil for a plain legacy replay", rep.ContainerErr)
	}
}
