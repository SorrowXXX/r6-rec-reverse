# Status, in numbers

The technical side of the [README](../README.md): how many bytes of a replay are
understood, channel by channel.

Every byte of a decompressed replay is given a level:

| Level | Meaning |
|---|---|
| decoded | meaning confirmed and parsed |
| probable | meaning inferred, not yet cross-validated |
| framed | structure known (boundaries, types), meaning unknown |
| unknown | not readable yet |

Measured on 79 rounds (12 matches, Y11S1, 4.26 GB decompressed):

| | Pass 0 | Pass 1 | Pass 2 | After #1 | After #2 | Pass 5 |
|---|---:|---:|---:|---:|---:|---:|
| decoded | 11.5 % | 11.0 % | 16.6 % | 19.3 % | 19.3 % | **19.4 %** |
| probable | 0.5 % | 10.4 % | 19.4 % | 23.2 % | 24.4 % | **24.4 %** |
| framed | 72.2 % | 78.6 % | 63.9 % | 57.5 % | 56.2 % | 56.2 % |
| unknown | 15.8 % | 0.0 % | 0.0 % | 0.0 % | 0.0 % | **0.0 %** |

By channel, after pass 5 (same 79 rounds). Every entry of every channel is read
exactly to its last byte; what is missing is the meaning of the `framed` bytes.

| Channel | Share of the file | decoded | probable | framed |
|---|---:|---:|---:|---:|
| `EntityChannel` | 83.3 % | 21.7 % | 16.8 % | 61.6 % |
| `SoundChannel` | 11.6 % | 8.4 % | 68.8 % | 22.8 % |
| `FXChannel` | 3.4 % | 3.7 % | 44.6 % | 51.7 % |
| `HUDChannel` | 1.2 % | 5.4 % | 66.6 % | 28.0 % |
| `ControllerChannel` | 0.2 % | 60.5 % | 9.2 % | 30.3 % |
| `DecalChannel` | 0.1 % | 0.0 % | 58.3 % | 41.7 % |

The other channels and the prelude are 0.2 % of the file or less. New with #2:

- **Exact time of every entry.** The container holds a frame time table (frame
  → seconds). All 1 352 036 entries of the 79 rounds have an exact time, checked
  against the round timer.
- **Three `ControllerChannel` layouts** (Y11S1, Y11S3, Y11S4), detected per file.
  Y11S1 (65 013 / 65 013 entries) and Y11S3 (55 442 / 55 442) were re-measured by
  the maintainer.
- **`probable`, not validated yet** (parts of H-400 to H-414): destruction holes, rappel
  rope, Wwise event ids, decal freeze zones, timeline variants, 50 property names.

## Y11S3, measured by the maintainer

47 rounds, 4 matches, 3.03 GB decompressed, all recorded by a spectator. The
rounds are different from the 49 rounds of the contributor of #2.

| | Before pass 5 | Pass 5 |
|---|---:|---:|
| decoded | 18.7 % | **19.4 %** |
| probable | 17.9 % | **19.3 %** |
| framed | 63.4 % | **61.3 %** |
| unknown | 0.0 % | **0.0 %** |

Every entry of every channel is read exactly. The meaning was retested by two
independent validators: what is validated, only probable or wrong on Y11S3 is in
the last table of [HYPOTHESES.md](../data/HYPOTHESES.md). Fixed at the same time:

- `TimelineEvents` silently returned an older list after a team kill, a suicide
  or a revive (2 of 47 rounds).
- `DetectAnimBlob` found 12 351 of the 2 526 017 posture blocks of Y11S1. It now
  finds them all, and 1 746 982 in Y11S3.
- `DecodeBulletRays` missed 12 % of the Y11S3 traces and returned the wrong distance.
- `DefuserState.DisabledTick` finds the disables that `EndTick` misses (1 of 6).
- `MarkerPing.OwnerID` is now only a player account; marked entities are in
  `TargetRef`.
- Deployed objects are no longer taken for players or weapons, and the records
  `M=0xC0` (33.9 % → 92.3 % read) and `M=0x20` (94.4 % → 99.9 %) of Y11S3.

## Where the gaps are

The biggest open area is `EntityChannel`, mostly the player and weapon updates.
Controlled replays ([CONTROLLED_REPLAYS.md](CONTROLLED_REPLAYS.md)) are what would help most.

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

## Known issues

- `SoundEvent.PosXY` is only a position in Y11S1. In Y11S3 use `SoundFrame.Positions`.
- `DecodeBulletRays` looks for a pattern instead of reading the tags. On 47 Y11S3
  rounds it returns 82 690 traces, against 82 506 found by reading the tags: up to
  0.2 % may be false.
- `M=0x08` records of deployed objects and most `M=0xF0` records are not read.
- All Y11S3 rounds measured here were recorded by a spectator. A recording made
  by a player may differ.
- The names of weapons, gadgets, reinforcements and barricades in
  `format/catalogs.go` come from contributed tables and have not been checked
  independently yet.
