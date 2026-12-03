# r6-rec-reverse

**What is inside a Rainbow Six Siege replay file (`.rec`), and how to read it.**

When you save a match replay, the game writes one `.rec` file per round. Ubisoft
does not document that format. This project works it out, and shares what it finds.

It is not a replay viewer and it does not compute statistics. It is the
groundwork that such tools can build on (for example
[wnc-replay/replay-tool](https://github.com/wnc-replay/replay-tool)).

## Where we are

- We can split **the whole file** into its parts. No zone is unreadable any more.
- We know for sure what about **19 %** of the data means, and we have a good idea
  for another **24 %**.
- For the remaining **56 %**, we know how it is cut up, but not yet what it is for.

Measured on 79 rounds of Y11S1. On 144 rounds of Y11S3, the same figures are 20 %,
26 % and 55 %. The detailed numbers are in [docs/STATUS.md](docs/STATUS.md).

## What you can get from a replay

### Confirmed

Re-tested on many rounds.

| Information | Details |
|---|---|
| Match | map, mode, date, game version, round number, score, team names |
| Players | name, team, operator, and which character on the map is theirs |
| Operator bans | for both teams |
| Round timer | preparation, action and end of round |
| Positions | where players, drones and objects are, and which way they face |
| Aim | where each player is looking |
| Feet | position of the feet and toes |
| Health | alive, overhealed, wounded, down, dead, and the moment of death |
| Kill feed | killer, victim, teams, headshot |
| Scoreboard | score, kills, assists, deaths |
| Objects | when and where something appears on the map |
| Spectating | which player someone is watching |
| Exact time | the second at which each thing happens |
| Defuser planted | who plants, when it starts and when it is finished (checked on Y11S3) |
| Item in hand | which gadget, ability or drone a player is handling (Y11S3 only) |
| Reloading | when a player reloads (Y11S3 only) |
| Throws | when a gadget is thrown or a drone launched (Y11S3 only) |
| On a drone or camera | when a player looks through one; some cases are missed (Y11S3 only) |

### Probable

It reads well and the values make sense, but the meaning still has to be
validated independently.

| Information | Details |
|---|---|
| Revives | who revives whom, and when (16 cases seen so far, all consistent) |
| Posture | standing, crouched, prone, on a rope, down |
| Movement | speed, direction, walking or sprinting, leaning, aiming down sights |
| Shots | where they start, their direction and their range |
| Ammo | ammo left, reloads |
| Reload type | empty magazine, rounds left, shell by shell (Y11S3 only) |
| Rappel | on the rope, moving or still, and since when (Y11S3 only) |
| Weapon in hand | putting away, drawing, shots, class and fire mode (Y11S3 only) |
| Equipment | weapon attachments and skins |
| Gadgets | which gadget and where (30 types seen so far) |
| Reinforcements and barricades | where they are placed |
| Destruction | holes in walls |
| Pings | position and type |
| Bullet impacts | position and surface |
| Sounds | start, position and category |
| Visual effects | when, and often where |
| Defuser disabled | who disables it, and when |

### Not yet

- Most of what is stored about players and weapons besides the list above.
- What operator abilities do, in detail.
- Where exactly a player was hit.

### Which seasons?

| Season | State |
|---|---|
| Y11S1 | measured here, on 79 rounds |
| Y11S3 | measured here, on 191 rounds recorded by a spectator |
| Y11S4 | reported by a contributor, not re-checked by the maintainer |
| Older seasons | partly covered by a contributor, not re-checked by the maintainer |

## Good to know

- There is no "export everything" command yet. The information above is read by
  separate Go functions, or described in the documentation.
- What a player is doing (item, reload, rope, revive…) is read by
  `format.DecodeY11S3PlayerActions`, for Y11S3 only.
- Player movement is documented and read by the coverage tool, but there is no
  ready-made function for it yet.
- The names of weapons and gadgets come from contributed tables that have not
  been checked independently yet.

## How to help

You do not need to know reverse engineering:

- **Record a test replay.** In a custom game, do one simple action at a precise
  time (crouch, reload, throw a drone…). That is the fastest way to understand
  what is left. The list is in
  [docs/CONTROLLED_REPLAYS.md](docs/CONTROLLED_REPLAYS.md).
- **Have replays from another season?** Open an issue.
- **Found a mistake?** Open an issue too.

**Never post a `.rec` file publicly.** It contains the names of every player in
the match. Share it only with their agreement.

---

# For developers

| File | Content |
|---|---|
| [docs/STATUS.md](docs/STATUS.md) | coverage numbers and known issues |
| [docs/FORMAT.md](docs/FORMAT.md) | the format specification |
| [data/HYPOTHESES.md](data/HYPOTHESES.md) | every hypothesis, its evidence and its status |
| [data/hashes.csv](data/hashes.csv) | named hashes |

## Layout

```
rec/                 open a .rec: V7/V8 container, frame time table, zstd decompression
                     (header and fallback adapted from r6-dissect, MIT)
format/              exact parsers: prelude + channels, HUDChannel operations & operator bans,
                     ControllerChannel player table (Y11S1, Y11S3, Y11S4), player life timeline,
                     TimelineChannel typed events, WorldChannel round phases
internal/rectest/    synthetic data for the tests only
cmd/coverage/        byte-level coverage of one or many replays (grammars + knowledge base in rules.go)
cmd/recdump/         print a replay's layout, optionally write the decompressed stream
docs/STATUS.md       coverage numbers and known issues
docs/FORMAT.md       the format specification
docs/CONTROLLED_REPLAYS.md   custom-game protocols that would settle the remaining fields
data/HYPOTHESES.md   every hypothesis tested so far, with its evidence and status
data/hashes.csv      named hashes (hash, name, value, context, status)
```

## Usage

Requires Go 1.23+.

```bash
go run ./cmd/recdump -o round.bin path/to/Match-…-R01.rec
go run ./cmd/coverage -top 30 path/to/replay-folder
```

`coverage` walks folders recursively, aggregates the results, and prints the
channels, the record types and property hashes that are still not understood,
and the largest framed-only runs. `-json report.json` writes the full report;
`-shuffle` runs the anti-chance control (a grammar must not accept shuffled data).

## How the work is done

Each pass follows the same loop: measure coverage, propose hypotheses, have a
separate validator re-test each one with its own scripts on at least 20 rounds
from at least 3 matches, integrate only what is validated, then measure again.
The passes so far were run with a team of AI agents (Claude Code) directed by
the maintainer. The registry in `data/HYPOTHESES.md` records what was validated,
what is only probable and what was rejected.

## Contributing

- Pick a framed area from the coverage report or a `probable` row in
  `data/HYPOTHESES.md`, and bring evidence that holds on many rounds.
- Name hashes: `crc32("SomeFieldName")` with Python's `zlib.crc32`; see
  `data/hashes.csv` for the `uncertain` ones to confirm.
- Record a controlled replay from `docs/CONTROLLED_REPLAYS.md`.
- Replays from other seasons are welcome: results so far cover Y11S1, Y11S3 and Y11S4.

Do not commit `.rec` files.

## Credits

- [r6-dissect](https://github.com/redraskal/r6-dissect) by redraskal (MIT) for
  the original header and decompression logic, see `rec/LICENSE-r6-dissect`.
- [wnc-replay/replay-tool](https://github.com/wnc-replay/replay-tool) and its
  contributors for the first version of the format reference.

Independent fan project, not affiliated with or endorsed by Ubisoft. Rainbow Six
Siege is a trademark of Ubisoft.

## License

MIT, see `LICENSE`.
