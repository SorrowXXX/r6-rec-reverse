package main

import (
	"encoding/csv"
	"hash/crc32"
	"os"
	"strconv"
	"strings"
	"testing"
)

// wwiseFNV1 is the Wwise ID hash (FNV-1 32-bit over the lower-cased name),
// used by the SoundChannel rows of hashes.csv marked "Wwise FNV-1".
func wwiseFNV1(s string) uint32 {
	h := uint32(2166136261)
	for _, b := range []byte(strings.ToLower(s)) {
		h = (h * 16777619) ^ uint32(b)
	}
	return h
}

// TestHashesCSVNamesAreCRC32 guards data/hashes.csv: every name listed for a
// hash must be the CRC-32 (IEEE) of that name (H-100; Wwise FNV-1 for rows
// marked so, none for "~" behavioral aliases), and no hash may carry
// an "uncertain" name next to a different probable/decoded name for the same
// hash. Such pairs are dictionary-attack collisions: the strong name (pass 2
// marked seven of them "wrong, replaced by ..." by hand) refutes the weak
// one, so the weak row belongs in "wrong", not in "uncertain".
func TestHashesCSVNamesAreCRC32(t *testing.T) {
	f, err := os.Open("../../data/hashes.csv")
	if err != nil {
		t.Fatalf("open hashes.csv: %v", err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("parse hashes.csv: %v", err)
	}
	if len(recs) < 2 || strings.Join(recs[0], ",") != "hash,name,value,context,status" {
		t.Fatalf("unexpected hashes.csv header: %v", recs[0])
	}
	type row struct{ name, status string }
	byHash := map[uint32][]row{}
	for i, rec := range recs[1:] {
		if len(rec) != 5 {
			t.Fatalf("line %d: want 5 fields, got %d", i+2, len(rec))
		}
		h, err := strconv.ParseUint(strings.TrimPrefix(rec[0], "0x"), 16, 32)
		if err != nil {
			t.Fatalf("line %d: bad hash %q", i+2, rec[0])
		}
		switch {
		case strings.HasPrefix(rec[1], "~"):
			// Behavioral alias (pass 5): not a name, so no checksum.
		case strings.Contains(rec[3], "Wwise FNV-1"):
			if got := wwiseFNV1(rec[1]); got != uint32(h) {
				t.Errorf("line %d: Wwise FNV-1(%q) = 0x%08X, want %s", i+2, rec[1], got, rec[0])
			}
		default:
			if got := crc32.ChecksumIEEE([]byte(rec[1])); got != uint32(h) {
				t.Errorf("line %d: crc32(%q) = 0x%08X, want %s", i+2, rec[1], got, rec[0])
			}
		}
		byHash[uint32(h)] = append(byHash[uint32(h)], row{rec[1], rec[4]})
	}
	for h, rows := range byHash {
		var strong []string
		for _, r := range rows {
			if r.status == "probable" || r.status == "decoded" {
				strong = append(strong, r.name)
			}
		}
		if len(strong) == 0 {
			continue
		}
		for _, r := range rows {
			if r.status != "uncertain" {
				continue
			}
			for _, s := range strong {
				if r.name != s {
					t.Errorf("hash 0x%08X: uncertain name %q sits next to %s name %q; mark it wrong (replaced by %q) or drop the strong row", h, r.name, "probable/decoded", s, s)
				}
			}
		}
	}
}
