package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// A match with more rounds than readers: the export ends, and the labels are
// given in the order of the rounds, whatever round is read first.
func TestManyRounds(t *testing.T) {
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "result")
	const rounds = 2*maxReaders + 3
	for i := range rounds {
		players := []testPlayer{alpha, bravo}
		if i%2 == 1 {
			players = []testPlayer{subst, bravo, alpha}
		}
		writeFile(t, filepath.Join(in, matchSecret, fmt.Sprintf("%s-R%02d.rec", matchSecret, i+1)),
			testReplay(t, "Y11S1_Alpha03", i, standardTimeline(), players...))
	}
	// A damaged round gives its turn to the next one.
	writeFile(t, filepath.Join(in, matchSecret, fmt.Sprintf("%s-R%02d.rec", matchSecret, rounds+1)), []byte("dissect\x00 damaged"))
	writeFile(t, filepath.Join(in, matchSecret, fmt.Sprintf("%s-R%02d.rec", matchSecret, rounds+2)),
		testReplay(t, "Y11S1_Alpha03", rounds+1, standardTimeline(), noName, subst))

	var so, se bytes.Buffer
	code := make(chan int, 1)
	go func() { code <- run([]string{"-no-xlsx", "-o", out, in}, &so, &se) }()
	select {
	case c := <-code:
		if c != 0 {
			t.Fatalf("exit code %d\n%s", c, se.String())
		}
	case <-time.After(time.Minute):
		t.Fatal("the export does not end")
	}
	rows := readCSV(t, filepath.Join(out, "players.csv"))[1:]
	got := map[string][]string{}
	var order []string
	for _, r := range rows {
		if got[r[1]] == nil {
			order = append(order, r[1])
		}
		got[r[1]] = append(got[r[1]], r[2])
	}
	if len(order) != rounds+1 {
		t.Fatalf("%d rounds, want %d", len(order), rounds+1)
	}
	for i, n := range order {
		want := "[P1 P2]"
		switch {
		case i == rounds:
			want = "[P4 P3]"
		case i%2 == 1:
			want = "[P3 P2 P1]"
		}
		if s := fmt.Sprint(got[n]); s != want {
			t.Errorf("round %s: players %s, want %s", n, s, want)
		}
	}
}
