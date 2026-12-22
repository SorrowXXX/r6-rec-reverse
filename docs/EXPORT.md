# Export your replays

The short version is in the [README](../README.md#export-your-replays). This page lists every option, file and column.

`recexport` reads a folder of `.rec` files and writes files you can open in a
spreadsheet or load in a script.

## Without installing anything (Windows)

1. Download `recexport-windows-amd64.zip` from the
   [latest release](https://github.com/SorrowXXX/r6-rec-reverse/releases/latest) and unzip it.
2. Find your replays: the `MatchReplay` folder in the game folder, for example
   `C:\Program Files (x86)\Ubisoft\Ubisoft Game Launcher\games\Tom Clancy's Rainbow Six Siege\MatchReplay`,
   or `…\steamapps\common\Tom Clancy's Rainbow Six Siege\MatchReplay` with Steam.
3. Drag the `MatchReplay` folder (or one match folder) onto `recexport.exe`.
4. The result is written next to it, in `MatchReplay-export`, or in your
   `Documents` folder when the game folder cannot be written (the window says where).
   Open `round.xlsx` in each round folder with Excel, LibreOffice or Google Sheets:
   one sheet per table, except the raw tables of the `technique` folder.

Windows may show "Windows protected your PC", because the program is not signed
with a paid certificate. Click "More info", then "Run anyway", only if you
downloaded it from the release page above. See [Is it safe?](#is-it-safe).

Binaries for macOS and Linux are in the same release.

## Is it safe?

- **It only reads.** It opens your `.rec` files read-only and writes one new folder.
  It never changes or deletes a replay and never needs administrator rights.
- **It does not connect to the internet.** The program does not contain Go's network
  code at all. Check it with `go list -deps ./cmd/recexport`: there is no `net` package.
- **It is built by GitHub, not on someone's PC.** The release files are built from
  the public source by [a workflow](../.github/workflows/release.yml) you can read, and
  each one has a signed record of the commit it was built from. To check a file:
  `gh attestation verify recexport.exe --repo SorrowXXX/r6-rec-reverse`
- **You can rebuild it and compare.** `scripts/build-release.sh` with the Go version
  named in the release notes gives files with the same SHA-256 as `SHA256SUMS.txt`.
  On Windows, `certutil -hashfile recexport.exe SHA256` prints the hash of yours.
- **It writes no player name** unless you ask for it with `-with-identity`
  (see [Privacy](#privacy)).

Only download it from this repository. A copy sent by someone else is not this program.

## With Go

You need [Go](https://go.dev/dl/) 1.23 or later.

```bash
go run ./cmd/recexport my-replays/ -o result/
```

Without `-o`, the result goes to `<folder>-export` next to the first folder given,
or in your `Documents` folder when that place cannot be written.

With `-o`, the output folder must be empty or not exist yet. There is one folder per match
and per round, named after the map: `result/match-01-oregon/round-01/`. The
raw tables of the map and of the objects are in its sub-folder `technique/`. Rounds are grouped with
the original file names (`Match-…-R01.rec`, or `<match uuid>-0.rec`) and their
folder. Files with another name are grouped with the match id stored in the file,
which is never written. Keep the rounds of a match in the same folder.

| Option | Meaning |
|---|---|
| `-o` | output folder |
| `-with-identity` | also write `identity.json` in each round folder. Off by default, see [Privacy](#privacy) |
| `-hz` | maximum position rows per second and per player, 10 by default; `0` keeps every update |
| `-no-xlsx` | write no `round.xlsx` and no `all-rounds.xlsx`, only the CSV and JSON files: about 10 % faster, for scripts |

**Start with the tables at the top of the output folder.** They gather every
round of the export, one row per item, with the columns `match` and `round`; open
`all-rounds.xlsx` in Excel or Google Sheets for all five at once. `README.txt`
explains them in a few lines.

| File | One row per | Columns |
|---|---|---|
| `rounds.csv` | round | `match`, `round`, `folder` (the round folder), `season`, `map`, `mode`, `match_type`, `site`, `attack_team`, `winner_team`, `winner_side`, `win_condition`, `score_team0`, `score_team1` (after the round), `action_seconds` (length of the action phase), `kills`, `planted`, `plant_t`, `plant_clock` and `plant_x`, `plant_y`, `plant_z`: when and where the defuser was planted (where it was put down, H-1509). `plant_clock` is the time left in the action phase, before the timer jumps to the 45 s of the defuser. `same_as`: this round is already in the export, recorded by another player: the `folder` of the first recording. Empty for a round seen once. Leave these rows out of your totals (H-1936) |
| `players.csv` | player and round | `match`, `round`, `player`, `team`, `side`, `operator`, `spawn`, `kills` and `headshots` (kill feed), `deaths`, `downs` (players he downed), `bullets_fired` (rounds that left his two weapons, deduced, H-1508, H-1913, H-1935), `hits` (his shots that made a player of the other team lose health, and the shot of each of his kills with a primary or secondary weapon, also on a downed player with no health left), `damage_dealt` (health lost by the other team because of him: shots, explosions, fire, gas, gadgets), `damage_taken` (all the health he lost, also when the author is unknown); the three are deduced from the same losses as `wounds.csv`, and `damage_dealt` is the sum of his `damage` in `damage.csv` against the other team. What he does to himself or to a teammate is not in `damage_dealt` (see `by` in `wounds.csv`), and a boost that wears off (`overheal`) is in no total. The health above the normal that a shot takes is counted, `trades` (kills back he made), `traded` (his death was traded), `round_score`, `round_kills`, `round_deaths`, `round_assists` (the game's scoreboard), `primary_weapon`, `secondary_weapon`, `reinforcements` (finished by him), `blinded` and `concussed` (times it happened to him), `enemies_blinded` and `enemies_concussed` (by him, deduced; a player hit twice counts twice) |
| `kills.csv` | kill | `match`, `round`, then the columns of the round's [`kills.csv`](#killscsv): the two players and their operators, weapon, distance, positions, rooms, hit zone, trade. `player` is the one the kill feed shows: when a downed player is finished by someone else, he is the finisher and `credited_to` the one who downed (3.4 % of the kills). `kills` in `players.csv` counts `player`, `round_kills` counts `credited_to` |
| `damage.csv` | loss of health with a known author | `match`, `round`, `t`, `clock`, then who hurt whom, deduced (H-1506, H-1936): `player` (the author), `target`, `damage` (health lost), `health` (health left), `x`, `y`, `z` of the impact (bullets only), then `cause` and `weapon`, as in `wounds.csv`: shots, explosions, fire, gas, gadgets and blows. `player` and `target` can be the same player or teammates. For the bullets alone, keep the rows whose `cause` is `bullet`; `cause` is empty when only the kill feed names the author, and `weapon` is then its weapon. How a shot finds its author: a loss of health with no other cause is linked to an impact on that player less than 0.15 s away, and the impact to a shot of another player whose line of fire passes less than 0.5 m from it; when several do, the killer comes first, then an enemy. The file has no impact for about 1 hit in 20: there, the shooter is the one whose line of fire passes less than 0.7 m from the body, if the game says that a bullet has just hit the player, and `x`, `y`, `z` are empty (H-1918). Losses with no known author (falls, some explosions) are only in the `wounds.csv` of the round, and the wear of a boost (`overheal`) is not here |
| `trades.csv` | trade | `match`, `round`, `t`, `clock`, then a kill back less than 5 s after a teammate's death, deduced (H-1507): `player` (who trades, at `t`), `target` (the killer, killed back), `traded` (the teammate killed first), `delay` in seconds. In a round folder, `traded` and `delay` are in `kills.csv` |

A label such as `P1` is the same player for a whole match only: `P1` of match 1 is
not `P1` of match 2.

**`round.xlsx`**: the tables below in one workbook, one sheet per CSV file, with
the same rows. The raw tables of the `technique` folder are not in it: they are long,
and they exist as CSV files only. Use it in Excel: a CSV file uses a comma, and Excel set to a region
that writes `0,5` (most of Europe) puts each row of a CSV in one cell. Numbers are
numbers and `true`/`false` are booleans; a number with more than 15 digits stays
text, because Excel would round it. A sheet holds at most 1 048 575 rows: a longer
table is cut in `round.xlsx` only, with a warning.

**`round.json`**: `format_version` (`"0.5"`: it changes when a file, a column or
the meaning of a value changes), season, game version and build, map, mode, match type, playlist,
game settings, round number, planned rounds and overtime, score before and after
the round, winning team, `win_condition`, bomb `site`, phases with their duration,
operator bans, `confidence` of each field and column, and `warnings`. Read the warnings: they say what is missing.
`map_id`, `mode_id`, `playlist_category`, `settings` and `match_result` are raw values
of the game; `null` means not in the file. We do not know what `match_result` means.

- **`site`**: the bomb site of the round, as the game names it: two rooms, for example
  `1F Bar, 1F Gaming Room`. It is the site of the defenders' vote of type 1 (H-1500).
  `null` when the file has none.
- **`win_condition`** (Bomb rounds, `deduced`, H-1502): `opponents_eliminated`,
  `defuser_disabled`, `defuser_detonated` (the defuser timer ran out), `time` or
  `unknown`. It comes from the winner, the deaths, the defuser events and the phases;
  the end phase must start less than 3 s after the event that ends the round, or the
  condition is `unknown`. When the file gives no duration for the action phase, its
  end is the time the timer shown on screen reaches 0. `null` for another mode.

**`players.csv`**

| Column | Content |
|---|---|
| `player` | `P1` to `P10`, the same player during the whole match (`P11` and more for substitutes). It starts again at `P1` in each match |
| `team` | `0` or `1` |
| `side` | `attack` or `defense` |
| `operator` | operator name. A player who is in the round but not in the file header (a substitute?) has no operator, team or side in the file: they are deduced (`players.not_in_header` = `deduced` in `round.json`, and a warning) from his ability, which one operator only carries; the side is the operator's, the team the one of the header players of that side |
| `portrait_id` | id of the operator portrait |
| `primary_weapon_id`, `secondary_weapon_id`, `primary_gadget_id`, `secondary_gadget_id` | loadout, as ids of the game. These ids are not the same as `weapon_id`. The primary gadget is the operator's own ability, the secondary one is a choice. Sentry and Striker have no ability: they choose two different secondary gadgets |
| `primary_weapon`, `secondary_weapon`, `primary_gadget`, `secondary_gadget` | the same loadout, named from the [public UID list](#names-from-the-public-uid-list), else from the [deduced names](#deduced-loadout-names). Internal names of the list are replaced by the names the game shows (`Breach Charge`, `Hard Breach Charge`, `Le Roc Shield`, `Remah Dash`, `DP27`, `5.7 USG`, H-1641). Blitz, Montagne and Clash have no primary weapon in the file: `primary_weapon` gives their shield, as the game does, with an empty id. The file keeps Blackbeard's rifle in the secondary slot; it is written as his primary weapon, and he has no secondary weapon (H-1641). Empty when no name is known |
| `score`, `kills`, `deaths`, `assists` | the game's scoreboard: totals of the match at the end of the round (H-1501). Empty when the file does not link the player to the scoreboard |
| `round_score`, `round_kills`, `round_deaths`, `round_assists` | what this round added to the scoreboard. It is the game's count, so `round_kills` can differ from the kills of `events.csv`, which follow the kill feed: since Y6S3 the game gives the kill of a downed player to the one who downed him, and the kill feed shows the one who finished him |
| `spawn` | attackers only: the spawn point chosen at the start of the action phase, as the game names it (`Helipad`…) (H-1505). Empty for the defense: it defends the bomb site of `round.json` |
| `primary_weapon_level`, `secondary_weapon_level`, `primary_gadget_level`, `secondary_gadget_level` | where each name comes from: `list` (public UID list), `validated` (deduced, then confirmed blind on other rounds), `deduced` (deduced, not confirmed blind), `probable` (one option left, weak measure). Empty when the name is empty |
| `primary_weapon_magazine`, `primary_weapon_loaded`, `primary_weapon_reserve`, and the same for `secondary_weapon` | ammunition when the loadout is given: magazine size, rounds in the weapon (one more with a round chambered) and rounds outside it. First HUD values of the slot (H-1633). Empty for a shield |
| `primary_gadget_count`, `primary_gadget_max`, `secondary_gadget_count`, `secondary_gadget_max` | gadgets when the loadout is given, and the maximum (H-1633). Empty when the HUD has no count. The maximum is also empty when the HUD gives 99, a placeholder (Azami, Blackbeard, Blitz, Deimos, Finka, Kali, Lesion, Lion, Wamai) |
| `gadget_weapon_id`, `gadget_weapon`, `gadget_weapon_level` | the weapon that fires the operator's ability (launcher, crossbow, torch…), held like a weapon; empty for the others (H-1639). Level `list` (public UID list) or `ability` (no name in the list: named after the ability it fires) |

**`positions.csv`**

| Column | Content |
|---|---|
| `t` | seconds since the start of the recording |
| `player` | `P1`… |
| `x`, `y`, `z` | position in metres, `z` is up |
| `yaw` | where the player looks, in degrees: 0 = +x, 90 = +y |
| `pitch` | in degrees, positive = up |
| `room` | the room or outside area where the player is, as the game names it: `1F Bar`, `EXT Garden` (H-1900). It is the room of the body, also while the player uses a drone or a camera. The files of Y11S3 and Y11S4 have no room name: there the room is **deduced** from the position (`positions.room` = `deduced`, see [Deduced columns](#deduced-columns)), and empty on the maps with no table, such as Villa and Outback. Also empty after the death, and for a moment when the game gives none |

Skopós has two bodies and plays one at a time: the rows follow the one she is in, so her
position jumps when she changes (cause `body_swap` in `health.csv`). The
body left alone is an object `character` (H-1937).

A row is written only when the game writes something new for this player. No
row means no change. The last position and the last aim known are repeated.

**`events.csv`**

| Column | Content |
|---|---|
| `t` | seconds since the start of the recording |
| `clock` | the timer shown on screen at `t`, as `m:ss`. Empty before the first value. When the defuser is planted, the timer jumps to the 45 s of the defuser: the `planted` row gives the value before the jump, the rows after it the defuser's timer |
| `type` | `kill`, `dbno` (down), `revive`, `revive_try`, `death`, `phase`, `defuser`, `spotted`, `player_left` or `objective_located`. `revive_try` (Y11S3 and Y11S4, H-1929): a player starts to revive a downed teammate (`player` revives, `target` is down); `detail` is `done` if the downed player is up after it, `stopped` if he is still down or dead (the reviver let go, was shot, or the downed player was finished), empty if the file stops. The `revive` row is the kill feed's |
| `player` | who acts: the killer, the player who downed someone (`dbno`), the player who revives a teammate (`revive`), the planter (`defuser`), the player who leaves the match (`player_left`, H-1503). Empty if unknown, and for `death`, `spotted`, `phase` and `objective_located` (the attackers found the bomb site, H-1504) |
| `target` | always a player: the victim of a `kill` or `dbno`; the player who gets up for a `revive`; the player who dies (`death`) or who is spotted by the other team (`spotted`, H-1503) |
| `detail` | `prep`, `action` or `end` for a `phase`; `plant_started`, `planted`, `disable_started`, `disabled` (the defense won) or `stopped` (winner unknown) for `defuser` |
| `weapon` | for a `kill`, empty if the weapon is unknown |
| `weapon_id` | id of the weapon of a `kill`, also when it has no name |
| `headshot` | `true` or `false`, for a `kill` |
| `confidence` | `confirmed`, `probable` or `deduced` |

`confirmed` means that the [registry](../data/HYPOTHESES.md) validates it **and** the
replay is from Y11S1. `deduced` means that the value is not in the file: it is
computed from other columns by a rule (see [Deduced columns](#deduced-columns)).
Everything else is `probable`. In `events.csv` it is about
the type, the players and the headshot. `t` and `weapon` are always `probable`. A
kill is `confirmed` when the kill feed shows the same killer, victim and headshot.

#### `kills.csv`

Everything about a kill in one row, in the order of the kills of `events.csv`. The
`kills.csv` of all rounds has the same columns after `match` and `round`.

| Column | Content |
|---|---|
| `t`, `clock`, `player`, `target`, `weapon`, `headshot`, `confidence` | as in `events.csv` |
| `player_operator`, `target_operator` | operators of the two players |
| `distance` | metres between the two players |
| `player_x`, `player_y`, `player_z`, `target_x`, `target_y`, `target_z` | their positions: last row of `positions.csv` at or before `t`; empty if unknown |
| `player_room`, `target_room` | the room of each, as in `positions.csv` (deduced from Y11S3 on) |
| `credited_to` | the player whose scoreboard kills rise at the kill: the downer when someone else finishes (H-1604, H-1915). Empty when nobody's rise: a suicide, or the kill of a teammate |
| `weapon_slot` | `primary`, `secondary`, `gadget` or `melee`: the kill's weapon found in the killer's loadout (H-1605) |
| `zone`, `region`, `side`, `damage_class` | the killing hit, see below (H-1601 to H-1603) |
| `hit_words` | `death`: read on the death update; `latched`: that update had no hit, the last hit before the kill is used |
| `killer_rappel`, `victim_rappel` | `true` when on a rope at the kill, from `posture.csv` |
| `traded`, `delay` | deduced (H-1507): the teammate this kill avenges, less than 5 s after his death, and the seconds between the two kills. Empty when the kill is no trade |

**Other files**

| File | Content |
|---|---|
| `health.csv` | `t`, `player`, `health`, `max_health`, `state` (`alive`, `overheal`, `wounded`, `dbno`, `dead`). From the start of the action phase, one row per change. A player who loses health in the preparation phase also has his rows from before that loss (H-1911). `overheal` was seen with Finka and with Thunderbird's Kóna Station. Rook's armour adds 25 to `max_health`. At a death, the game often writes `wounded` with 0 health for one frame (about 0.04 s) before `dead`: this row is not a revive. A revive always has health above 0. `cause` and `by` are deduced (see below) |
| `timer.csv` | `t` and the timer shown on screen, in seconds |
| `rappels.csv` | one row per stay on a rope (H-1664, H-1921): `t`, `t_end` (empty if the round ends first; a player who looks at a drone or a camera from his rope is still on it, although `posture.csv` says `phone`), `player`, `rope` (object of `objects.csv`), `anchor_x`, `anchor_y`, `anchor_z` (the hook on the roof), `outward_x`, `outward_y` (out of the building), `min_z`, `max_z` of the player, `head_down_s` (seconds head down), `end` (`top`: over the edge, `window`: he swings in by a window, or over the rail of a balcony, `released`: let go, `death`, empty if unknown), `rope_distance` (median distance in metres between the player and the bottom of the rope) |
| `blasts.csv` | deduced (H-1665): explosions of gadgets that break walls. `t`, `effect` (row of `technique/effects.csv`), `gadget`, `destroys` (`soft`: soft walls, floors and hatches; `hard`: reinforced ones too; `gadgets`: gadgets behind a wall; game knowledge, not read in the file), `player`, `player_by` (`operator`: the only player with the operator of this gadget; `object`: owner of the grenade or charge that leaves the world there; for Mag-NET, the attacker whose projectile it caught), `x`, `y`, `z`, `surface` (`wall` or `floor`, from the hits around it) and `hits` (rows of `technique/hits.csv` less than 3 m and 1 s after) |
| `crossings.csv` | deduced (H-1667): a player passing through an opening made in a wall (hits on the map or a reinforced wall, chained less than 0.8 m apart), after its first hit and where its holes meet the body (feet + 0.3 m to feet + 1 m). `t`, `player`, `hit` (first hit of the opening, `technique/hits.csv`), `x`, `y`, `z` (feet where they cross the wall), `rise` (feet above the floor beside the opening, the most common feet height of the players there), `stance` and `way` (`walk`, `crouch`, `prone`, or `vault` when `posture.csv` shows a vault less than 0.6 s away). A place crossed before the opening existed is a door or a window: left out. The kinds of `way` seen for one opening give what it lets through |
| `openings.csv` | deduced (H-1670, H-1671): an estimate of the size and shape of each opening of `crossings.csv` (wall hits chained less than 0.8 m apart). The file stores no hole size: each hole is a disc whose radius comes from the family of its source (pellets 0.24 to 0.34 m, slugs and the DP27 0.4 m, charges 1.12 m, grenades 0.94 m, a blow of Sledge's hammer 0.8 m (H-1912); bullets, frame breaks and the other blows 0) times `holes.scale` for bullets and pellets. `opening` (`W1`…), `hit` (its first hit), `t`, `t_end` (first and last hole), `x`, `y`, `z` (centre), `holes`, `floor` (feet height beside it; empty when no player came near), `width`, `height` and `area` of the union of the discs on a 5 cm grid, `bottom` and `top` above the floor, `class` and `crossed` (rows of `crossings.csv`). `class`: `stand` (a column 0.3 m wide from the floor + 0.15 m up to + 1.5 m is 90 % open somewhere), `crouch` (up to + 1 m), `vault` (the same above a sill 0.3 to 1.4 m high), `head` (open between 0.6 and 1.75 m only), `foot` (open lower only), `none`. The shape is the one at the end of the round, both faces of the wall together. `width`, `height`, `area` and `class` are estimates: on 357 recent rounds the class fits the way players cross for 80.7 % of the crossings, and 11.1 % cross an opening classed `head`, `foot` or `none` |
| `defuser_carriers.csv` | who carries the defuser (H-1660): `t` (taken), `t_end` (empty = still carried at the end), `player`, `end` (`dropped` by choice, `dbno` or `death` of the carrier, `passed` to a teammate standing next to him, `planted`, empty if still carried), `x`, `y`, `z` where it left the carrier (the plant spot for `planted`), and `rest_x`, `rest_y`, `rest_z` where it came to rest after a drop. A plant that stops does not end the carry: the defuser goes back to the hand |
| `defuser_actions.csv` | every attempt to plant or disable the defuser (H-1661): `t` (start), `t_end`, `player`, `action` (`plant` or `disable`), `result` (`done`, `stopped`, or `done_after_end`: the plant ended after the end of the round, which was already won; the game's scoreboard still counts it as a plant (`plants` of `score_changes.csv`), but there is no `planted` in `events.csv` and the win condition does not change), `seconds_left` (last value shown to the player, about 0 when done), `x`, `y`, `z` of the defuser |
| `kills.csv` | one row per kill: see [`kills.csv`](#killscsv) |
| `downs.csv` | one row per `dbno`: `t`, `clock`, `player` (who downed), `target`, `player_source` (`timeline`, `scoreboard`: the player credited with the kill, or `damage`: deduced from the shot that hit him), `end` (`revived`, `finished`, `bled_out`, `left`: the player left the match, or `round_end`), `t_end`, `finished_by` (the kill feed's killer), `revived_by`, `credited_to`, `bleed_progress` (the game's bleed-out progress, 0 to 1, at the end) (H-1606, H-1607), `revive_tries` (Y11S3 and Y11S4: how many times a teammate started to revive him, see `revive_try` in `events.csv`; H-1929) |
| `wounds.csv` | one row per loss of health: `t`, `clock`, `player` (who is hit), `by` and `weapon` (deduced: for a kill, the kill feed; else the shooter found as for the `damage.csv` of all rounds, and the weapon of his shot; else `by` of `health.csv`, with the weapon of the last shot of the author for a `bullet`, and no weapon for the rest. Empty when nothing gives the author, 2 % of the health lost on 1 340 rounds, mostly explosions), `damage`, `health` (left), `lethal` (the loss that kills. At about one death in three the game keeps the health before the last hit: the health left is then this loss, deduced, H-1718; `health.csv` keeps what the file writes), `zone`, `region`, `side`, `damage_class`, `hit_words` (`new`: the hit words changed less than 0.15 s from the loss; `same`: they did not change, the previous hit is repeated; `death`, `latched`: as in `kills.csv`; empty: no hit) (H-1600), `cause` (deduced: `bullet`, or the `cause` of `health.csv`, such as `fire`, `nitro_cell` or `overheal`, a boost that wears off; empty if unknown, also when the only shot found is not one of the killer), and `x`, `y`, `z` of the impact of the bullet (empty when the file has none) |
| `melee.csv` | one row per melee blow, whether it hit something or not: `t` (start of the blow), `clock`, `player`, `kind` (`knife`, `punch` for Aruni, `skopos_punch`, `kunai` for Azami, `shield` for Montagne, Blitz and Clash, `hammer` for Sledge; deduced from the operator and the length of the blow), `t_hit` (time of the contact: the contact found below, else a default of 0.25 s after `t`, 0.55 s for the hammer, not measured; `hit` is then empty), `x`, `y`, `z`, `yaw`, `pitch` (the player at `t_hit`, from `positions.csv`; for Skopós's second body, its own position and no aim), `target` (deduced: `player`, `wall`, `floor`, `barricade`, `reinforcement`, `gadget`, `drone`, `camera`, `map_camera`, or `unknown`: a blow with no known contact, not an unknown target: a missed blow, a surface or a gadget that keeps no hole, or a body; about a third of the blows), `target_player`, `object`, `hit` (the row of `hits.csv`), `hit_x`, `hit_y`, `hit_z` (contact point), `holes`, `through` (as in `hits.csv`). Y11S1 to Y11S4 (H-1620 to H-1622, H-1701) |
| `clutches.csv` | deduced (H-1610): the last player alive of a team while opponents are alive. `t` (the death that leaves him alone), `clock`, `player`, `opponents` (alive at that time: 1vX), `won` |
| `heals.csv` | deduced (H-1713): one row per heal, from the gains of `health.csv`: `t`, `t_end` (last gain), `clock`, `player` (who is healed), `source` (`doc`, `kona`, `finka`, `revive`, or empty), `by`, `health_from`, `health_to`, `revive` (`true`: the player was down), `distance` (m, between `by` and `player` at `t`) |
| `moves.csv` | one row per vault, climb and fall (H-1905): `t`, `t_end`, `clock`, `player`, `kind` (`vault`: over an obstacle; `climb`: up onto a ledge; `fall`: 0.5 m or more), `dz` (m, height won or lost; for a fall, the height that the game keeps), `x`, `y`, `z` (start), `end_x`, `end_y`, `end_z`, `room` (at the start). Going down a ladder or a rope is not a fall |
| `player_effects.csv` | one row per effect on a player (H-1905): `t`, `t_end` (the end of the effect, or the death), `clock`, `player`, `effect` (`blinded`, `gas`, `concussion`, `fire`, and `call`: the phone rings because of Dokkaebi (H-1924); a number if we do not know it), `duration` (s, as the game sets it at the start; the effect can end before; empty for gas, fire and `call`), then three deduced columns (H-1908): `source` (for example `Stun Grenade`, `Candela`, `Flash Shield`, `Grzmot Mine`, `KS79 LIFELINE`, `Yokai`, `Logic Bomb`, `fire_extinguisher`, `gas_pipe`), `object` and `by` (who caused it: can be a teammate or the player himself), then `x`, `y`, `z`, `room` of `player`. A `call` row has `source` `Logic Bomb` (the call until Y11S1) or `Jegeo Payload` (from Y11S2) and `by` Dokkaebi of the other team; `t_end` is when the call stops, empty if the file does not say. Two more columns: `status_code` and `count`. Rows of the HUD (H-1925): the effects that the game lists on the screen of the player, with `status_code` (the game's number of the effect) and `count` (the counter the game shows, empty if none); their `effect`, `source` (the gadget) and `by` are deduced from what is near the player and which operators are in the round: `jammed` (Mute's `Signal Disruptor` jams the attacker's gadgets), `jammer field` (a defender in the field of a Signal Disruptor of his team), `logic bomb` (Dokkaebi), `lion scan` (`EE-ONE-D`), `kawan hive` and `kawan hive mark` (Grim), `dread mine` (Fenrir), `banshee` (Melusi), `deathmark` (Deimos tracks the player) and `deathmark tracking` (Deimos himself), `soliton radar` (Solid Snake), `cce shield` (Clash), `razorbloom` (Thorn), `trax stingers` (Gridlock), `gu mine` (Lesion), `trip connector` (Denari), `zoto canister` (Tubarão), `adrenal surge` (Finka), `kona station` (Thunderbird), `armor` (Rook), `healing` (Doc, Y11S4), `proximity alarm`, `burning`; three names end with `?` because the cause is clear but what the effect does is a guess: `shield?` (only on players who carry a shield), `emp?` (defenders whose ability is electronic, in rounds with Thatcher in the other team; lasts 15 s), `outside warning?` (a defender at or past a way out of the building). `unknown`: the operator is known (`by`), not the effect (Doc in Y11S4, Dokkaebi, Noor), or the cause is not clear (codes 5, 16, 21). Every name was checked a second time, blind, on another half of the rounds. When the HUD lists an effect that a row already says, that row gets the `status_code` and no new row is written (`logic bomb` is the `call` row, `burning` the `fire` row; H-1933). Rows about a drone or a camera of the player (H-1927): `effect` is its name and what happens to it: `destroyed` (the game's drone state; the object leaves the world less than 10 s later), `catcher zone` (in the warning zone of Mozzie's Pest: `source` `Pest`, `by` the Mozzie of the other team), `hacking` (Brava's drone takes a gadget), `losing signal` (mostly Echo's Yokai), `signal lost`, `connecting` (a camera that is placed: Valkyrie's Black Eye, Zero's Argus), for example `drone destroyed` or `Black Eye connecting`; `object` is the drone or camera (of `technique/objects.csv`, or `CAM…` for a camera of the map) |
| `reinforcements.csv` | one row per wall or hatch that a defender reinforces (H-1906): `t` (start), `t_end`, `clock`, `player`, `on` (`wall` or `hatch`, deduced), `result` (`done`, `stopped`, or empty if the round ends first), `x`, `y`, `z`, `room`, `object`, `left` (the reinforcements left to the team after this one, as the game counts them: 10 at the start, one less at the start of each reinforcement, one more if it is stopped; empty if the count did not change at the start; H-1931) |
| `map_hazards.csv` | deduced (H-1907): the fire extinguishers and gas pipes of the map that go off: `t`, `t_end`, `clock`, `kind` (`fire_extinguisher`, `gas_pipe`), `player` (the one whose shot passes less than 0.5 m away; empty if none does), `x`, `y`, `z`, `room`, `players` (how many are concussed or burned by it) |
| `score_changes.csv` | each change of the game's scoreboard during the round: `t`, `clock`, `player`, `stat` (`score`, `kills`, `deaths`, `assists`, `plants`; for `plants`, `clock` is the value before the timer jumps to the defuser's), `value` (match total), `change` (H-1608, H-1609) |
| `spectating.csv` | who a dead player watches: `t`, `player`, `target` (empty = nobody) |
| `technique/objects.csv` | `t` and `t_end` (empty = still there), `object` (`O1`…, or `CAM1`… for a camera of the map), `type_id` (empty for a weapon charm, see [Privacy](#privacy)), `kind` (see below), `name` (from the catalogues of this project, else from the [public UID list](#names-from-the-public-uid-list) for weapons, gadgets and weapon attachments), `owner` (player it belongs to, the last one if it changed), `width` of a barricade in metres, `follows` and `dropped_by` (deduced, see below) |
| `technique/sounds.csv` | one row per noise. For one step or one impact the game starts several sounds at the same place and time: they are one row, unless their kind, surface or weapon differ. A sound with no position keeps its own row. `t`, `t_end` (end of the last of these sounds, empty = no end in the file), `sound_ids` (the ids known, separated by a space), `category`, `player` who makes it, `x`, `y`, `z`, `kind` (deduced: `step_walk_run`, `step_sprint`, `step_crouch` for footsteps, `crouch`, `stand_up`, `lean`, `lean_back` for a change of posture, `hurt` when he loses health; else empty. One row per step or change), `material` (the surface, as the game names it: `concrete`, `carpet`, `hardwoodfloor`, `bodyflesh`…: the floor for a footstep, what is hit for an impact, category 10; less sure for the other sounds), `weapon_family` (the weapon in hand of the player who makes the sound: `rifle`, `smg`, `lmg`, `handgun` or `shotgun`; see below). Both are empty when the game does not write them with the sound, which is the case for shots (H-1902). `layers`: number of sounds in the row. `range_m`: the distance in metres at which the game stops playing the sound, as the game writes it for about 2 % of the sounds (the largest of the row); not checked against what players hear (H-1932) |
| `technique/object_states.csv` | `t`, `object`, `state`, `placed`, `x`, `y`, `z`, `yaw`. `state`: `world`, `attached` (carried or stuck to something), `reserve` (not in play) or `broken` (barricade removed, or camera of the map destroyed). `placed`: `true` when the object is put down or active. `yaw` is the direction of the width of a wall or barricade |
| `technique/owners.csv` | `t`, `object`, `player`: one row for the first owner seen and one per change (capture) |
| `shots.csv` | one row per bullet (one per shell for a shotgun), at its first trace (H-1910): `t`, `player`, `weapon_object`, start `x`, `y`, `z` and end `end_x`, `end_y`, `end_z` of the line of fire, unit direction `dir_x`, `dir_y`, `dir_z`, `range` (metres from the start to the end), `weapon_id`, `weapon` and `slot` of the weapon, from the loadout of the player who holds it (H-1635). A shot of Buck's Skeleton Key or of Nomad's Airjab Launcher has the rifle as `weapon_object`, the name of the gadget and the slot `primary_gadget` (H-1914). A Shock Drone, an Evil Eye and the other gadgets that shoot also have rows, with their owner as `player` and no `slot` (H-1919). The launchers held in hand (Ash, Zofia, Capitão…) have none. A very fast weapon can miss some bullets, with no trace in the file (3 % for the SMG-11): `rounds_fired` of `weapons.csv` is then the better count |
| `weapons.csv` | one row per weapon in hand: `weapon_object`, `player` who holds it, `slot` (`primary_weapon`, `secondary_weapon` or `gadget_weapon`), `weapon_id`, `weapon`, `rounds_fired` (one per round the weapon fires), `ammo_spent` (falls of the HUD count, as `bullets_fired` of the summary; Skopós has one row per body and per weapon, each with its own count), `fire_interval` (seconds between two rounds; for a weapon not fired in automatic mode, the shortest time the game allows between two shots), `rate_of_fire` (rounds per minute, only when `fire_mode` is `automatic`, else empty), `weapon_class_id` (raw code of the player block, meaning unknown, not one value per weapon) and `fire_mode` (`automatic`, `single`, or the code; the mode selected by the player, empty when it is not read), Y11S3 and later; attachment ids `sight_id`, `barrel_id`, `grip_id`, `underbarrel_id`, `magazine_id` with their name in the [public UID list](#names-from-the-public-uid-list) when it gives one of the right type (H-1631, H-1632, H-1637, H-1638). The skin, attachment finish and charm ids are only in `identity.json` (`weapon_cosmetics`), see [Privacy](#privacy) |
| `technique/weapon_states.csv` | `t`, `player`, `weapon_object`, `state` (`idle`, `firing`, `reloading`, `drawing`, `putting_away`, or empty for the other codes), `code` of the game. One row per change; the two firing codes that alternate shot after shot are one `firing` state (`code` 4) (H-1636) |
| `technique/holes.csv` | `t`, `x`, `y`, `z`, direction `dir_x`, `dir_y`, `dir_z`, `on` (`map`, `barricade` or `reinforcement`), `object`, `source_id` of what made the hole, `panel` hit (`MAP1`…, only for `map`), `hit` (deduced, see `hits.csv`), `source`: name of `source_id` in the [public UID list](#names-from-the-public-uid-list), without its `DestructionInput_` prefix (`Shell_MidRadius_2m`, `Bullet_DMR`, `Falling`…), `player` who made the hole and `by`, the object that made it (a grenade, a charge, Ram's BU-GI; empty for a weapon or a blow), both read in the hole (probable, H-1666); empty when the source is not a player or an object, as for a fall; then the cut as the file gives it (H-1668): `type` (u32; its low 10 bits index a piece of decor attached to the hole, 4294967295: none), `scale` (0 to 1: falls in steps with the shooter's distance, H-1669; the file stores no hole size) and `flag` (0 or 1) |
| `technique/collapses.csv` | probable (H-1668): a part of a map panel, a barricade or a reinforcement that falls whole (a destruction group with the code 0xFE). `t`, `on`, `object`, `panel`, `x`, `y`, `z` (the object, or the panel for the map). For a barricade the first one is its break |
| `technique/hits.csv` | deduced: the holes of one shot, blow or blast. `hit` (`H1`…), `t`, centre `x`, `y`, `z`, direction `dir_x`, `dir_y`, `dir_z`, `surface` (`wall` or `floor`), `through` (`true` if it goes through), `cause`, `holes` (rows of `holes.csv`), `width` in metres along the wall (0 for one hole), `on`, `object`, `source` (as in `holes.csv`, for the hole that gives the cause), `player` (the first of its holes with a player) |
| `technique/panels.csv` | fixed parts of the map that have a hole or a state: `panel`, centre `x`, `y`, `z`, and `normal_x`, `normal_y`, `normal_z`, the direction through the wall. Two panels hit by the same blast, back to back, make a hole through the wall |
| `technique/map_states.csv` | `t`, `x`, `y`, `z`, `yaw`, `state`, `panel`: raw state of fixed parts of the map such as hatches (`32768` = intact) |
| `impacts.csv` | marks painted on surfaces: `t`, `x`, `y`, `z`, `target` (the player hit), `type_code` of the game, `kind` (H-1662: `bullet`, `blood`, `blood_trail`, empty for the other codes), `normal_x`, `normal_y`, `normal_z` of the surface and `surface` (`wall`, `floor` or `ceiling`, from the normal). The game sends some marks again: a mark can have several rows |
| `technique/effects.csv` | `t`, `t_end`, `effect` (`E1`…), `effect_id`, `kind` (`frag`, `stun`, `impact`, `smoke`, `fire`, `gas`, `swarm`, `laser`, `fire_extinguisher` and `gas_pipe` (deduced, H-1907), and from Y11S4 `e_heal`, `kona_heal`, `kona_protection` (H-1710, H-1712), or empty), `x`, `y`, `z`, `object` and `player` (deduced: the object that disappears where the effect starts, and its owner). `name`, `operator`, `operator_player` (H-1930): the name that the game gives to the effect, for grenades (`Frag Grenade`, `Stun Grenade`, `Smoke Grenade`, `Impact Grenade`, `Nitro Cell`), breaches (`Hard Breach Charge`, `X-KAIROS`, `Breaching Round`, `S.E.L.M.A. Aqua Breacher`) and abilities (`Active Defense System` of Jäger: an interception; `Entry Denial Device` of Kapkan, `Mag-NET` of Wamai, `Remote Gas Grenade` of Smoke, `Candela`, `Kiba Barrier`, `Kawan Hive`, `Signal Disruptor`, `Dread Mine`, `T.R.I.P. Connector`, `Pest`...), the operator, and the player of that operator in the round (empty for what anyone carries). A name that ends with `?` is not sure: the operator is in every round where the effect is seen, what it shows is not checked |
| `technique/effect_points.csv` | points of a cloud (gas, fire, swarm): `t`, `effect`, `x`, `y`, `z` |
| `pings.csv` | `t`, `player`, `kind` (`yellow`, `red` or `smart`), `x`, `y`, `z`, `target` (H-1663: the player a `red` mark is on; the mark follows him, one row per new position), `t_cleared` (when the game removes the mark on that player; empty for the other pings, which the game replaces without a record), `channel` (the team that sees the ping: `attack` or `defense`; for a `red` mark, which has no `player`, the team that marked), `target_object` (what a `smart` ping, and some `yellow` ones, points at: `Barbed Wire`, `Default Camera`, `Drone`, `Kiba Barrier`...; the game's number when it has no name) (H-1928). `kind` `scan` (H-1923): an object that Solis marks with her SPEC-IO: `player` is the Solis of the round (deduced), `t_cleared` when the mark is removed or moves (one row per place; a mark often lasts less than a second), `target_object` the kind of the object, and `object` (the last column, only for these rows) the object of `technique/objects.csv`, empty for an entity of the map |
| `posture.csv` | `t`, `player`, `stance`, `lean` (`-1` left, `0`, `1` right), `ads` (aims down sights), `gait`, `movement`, then two Y11S3 and Y11S4 columns (empty for other seasons): `ladder` (`mounting`, `climbing`, `still`, `sliding`; empty off a ladder, H-1304, H-1702) and `crawling` (while down: `true` crawling, `false` lying still; empty otherwise, H-1333). One row per change |
| `actions.csv` | Y11S3 and Y11S4 (Y11S4 probable): `t`, `player`, `action` (`throw`, `deploy`, `drone`, `ability`, `none`), `phase` (`take_out`, `hold`, `release`, `placing`, `put_away`, or the game's number), `item_id`, `item` (gadget or ability name, empty if not named yet; H-448, H-1640), then three Y11S3 and Y11S4 columns (empty for other seasons): `ability_ammo` (Zofia and Capitão: `primary` or `secondary`; empty before the first change in the round, H-1300), `ability_charge` (`true` for about 2.4 s after Blackbeard or Oryx uses a charge, H-1302), `tablet` (`true` for 0.5 s when Dokkaebi takes out her tablet, H-1301). One row per change. `action` `pickup` (Y11S3 and Y11S4, H-1929): the player picks up an object, his own gadget or drone most often; `item` says what (`Drone`, `Black Eye`, `Shock Wire`...; `Defuser` is picking up the defuser, or disabling it) |
| `watching.csv` | camera or drone a living player looks at: `t`, `player`, `object`, and `x`, `y`, `z` for a camera of the map. All empty = back to the character. `yaw`, `pitch` (H-1934): where he looks through it, in degrees, as in `positions.csv` (`yaw` 0 = +x, 90 = +y; `pitch` positive = up). A row at each change of object, and at each change of direction (the player turns the camera, or the drone turns), at most as many rows per second as `positions.csv`. Empty for Echo's Yokai and for a camera stuck on a floor that looks straight up (the direction does not match the pings there). Checked on the pings made through a camera, which go where the centre of the screen points: on 200 rounds not used to find it, median 0.8° for the cameras of the map (127 of 128 pings within 5°), 0.2° to 0.4° for Black Eye, Evil Eye, Bulletproof Camera and placed cameras, 5° for drones (92 of 111 within 15°: the camera is above the drone's position) |
| `inventory.csv` | `t`, `player`, `slot`, `count` (rounds in the weapon, or gadgets left), `reserve`, `max`. The game can give a weapon a new counter during the round (Skopós changes body, a player comes back after a disconnection): the count then jumps with no shot (H-1935) |
| `gauges.csv` | the gauges that the game shows for the abilities of a player (H-1922, H-1926): `t`, `player`, `gauge`, `percent` (0 to 100, in steps of 5, rounded down: 100 only when full). One row per change, from the first change in the round; a gauge that never moves, or that repeats another one, has no row. `gauge` is the name of the game: `cooldown`, `resource`, `refill`, `battery`, `deathmark`, `cooldown progress`, `scan cooldown`, `pre-tracking`; the hash of the property when the game's name is not known (`FD997976` Fenrir, `76A5F09A` Thatcher, `A06FEEB9` Solis, `A436B096` Deimos and Dokkaebi); `... (detail)` when the same gauge is shown again, with other values, on the panel of the ability; `target ...` for the enemy the ability aims at (Deimos, Dokkaebi). The cooldown of an observation tool is on its owner, named after the tool: `Shock Drone cooldown` (Twitch), `Yokai cooldown` (Echo), `drone cooldown` (Brava). What a gauge counts depends on the operator: `refill` fills up to the next gadget for Azami and Wamai, `deathmark` is Deimos's, `battery` Solid Snake's. Seen on 1 340 rounds: Amaru, Azami, Blackbeard, Blitz, Brava, Caveira, Clash, Deimos, Dokkaebi, Echo, Fenrir, Finka, Lesion, Lion, Maverick, Nøkk, Oryx, Rauora, Solid Snake, Solis, Thatcher, Twitch, Vigil, Wamai, Warden. The other operators have no gauge in the file: their gadgets are counts, in `inventory.csv` |
| `reloads.csv` | `t`, `t_end`, `player`, `slot`, `before` (rounds in the weapon before), `after` (highest count from the start to 0.5 s after the end), `magazine`, `refilled` (`after` reaches the magazine size), `weapon_id`, `weapon` (H-1634), `type` (H-1929: `empty`, the magazine was empty; `partial`, rounds were left; `shell`, shell by shell; empty when the file does not say: Y11S2, and some Y11S1 reloads) |
| `equipped.csv` | `t`, `player`, `slot` (`primary_weapon`, `secondary_weapon`, `gadget_launcher`, or empty for anything else), `slot_code` of the game |

The hit of `wounds.csv` and `kills.csv` is what the game keeps in the
animation of the player who is hit (Y11S1, Y11S2, Y11S3). `zone`: `1` and `17` head,
`2` to `7` arms, `8` upper torso, `9` lower torso, `10` pelvis, `11` and `12` thighs,
`13` and `14` lower legs, `15` and `16` feet; `region` names it. `side`: where the hit
comes from, seen from the player hit: `front`, `back`, `left`, `right`, or
`gadget_blast`. `damage_class`: `ar`, `smg`, `lmg`, `dmr`, `pistol`, `shotgun`,
`machine_pistol`, `explosive`, `melee` (a melee kill) or `other`.

An object in `objects.csv` exists in the game, but it is not always visible or used:
the game creates many of them in advance. Objects that are part of the map are left
out, except its cameras. The sounds are ids, not names.

`kind` of an object: `defuser`, `reinforcement`, `barricade`, `drone` (anything a player
drives), `camera` (can be watched), `character` (Iana's hologram, Skopós's second body),
`loot` (the gadgets an eliminated player leaves on the ground, which other players can pick
up), `phone` (ringing phone of Dokkaebi's call),
`thrown` (thrown or launched: grenades, and gadgets that fly before they stick), `gadget`
(placed), `weapon` (in hand), `dropped_weapon`, `held_item`, `map_camera`, or empty when
unknown. Some gadgets are two objects: the one that is thrown and the one that opens.
A `reinforcement` appears in `object_states.csv` as `world` when its owner starts to put it
up, about 0.5 m from them, and gets `placed` `true` when it is up: 4.0 to 4.4 s later for
96 % of the 6 432 of the 725 rounds tested (the game gives 4.5 s from the key press). One
that goes to `reserve` before `placed` was stopped (135).

The cameras of the map (`map_camera`, 7 to 10 per map) are all listed, watched or not.
Their label is the same for the same camera in every round of a map. Their row in
`object_states.csv` is `world` at the start, `broken` when destroyed, and `world` again if
the camera works again: we saw this for 20 cameras in 4 rounds, always with Dokkaebi in the
round and for several cameras at the same moment, but we do not know why. The free camera
of a spectator who records the match is left out.

`owner` comes from the player account in the updates of the object. It is empty for the
defuser, which changes hands, for dropped weapons and for objects the game never links to
a player. A drone captured by Mozzie belongs to Mozzie, and a gadget taken by Brava belongs
to Brava. `owners.csv` has the first owner and the time of the change. Most names are empty, because the public catalogs do not have them.

The tables from `object_states.csv` down are `probable`. They start from what the game
file says, but three things are deduced: the `player` of a shot is the one who holds the
weapon if he is less than 2.5 m from its start, else the nearest living player (H-1919),
or the owner of a gadget that shoots; the `kind` of an effect comes
from the events seen at the same time, and `broken` comes from the shape of the update:
a barricade is `broken` when it falls whole (a row of `technique/collapses.csv`), also when
the same update makes holes.
The game writes the trace of a bullet again at every frame, with the same direction, until
the next one: `shots.csv` keeps the first (H-1910). Two bullets fired between two updates
of the file have the same `t`. `-hz` also limits the rows of a moving object. Original damage of the map (first second) is left
out of `holes.csv` and `impacts.csv`. An object that was created attached to another
one has no row in `object_states.csv`, because its position is relative.

## Names from the public UID list

Many ids of the game are object UIDs. The export names some of them with the list
`uidToName.txt` of [ArtemisDevGroup/Chisel](https://github.com/ArtemisDevGroup/Chisel)
(MIT License, see [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md)), kept in
`format/uids.csv` (H-1100 to H-1104 in the [registry](../data/HYPOTHESES.md)). Named this
way: the loadout in `players.csv`, weapons, gadgets and weapon attachments in
`objects.name`, and the source of the holes (`holes.source`, `hits.source`). `round.json`
gives them the confidence `probable`. Where the list has an internal name, every file
writes the name the game shows instead (H-1641): `SHEET CHARGE` → `Breach Charge`,
`SECONDARY HARD BREACHER` → `Hard Breach Charge`, `EXTENDABLE SHIELD` → `Le Roc Shield`,
`NAV BOOST` → `Remah Dash`, `DP28` → `DP27`, `57 USG` → `5.7 USG`, `KULAKOV` →
`Shumikha Launcher`.

**One name per object.** A weapon, gadget or item has one name in the whole export,
the name the game shows with its writing (`Bearing 9`, `Volcán Canister`,
`S.E.L.M.A. Aqua Breacher`, `Mag-NET System`, `Nitro Cell`), whether the name comes
from the list (`BEARING 9`, `Selma`, `NITRO CELL (MUTE)`), from a catalogue of this
project (`Volcan Canister`, `Mag-NET`, `Surya Laser Gate`) or from the deduced names.
The table of the writings and their game name is `cmd/recexport/game_names.csv`; it
applies to the columns that name a weapon, a gadget or an item (`weapon`, `item`,
`gadget`, the loadout columns of `players.csv`, `objects.name`). Dokkaebi's ability keeps
its name by season (`Logic Bomb` until Y11S1, `Jegeo Payload` from Y11S2), as does Doc's.
The list is from 2024 and keeps only objects seen
in at least two matches: weapons and gadgets added later have no name. On 79 Y11S1 and
30 Y11S3 rounds, 50 to 60 % of the weapons and 35 to 41 % of the gadgets of the loadout
get a name, and 97 % of the holes.

## Deduced loadout names

The ids of the loadout that the list does not name are named from
`cmd/recexport/loadout_names.csv` (H-1510 to H-1512 in the [registry](../data/HYPOTHESES.md)).
These names were deduced from replays, not read from the game files: the
operator's loadout for the season, then a measure that separates the options
left. Weapons: the magazine and the total ammunition at the start of the round,
and the kill feed, which names the weapon of a kill. Gadgets: the action the
player uses, the count per loadout and the effect (smoke, stun, explosion…).
Primary gadgets: the operator's own ability. The `*_level` columns of
`players.csv` say how sure each name is. A few names depend on the season
(Dokkaebi's ability is Logic Bomb in Y11S1, Jegeo Payload from Y11S2).

With both sources, on 357 Y11S3 rounds that the deduction did not use: 99.8 % of
the primary weapons, 99.9 % of the secondary weapons, 99.3 % of the primary
gadgets and 98.6 % of the secondary gadgets of the loadout have a name (58.6 %,
49.8 %, 34.4 % and 40.7 % with the list alone). On 208 Y11S4 rounds, every loadout has
its four names, except one secondary gadget (H-1706); part of the new names were found
on these rounds.

## Deduced columns

These values are not in the game file. They are computed from the other tables by the
rules below, and `round.json` gives them the confidence `deduced`. They were measured
on 79 Y11S1 rounds and checked on 646 competition rounds of Y11S1, Y11S2 and Y11S3; on
another season they can be wrong, or empty.

- **`hits.csv` and `holes.hit`**: holes of the same cause less than 0.06 s, 1.2 m apart
  and on aligned faces make one hit. A hit goes `through` when two panels 0.14 to 0.5 m
  apart are hit together. A blast (grenade, charge) gives its centre on every panel it
  reaches: it goes through a wall when both faces (0.14 to 0.3 m apart) are reached,
  through a floor when both layers (0.3 to 0.45 m apart) are. On a barricade every hit
  goes through. Holes on a reinforcement made by a charge, a Black Mirror or a flash
  get no hit. Checked against the round-map viewer, which groups the holes in the game
  file, on the 75 rounds both read: 26 662 of its 26 759 hits found at the same
  place, with the same `through` for 26 660 and the same `cause` for 26 540 (before the
  names below).
- **`cause`** comes from `source_id`, matched on 11 rounds with shots, objects and
  players nearby: `bullet`, `shotgun`, `punch` (Aruni,
  Skopós: a punch breaks a wall), `vault` (a player jumping through a barricade), `sledgehammer`, `impact_grenade`, `frag_grenade`, `ash_charge`,
  `bu_gi` (Ram, 87 % on floors), `exothermic_charge`, `ks79` (Zofia), `black_mirror`, `explosive` (C4,
  Ratero), `blast` (flash grenade or Grzmot mine, no breach), `reinforcement`, `selma`
  (the cut of Ace's S.E.L.M.A., 0.53 m under it) and `selma_charge` (its charge, given at
  the S.E.L.M.A. itself, grouped like a blast). The names of the public UID list
  (`source`) agree with these families, except two that were wrong and are now fixed:
  `frame` was `Shotguns_Generic` and is written `shotgun` (on 79 Y11S1 rounds, 14 816
  of its 17 494 holes come with shotgun shells, 15 with bullets); `melee` was
  `VaultLarge` and is written `vault`. A source that is not in the list above gets its
  family from its name when the name says it plainly: `Bullet_…` `bullet` (BOSG, DP28),
  `Shell_…` `shotgun`, `Melee` `melee`, `Falling` `falling`, `Vault…` `vault`, `FragGrenade_…` `frag_grenade`, `BlowTorch` `blowtorch`
  (Maverick). The hits that keep an empty cause fell from 12–14 % to 2–3 % of the hits
  (79 Y11S1 rounds, 30 Y11S3 rounds); their `source` still names most of them
  (`SecondaryHardBreacher_Conical`, `Slicer`, `Reeling`…).
- **`effects.object` and `effects.player`**: for an effect of a known `kind`, the
  object that leaves the world from 1.5 s before to 2.5 s after the start of the
  effect, less than 2 m from it, and the owner of that object. If there are several,
  the nearest wins, an object with an owner first and Wamai's Mag-NET System last: it pulls a
  grenade or Grim's capsule to it, but the cause is the projectile. A grenade destroyed
  by Jäger's ADS makes no effect, so it is the source of none. On 79 Y11S1 rounds and
  646 rounds of competition (Y11S1 to Y11S3): gas 557 of 557 to Smoke, swarm 621 of
  623 to Grim, Volcan fires
  to Goyo, 12.8 s fires to Capitão, 6.8 s fires to Tachanka, and frag, stun, smoke and
  impact grenades to their thrower. The short fires (1.8 to 2 s) are the gas canisters
  of the map that burst: the object is the canister and `player` is empty (617 of 617
  start less than 1 m from one). For a `laser`, the object is the one burnt there, not
  the cause, and often there is none.
- **`health.cause` and `health.by`**: for a loss of health with no impact on the player
  0.3 s around. `by` is the player the damage comes from.
  - `gas`: a loss of exactly 15 less than 4 m from Smoke's gas (from its start to 0.5 s
    after its end), every 0.6 s in the gas.
  - `fire`: a loss of 12 or 14 less than 5 m from a fire, every 0.3 s in it (`by` empty
    for a gas canister of the map), or less than 4 m from a Dokkaebi phone that burst in
    the 5 s before.
  - `overheal`: a loss of 1 while the player is above normal health (Finka's boost),
    every second; `by` is empty.
  - `barbed_wire`: a loss of exactly 5 less than 2 m from a barbed wire on the ground,
    including the ids Clash and Sentry carry; `by` is its owner.
  - `phone`: a loss of exactly 40 less than 2 m from a phone of Dokkaebi's call that goes
    away 0.1 s before to 0.7 s after: not reset in 7 s, it bursts. `by` is Dokkaebi.
  - `laser`: a loss of exactly 20, the body (feet to 1.8 m above) less than 0.5 m from
    the line between two of Denari's T.R.I.P. Connectors, less than 12 m apart.
  - `razorbloom`: any other loss 0 to 0.5 s after one of Thorn's Razorblooms bursts,
    less than 6 m from it; `by` is its owner. The burst is the effect `375748522318`,
    0.2 m from the Razorbloom, which leaves the world 3 s later. The damage goes down
    with the distance: 20 at the edge, 3 to 4.6 m away.
  - `frag`: any other loss 0 to 0.2 s after a frag grenade bursts, less than 6 m from it.
  - `impact_grenade`: the same, 0 to 0.15 s after an impact grenade.
  - `bullet`: any other loss 0.3 s before to 0.05 s after a shot of the other side that
    ends less than 1 m from the body (feet to 1.6 m above); `by` is the shooter. The file
    gives no impact for these hits. The same test finds a shot for 74 % of the losses
    with an impact, and for 2 % of the losses that have another cause.
  - `nitro_cell`: any other loss 0.25 s before to 0.2 s after a thrown object of a
    defender that has no name in the catalogue goes away, less than 4.5 m from it: the C4
    (Nitro Cell) set off. Its id changes with the operator, and every owner of such a
    blast in the files is a defender who can carry the C4. `by` is its owner. A loss
    of all health is up to 3.3 m away.
  - `impact_grenade` also covers Zofia's KS79: any other loss 0.3 s before to 0.6 s after
    it goes away, less than 2.5 m from it.
  - `gu`: a loss of exactly 3 less than 1 m from one of Lesion's Gu mines (its bite).
  - `evil_eye`: a loss of exactly 5 less than 6 m from a camera of Maestro (its laser).
  - `shock_drone`: a loss of exactly 5 less than 3.5 m from one of Twitch's drones.
  - `airjab`: a loss of exactly 5 0.3 s before to 0.6 s after one of Nomad's Airjabs goes
    off, less than 4 m from it.
  - `trax`: a loss of exactly 15 less than 2 m from a thrown object of Gridlock (her Trax
    Stingers).
  - `surya_gate`: a loss of exactly 30 less than 1.5 m from one of Aruni's gates.
  - `oryx_dash`: a loss of exactly 5 of Oryx himself, his dash through a soft wall.
  - `fire` also covers the flames of Noor's lances: a loss of 12 or 14 less than 3 m
    from a thrown object of Noor, in the 10 s after it lands.
  - `bullet`, as a last test: any other loss 0.3 s before to 0.05 s after a shot of the
    other side whose line, from its start to its end, passes less than 0.5 m from the
    body. The shot went through the player, and its end is further. This test finds such
    a shot for 47 of the 3 042 losses that have a cause other than `bullet`.

  For these gadgets, the object must belong to the other side.

  On the 725 rounds, 4 883 of the 5 466 losses without impact get a cause: 183 gas (177
  on the other side than Smoke), 520 fire, 1 430 overheal, 263 barbed_wire, 72 phone (of
  132 losses of 40, all in Y11S2 and Y11S3: Dokkaebi's call did no damage before), 20
  laser, 133 razorbloom (132 on attackers), 60 frag, 97 impact_grenade, 1 815 bullet
  (813 of them by the line of the shot), 227 nitro_cell (the same test finds a charge for
  4 of the 2 432 losses that are bullet or overheal), 21 evil_eye, 11 shock_drone,
  11 trax, 8 oryx_dash, 4 airjab, 4 gu, 3 surya_gate. Fire takes 12 per tick, then 14 from the Y11S3 mid-season update:
  the files show 14 only in Y11S3. Still not explained: 139 losses of exactly 5 (not
  Smoke's gas, always 15 in the files; not a fall, as none of 9 200 drops of more than
  1.5 m is followed by a loss; not Clash, whose shield does no damage since Y10S2), and
  42 losses of 12 away from any fire. No loss is given to Kapkan's traps: no Entry Denial
  Device is near the player when one of 60 or 62 happens, and most of these (32 of 40)
  are shots of a rifle that takes 60 a bullet.

  For a gain of health:
  - `revive`: the first row after a down; `by` is the nearest living teammate less than
    2 m away (0.7 m in the middle), or else Finka, who can revive from afar. The
    `revive` event gives no reviver.
  - `finka`: Finka's boost, a gain of more than 1 on two players or more of her side less
    than 0.1 s apart, or a gain of 20 of Finka alone.
  - `kona`: a pulse of 20 (19 to 22 with the gains of 1 already running, in one row or
    split over 0.15 s) less than 2.5 m from a Kóna Station, then the gains of 1 that
    follow every 0.3 s.
  - `body_swap`: Skopós takes her other body, which has its own health. This is not a
    heal, and it is not in `heals.csv` (H-1714).
  - `doc`: a gain up to `max_health` + 20 that is none of these, with Doc in the side
    (his stim before Y11S4). From Y11S4, his E-HEAL Monitor heals slowly and from afar:
    every gain in his side while its effect (`e_heal` in `technique/effects.csv`) lasts
    (H-1710). A revive that gives 100 health at once, instead of 20 or 30, is his Healing
    Patch, and `by` is Doc (H-1711).

  On the 725 rounds, 693 of the 724 gains get a cause: 54 revive, 128 finka, 509 kona,
  2 doc. Near a fire, a barbed wire or a phone, the
  losses of other amounts are rare (1 to 4 %).
- **`objects.follows`**: Ace's S.E.L.M.A. opens the wall once, goes down and opens it a
  second time; a player can go through only after the second opening. Each step is a new
  object (`type_id` 388352500293): the next one has the same owner, the same place
  within 0.1 m, is 0.45 to 0.6 m lower, comes 3 to 4.5 s later, and gives the one it
  follows. A S.E.L.M.A. that nothing follows stopped after one opening at most (for example
  because it was destroyed). On the 725 rounds: 368 went down, 116 did not.
- **`objects.dropped_by`**: for the gadgets left on the ground (`loot`), the player whose
  `death` is less than 1 s from the moment they appear, less than 0.5 m from them. On
  the 725 rounds: 1 335 of the 1 345 that reach the ground appear at a death, 0.10 m
  from the player; `dropped_by` is the `owner` each time the file gives one (778), and
  it is found for 549 that have no `owner`.
- **`objects.end_cause` and `objects.ended_by`**: for a gadget or a camera that goes away
  while on the ground (its last end): `shot` when a shot ends less than 0.6 m from it,
  0.6 s before to 0.05 s after (`ended_by` is the shooter, of either side: Goyo's team
  sets off its own Volcan by shooting it); the `kind` of an effect less than 4 m from it,
  0.6 s before to 0.1 s after (`frag`, `impact`, ..., `ended_by` is the player of the
  effect); `picked_up` when it goes back to `reserve` with its owner less than 2 m away.
  On the 725 rounds, of the 1 458 defender gadgets that go away: 542 shot (339 by an
  attacker), 124 by an explosion (115 frag), 12 picked up. A gadget of the attackers
  mostly goes away when it is used (a charge set off) and gets no cause; the cameras of
  the defenders get none either.
- **`plant_started` and `disable_started`** when the file has no plant start (Y11S1, Y11S2):
  the player of the right side, alive and less than 2 m from the defuser at the end,
  whose hand became empty (`slot_code` 0) 6 to 8 s before. Every plant and disabling
  gets a start on 79 Y11S1 rounds and on the Y11S1 and Y11S2 competition rounds tested
  (66 plants, 21 disablings). On 82 Y11S3 plants, where the file gives the start, the
  same rule finds the same player, 0.03 s before to 0.15 s after the time read.
- **`room`**, `player_room` and `target_room` from Y11S3 on (H-1904): the files no longer
  name the rooms, so the room comes from the position, with a table of 1 m cells (0.5 m
  near the limits) learned on 534 Y11S1 and Y11S2 rounds. 10 maps: Bank, Border, Chalet,
  Club House, Consulate, Fortress, Kafe Dostoyevsky, Lair, Nighthaven Labs (Y10 versions)
  and Oregon. On 129 Y11S2 rounds that a first table had not seen, 98.2 % of the positions
  and 98.5 % of the rooms at a kill are the ones the game gives (3.6 % for the room of
  another player). The errors are near the doors and the limits between two rooms. Oregon
  and Consulate, with fewer rounds, are at 96.4 % and 97.0 %. Y11S3 and Y11S4 have no name
  to compare with: there, 45 of 50 plants are in a room of the site, and 4 of the 5 others
  are in the Mask Room of Lair, where the game also puts some plants of that site.
  A place more than about 2 m from every place seen in Y11S1 and Y11S2 has no room.
- **`sounds.kind`**: 3 footstep sounds. On the Y11S1 to Y11S3 competition rounds, 88
  to 92 % of `step_walk_run`, 89 to 96 % of `step_sprint` and 75 to 76 % of
  `step_crouch` come while `posture.csv` gives that gait (19 to 37 % with the same
  test 15 s later).
  `crouch`, `stand_up`, `lean`, `lean_back` and `hurt` come within 0.3 s of the change
  in `posture.csv` or `health.csv` in 98 to 99.8 % of the cases (0.3 to 11 % 15 s later).
  About 4 losses of health out of 10 have no `hurt` sound.
- The `player` of a shot and the `kind` of an effect are deduced too (see above).

`material` and `weapon_family` of `sounds.csv` are read in the file, not deduced. On 663
rounds of Y11S1 to Y11S4, the material of a footstep is the expected one in 98 % of the
cases away from the limit between two floors, and the one of an impact in 92 to 94 %
(24 to 33 % with another sound). `weapon_family` is the game's own sorting: `lmg` also
covers marksman rifles such as the SR-25, the C75 Auto is a `rifle`, and the SMG-12 is a
`handgun` in Y11S1.

- **Who blinds, concusses or burns a player** (`source`, `object` and `by` of
  `player_effects.csv`, H-1908). Found from what starts or ends near the player at the same
  moment: a grenade, a Candela, Ela's mine, the gas or the fire of an operator. For Blitz, it
  is the only Blitz of the other team, less than 8 m away. For Dokkaebi's phones, it is the
  only Dokkaebi of the round. The rules were written on 663 rounds, then tested on 486 other
  rounds of Y11S2 and Y11S3: the source fits the duration set by the game for 250 concussions
  out of 251 (9 s Ela, 7 s Zofia, 10 s Echo, 5 s extinguisher), and 47 burns and 2 blinded
  players, out of the 889 other effects, have no source. Wrong authors are
  possible when two gadgets of the same kind go off at the same moment.
- **Fire extinguishers and gas pipes** (`map_hazards.csv`, H-1907). These two effects always
  start at the same places of a map. The names come from what they do (an extinguisher
  concusses for 5 s, a pipe burns), not from the file.

## Rebuild a round from these files

Everything is in metres and seconds, with `z` up, so you can draw a round from scratch.

1. Read `round.json` for the map, the phases and the winner, and read its `warnings`.
2. Read `players.csv` for the team, side and operator of each `P1`…`P10`.
3. For each player, take the rows of `positions.csv` in order of `t`. Between two rows,
   keep the last position: no row means the player did not move. Stop at the `death`.
4. Draw `events.csv` (kills, downs, revives, defuser) and `health.csv` at their `t`.
5. Add the objects: `technique/objects.csv` says what they are, `technique/object_states.csv` where they are.
   Link them with `object`.
6. Add what you need: `shots.csv`, `pings.csv`, `inventory.csv`, `watching.csv`, and in
   `technique/`: `holes.csv` and `panels.csv`, `effects.csv`, `sounds.csv`.

You must bring the map: the files have no floor plan, no walls and no floors, only the
name of the map, positions and, in Y11S1 and Y11S2, the name of the room of each player
(`recexport` deduces it for the later seasons, on 10 maps). Line up your own plan with a few known
positions. The bomb site is in `round.json` (`site`), as the game names its two rooms.

## Report a bug

The data can be wrong in places: please tell us, so it can be fixed.
[Open an issue](https://github.com/SorrowXXX/r6-rec-reverse/issues/new) for example for:

- a wrong or missing name (weapon, gadget, operator, map);
- a wrong distance, position or direction;
- an event, an object or an owner that is missing, or at the wrong time;
- a file that is skipped or a command that fails.

Please give the season and the map (`round.json`), the file and the line, and what you
saw in the game at that time. If you know the right name of an id, tell us too.
**Do not post a `.rec` file, `identity.json` or a player name.** Write `P3`, not the name.

## Privacy

By default, the files contain no player name, account id, team name, date or source
file name. With `-with-identity`, each round folder also gets `identity.json`: the
name, account id and profile id of `P1`…, the team names, the date, the match id and
who recorded the replay, and the skin, attachment finish and charm of each weapon
(`weapon_cosmetics`: `weapon_object` of `weapons.csv`, `player`, `weapon_id`,
`skin_id`, `attachment_skin_id`, `charm_id`). The look of a player's weapons is
almost always a combination of his own and stays the same from match to match, so
it would let anyone follow a player across matches: it is never in the CSV files. A
weapon charm is also an object of its own in `technique/objects.csv`; its `type_id` is
left empty there.
The other files do not change. This is personal data of every player: keep it for
yourself, and delete these files before you share.

The terminal does show file names, which contain the date, so be careful when you
share a screenshot. Someone who was in the match can still recognise it from the
map, the score and the operators.

## Limits

- The export was checked the most on Y11S1 (79 rounds). For another season you get a
  warning, and data can be missing. Old files without a time table are skipped.
- The last check of the tables against each other covers 1 340 rounds (Y11S1 to Y11S4):
  every kill has its death, its killer and its weapon, and kills, deaths and scores match
  the game's scoreboard for all the players.
- Y11S3 was tested on 38 competition rounds (6 matches, 6 maps) and on 47 rounds of
  custom games (some are the same): all the files give 10 players with positions. It
  stays `probable`, because `confirmed` is kept for Y11S1. Ranked Y11S3 matches were
  not tested.
- Quick test on 3 rounds each: Y10S4 gives kills, deaths, bans and positions. Y10S1
  gives kills and deaths, but no positions and no bans.
- Y11S4 was tested on 289 rounds (40 matches), ranked and custom games recorded by players,
  with two game builds: the one of the season start and the one of 15 December (Y11S4.1,
  64 rounds). Every round is exported. It stays `probable`, because
  `confirmed` is kept for Y11S1.
- A file that cannot be read is skipped with a message, and the others continue.
- The files of Y11S1 do not say who downs a player and who revives: the `player` of these
  events is empty, and `downs.csv` and `heals.csv` deduce them. From Y11S2 on the file says
  it, except for 1 down in 18. `plant_started` is in the files from Y11S3 only: before, it
  is deduced, and `disable_started` always is (see above).
- A round can be cancelled (a player leaves at the start): no winner, no deaths, and
  `win_condition` is `null` (H-1917).
- A `revive` is a player who was down and is alive again. It is always `probable`.
  We found 7 in 79 Y11S1 rounds and 3 in 79 Y11S3 rounds. The 3 Y11S3 ones are also
  in the game's own event list, and the reviver stands less than 1 m away. Finka's
  ability also gives a `revive`, from a distance: seen once in Y11S1, the player got
  up with 30 health instead of 20.
- A `plant_started` without `planted` is a plant that was not finished.
- Which team made a ban is not exported.
- A kill and the matching death are two separate events. Their times can differ by
  some hundredths of a second.
- A player who kills themself appears as `player` and `target` of the same `kill`. It
  does not count in the `kills` of the summary `players.csv`, but it is a row of `kills.csv`
  and counts in the `kills` of `rounds.csv`.
- A player who leaves can get a `death` without a `kill`. It is marked `probable`.
- Sometimes a player is missing from the file header. Their team, side and
  operator are then empty.
- Map names are the names of `format/catalogs.go`, for example `BorderY10`.
- Not exported: the names of most sounds, and the size of holes (the file has none).
- 79 rounds give about 140 to 170 MB of CSV and JSON files, a third of it in `sounds.csv`.
