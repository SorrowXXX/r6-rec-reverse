package format

import (
	"strconv"
	"strings"
	"testing"
)

func TestUIDTableWellFormed(t *testing.T) {
	var prev uint64
	n := 0
	for i, line := range strings.Split(uidsCSV, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "uid,") {
			if line != "uid,type,name" {
				t.Fatalf("header = %q", line)
			}
			continue
		}
		p := strings.SplitN(line, ",", 3)
		if len(p) != 3 || p[1] == "" || p[2] == "" {
			t.Fatalf("line %d: %q", i+1, line)
		}
		u, err := strconv.ParseUint(strings.TrimPrefix(p[0], "0x"), 16, 64)
		if err != nil {
			t.Fatalf("line %d: %v", i+1, err)
		}
		if u < 1<<32 || u >= 1<<48 {
			t.Fatalf("line %d: uid 0x%X out of range", i+1, u)
		}
		if u <= prev {
			t.Fatalf("line %d: not strictly sorted", i+1)
		}
		prev = u
		n++
	}
	if n != UIDCount() || n < 1000 {
		t.Fatalf("rows %d, table %d", n, UIDCount())
	}
}

func TestLookupUIDKnownCatalogs(t *testing.T) {
	// Values already named by catalogs.go from replay evidence must get the
	// same object from the UID table.
	cases := []struct {
		u    uint64
		typ  string
		part string
	}{
		{0x0037802D1E3A, "Gadget", "SIGNAL DISRUPTOR"},
		{0x0037802D1A46, "Gadget", "GRZMOT MINE"},
	}
	for _, c := range cases {
		i, ok := LookupUID(c.u)
		if !ok {
			t.Errorf("0x%X: not in table", c.u)
			continue
		}
		if i.Type != c.typ || !strings.Contains(i.Name, c.part) {
			t.Errorf("0x%X: got %+v", c.u, i)
		}
	}
	if _, ok := LookupUID(0); ok {
		t.Error("0 must not be a UID")
	}
}
