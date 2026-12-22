`recexport` turns Rainbow Six Siege replays (`.rec`) into CSV and JSON files,
without any player name. Windows: unzip, then drag your `MatchReplay` folder onto
`recexport.exe`. Instructions: [Export your replays](https://github.com/SorrowXXX/r6-rec-reverse#export-your-replays).

**Using a script on these files? `damage.csv` has more kinds of rows in v0.5.0: see
"Files that change" below.**

**What is new in v0.5.0**

- **All the damage in one table.** The `damage.csv` of all rounds had only the bullets. It now
  has every loss of health with a known author: explosions, fire, gas, gadgets and blows too.
  Two new columns say the `cause` and the `weapon`. The rows of a player against the other
  team add up exactly to his `damage_dealt` in `players.csv`.
- **The weapon of nearly every bullet.** `weapon` was empty for about 40 % of the bullets that
  hit, in `wounds.csv`. It is now filled for more than 99 % of them.
- **Skopós in both her bodies.** Her positions, her aim and her shots were missing or wrong
  while she played the second one. They now follow the body she is in, and her aim, which was
  nearly always empty, is there.
- **Bullets that were missing.** `bullets_fired` was too low, sometimes 0, for Skopós and for a
  player who came back after a disconnection. `inventory.csv` and `ammo_spent` too.
- **Rounds recorded twice.** If your folder has the replays of two players of the same game,
  the new column `same_as` of `rounds.csv` marks the second copy, and a message tells you.
  Leave these rounds out of your totals.
- **Checked on the game update of 15 December 2026 (Y11S4.1)**: 64 rounds, all exported, with
  the same figures as before the update. New names: Observation Blocker for Thorn, FO-12 for
  Ela, Keratos .357 for Wamai.

Files that change:

- `damage.csv` (all rounds): 38 to 66 % more rows, and the columns `cause` and `weapon` at the
  end. **To keep the bullets only, take the rows whose `cause` is `bullet`.**
- `rounds.csv`: the column `same_as` at the end.
- `player_effects.csv`: the rows have the same order at each run.
- No other column is added, removed or renamed. `format_version` in `round.json` is now 0.5.

Checked on more than 1 100 rounds of the four Y11 seasons. The damage, its author, its cause
and its weapon are `deduced`, not `confirmed`: see the confidence levels in `round.json` and the
[details](https://github.com/SorrowXXX/r6-rec-reverse/blob/main/docs/EXPORT.md).

**Checking the files**

- These files were built by GitHub Actions from the tagged commit, with Go 1.26.1.
- `SHA256SUMS.txt` lists the hash of every binary and zip.
- Provenance: `gh attestation verify <file> --repo SorrowXXX/r6-rec-reverse`
- Rebuild: `scripts/build-release.sh` with Go 1.26.1 gives the same binaries.
- The program reads replays, writes one new folder and never uses the network.

Independent fan project, not affiliated with Ubisoft.
