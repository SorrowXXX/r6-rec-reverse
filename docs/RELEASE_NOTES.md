`recexport` turns Rainbow Six Siege replays (`.rec`) into CSV and JSON files,
without any player name. Windows: unzip, then drag your `MatchReplay` folder onto
`recexport.exe`. Instructions: [Export your replays](https://github.com/SorrowXXX/r6-rec-reverse#export-your-replays).

**What is new in v0.2.0**

- Start with `all-rounds.xlsx` at the top of the result: every round in one
  workbook (rounds, players, kills, damage, trades), with a short `README.txt`.
- More data: bomb site, win condition, the game's scoreboard, attackers' spawn,
  who was spotted, who left, when the objective was found, who hit whom and for
  how much, trades, kill distance, place of the plant, bullets fired and hits.
- A match folder has the name of its map (`match-01-oregon`), and the raw tables
  of the map and of the objects are in the sub-folder `technique/` of each round.

**Scripts written for v0.1 need changes**: the folder names, `events.csv` (new
columns `clock` and `detail`; a death is now in `target`), `impacts.csv`
(`player_hit` is now `target`). The list is in the
[News](https://github.com/SorrowXXX/r6-rec-reverse#news).

**Checking the files**

- These files were built by GitHub Actions from the tagged commit, with Go 1.26.1.
- `SHA256SUMS.txt` lists the hash of every binary and zip.
- Provenance: `gh attestation verify <file> --repo SorrowXXX/r6-rec-reverse`
- Rebuild: `scripts/build-release.sh` with Go 1.26.1 gives the same binaries.
- The program reads replays, writes one new folder and never uses the network.

Independent fan project, not affiliated with Ubisoft.
