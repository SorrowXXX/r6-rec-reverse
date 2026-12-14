package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestSummaryTables(t *testing.T) {
	_, out, _ := exportFixture(t)
	for _, f := range []string{"rounds.csv", "players.csv", "kills.csv", "damage.csv", "trades.csv", summaryBook, "README.txt"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	rounds := readCSV(t, filepath.Join(out, "rounds.csv"))
	if len(rounds) < 2 {
		t.Fatalf("rounds.csv: %v", rounds)
	}
	// Each row points to a round folder, and the kills of all rounds are the kill
	// events of these folders, in the same order.
	var wantKills [][]string
	for _, r := range rounds[1:] {
		dir := filepath.Join(out, filepath.FromSlash(r[2]))
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("folder %s: %v", r[2], err)
		}
		for _, e := range readCSV(t, filepath.Join(dir, "events.csv"))[1:] {
			if e[2] == "kill" {
				wantKills = append(wantKills, []string{r[0], r[1], e[0], e[3], e[4], e[6], e[8], e[9]})
			}
		}
	}
	var gotKills [][]string
	for _, k := range readCSV(t, filepath.Join(out, "kills.csv"))[1:] {
		gotKills = append(gotKills, []string{k[0], k[1], k[2], k[4], k[6], k[8], k[9], k[10]})
	}
	if !reflect.DeepEqual(gotKills, wantKills) {
		t.Errorf("kills.csv:\n got %v\nwant %v", gotKills, wantKills)
	}

	// credited_to is the column of kill_details.csv, kill by kill.
	var wantCredit, gotCredit []string
	for _, r := range rounds[1:] {
		for _, k := range readCSV(t, filepath.Join(out, filepath.FromSlash(r[2]), "kill_details.csv"))[1:] {
			wantCredit = append(wantCredit, k[5])
		}
	}
	kills := readCSV(t, filepath.Join(out, "kills.csv"))
	for _, k := range kills[1:] {
		gotCredit = append(gotCredit, k[len(k)-1])
	}
	if h := kills[0][len(kills[0])-1]; h != "credited_to" || !reflect.DeepEqual(gotCredit, wantCredit) {
		t.Errorf("kills.csv %s:\n got %v\nwant %v", h, gotCredit, wantCredit)
	}

	r1 := rounds[1]
	if want := []string{"1", "1", "match-01-oregon/round-01", "Y11S1", "Oregon", "Bomb", "Ranked", "1F Bar, 1F Gaming Room"}; !reflect.DeepEqual(r1[:8], want) {
		t.Errorf("rounds.csv row 1 = %v", r1)
	}
	// Round 1 of match 1: P1 killed P2 (headshot) and P3, P4 killed P1.
	players := map[string][]string{}
	for _, p := range readCSV(t, filepath.Join(out, "players.csv"))[1:] {
		if p[0] == "1" && p[1] == "1" {
			players[p[2]] = p
		}
	}
	for _, c := range []struct {
		player                   string
		kills, headshots, deaths string
	}{{"P1", "2", "1", "0"}, {"P2", "0", "0", "1"}, {"P3", "0", "0", "1"}} {
		p := players[c.player]
		if p == nil || p[7] != c.kills || p[8] != c.headshots || p[9] != c.deaths {
			t.Errorf("players.csv %s = %v", c.player, p)
		}
	}
}

func TestClockAt(t *testing.T) {
	timers := []timerRow{{10, 180}, {11, 179}, {70, 65}}
	for _, c := range []struct {
		t    float64
		want string
	}{{5, ""}, {10, "3:00"}, {30, "2:59"}, {80, "1:05"}} {
		if got := clockAt(timers, c.t); got != c.want {
			t.Errorf("clockAt(%v) = %q, want %q", c.t, got, c.want)
		}
	}
}

// The matches are read at the same time: the result and the messages must not
// depend on which one finishes first.
func TestParallelExportIsStable(t *testing.T) {
	in, out, stderr := exportFixture(t)
	rounds := readCSV(t, filepath.Join(out, "rounds.csv"))
	for i := 2; i < len(rounds); i++ {
		a, _ := strconv.Atoi(rounds[i-1][0])
		b, _ := strconv.Atoi(rounds[i][0])
		if b < a {
			t.Fatalf("rounds.csv not in match order: %v then %v", rounds[i-1][:3], rounds[i][:3])
		}
	}
	want := snapshot(t, out)
	for k := range 5 {
		o := filepath.Join(t.TempDir(), "result")
		var so, se bytes.Buffer
		if code := run([]string{in, "-o", o}, &so, &se); code != 0 {
			t.Fatalf("exit code %d", code)
		}
		if se.String() != stderr {
			t.Fatalf("run %d: messages differ:\n%s\n---\n%s", k, se.String(), stderr)
		}
		if got := snapshot(t, o); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d: files differ", k)
		}
	}
}

// snapshot maps each file of dir to its content.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		m[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// -no-xlsx writes every other file, the same.
func TestNoXLSX(t *testing.T) {
	in, out, _ := exportFixture(t)
	o := filepath.Join(t.TempDir(), "result")
	var so, se bytes.Buffer
	if code := run([]string{"-no-xlsx", in, "-o", o}, &so, &se); code != 0 {
		t.Fatalf("exit code %d\n%s", code, se.String())
	}
	want := snapshot(t, out)
	got := snapshot(t, o)
	for name := range want {
		if filepath.Ext(name) == ".xlsx" {
			delete(want, name)
		}
	}
	if !reflect.DeepEqual(got, want) {
		for name := range got {
			if _, ok := want[name]; !ok {
				t.Errorf("extra file %s", name)
			}
		}
		for name := range want {
			if got[name] != want[name] {
				t.Errorf("file %s differs or is missing", name)
			}
		}
	}
	if !strings.Contains(so.String(), "rounds.csv: one row per round") {
		t.Errorf("stdout: %s", so.String())
	}
}
