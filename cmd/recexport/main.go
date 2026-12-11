// recexport: turn a folder of .rec replays into readable files (JSON and CSV),
// without any player name, account id or date, unless -with-identity is given.
//
// Usage:
//
//	recexport [-hz 10] [-with-identity] -o <output folder> <replay folder or .rec file>…
//
// Without -o, the result goes to a new folder next to the first input, named
// "<input>-export". On Windows this lets a user drop the replay folder onto
// recexport.exe; the window then stays open until Enter is pressed.
//
// Output: <output folder>/match-01/round-01/{round.json,round.xlsx,events.csv,players.csv,positions.csv,…}
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

func main() {
	code := run(os.Args[1:], os.Stdout, os.Stderr)
	waitIfOwnWindow(os.Stdout)
	os.Exit(code)
}

const dropHelp = `recexport reads Rainbow Six Siege replays (.rec) and writes
Excel files (round.xlsx), CSV and JSON, without any player name.

How to use it: drag your replay folder onto recexport.exe.
The game keeps replays in the MatchReplay folder of the game folder.
The result is written next to that folder, in "<folder>-export",
or in your Documents folder if the game folder is protected.

This program only reads your replays and writes the new folder.
It does not connect to the internet.

For the options, run: recexport -h`

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("recexport", flag.ContinueOnError)
	fl.SetOutput(stderr)
	out := fl.String("o", "", "output folder (must be empty or not exist yet)")
	hz := fl.Float64("hz", 10, "maximum position rows per second and per player (0 = keep every update)")
	withIdentity := fl.Bool("with-identity", false, "also write "+identityFile+": names, account ids, team names, date, match id (personal data, do not share)")
	fl.Usage = func() {
		fmt.Fprintln(stderr, "usage: recexport [-hz 10] [-with-identity] -o <output folder> <replay folder or .rec file>…")
		fl.PrintDefaults()
	}
	// The flag package stops at the first path; go on so that options can also
	// come after the paths.
	var in []string
	for {
		if err := fl.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fl.NArg() == 0 {
			break
		}
		in = append(in, fl.Arg(0))
		args = fl.Args()[1:]
	}
	if len(in) == 0 && *out == "" && len(fl.Args()) == 0 && fl.NFlag() == 0 {
		fmt.Fprintln(stdout, dropHelp)
		return 2
	}
	if len(in) == 0 || !(*hz >= 0 && *hz <= 1e6) {
		fl.Usage()
		return 2
	}

	matches, err := findMatches(in)
	if err != nil {
		fmt.Fprintln(stderr, "recexport:", err)
		return 1
	}
	if len(matches) == 0 {
		fmt.Fprintln(stderr, "recexport: no .rec file found")
		return 1
	}
	if *out == "" {
		o, err := defaultOutput(in[0])
		if err != nil {
			fmt.Fprintln(stderr, "recexport:", err)
			return 1
		}
		*out = o
	}
	if err := prepareOutput(*out); err != nil {
		fmt.Fprintln(stderr, "recexport:", err)
		return 1
	}

	var tot totals
	sum := newSummary()
	skipped := 0
	for i, m := range matches {
		folder := ""       // named after the map of the first round read
		lb := newLabeler() // labels start again at P1 in every match
		for _, rf := range m {
			name := filepath.Base(rf.path)
			r, err := readRound(rf.path, lb, *hz, *withIdentity)
			if err != nil {
				skipped++
				fmt.Fprintf(stderr, "SKIPPED %s: %v\n", name, err)
				continue
			}
			// The file name counts the recorded files: it is not the round number
			// when the recording starts in the middle of a match.
			n := rf.round
			if r.info.Round > 0 {
				n = r.info.Round
			}
			if folder == "" {
				folder = matchFolder(i+1, r.info.Map)
			}
			roundDir := fmt.Sprintf("round-%02d", n)
			if err := writeRound(filepath.Join(*out, folder, roundDir), r); errors.Is(err, errRoundExists) {
				skipped++
				fmt.Fprintf(stderr, "SKIPPED %s: %v\n", name, err)
				continue
			} else if err != nil {
				fmt.Fprintf(stderr, "recexport: cannot write the result of %s: %v\n", name, err)
				return 1
			}
			for _, w := range r.info.Warnings {
				fmt.Fprintf(stderr, "warning %s: %s\n", name, w)
			}
			tot.add(r)
			sum.add(i+1, n, folder+"/"+roundDir, r)
		}
	}
	if tot.rounds > 0 {
		if err := sum.write(*out); err != nil {
			fmt.Fprintln(stderr, "recexport: cannot write the tables of all rounds:", err)
			return 1
		}
	}
	if abs, err := filepath.Abs(*out); err == nil {
		fmt.Fprintf(stdout, "Result: %s\n", abs)
		if tot.rounds > 0 {
			fmt.Fprintf(stdout, "Start with %s: every round in one workbook.\n", filepath.Join(abs, summaryBook))
		}
	}
	fmt.Fprintf(stdout, "%d matches, %d rounds exported, %d files skipped\n", len(matches), tot.rounds, skipped)
	fmt.Fprintf(stdout, "%d positions read, %d position rows written\n", tot.positions, tot.rows)
	var types []string
	for t := range tot.events {
		types = append(types, t)
	}
	sort.Strings(types)
	for _, t := range types {
		fmt.Fprintf(stdout, "%-8s %d (%d confirmed)\n", t, tot.events[t], tot.confirmed[t])
	}
	if *withIdentity && tot.rounds > 0 {
		fmt.Fprintf(stderr, "WARNING: each round folder has a file %s with personal data. Delete these files before you share the result.\n", identityFile)
	}
	if tot.rounds == 0 {
		return 1
	}
	return 0
}

type totals struct {
	rounds, positions, rows int
	events, confirmed       map[string]int
}

func (t *totals) add(r *round) {
	if t.events == nil {
		t.events, t.confirmed = map[string]int{}, map[string]int{}
	}
	t.rounds++
	t.positions += r.rawPositions
	t.rows += len(r.positions)
	for _, e := range r.events {
		t.events[e.kind]++
		if e.confidence == confirmed {
			t.confirmed[e.kind]++
		}
	}
}

type roundFile struct {
	path  string
	round int
}

var (
	roundName = regexp.MustCompile(`(?i)^(Match-.+)-R(\d{1,3})\.rec$`)
	// Some sites rename the files to "<match uuid>-<round, from 0>.rec".
	uuidName = regexp.MustCompile(`(?i)^([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})-(\d{1,3})\.rec$`)
)

// findMatches lists the .rec files under the given paths, grouped by match: the
// same parent folder and the same "Match-…" name before "-Rnn" (or the same
// match uuid). A file with another name is grouped with the match id and the
// round number of its header; without them it is a match of its own.
func findMatches(in []string) ([][]roundFile, error) {
	groups := map[string][]roundFile{}
	seen := map[string]bool{}
	for _, root := range in {
		root, err := filepath.EvalSymlinks(root)
		if err != nil {
			return nil, err
		}
		if root, err = filepath.Abs(root); err != nil {
			return nil, err
		}
		err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".rec") || seen[p] {
				return nil
			}
			seen[p] = true
			key, n := p, 1
			if m := roundName.FindStringSubmatch(filepath.Base(p)); m != nil {
				key = filepath.Join(filepath.Dir(p), strings.ToLower(m[1]))
				n, _ = strconv.Atoi(m[2])
			} else if m := uuidName.FindStringSubmatch(filepath.Base(p)); m != nil {
				key = filepath.Join(filepath.Dir(p), strings.ToLower(m[1]))
				n, _ = strconv.Atoi(m[2])
				n++
			} else if id, r := headerMatch(p); id != "" {
				key = filepath.Join(filepath.Dir(p), "id "+id)
				n = r
			}
			groups[key] = append(groups[key], roundFile{p, n})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([][]roundFile, 0, len(keys))
	for _, k := range keys {
		g := groups[k]
		sort.Slice(g, func(i, j int) bool {
			if g[i].round != g[j].round {
				return g[i].round < g[j].round
			}
			return g[i].path < g[j].path
		})
		out = append(out, g)
	}
	return out, nil
}

// headerMatch returns the match id and the round (from 1) of the file header, ""
// if the file does not have them. The id is only used to group files: it is
// never written.
func headerMatch(path string) (id string, round int) {
	defer func() {
		if recover() != nil {
			id, round = "", 0 // readRound reports the damaged file
		}
	}()
	r, err := rec.Open(path)
	if err != nil {
		return "", 0
	}
	n, err := strconv.Atoi(r.Header.Get("roundnumber"))
	if err != nil || n < 0 {
		return "", 0
	}
	return r.Header.Get("id"), n + 1
}

// defaultOutput creates and returns the output folder used without -o:
// "<folder>-export" next to a replay folder (or next to the folder of a single
// file), with " (2)", " (3)"… added when that name is taken. When that place
// cannot be written, for example under C:\Program Files without administrator
// rights, the folder is made in the user's Documents folder instead.
func defaultOutput(in string) (string, error) {
	abs, err := filepath.Abs(in)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		abs = filepath.Dir(abs)
	}
	name := filepath.Base(abs) + "-export"
	p, err := makeFree(filepath.Dir(abs), name)
	if err == nil {
		return p, nil
	}
	home, herr := os.UserHomeDir()
	if herr != nil {
		return "", err
	}
	docs := filepath.Join(home, "Documents")
	if st, serr := os.Stat(docs); serr != nil || !st.IsDir() {
		docs = home
	}
	if p, err2 := makeFree(docs, name); err2 == nil {
		return p, nil
	}
	return "", fmt.Errorf("cannot create the output folder (%v), use -o", err)
}

// makeFree creates dir/name, or dir/name (2)… when the name is taken.
func makeFree(dir, name string) (string, error) {
	for i := 1; i < 1000; i++ {
		p := filepath.Join(dir, name)
		if i > 1 {
			p = filepath.Join(dir, fmt.Sprintf("%s (%d)", name, i))
		}
		err := os.Mkdir(p, 0o755)
		if err == nil {
			return p, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", errors.New("no free name for the output folder")
}

// prepareOutput creates the output folder and refuses one that has any content.
func prepareOutput(dir string) error {
	ents, err := os.ReadDir(dir)
	if err == nil && len(ents) > 0 {
		return errors.New("the output folder is not empty, choose another one")
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}
