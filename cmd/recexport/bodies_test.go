package main

import (
	"math"
	"reflect"
	"testing"
)

func TestBodySpans(t *testing.T) {
	const pawn, shell = 1, 2
	run := func(ref uint64, from float64, n int) (out []bodySpan) {
		for i := range n {
			out = append(out, bodySpan{from + float64(i), ref})
		}
		return out
	}
	join := func(parts ...[]bodySpan) (out []bodySpan) {
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	inf := math.Inf(-1)
	for _, c := range []struct {
		name string
		seen []bodySpan
		want []bodySpan
	}{
		{"never changes", run(pawn, 0, 9), []bodySpan{{inf, pawn}}},
		{"the body left alone writes once", join(run(pawn, 0, 9), run(shell, 9, 1), run(pawn, 10, 9)), []bodySpan{{inf, pawn}}},
		{"there and back", join(run(pawn, 0, 9), run(shell, 20, 9), run(pawn, 40, 9)), []bodySpan{{inf, pawn}, {20, shell}, {40, pawn}}},
		{"starts in the other body", join(run(pawn, 0, 1), run(shell, 1, 9)), []bodySpan{{inf, shell}}},
		{"nothing", nil, []bodySpan{{inf, pawn}}},
	} {
		if got := bodySpans(c.seen, pawn); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	p := &player{pawn: pawn, shell: shell, bodies: []bodySpan{{inf, pawn}, {20, shell}}}
	if !p.inBody(pawn, 19) || p.inBody(shell, 19) || !p.inBody(shell, 20) || p.inBody(pawn, 20) {
		t.Error("inBody")
	}
	if q := (&player{pawn: 7}); !q.inBody(7, 3) || q.inBody(8, 3) {
		t.Error("a player with one body is always in it")
	}
}

// The rounds that leave a weapon go to the weapon of the body she is in, and the
// first count of the other body is no shot.
func TestAmmoOfTwoBodies(t *testing.T) {
	b := combatBuilder()
	b.worldRows["inventory.csv"] = [][]string{
		{"1", "P1", "primary_weapon", "32", "", ""}, {"2", "P1", "primary_weapon", "31", "", ""},
		{"30", "P1", "primary_weapon", "28", "", ""}, {"31", "P1", "primary_weapon", "26", "", ""}}
	b.newAmmo = map[[3]string]bool{{"30", "P1", "primary_weapon"}: true}
	if got := b.bulletsFired()["P1"]; got != 3 {
		t.Errorf("bullets fired = %d, want 3", got)
	}
}

func TestSameRoundRecordedTwice(t *testing.T) {
	s := newSummary()
	s.merge(&summary{rounds: [][]string{{"1", "1", "a/round-01", ""}, {"1", "2", "a/round-02", ""}}, recording: []string{"id 0", ""}})
	s.merge(&summary{rounds: [][]string{{"2", "1", "b/round-01", ""}, {"2", "2", "b/round-02", ""}}, recording: []string{"id 0", ""}})
	var got []string
	for _, r := range s.rounds[1:] {
		got = append(got, r[3])
	}
	if want := []string{"", "", "a/round-01", ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("same_as = %q, want %q", got, want)
	}
}

func TestSortRows(t *testing.T) {
	rows := [][]string{{"10", "b"}, {"9", "z"}, {"10", "a"}}
	sortRows(rows)
	if want := [][]string{{"9", "z"}, {"10", "a"}, {"10", "b"}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("%v", rows)
	}
}
