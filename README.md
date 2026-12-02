# r6-rec-reverse

Reverse engineering of the Rainbow Six Siege `.rec` replay format.

This repository is only about the file format: how a replay is laid out, what
each byte means, and how sure we are. It does not compute match statistics or
build a viewer. Tools that do (for example
[wnc-replay/replay-tool](https://github.com/wnc-replay/replay-tool)) can use the
decoder and the specification from here.

## Status

Every byte of a decompressed replay is given a level:

| Level | Meaning |
|---|---|
| decoded | meaning confirmed and parsed |
| probable | meaning inferred, not yet cross-validated |
| framed | structure known (boundaries, types), meaning unknown |
| unknown | not readable yet |

Measured on 79 rounds (12 matches, Y11S1, 4.26 GB decompressed):

| | Pass 0 | Pass 1 | Pass 2 | After #1 |
|---|---:|---:|---:|---:|
| decoded | 11.5 % | 11.0 % | 16.6 % | **19.3 %** |
| probable | 0.5 % | 10.4 % | 19.4 % | **23.2 %** |
| framed | 72.2 % | 78.6 % | 63.9 % | 57.5 % |
| unknown | 15.8 % | 0.0 % | 0.0 % | **0.0 %** |

Y11S4, **reported by the contributor of #1 and not reproduced by the maintainer**
(11 rounds, 3 matches, 618.4 MB decompressed, levels after the validation of
pass A). The Y11S4-only hypotheses stay `probable`:

| | Pass 2 (baseline) | Pass 3 / 4 (Pass A levels) |
|---|---:|---:|
| decoded | 4.8 % | **18.1 %** |
| probable | 7.5 % | **24.6 %** |
| framed | 87.7 % | **57.3 %** |
| unknown | 0.0 % | **0.0 %** |
| exact grammar bytes | 99.97 % (0.2 MB unparsed) | **100.00 %** (0.0 MB unparsed, 100/100 prelude blocks) |

The whole file now splits into a prelude and 11 channels (`EntityChannel` 83–85 %,
`SoundChannel` 11–12 %, `FXChannel` 3 %, `HUDChannel` 1 %, …). Property, UI class
and channel ids are the CRC-32 of their PascalCase names, which is how 500+
hashes have been named so far.

## Layout

```
rec/                 open a .rec: text header + zstd decompression (adapted from r6-dissect, MIT)
format/              exact parsers: prelude + channels, HUDChannel operations & operator bans,
                     ControllerChannel player table (Y11S1 + Y11S4), player life timeline,
                     TimelineChannel typed events, WorldChannel round phases
cmd/coverage/        byte-level coverage of one or many replays (grammars + knowledge base in rules.go)
cmd/recdump/         print a replay's layout, optionally write the decompressed stream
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
- Replays from other seasons are welcome: results so far cover Y11S1 and Y11S4.

Do not commit `.rec` files: they contain the names of every player in the
match. Share them only with the agreement of the players.

## Credits

- [r6-dissect](https://github.com/redraskal/r6-dissect) by redraskal (MIT) for
  the original header and decompression logic, see `rec/LICENSE-r6-dissect`.
- [wnc-replay/replay-tool](https://github.com/wnc-replay/replay-tool) and its
  contributors for the first version of the format reference.

Independent fan project, not affiliated with or endorsed by Ubisoft. Rainbow Six
Siege is a trademark of Ubisoft.

## License

MIT, see `LICENSE`.
