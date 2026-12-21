# For developers

## Layout

```
rec/                 open a .rec: V4/V7/V8 container, frame time table, zstd decompression
                     (header and fallback adapted from r6-dissect, MIT)
format/              exact parsers: prelude + channels, HUDChannel operations & operator bans,
                     ControllerChannel player table (Y11S1, Y11S3, Y11S4), player life timeline,
                     EntityChannel player/drone movement, posture and last hit,
                     TimelineChannel typed events, WorldChannel round phases,
                     player positions and aim
internal/rectest/    synthetic data for the tests only
cmd/coverage/        byte-level coverage of one or many replays (grammars + knowledge base in rules.go)
cmd/recexport/       export replays to JSON and CSV, without player names
cmd/recdump/         print a replay's layout, optionally write the decompressed stream
docs/STATUS.md       coverage numbers and known issues
docs/FORMAT.md       the format specification
docs/CONTROLLED_REPLAYS.md   custom-game protocols that would settle the remaining fields
data/HYPOTHESES.md   every hypothesis tested so far, with its evidence and status
data/hashes.csv      named hashes (hash, name, value, context, status);
                     a hash can have two names: leave out the `wrong` one
```

## Usage

Requires Go 1.23+.

```bash
go run ./cmd/recdump -o round.bin path/to/Match-…-R01.rec
go run ./cmd/coverage -top 30 path/to/replay-folder
go run ./cmd/recexport -o result path/to/replay-folder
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
