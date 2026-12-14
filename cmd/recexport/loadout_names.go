package main

import (
	_ "embed"
	"encoding/csv"
	"strconv"
	"strings"
	"sync"
)

// Names of loadout ids that the public UID list does not name (H-1510, H-1511).
// They were deduced from replays: the operator's loadout for the season, then a
// measure that separates the options left. Each name keeps its level, written in
// the *_level columns of players.csv:
//   - list: name from the public UID list (uids.csv);
//   - validated: deduced, then confirmed blind on rounds the deduction did not use;
//   - deduced: the measure separates the options, not confirmed blind;
//   - probable: one option left, weak measure.

//go:embed loadout_names.csv
var loadoutNamesCSV string

// Loadout slots, in the order of player.loadout.
var loadoutSlots = [4]string{"primary_weapon", "secondary_weapon", "primary_gadget", "secondary_gadget"}

const levelList = "list"

type loadoutName struct {
	name, level string
	operator    string // the operator the id was deduced for
	from, to    string // seasons, "" = no limit
}

var (
	loadoutNamesOnce sync.Once
	loadoutNames     map[string][]loadoutName // "uid/slot" -> names
)

func loadLoadoutNames() {
	loadoutNames = map[string][]loadoutName{}
	var lines []string
	for _, l := range strings.Split(loadoutNamesCSV, "\n") {
		if l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	rows, err := csv.NewReader(strings.NewReader(strings.Join(lines, "\n"))).ReadAll()
	if err != nil {
		panic("loadout_names.csv: " + err.Error())
	}
	for _, r := range rows[1:] {
		k := r[0] + "/" + r[1]
		loadoutNames[k] = append(loadoutNames[k], loadoutName{name: r[2], level: r[3], operator: r[4], from: r[5], to: r[6]})
	}
}

// deducedLoadoutName returns the deduced name of a loadout id for a slot (index
// in loadoutSlots) and a season ("Y11S3"; "" when unknown), and its level.
// A name limited to some seasons is not given when the season is unknown.
func deducedLoadoutName(uid uint64, slot int, season string) (name, level string) {
	loadoutNamesOnce.Do(loadLoadoutNames)
	for _, n := range loadoutNames[strconv.FormatUint(uid, 10)+"/"+loadoutSlots[slot]] {
		if n.from != "" || n.to != "" {
			if season == "" || n.from != "" && laterSeason(n.from, season) || n.to != "" && laterSeason(season, n.to) {
				continue
			}
		}
		return n.name, n.level
	}
	return "", ""
}
