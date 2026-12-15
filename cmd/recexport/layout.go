package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

// The layout of the output folder (format 0.4).

// formatVersion is written in round.json. It changes when a file, a column or
// the meaning of a value changes, so that a script can check it.
const formatVersion = "0.4"

// technicalDir is the sub-folder of a round for the raw tables of the map and
// of the objects, which most people do not need.
const technicalDir = "technique"

// tableOrder is the order of the tables: what a player reads first, then the
// analysis tables, then the technical ones, which are not in round.xlsx. A table
// not listed here comes last.
var tableOrder = []string{
	"events", "players", "kills", "wounds", "downs", "melee", "clutches",
	"heals", "player_effects", "health", "score_changes", "timer",
	"defuser_carriers", "defuser_actions", "reinforcements", "rappels", "moves", "map_hazards", "blasts", "crossings", "openings",
	"positions", "shots", "weapons", "impacts", "pings", "watching", "spectating",
	"posture", "reloads", "inventory", "gauges", "equipped", "actions",
	"objects", "object_states", "owners", "effects", "effect_points",
	"sounds", "holes", "hits", "collapses", "panels", "map_states", "weapon_states",
}

// technical are the tables written in technicalDir. They are CSV files only: they
// made two thirds of the size of round.xlsx.
var technical = map[string]bool{
	"objects": true, "object_states": true, "owners": true, "effects": true, "effect_points": true,
	"sounds": true, "holes": true, "hits": true, "collapses": true, "panels": true, "map_states": true,
	"weapon_states": true,
}

// tablePath is the CSV file of the table name in the round folder dir.
func tablePath(dir, name string) string {
	if technical[name] {
		return filepath.Join(dir, technicalDir, name+".csv")
	}
	return filepath.Join(dir, name+".csv")
}

func tableRank(name string) int {
	for i, n := range tableOrder {
		if n == name {
			return i
		}
	}
	return len(tableOrder)
}

// matchFolder is the folder of the n-th match: "match-01-oregon".
func matchFolder(n int, mapName string) string {
	if s := slug(mapName); s != "" {
		return fmt.Sprintf("match-%02d-%s", n, s)
	}
	return fmt.Sprintf("match-%02d", n)
}

// slug writes a map name for a folder: "NighthavenLabsY10" -> "nighthaven-labs-y10".
// A new word starts at a capital letter after a small letter or a digit.
func slug(s string) string {
	var b strings.Builder
	prev := rune(0)
	for _, r := range s {
		ascii := r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r))
		if !ascii {
			if b.Len() > 0 && prev != '-' {
				b.WriteByte('-')
			}
			prev = '-'
			continue
		}
		if unicode.IsUpper(r) && (unicode.IsLower(prev) || unicode.IsDigit(prev)) {
			b.WriteByte('-')
		}
		b.WriteRune(unicode.ToLower(r))
		prev = r
	}
	return strings.Trim(b.String(), "-")
}

// eventRow is a row of events.csv: "player" is who acts and "target" a player
// the event is about; what is neither goes in "detail".
func eventRow(e event, clock string) []string {
	player, target, detail := e.player, e.target, ""
	switch e.kind {
	case "death", "spotted":
		player, target = "", e.player // the player who dies, who is spotted
	case "phase", "defuser":
		target, detail = "", e.target // prep, action, end; planted…
	}
	return []string{num(e.t), clock, e.kind, player, target, detail, e.weapon, e.weaponID, e.headshot, e.confidence}
}

var eventHeader = []string{"t", "clock", "type", "player", "target", "detail", "weapon", "weapon_id", "headshot", "confidence"}
