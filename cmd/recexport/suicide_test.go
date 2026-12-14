package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/internal/rectest"
)

// A suicide (TimelineChannel kind 3) is a kill of oneself, and does not count in
// the kills of the player.
func TestSuicide(t *testing.T) {
	seat := func(p testPlayer) format.TimelineSeat { return format.TimelineSeat{PlayerID: p.account} }
	tl, err := rectest.EncodeTimelineY11S3([]format.TimelineEventY11S3{
		{Kind: 1, Tick: 300, WeaponID: ak12, SourceID: alpha.pawn(), Actor: seat(alpha), Target: seat(bravo), Headshot: true},
		{Kind: 3, Tick: 500, WeaponID: ak12, SourceID: alpha.pawn(), Target: seat(alpha)},
	})
	if err != nil {
		t.Fatal(err)
	}
	in, out := t.TempDir(), filepath.Join(t.TempDir(), "result")
	writeFile(t, filepath.Join(in, "a.rec"), testReplay(t, "Y11S3_Alpha04", 0, [][]byte{tl}, alpha, bravo, noName, missing))
	var so, se bytes.Buffer
	if code := run([]string{in, "-o", out}, &so, &se); code != 0 {
		t.Fatalf("exit code %d\n%s", code, se.String())
	}
	kills := readCSV(t, filepath.Join(out, "kills.csv"))
	if len(kills) != 3 {
		t.Fatalf("kills.csv: %v", kills)
	}
	col := func(rows [][]string, row int, name string) string {
		for i, h := range rows[0] {
			if h == name {
				return rows[row][i]
			}
		}
		t.Fatalf("no column %s", name)
		return ""
	}
	killer := col(kills, 1, "player")
	if p, v := col(kills, 2, "player"), col(kills, 2, "target"); p != killer || v != killer || col(kills, 2, "weapon") != "AK-12" || col(kills, 2, "headshot") != "false" {
		t.Errorf("suicide: %v", kills[2])
	}
	players := readCSV(t, filepath.Join(out, "players.csv"))
	for i := 1; i < len(players); i++ {
		if col(players, i, "player") == killer && (col(players, i, "kills") != "1" || col(players, i, "headshots") != "1") {
			t.Errorf("the suicide counts as a kill: %v", players[i])
		}
	}
}
