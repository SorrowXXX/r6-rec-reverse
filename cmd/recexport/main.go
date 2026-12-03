// Command recexport writes everything the format package can decode from
// a .rec replay as one JSON document: header, players, operator bans,
// kill feed, defuser timeline, world and timeline events, and the entity
// record index (with decoded SPAWN headers).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/SorrowXXX/r6-rec-reverse/format"
	"github.com/SorrowXXX/r6-rec-reverse/rec"
)

type spawnExport struct {
	Ref          uint64     `json:"ref"`
	Tick         int        `json:"tick"`
	Size         int        `json:"size"`
	HasPos       bool       `json:"hasPos"`
	Pos          [3]float32 `json:"pos,omitempty"`
	HasQuat      bool       `json:"hasQuat"`
	Quat         [4]float32 `json:"quat,omitempty"`
	Components   []uint32   `json:"components,omitempty"`
	ArchetypeUID uint64     `json:"archetypeUid,omitempty"`
}

type exportDoc struct {
	Version         string                 `json:"version"`
	Code            string                 `json:"code"`
	WorldID         string                 `json:"worldId"`
	GameModeID      string                 `json:"gameModeId"`
	RoundNumber     string                 `json:"roundNumber"`
	DurationSeconds float64                `json:"durationSeconds,omitempty"`
	Players         []format.HUDPlayer     `json:"players,omitempty"`
	Bans            []format.OperatorBan   `json:"bans,omitempty"`
	Ticker          []format.TickerEntry   `json:"ticker,omitempty"`
	Defuser         format.DefuserState    `json:"defuser"`
	World           []format.WorldEvent    `json:"world,omitempty"`
	Timeline        []format.TimelineEvent `json:"timeline,omitempty"`
	RecordCounts    map[string]int         `json:"recordCounts"`
	Spawns          []spawnExport          `json:"spawns,omitempty"`
}

func buildExport(r *rec.Replay) (*exportDoc, error) {
	f, ok := format.Frame(r.Data)
	if !ok {
		return nil, fmt.Errorf("the prelude + channels model does not read this file exactly")
	}
	codeVer, _ := strconv.Atoi(r.Header.Get("code"))
	ops := format.HUDOps(r.Data, f)
	ctrl := format.ControllerElems(r.Data, f)
	doc := &exportDoc{
		Version:      r.Header.GameVersion(),
		Code:         r.Header.Get("code"),
		WorldID:      r.Header.Get("worldid"),
		GameModeID:   r.Header.Get("gamemodeid"),
		RoundNumber:  r.Header.Get("roundnumber"),
		Players:      format.Players(ops, ctrl),
		Bans:         format.OperatorBans(ops),
		Ticker:       format.TickerMessages(ops),
		Defuser:      format.DefuserTimeline(ops),
		World:        format.WorldEvents(r.Data, f),
		Timeline:     format.TimelineEvents(r.Data, f),
		RecordCounts: map[string]int{},
	}
	if r.Container != nil {
		doc.DurationSeconds = r.Container.DurationSeconds()
	}
	for _, rec := range format.EntityRecordsAuto(r.Data, f) {
		kind := "update"
		switch byte(rec.Archetype) {
		case 0x61:
			kind = "spawn"
		case 0x62:
			kind = "spawnObject"
		case 0x63:
			kind = "destroy"
		}
		doc.RecordCounts[kind]++
		if kind == "spawn" || kind == "spawnObject" {
			if sh, ok := format.DecodeSpawnHeader(rec.Payload, codeVer); ok {
				doc.Spawns = append(doc.Spawns, spawnExport{
					Ref: rec.Ref, Tick: rec.Tick, Size: rec.Size,
					HasPos: sh.HasPos, Pos: sh.Pos, HasQuat: sh.HasQuat, Quat: sh.Quat,
					Components: sh.Components, ArchetypeUID: sh.ArchetypeUID,
				})
			}
		}
	}
	return doc, nil
}

func main() {
	out := flag.String("o", "", "write the JSON to this file instead of stdout")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: recexport [-o out.json] <file.rec>")
		os.Exit(1)
	}
	r, err := rec.Open(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	doc, err := buildExport(r)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	enc, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *out == "" {
		fmt.Println(string(enc))
		return
	}
	if err := os.WriteFile(*out, append(enc, '\n'), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
