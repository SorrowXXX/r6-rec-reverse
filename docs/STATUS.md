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

The whole file now splits into a prelude and 11 channels (`EntityChannel` 83–85 %,
`SoundChannel` 11–12 %, `FXChannel` 3 %, `HUDChannel` 1 %, …). Property, UI class,
socket/bone, FX, P2 tag, and channel ids are IEEE CRC-32 of their names (and
`SoundChannel` Lists 3–4 use lowercase Wwise FNV-1), with **953 active entries
(947 checksum-verified literals + 6 behavioral `~` aliases, plus 8 historical
`wrong` warnings)** documented in `data/hashes.csv`.

## Known issues

- The names of weapons, gadgets, reinforcements and barricades in
  `format/catalogs.go` come from contributed tables and have not been checked
  independently yet.
- The 8 V7 (`Y8S1`–`Y8S2`) historical fixtures are decoded by `rec/` and `format/`
  channel decoders, while `cmd/coverage`'s prelude+sections framing currently targets
  V8 (`Y9S1`–`Y11S4`) streams.
