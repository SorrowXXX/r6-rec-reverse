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

| | Pass 0 | Pass 1 | Pass 2 | After #1 | After #2 | Pass 5 | 9 December |
|---|---:|---:|---:|---:|---:|---:|---:|
| decoded | 11.5 % | 11.0 % | 16.6 % | 19.3 % | 19.3 % | 19.4 % | **22.9 %** |
| probable | 0.5 % | 10.4 % | 19.4 % | 23.2 % | 24.4 % | 24.4 % | **26.2 %** |
| framed | 72.2 % | 78.6 % | 63.9 % | 57.5 % | 56.2 % | 56.2 % | **50.9 %** |
| unknown | 15.8 % | 0.0 % | 0.0 % | 0.0 % | 0.0 % | 0.0 % | **0.0 %** |

"9 December" is the code after the merges of 5 to 9 December 2026 (#5 to #26). For the
latest figures (49.3 % decoded), see
[Decoding passes of December 2026](#decoding-passes-of-december-2026).

By channel, on 9 December (same 79 rounds). Every entry of every channel is read
exactly to its last byte; what is missing is the meaning of the `framed` bytes.

| Channel | Share of the file | decoded | probable | framed |
|---|---:|---:|---:|---:|
| `EntityChannel` | 83.3 % | 24.9 % | 18.6 % | 56.5 % |
| `SoundChannel` | 11.6 % | 9.7 % | 75.3 % | 14.9 % |
| `FXChannel` | 3.4 % | 23.2 % | 29.7 % | 47.1 % |
| `HUDChannel` | 1.2 % | 6.9 % | 67.1 % | 26.1 % |
| `ControllerChannel` | 0.2 % | 60.5 % | 9.2 % | 30.3 % |
| `DecalChannel` | 0.1 % | 0.4 % | 58.3 % | 41.3 % |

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

| | Before pass 5 | Pass 5 | Pass 6 |
|---|---:|---:|---:|
| decoded | 18.7 % | 19.4 % | **19.9 %** |
| probable | 17.9 % | 19.3 % | **26.6 %** |
| framed | 63.4 % | 61.3 % | **53.6 %** |
| unknown | 0.0 % | 0.0 % | **0.0 %** |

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

### Pass 6: what a player is doing

144 more `Y11S3_Alpha04` rounds (10 matches, 100 players, 10.4 GB decompressed), also
recorded by a spectator. The code of pass 5 read every entry of every file exactly.

| 144 rounds | Pass 5 code | Pass 6 |
|---|---:|---:|
| decoded | 19.0 % | **19.5 %** |
| probable | 18.2 % | **25.8 %** |
| framed | 62.8 % | **54.8 %** |
| unknown | 0.0 % | **0.0 %** |

With the code after the merges of 5 to 9 December 2026, the same 144 rounds give
24.9 % decoded, 26.8 % probable, 48.3 % framed, 0.0 % unknown.

The gain comes from the player block. `probable` grows much more than `decoded`,
because many words are only known as relations or with less than 99 % agreement.
New in the code:
`DecodeY11S3PlayerActions` (item in hand, reload, weapon swap, observation tool,
rappel, plant, disable, revive), `ItemIcons` and `OperatorSpawnAssets`. On the 191
Y11S3 rounds, `Planting()` finds the 116 plant starts of the timeline and nothing
else, and the 16 revives have the expected roles.

## Decoding passes of December 2026

Meaning of the `EntityChannel` words (H-700 to H-1364), then Y11S4 and the sounds
(H-1720 to H-1894). "Before" is the code after #23; both columns are measured on the
same rounds, the study rounds and the blind ones together.

| | Y11S1, 79 rounds | | Y11S3, 47 rounds | | Y11S4, 208 rounds | |
|---|---:|---:|---:|---:|---:|---:|
| | before | after | before | after | before | after |
| decoded | 31.8 % | **49.3 %** | 33.5 % | **53.2 %** | 35.6 % | **53.3 %** |
| probable | 25.6 % | 15.2 % | 27.7 % | 13.7 % | 40.1 % | 20.3 % |
| constant | 6.3 % | 6.5 % | 6.8 % | 7.3 % | 21.0 % | 23.0 % |
| framed | 36.3 % | 28.9 % | 32.0 % | 25.8 % | 3.2 % | 3.3 % |
| `EntityChannel` decoded | 28.8 % | **49.8 %** | 31.3 % | **52.4 %** | 33.7 % | **51.9 %** |
| `SoundChannel` decoded | 43.4 % | 43.4 % | 43.5 % | **58.3 %** | 42.7 % | **63.7 %** |

In Y11S4 decoded + probable goes down (75.7 % to 73.6 %): words that never change
moved from `probable` to `constant`. `-shuffle`: 0.1 % decoded in the three seasons.
The Y11S4 rounds come from one recorder and one build, so a word that is constant
there may move in other files.

## Accounted bytes per season

A fifth level, `constant`, holds the bytes that carry one fixed value, checked
when the byte is read: zero padding, fixed words, values fixed for a whole round
per class (H-600 to H-603, H-617), and bytes fixed per operator (H-614).
Accounted = decoded + probable + constant. One sample per season
(`cmd/coverage`, one season per run):

| Season | Rounds | MB | understood | constant | accounted |
|---|---:|---:|---:|---:|---:|
| Y6S1 | 10 | 2 521.4 | 84.73 % | 12.75 % | 97.48 % |
| Y7S4 | 1 | 149.0 | 78.32 % | 16.55 % | 94.87 % |
| Y8S1 | 3 | 454.1 | 78.45 % | 16.72 % | 95.17 % |
| Y8S2 | 5 | 552.8 | 78.51 % | 16.72 % | 95.22 % |
| Y8S4 | 1 | 171.1 | 74.53 % | 22.09 % | 96.62 % |
| Y9S1 | 2 | 273.2 | 78.24 % | 18.16 % | 96.40 % |
| Y9S2 | 4 | 551.6 | 76.16 % | 19.87 % | 96.03 % |
| Y10S3 | 1 | 83.7 | 68.97 % | 25.47 % | 94.44 % |
| Y11S4 | 11 | 618.4 | 76.05 % | 21.45 % | 97.51 % |

`-shuffle` control (entry payloads shuffled): accounted 0.346 % (Y10S3),
0.154 % (Y8S2). The rest is `framed`: varying words of the player blocks with
no measured meaning yet, stale padding, and hashes with no known name.

### How these numbers were reached

Before this work the coverage tool scored only Y11S4 and seasons back to Y8S4; files before Y8S4 (Dissect V4 and V7 containers) did not fit its prelude + sections model and read as 0 %. The work went in four steps:

1. **Read every container.** `cmd/coverage/container_view.go` rebuilds the prelude + sections layout from the container streams, so V4 (Y6S1) and V7 (Y7S4-Y8S3) files go through the same channel grammars as modern files.
2. **Season layouts.** The EntityChannel layouts of each era (pre-Y10 u16 groups, Y9S2, Y10S3, Y6S1 per-entity streams), the Y6S1 pose and HUD trees, and the other channels were mapped by measuring each field against an independent signal in the same file (positions, clock, HUD values, List 7 keys, live FX ids). Each claim is an H-row in `data/HYPOTHESES.md` with its counts.
3. **Constant level.** Bytes that hold one fixed value are scored `constant` only when the grammar checks that value on the record it reads; accounted = decoded + probable + constant.
4. **Checks on every step.** Each new reading reads its entries exactly to the last byte; `-shuffle` (entry payloads shuffled) stays near 0 %; no season's number dropped when the branches were merged.

### Replays used to verify

Old public replays, one sample per season, read only, kept outside the repo. No replay file is committed.

| Season | Rounds | Source |
|---|---|---|
| Y6S1 | 10 | Ubisoft's Six Invitational 2021 pro replays, group stage day 4 (`R6_Esports_SI2021_GS_Day4.zip`), from the Wayback Machine copy: https://web.archive.org/web/20211028201412id_/https://ubistatic-a.akamaihd.net/0106/gamesites/rainbow6/esports/replays/R6_Esports_SI2021_GS_Day4.zip (the archived zip is truncated; the 10 rounds whose entries are complete were used) |
| Y7S4 | 1 | [r6-dissect issue 11](https://github.com/redraskal/r6-dissect/issues/11) |
| Y8S1 | 3 | r6-dissect test corpus: https://github.com/redraskal/r6-dissect/tree/main/dissect/test/data/replays/valid/Y8S1 (`quick_1`, `ranked_1`, `ranked_2`) |
| Y8S2 | 5 | r6-dissect test corpus: https://github.com/redraskal/r6-dissect/tree/main/dissect/test/data/replays/valid/Y8S2 (attacker, defender ×2, spectator ×2 site tests) |
| Y8S4 | 1 | [r6-dissect issue 70](https://github.com/redraskal/r6-dissect/issues/70) |
| Y9S1 | 2 | r6-dissect test corpus `Y9S1/custom_1.rec`: https://github.com/redraskal/r6-dissect/tree/main/dissect/test/data/replays/valid/Y9S1, and [r6-dissect issue 89](https://github.com/redraskal/r6-dissect/issues/89) |
| Y9S2 | 4 | [r6-dissect issue 99](https://github.com/redraskal/r6-dissect/issues/99) |
| Y10S3 | 1 | [r6-dissect issue 123](https://github.com/redraskal/r6-dissect/issues/123) |
| Y11S4 | 11 | `Y11S4_Alpha05` rounds recorded by a contributor in their own game |

Seasons with no public replay found, so not measured: Y6S2-Y7S3, Y8S3, Y9S3, Y9S4, Y10S1, Y10S2, Y10S4, Y11S1-Y11S3 (Y11S1 and Y11S3 are covered by the maintainer's own corpus).

## Where the gaps are

The biggest open area is `EntityChannel`, mostly the player and weapon updates.
Controlled replays ([CONTROLLED_REPLAYS.md](CONTROLLED_REPLAYS.md)) are what would help most.

Y11S4 & cross-season (`Y8S1`–`Y11S4`) results, **reported by contributors and independently Pass-B validated on 49 `Y11S4_Alpha05` rounds (7 matches, 3 004.8 MB decompressed) and 38 valid historical fixtures (`Y8S1`–`Y11S3`, 2 891.1 MB decompressed; 30 V8 + 8 V7)** (not yet re-run on the maintainer's 79-round `Y11S1` corpus):

| Corpus | | Baseline (`2cf0445`) | Pass 5 | `-shuffle` control |
|---|---|---:|---:|---:|
| **49 `Y11S4_Alpha05` rounds** (3 004.8 MB) | decoded | 18.3 % | **27.0 %** | **0.0 %** |
| | probable | 24.5 % | **20.8 %** | 0.1 % |
| | framed | 57.2 % | **52.1 %** | 99.9 % |
| | unknown | 0.0 % | **0.0 %** | 0.0 % |
| | exact grammar entries / `EntityChannel` records | `327/329` Timeline; `96.5 %` Entity | **100.000 % all channels** (`452/452` preludes, **`7 604 795 / 7 604 795`** Entity records) | `0.000 %` Entity |
| **38 historical fixtures (`Y8S1`–`Y11S3`)** (2 891.1 MB; 30 V8 + 8 V7) | decoded | 9.6 % | **11.9 %** | **0.0 %** |
| | probable | 10.5 % | **10.3 %** | 0.1 % |
| | framed | 45.1 % | **42.9 %** | 65.1 % |
| | unknown *(8 V7 `Y8S1`–`Y8S2` files)* | 34.8 % | **34.8 %** | 34.8 % |
| | exact V8 grammar bytes (30/30 `Y9S1`–`Y11S3`) | `49.4 %` Timeline, `96.6 %` Entity, `94.3 %` FX, `97.4 %` Sound | **100.000 % all 11 channels** (`0.0 MB` unparsed, `273/273` preludes) | `0.000 %` Entity |

By channel on the 49 `Y11S4_Alpha05` rounds (Pass 5):

| Channel | Share of the file | decoded | probable | framed |
|---|---:|---:|---:|---:|
| `EntityChannel` | 84.4 % | **29.8 %** | 13.1 % | 57.1 % |
| `SoundChannel` | 11.1 % | **9.3 %** | 75.0 % | 15.7 % |
| `FXChannel` | 2.9 % | **22.3 %** | 19.0 % | 58.7 % |
| `HUDChannel` | 1.1 % | **4.3 %** | 66.4 % | 29.3 % |
| `ControllerChannel` | 0.2 % | **60.7 %** | 9.1 % | 30.2 % |
| `DecalChannel` | 0.1 % | **0.5 %** | 58.1 % | 41.4 % |
| `MarkerChannel` | < 0.1 % | **46.1 %** | 22.0 % | 31.9 % |
| `TimelineChannel` | < 0.1 % | **90.2 %** | 1.8 % | 8.0 % |
| `WorldChannel` | < 0.1 % | **16.2 %** | 20.5 % | 63.3 % |
| `CameraEffectChannel` | < 0.1 % | **0.0 %** | 29.7 % | 70.3 % |
| `prelude` | 0.1 % | **22.0 %** | 54.1 % | 23.8 % |

> Note on scientific discipline: uninitialized struct/SIMD padding in `SoundChannel` List 0 `+28..+35` (`H-309` falsified across 1.10 M records) and `FXChannel` List 7 `kind=3` `+10..+24` (15 B) was explicitly downgraded from `probable` to `framed` in Pass 5, alongside upper bytes of 1-byte player P-block fields. Normal and `-shuffle` modes share the exact same scoring rules (entry-header ticks remain `probable` in both), and every `decoded` mark meets strict Pass B thresholds (`≥ 20` rounds / `≥ 3` matches, `≥ 99 %` / `r ≥ 0.99`).

PR #6 cross-checks on 11 `Y11S4` rounds (**reported by the contributor, not reproduced by the maintainer**; the PR #6 coverage table is not reproduced here because it predates the Pass 5 levels above):
- `rec.DecodeContainer` V8: 11/11 rounds (`FrameTimes` exact on all rounds).
- Channel decoders: `WorldChannel` 36/36, `TimelineY11S3` 80/80 (414 events),
  `SoundChannel` 52 425/52 425, `FXChannel` 23 190/23 190, `DecalChannel`
  3 067/3 067, `MarkerChannel` 315/315, `DecodeSpawnHeader` 5 692/5 692.
- `format.DetectAnimBlob` (fixed): 350 932/350 932 (100.00 %, up from 0.48 %
  when scanning for `AnimTableMarker` `0x4CB9B20C`).
- `format.PlayerMovement`: 107/107 player pawns matched (350 293 samples,
  `mean|aim_pitch - posture_pitch| = 0.000°` over 165 243 paired samples);
  `format.EntityMovement` tracks all 581 spawned drones (35 348 positions,
  20 166 camera orientations).
- `cmd/recexport` on the 11 real Y11S4 rounds (after rebasing on pass 6): 3
  matches, 11 rounds, 0 files skipped; 217 446 positions read, 73 kills, 73
  deaths, 16 DBNO, 5 defuser events, 32 phases. Header `matchtype=22` (both
  Bomb matches) is Ranked Solo/Duo (probable, H-1709).

The whole file now splits into a prelude and 11 channels (`EntityChannel` 83–85 %,
`SoundChannel` 11–12 %, `FXChannel` 3 %, `HUDChannel` 1 %, …). Property, UI class,
socket/bone, FX, P2 tag, and channel ids are IEEE CRC-32 of their names (and
`SoundChannel` Lists 3–4 use lowercase Wwise FNV-1), with **1 031 active entries
(1 025 checksum-verified literals + 6 behavioral `~` aliases, plus 40 historical
`wrong` warnings)** documented in `data/hashes.csv`.

## Known issues

- `DecodeBulletRays` looks for a pattern instead of reading the tags. On 47 Y11S3
  rounds it returns 82 690 traces, against 82 506 found by reading the tags: up to
  0.2 % may be false.
- `DecodeY11S3PlayerActions` reads the Y11S3 block and `DecodeY11S4PlayerActions` the Y11S4 block
  (H-447, probable, 11 rounds recorded by a player; revive role and action duration are not
  mapped there). The same words exist at other offsets in other seasons and were not mapped.
- All Y11S3 rounds measured here were recorded by a spectator. A recording made
  by a player may differ.
- The names of weapons, gadgets, reinforcements and barricades in
  `format/catalogs.go` come from contributed tables and have not been checked
  independently yet.
- The 8 V7 (`Y8S1`–`Y8S2`) historical fixtures are decoded by `rec/` and `format/`
  channel decoders, while `cmd/coverage`'s prelude+sections framing currently targets
  V8 (`Y9S1`–`Y11S4`) streams.
- Roughly 23.4 % of the 722-byte Y11S4 player animation block (`0x1DA01F18`, 41
  of 175 words) is always zero across the 11 observed rounds and stays `framed`
  until controlled replays exercise the corresponding states/abilities; another
  11 words are non-zero constants across all observed rounds, leaving only ~6
  active dynamic words still unexplained in the player block.
