# r6-rec-reverse

**Turn your Rainbow Six Siege replays into spreadsheets. Free, open source, nothing uploaded.**

The game saves each round of a match replay as a `.rec` file, in a format Ubisoft
does not document. This project decodes it, and its tool `recexport` turns your
replays into Excel, CSV and JSON files: every position, shot, kill, hit, camera
watched, gadget and plant, ready for your own stats, charts or tools.

**[Download recexport](https://github.com/SorrowXXX/r6-rec-reverse/releases/latest)** ·
[Every file and column](docs/EXPORT.md) · [News](docs/NEWS.md)

## Export your replays

1. Download `recexport-windows-amd64.zip` from the
   [latest release](https://github.com/SorrowXXX/r6-rec-reverse/releases/latest) and unzip it.
2. Find the `MatchReplay` folder in the game folder, for example
   `C:\Program Files (x86)\Ubisoft\Ubisoft Game Launcher\games\Tom Clancy's Rainbow Six Siege\MatchReplay`.
3. Drag it onto `recexport.exe`. It takes a few seconds per match.
4. Open `all-rounds.xlsx` in the folder `MatchReplay-export` next to it (or in
   `Documents`, the window says where).

Windows may say "Windows protected your PC" because the program is not paid-signed:
click "More info", then "Run anyway", only for a file from the release page.
macOS and Linux builds are in the same release. With Go:
`go run ./cmd/recexport <replay folder>`.

## What you get

| Where | What |
|---|---|
| top of the result | `all-rounds.xlsx` and five tables of every round: rounds (map, site, winner, how it was won), players (operator, kills, deaths, damage, bullets, trades), kills (with distance), hits, trades |
| one folder per round | `round.xlsx`, `round.json` and the tables: events, positions and aim 10 times a second, shots, health, reloads, cameras watched, pings, gadgets, walls opened, plant and defuse… |

No player name by default: players are `P1` to `P10`. Every column is described in
[docs/EXPORT.md](docs/EXPORT.md).

## Is it safe?

- It only reads your replays and writes one new folder. It never connects to the
  internet: it does not even contain network code.
- It is built by GitHub from this public code, with a signed record of the commit
  (`gh attestation verify recexport.exe --repo SorrowXXX/r6-rec-reverse`), and you
  can rebuild it to the same bytes. [Details](docs/EXPORT.md#is-it-safe).

Only download it from this repository.

## Where the decoding is

Every byte of a file is cut into known parts. We know for sure what about **half**
of the data means, and have a good idea for 14 to 20 % more:

| Season | Known for sure | Good idea |
|---|---:|---:|
| Y11S1 (79 rounds) | **49 %** | 15 % |
| Y11S3 (47 rounds) | **53 %** | 14 % |
| Y11S4 (208 rounds) | **53 %** | 20 % |

The decoder also reads files from eight older seasons, from Y6S1 to Y10S3 (1 to 10
rounds each); the export was not tested on them.
What is read, season by season: [docs/DECODED.md](docs/DECODED.md).
The numbers: [docs/STATUS.md](docs/STATUS.md).

## News

- **22 December 2026, v0.5.0**: `damage.csv` now has all the damage, not only the bullets, with
  its cause and its weapon (scripts may have to change); Skopós is followed in both her
  bodies; bullets no longer missing for some players; rounds recorded twice are marked;
  checked on the game update of 15 December. [What changed](docs/NEWS.md).
- **15 December 2026, v0.4.0**: a faster export and smaller folders, with one table for the
  kills (scripts may have to change); every bullet in `shots.csv`, and 12 to 18 %
  more hits in `damage.csv`; who is blinded, concussed or burned, and by whom; reinforcements,
  vaults and falls; the room of each player (`1F Bar`), read in Y11S1 and Y11S2 and deduced
  from the position in Y11S3 and Y11S4 on 10 maps; the gauges and effects of the abilities
  (jammed by Mute, scanned by Lion, tracked by Deimos...), what happens to each drone, and
  where a player looks through a camera or a drone. [What changed](docs/NEWS.md).
- **14 December 2026, decoding**: about half of the data is now known for sure, up from
  23 % in Y11S1, and the decoder reads files from eight older seasons, back to Y6S1.
  `recexport` does not change. [Details](docs/NEWS.md).
- **13 December 2026, v0.3.0**: reads Y11S4 (Operation Vital Signal), new table of
  heals, and more complete damage totals: explosions, fire and the killing blow now
  count (55 to 81 % more than in v0.2.3). [What changed](docs/NEWS.md).
- **11 December 2026, v0.2.3**: hit zones, downs, melee blows, weapons and
  ammunition, defuser carriers, rappels, blasts and openings in walls; the game's
  names everywhere. [What changed](docs/NEWS.md).
- **11 December 2026, v0.2.2**: weapons, gadgets and abilities named for almost
  every player (about 99 %, instead of 35 to 60 %).
- **11 December 2026, v0.2.1**: the export is about 5 times faster, same files.
- **11 December 2026, v0.2.0**: tables of every round, more data, clearer folders.
  Folder and column names changed: [what to change in a v0.1 script](docs/NEWS.md).

[All the news](docs/NEWS.md).

## How to help

- **Record a test replay**: one simple action at a known time in a custom game.
  The list is in [docs/CONTROLLED_REPLAYS.md](docs/CONTROLLED_REPLAYS.md).
- **Have replays from another season?** Open an issue.
- **Found a wrong value?** [Report it](docs/EXPORT.md#report-a-bug).

Never post a `.rec` file publicly: it contains the names of every player.

## For developers

| Page | Content |
|---|---|
| [docs/FORMAT.md](docs/FORMAT.md) | the format specification |
| [docs/DEVELOPERS.md](docs/DEVELOPERS.md) | code layout, commands, how the work is done, contributing |
| [data/HYPOTHESES.md](data/HYPOTHESES.md) | every hypothesis, its evidence and its status |
| [data/hashes.csv](data/hashes.csv) | named hashes |

## Credits

- [r6-dissect](https://github.com/redraskal/r6-dissect) by redraskal (MIT) for
  the original header and decompression logic, see `rec/LICENSE-r6-dissect`.
- [wnc-replay/replay-tool](https://github.com/wnc-replay/replay-tool) and its
  contributors for the first version of the format reference.
- [ArtemisDevGroup/Chisel](https://github.com/ArtemisDevGroup/Chisel) (MIT,
  Copyright (c) 2024 Artemis Group) for the UID names of `format/uids.csv`, see
  [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

Independent fan project, not affiliated with or endorsed by Ubisoft. Rainbow Six
Siege is a trademark of Ubisoft.

## License

MIT, see `LICENSE`.
