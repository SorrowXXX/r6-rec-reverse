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

| | Pass 0 | Pass 1 | Pass 2 | After #1 | After #2 |
|---|---:|---:|---:|---:|---:|
| decoded | 11.5 % | 11.0 % | 16.6 % | 19.3 % | **19.3 %** |
| probable | 0.5 % | 10.4 % | 19.4 % | 23.2 % | **24.4 %** |
| framed | 72.2 % | 78.6 % | 63.9 % | 57.5 % | 56.2 % |
| unknown | 15.8 % | 0.0 % | 0.0 % | 0.0 % | **0.0 %** |

By channel, after #2 (same 79 rounds). Every entry of every channel is read
exactly to its last byte; what is missing is the meaning of the `framed` bytes.

| Channel | Share of the file | decoded | probable | framed |
|---|---:|---:|---:|---:|
| `EntityChannel` | 83.3 % | 21.7 % | 16.7 % | 61.6 % |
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
  Only Y11S1 was re-measured by the maintainer (65 013 / 65 013 entries).
- **`probable`, not validated yet** (H-400 to H-414): destruction holes, rappel
  rope, Wwise event ids, decal freeze zones, timeline variants, 50 property names.

The Y11S3 results (49 rounds) are **reported by the contributor of #2 and not
reproduced by the maintainer**.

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

- `format.DetectAnimBlob` finds only 12 351 of the 2 526 017 player posture blocks
  of the 79 Y11S1 rounds, because it looks for a marker that is rarely there.
  `format.DecodeActorPosture` reads all of them when it is given the right offset.
- The names of weapons, gadgets, reinforcements and barricades in
  `format/catalogs.go` come from contributed tables and have not been checked
  independently yet.
