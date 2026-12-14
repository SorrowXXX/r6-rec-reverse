`recexport` turns Rainbow Six Siege replays (`.rec`) into CSV and JSON files,
without any player name. Windows: unzip, then drag your `MatchReplay` folder onto
`recexport.exe`. Instructions: [Export your replays](https://github.com/SorrowXXX/r6-rec-reverse#export-your-replays).

**What is new in v0.3.0**

Y11S4 (Operation Vital Signal), tested on 208 rounds ([details](https://github.com/SorrowXXX/r6-rec-reverse/blob/main/docs/EXPORT.md)):

- New table `heals` in each round folder: one row per heal, with who is healed, by
  whom, the source (Doc, Kóna Station, Finka, revive), the health before and after and
  the distance. It reads Doc's new E-HEAL Monitor.
- `wounds` and `kill_details`: the hit zone, side and damage class are filled for almost
  every wound. Most were empty on Y11S4, and some were wrong.
- `melee`, the `ladder` and `crawling` columns of `posture.csv` and the `ability_ammo`,
  `ability_charge` and `tablet` columns of `actions.csv` now work on Y11S4.
- `technique/sounds.csv`: `kind` also names the sounds of a player who crouches, stands up,
  leans, stops leaning or loses health.
- Names: MBZ-19, E-HEAL Monitor and the loadouts of the season; kills made with an
  ability; `RankedSoloDuo` match type (probable).

Changes to existing data, for every season:

- `damage_dealt`, `damage_taken` and `hits` in `players.csv` were too low: they left out
  the shots with no impact in the file, explosions, fire, gas, gadgets, and the killing
  blow when the game does not write it. `damage_dealt` rises by 55 to 81 % on our test
  rounds. Damage to a teammate or to oneself is not counted as dealt. `wounds.csv` gets
  the missing killing blows and more authors (`by`); `damage.csv` does not change.
- The time of a plant (`plant_clock` in `rounds.csv`, `clock` of the `planted` row in
  `events.csv` and of `plants` in `score_changes.csv`) is now the time left in the action
  phase. It was the defuser's own timer, so always 0:44 or 0:45.
- A player who leaves the match no longer gets a false `death` later. He is out of the
  round from `player_left` on, also for `clutches`, `downs` (`left`) and the win condition. A replacement who leaves
  in turn is now seen.
- A defuser disabled at the very end of the round is no longer missed.
- `rappels.csv`: `head_down_s` was 0 or too low when a player took the rope already head
  down (28 of 1 449 stays).
- `health.csv`: more gains have a cause, and `body_swap` is new (Skopós takes her other
  body: not a heal).
- `format_version` in `round.json` is now 0.3.

Limits on Y11S4: all the test rounds come from one player's recordings and one version
of the game. Two revives by Doc's Healing Patch were seen, so they are only probable.
Each new value has a confidence level in `round.json` (`confirmed`, `probable` or
`deduced`).

**Checking the files**

- These files were built by GitHub Actions from the tagged commit, with Go 1.26.1.
- `SHA256SUMS.txt` lists the hash of every binary and zip.
- Provenance: `gh attestation verify <file> --repo SorrowXXX/r6-rec-reverse`
- Rebuild: `scripts/build-release.sh` with Go 1.26.1 gives the same binaries.
- The program reads replays, writes one new folder and never uses the network.

Independent fan project, not affiliated with Ubisoft.
