package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Oregon": "oregon", "NighthavenLabsY10": "nighthaven-labs-y10", "ConsulateY7": "consulate-y7",
		"Stadium2020": "stadium2020", "BartlettU": "bartlett-u", "Club House": "club-house", "": "", "Ünknown": "nknown",
	} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
	if got := matchFolder(3, ""); got != "match-03" {
		t.Errorf("matchFolder without a map = %q", got)
	}
}

func TestRoundLayout(t *testing.T) {
	_, out, _ := exportFixture(t)
	dir := roundPath(t, out, 1, "round-01")
	list := func(d string) []string {
		ents, err := os.ReadDir(d)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range ents {
			if strings.HasSuffix(e.Name(), ".csv") {
				names = append(names, strings.TrimSuffix(e.Name(), ".csv"))
			}
		}
		sort.Strings(names)
		return names
	}
	var want []string
	for name := range technical {
		want = append(want, name)
	}
	sort.Strings(want)
	if got := list(filepath.Join(dir, technicalDir)); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("%s: %v, want %v", technicalDir, got, want)
	}
	for _, name := range list(dir) {
		if technical[name] {
			t.Errorf("%s.csv is not in %s", name, technicalDir)
		}
	}
	if in := readInfo(t, filepath.Join(dir, "round.json")); in.FormatVersion != formatVersion {
		t.Errorf("format_version = %q", in.FormatVersion)
	}
	if filepath.Base(filepath.Dir(dir)) != "match-01-oregon" {
		t.Errorf("match folder %s", filepath.Dir(dir))
	}
}
