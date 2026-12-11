`recexport` turns Rainbow Six Siege replays (`.rec`) into CSV and JSON files,
without any player name. Windows: unzip, then drag your `MatchReplay` folder onto
`recexport.exe`. Instructions: [Export your replays](https://github.com/SorrowXXX/r6-rec-reverse#export-your-replays).

**What is new in v0.2.3**

New tables in each round folder ([details](https://github.com/SorrowXXX/r6-rec-reverse/blob/main/docs/EXPORT.md)):

- Combat: `kill_details` (who gets the kill on the scoreboard, weapon slot),
  `downs` (who downs, who finishes, revives), `wounds` (hit zone, side and damage
  class of each hit), `melee` (every melee blow, hit or miss), `clutches`,
  `score_changes` (dated score gains).
- Weapons: `weapons` (ammunition at the start, rounds fired, fire rate and mode,
  attachments) and `technique/weapon_states`.
- World: `defuser_carriers`, `defuser_actions` (every plant or disable attempt),
  `rappels`, `blasts`, `crossings` (players going through openings), `openings`
  (estimated size and shape of each opening in a wall or floor) and
  `technique/collapses`.

New columns at the end of `players.csv` (start ammunition), `shots.csv`
(direction, range, weapon), `reloads.csv` (before, after, magazine), `holes.csv`
and `hits.csv` (who made each hole), `pings.csv` (target), `impacts.csv` (decal
type and surface). Y11S3 replays also get `ladder` and `crawling` in
`posture.csv`, and `ability_ammo`, `ability_charge` and `tablet` in `actions.csv`.

Changes to existing data:

- One name per weapon, gadget and item in every file, the one the game shows
  (DP27, Breach Charge, Hard Breach Charge, Bearing 9, Volcán Canister…).
- Blackbeard's rifle is his primary weapon; the shields of Blitz, Montagne and
  Clash are written as primary weapons.
- Barricades broken at the same time as holes are made are now `broken`.
- A round won on time is no longer `unknown` when the file has no action-phase
  duration.
- A player missing from the file header gets a deduced operator, team and side.
- Weapon skins, finishes and charms are only written with `-with-identity`.

Each new value has a confidence level in `round.json` (`confirmed`, `probable` or
`deduced`), checked on 357 Y11S3 rounds that were not used to find it.

**Checking the files**

- These files were built by GitHub Actions from the tagged commit, with Go 1.26.1.
- `SHA256SUMS.txt` lists the hash of every binary and zip.
- Provenance: `gh attestation verify <file> --repo SorrowXXX/r6-rec-reverse`
- Rebuild: `scripts/build-release.sh` with Go 1.26.1 gives the same binaries.
- The program reads replays, writes one new folder and never uses the network.

Independent fan project, not affiliated with Ubisoft.
