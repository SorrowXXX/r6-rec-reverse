package main

import (
	"encoding/csv"
	"hash/crc32"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestHashesCSVNamesAreCRC32 guards data/hashes.csv: every name listed for a
// hash must be the CRC-32 (IEEE) of that name (H-100), except two kinds of
// rows that are not CRC-32 names: Wwise sound names, hashed with 32-bit FNV-1
// of the lowercase name (H-504, H-509), and behavioural aliases written with a
// leading "~", which are labels, not real names. No hash may carry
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
		name := rec[1]
		if got := crc32.ChecksumIEEE([]byte(name)); got != uint32(h) && !strings.HasPrefix(name, "~") && wwiseFNV1(name) != uint32(h) {
			t.Errorf("line %d: crc32(%q) = 0x%08X and FNV-1 = 0x%08X, want %s", i+2, name, got, wwiseFNV1(name), rec[0])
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

// wwiseFNV1 is the Wwise short-ID hash: 32-bit FNV-1 of the lowercase name.
func wwiseFNV1(name string) uint32 {
	h := uint32(0x811C9DC5)
	for _, c := range []byte(strings.ToLower(name)) {
		h *= 0x01000193
		h ^= uint32(c)
	}
	return h
}
