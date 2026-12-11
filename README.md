# r6-rec-reverse

**What is inside a Rainbow Six Siege replay file (`.rec`), and how to read it.**

When you save a match replay, the game writes one `.rec` file per round. Ubisoft
does not document that format. This project works it out, and shares what it finds.

It is not a replay viewer and it does not compute statistics. It is the
groundwork that such tools can build on (for example
[wnc-replay/replay-tool](https://github.com/wnc-replay/replay-tool)).

## Where we are

- We can split **the whole file** into its parts. No zone is unreadable any more.
- We know for sure what about **23 %** of the data means, and we have a good idea
  for another **26 %**.
- For the remaining **51 %**, we know how it is cut up, but not yet what it is for.

Measured on 79 rounds of Y11S1. On 144 rounds of Y11S3, the same figures are 25 %,
27 % and 48 %. The detailed numbers are in [docs/STATUS.md](docs/STATUS.md).

## News

- **11 December 2026: recexport v0.2.0.** The export is easier to read,
  and some names change, so a script written for v0.1 needs these changes:
  - the top of the output folder has tables of every round (`rounds.csv`,
    `players.csv`, `kills.csv`, `damage.csv`, `trades.csv`), `all-rounds.xlsx` and
    `README.txt`;
  - a match folder has the name of its map: `match-01-oregon/round-03/`;
  - the raw tables of the map and of the objects (`objects`, `object_states`,
    `owners`, `effects`, `effect_points`, `sounds`, `holes`, `hits`, `panels`,
    `map_states`) are in the sub-folder `technique/` of each round;
  - `events.csv`: new columns `clock` and `detail`. `player` is always who acts and
    `target` always a player: a `death` and a `spotted` player are now in `target`,
    the phase (`prep`…) and the defuser state (`planted`…) in `detail`;
  - `impacts.csv`: `player_hit` is now `target`;
  - `damage.csv` and `trades.csv` get `clock`;
  - `round.json` starts with `format_version` (`"0.2"`);
  - the sheets of `round.xlsx` come in order of use: `events`, `players`, `damage`…
  - new data: bomb site, win condition, scoreboard, attackers' spawn, `spotted`,
    `player_left`, `objective_located`, `damage.csv`, `trades.csv`, kill distance,
    place of the plant, bullets fired and hits per player.
- **9 December 2026**
  - `recdump` no longer stops on replays from before Y10: when the usual reading
    fails, it lists the channels of the file and still reads every entity entry
    (contributed by nezumi0627).
  - The findings on the older seasons (Y6S1 file, Y8S1 effects, Y9S2 timeline,
    pre-Y10 entity entries) are now in the register,
    [data/HYPOTHESES.md](data/HYPOTHESES.md), H-480 to H-485, as `probable`.
- **8 December 2026**
  - `recexport.exe` for Windows: drag your `MatchReplay` folder onto it, nothing
    to install. See [Export your replays](#export-your-replays).
  - Each round now also gets a `round.xlsx` file, one sheet per table.
  - The fixed cameras of the map are exported.
  - Releases are built by GitHub from the public code and can be checked
    ([Is it safe?](#is-it-safe)). Latest:
    [v0.1.1](https://github.com/SorrowXXX/r6-rec-reverse/releases/latest).
- **5 December 2026**: 13 pull requests merged, 11 of them from contributors
  (zaesho, nezumi0627, tutlouise). Y6S1 replays open, Y8S1 and Y9S2 layouts are read,
  bullet rays come from the weapon, Y11S4 player actions and 49 gadget names are
  read, and full player trajectories are available. On Y11S1, the part known for
  sure went from 19.4 % to 22.9 %.
- **3 December 2026**: the `recexport` command (anonymous JSON and CSV). Everything
  re-tested on 191 Y11S3 rounds; what a player is doing (item in hand, reload,
  rope, plant, revive…) is read on Y11S3.
- **2 December 2026**: the repository is public.

## What you can get from a replay

### Confirmed

Re-tested on many rounds.

| Information | Details |
|---|---|
| Match | map, mode, date, game version, round number, score, team names |
| Players | name, team, operator, and which character on the map is theirs |
| Operator bans | for both teams |
| Round timer | preparation, action and end of round |
| Positions | where players, drones and objects are, and which way they face |
| Aim | where each player is looking |
| Feet | position of the feet and toes |
| Health | alive, overhealed, wounded, down, dead, and the moment of death |
| Kill feed | killer, victim, teams, headshot |
| Scoreboard | score, kills, assists, deaths |
| Objects | when and where something appears on the map |
| Spectating | which player someone is watching |
| Exact time | the second at which each thing happens |
| Defuser planted | who plants, when it starts and when it is finished (checked on Y11S3) |
| Item in hand | which gadget, ability or drone a player is handling (Y11S3 only; Y11S4 under Probable) |
| Reloading | when a player reloads (Y11S3 only; Y11S4 under Probable) |
| Throws | when a gadget is thrown or a drone launched (Y11S3 only; Y11S4 under Probable) |
| On a drone or camera | when a player looks through one; some cases are missed (Y11S3 only; Y11S4 under Probable) |

### Probable

It reads well and the values make sense, but the meaning still has to be
validated independently.

| Information | Details |
|---|---|
| Revives | who revives whom, and when (16 cases seen so far, all consistent) |
| Actions in Y11S4 | item in hand and its name, throws, deploys, abilities, reloads, drone or camera view (11 rounds, 3 matches, one recorder) |
| Posture | standing, crouched, prone, on a rope, down |
| Movement | speed, direction, walking or sprinting, leaning, aiming down sights |
| Shots | where they start, their direction and their range |
| Ammo | ammo left, reloads |
| Reload type | empty magazine, rounds left, shell by shell (Y11S3 and Y11S4) |
| Rappel | on the rope, moving or still, and since when (Y11S3 and Y11S4) |
| Weapon in hand | putting away, drawing, shots, class and fire mode (Y11S3 and Y11S4) |
| Equipment | weapon attachments and skins |
| Gadgets | which gadget and where (30 types seen so far) |
| Reinforcements and barricades | where they are placed |
| Destruction | holes in walls |
| Pings | position and type |
| Bullet impacts | position and surface |
| Sounds | start, position and category |
| Visual effects | when, and often where |
| Defuser disabled | who disables it, and when |
| Hits & damage | incoming hit side (front/back/left/right/blast), weapon damage class, and hit region (head, torso, pelvis, arms, legs) |
| Reinforcing | when a player is reinforcing a wall or hatch (`IsReinforcing`) |

### Not yet

- Most of what is stored about players besides the list above (weapon block fields are mapped on Y11S4, but several D-group fields remain framed-only).
- What most operator abilities do, in detail (a first set of operator-specific words in the player block has been isolated on Y11S4).
- Exact bone-level hit zones beyond head vs torso vs arms/legs.

### Which seasons?

| Season | State |
|---|---|
| Y11S1 | measured here, on 79 rounds |
| Y11S3 | measured here, on 191 rounds recorded by a spectator |
| Y11S4 | reported by a contributor on 49 rounds from 7 matches, not re-checked by the maintainer |
| Y6S1 | the file opens and its entity entries are cut up, reported by a contributor on 10 rounds; meaning not checked yet |
| Y8S1 to Y11S3 | reported by a contributor on 38 rounds, not re-checked by the maintainer |

## Good to know

- The `recexport` command writes the main information to files, see
  [Export your replays](#export-your-replays). The rest is read by separate Go
  functions, or described in the documentation.
- What a player is doing (item, reload, rope, revive…) is read by
  `format.DecodeY11S3PlayerActions` (Y11S3) and `format.DecodeY11S4PlayerActions`
  (Y11S4, probable). The item in hand and its phase are in the export
  (`actions.csv`).
- Player positions and aim are read by `format.PlayerSamples`. Full trajectories
  of players and drones (position, orientation, aim, posture, death, last hit)
  are read by `format.PlayerMovement` and `format.EntityMovement`.
- The names of weapons and gadgets come from contributed tables that have not
  been checked independently yet (spot-checked on 11 Y11S4 rounds: 47/47
  operators and 35/35 timeline weapons).

## Export your replays

`recexport` reads a folder of `.rec` files and writes files you can open in a
spreadsheet or load in a script.

### Without installing anything (Windows)

1. Download `recexport-windows-amd64.zip` from the
   [latest release](https://github.com/SorrowXXX/r6-rec-reverse/releases/latest) and unzip it.
2. Find your replays: the `MatchReplay` folder in the game folder, for example
   `C:\Program Files (x86)\Ubisoft\Ubisoft Game Launcher\games\Tom Clancy's Rainbow Six Siege\MatchReplay`,
   or `…\steamapps\common\Tom Clancy's Rainbow Six Siege\MatchReplay` with Steam.
3. Drag the `MatchReplay` folder (or one match folder) onto `recexport.exe`.
4. The result is written next to it, in `MatchReplay-export`, or in your
   `Documents` folder when the game folder cannot be written (the window says where).
   Open `round.xlsx` in each round folder with Excel, LibreOffice or Google Sheets:
   one sheet per table.

Windows may show "Windows protected your PC", because the program is not signed
with a paid certificate. Click "More info", then "Run anyway", only if you
downloaded it from the release page above. See [Is it safe?](#is-it-safe).

Binaries for macOS and Linux are in the same release.

### Is it safe?

- **It only reads.** It opens your `.rec` files read-only and writes one new folder.
  It never changes or deletes a replay and never needs administrator rights.
- **It does not connect to the internet.** The program does not contain Go's network
  code at all. Check it with `go list -deps ./cmd/recexport`: there is no `net` package.
- **It is built by GitHub, not on someone's PC.** The release files are built from
  the public source by [a workflow](.github/workflows/release.yml) you can read, and
  each one has a signed record of the commit it was built from. To check a file:
  `gh attestation verify recexport.exe --repo SorrowXXX/r6-rec-reverse`
- **You can rebuild it and compare.** `scripts/build-release.sh` with the Go version
  named in the release notes gives files with the same SHA-256 as `SHA256SUMS.txt`.
  On Windows, `certutil -hashfile recexport.exe SHA256` prints the hash of yours.
- **It writes no player name** unless you ask for it with `-with-identity`
  (see [Privacy](#privacy)).

Only download it from this repository. A copy sent by someone else is not this program.

### With Go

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
| `-no-xlsx` | write no `round.xlsx` and no `all-rounds.xlsx`, only the CSV and JSON files: about 30 % faster, for scripts |

**Start with the tables at the top of the output folder.** They gather every
round of the export, one row per item, with the columns `match` and `round`; open
`all-rounds.xlsx` in Excel or Google Sheets for all five at once. `README.txt`
explains them in a few lines.

| File | One row per | Columns |
|---|---|---|
| `rounds.csv` | round | `match`, `round`, `folder` (the round folder), `season`, `map`, `mode`, `match_type`, `site`, `attack_team`, `winner_team`, `winner_side`, `win_condition`, `score_team0`, `score_team1` (after the round), `action_seconds` (length of the action phase), `kills`, `planted`, `plant_t`, `plant_clock` and `plant_x`, `plant_y`, `plant_z`: when and where the defuser was planted (where it was put down, H-1509) |
| `players.csv` | player and round | `match`, `round`, `player`, `team`, `side`, `operator`, `spawn`, `kills` and `headshots` (kill feed), `deaths`, `downs` (players he downed), `bullets_fired` (rounds that left his weapons, deduced, H-1508), `hits` (rows of `damage.csv` where he is the shooter), `damage_dealt` and `damage_taken` (from `damage.csv`), `trades` (kills back he made), `traded` (his death was traded), `round_score`, `round_kills`, `round_deaths`, `round_assists` (the game's scoreboard), `primary_weapon`, `secondary_weapon` |
| `kills.csv` | kill | `match`, `round`, `t`, `clock` (timer on screen), `player` and `player_operator` (killer), `target` and `target_operator`, `weapon`, `headshot`, `confidence`, `distance` in metres between the two players, and their positions `player_x`, `player_y`, `player_z`, `target_x`, `target_y`, `target_z` (last row of `positions.csv` at or before `t`; empty if unknown) |
| `damage.csv` | hit | `match`, `round`, `t`, `clock`, then the columns of the round's `damage.csv` |
| `trades.csv` | trade | `match`, `round`, `t`, `clock`, then the columns of the round's `trades.csv` |

A label such as `P1` is the same player for a whole match only: `P1` of match 1 is
not `P1` of match 2.

**`round.xlsx`**: every table below in one workbook, one sheet per CSV file, with
the same rows. Use it in Excel: a CSV file uses a comma, and Excel set to a region
that writes `0,5` (most of Europe) puts each row of a CSV in one cell. Numbers are
numbers and `true`/`false` are booleans; a number with more than 15 digits stays
text, because Excel would round it. A sheet holds at most 1 048 575 rows: a longer
table is cut in `round.xlsx` only, with a warning.

**`round.json`**: `format_version` (`"0.2"`: it changes when a file, a column or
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
  condition is `unknown`. `null` for another mode.

**`players.csv`**

| Column | Content |
|---|---|
| `player` | `P1` to `P10`, the same player during the whole match (`P11` and more for substitutes). It starts again at `P1` in each match |
| `team` | `0` or `1` |
| `side` | `attack` or `defense` |
| `operator` | operator name |
| `portrait_id` | id of the operator portrait |
| `primary_weapon_id`, `secondary_weapon_id`, `primary_gadget_id`, `secondary_gadget_id` | loadout, as ids of the game. These ids are not the same as `weapon_id`. The primary gadget is the operator's own ability, the secondary one is a choice. Sentry and Striker have no ability: they choose two different secondary gadgets |
| `primary_weapon`, `secondary_weapon`, `primary_gadget`, `secondary_gadget` | the same loadout, named from the [public UID list](#names-from-the-public-uid-list). These are the game's own names, so a gadget can differ from the shop name (`SHEET CHARGE` is the breach charge, `SECONDARY HARD BREACHER` the hard breach charge). Empty when the id is not in the list |
| `score`, `kills`, `deaths`, `assists` | the game's scoreboard: totals of the match at the end of the round (H-1501). Empty when the file does not link the player to the scoreboard |
| `round_score`, `round_kills`, `round_deaths`, `round_assists` | what this round added to the scoreboard. It is the game's count, so `round_kills` can differ from the kills of `events.csv`, which follow the kill feed: since Y6S3 the game gives the kill of a downed player to the one who downed him, and the kill feed shows the one who finished him |
| `spawn` | attackers only: the spawn point chosen at the start of the action phase, as the game names it (`Helipad`…) (H-1505). Empty for the defense: it defends the bomb site of `round.json` |

**`positions.csv`**

| Column | Content |
|---|---|
| `t` | seconds since the start of the recording |
| `player` | `P1`… |
| `x`, `y`, `z` | position in metres, `z` is up |
| `yaw` | where the player looks, in degrees: 0 = +x, 90 = +y |
| `pitch` | in degrees, positive = up |

A row is written only when the game writes something new for this player. No
row means no change. The last position and the last aim known are repeated.

**`events.csv`**

| Column | Content |
|---|---|
| `t` | seconds since the start of the recording |
| `clock` | the timer shown on screen at `t`, as `m:ss`. Empty before the first value |
| `type` | `kill`, `dbno` (down), `revive`, `death`, `phase`, `defuser`, `spotted`, `player_left` or `objective_located` |
| `player` | who acts: the killer, the player who downed someone (`dbno`), the player who revives a teammate (`revive`), the planter (`defuser`), the player who leaves the match (`player_left`, H-1503). Empty if unknown, and for `death`, `spotted`, `phase` and `objective_located` (the attackers found the bomb site, H-1504) |
| `target` | always a player: the victim of a `kill` or `dbno`; the player who gets up for a `revive`; the player who dies (`death`) or who is spotted by the other team (`spotted`, H-1503) |
| `detail` | `prep`, `action` or `end` for a `phase`; `plant_started`, `planted`, `disable_started`, `disabled` (the defense won) or `stopped` (winner unknown) for `defuser` |
| `weapon` | for a `kill`, empty if the weapon is unknown |
| `weapon_id` | id of the weapon of a `kill`, also when it has no name |
| `headshot` | `true` or `false`, for a `kill` |
| `confidence` | `confirmed`, `probable` or `deduced` |

`confirmed` means that the [registry](data/HYPOTHESES.md) validates it **and** the
replay is from Y11S1. `deduced` means that the value is not in the file: it is
computed from other columns by a rule (see [Deduced columns](#deduced-columns)).
Everything else is `probable`. In `events.csv` it is about
the type, the players and the headshot. `t` and `weapon` are always `probable`. A
kill is `confirmed` when the kill feed shows the same killer, victim and headshot.

**Other files**

| File | Content |
|---|---|
| `health.csv` | `t`, `player`, `health`, `max_health`, `state` (`alive`, `overheal`, `wounded`, `dbno`, `dead`). From the start of the action phase, one row per change. `overheal` was seen with Finka and with Thunderbird's Kona Station. Rook's armour adds 25 to `max_health`. `cause` and `by` are deduced (see below) |
| `timer.csv` | `t` and the timer shown on screen, in seconds |
| `damage.csv` | deduced (H-1506): who hit whom. `t`, `clock`, `player` (the shooter), `target`, `damage` (health lost), `health` (health left), `x`, `y`, `z` of the impact. A loss of health with no other cause is linked to an impact on that player less than 0.15 s away, and the impact to a shot of another player whose line of fire passes less than 0.5 m from it. Losses with no such shot (explosions, gadgets, falls) are left out |
| `trades.csv` | deduced (H-1507): a kill back less than 5 s after a teammate's death. `t` of the trade kill, `clock`, `player` (who trades), `target` (the killer, killed back), `traded` (the teammate killed first), `delay` in seconds |
| `spectating.csv` | who a dead player watches: `t`, `player`, `target` (empty = nobody) |
| `technique/objects.csv` | `t` and `t_end` (empty = still there), `object` (`O1`…, or `CAM1`… for a camera of the map), `type_id`, `kind` (see below), `name` (from the catalogues of this project, else from the [public UID list](#names-from-the-public-uid-list) for weapons, gadgets and weapon attachments), `owner` (player it belongs to, the last one if it changed), `width` of a barricade in metres, `follows` and `dropped_by` (deduced, see below) |
| `technique/sounds.csv` | `t`, `t_end` (empty = no end in the file), `sound_id` (empty if unknown), `category`, `player` who makes it, `x`, `y`, `z`, `kind` (deduced: `step_walk_run`, `step_sprint`, `step_crouch` for footsteps, else empty) |
| `technique/object_states.csv` | `t`, `object`, `state`, `placed`, `x`, `y`, `z`, `yaw`. `state`: `world`, `attached` (carried or stuck to something), `reserve` (not in play) or `broken` (barricade removed, or camera of the map destroyed). `placed`: `true` when the object is put down or active. `yaw` is the direction of the width of a wall or barricade |
| `technique/owners.csv` | `t`, `object`, `player`: one row for the first owner seen and one per change (capture) |
| `shots.csv` | `t`, `player`, `weapon_object`, start `x`, `y`, `z` and end `end_x`, `end_y`, `end_z` of the line of fire |
| `technique/holes.csv` | `t`, `x`, `y`, `z`, direction `dir_x`, `dir_y`, `dir_z`, `on` (`map`, `barricade` or `reinforcement`), `object`, `source_id` of what made the hole, `panel` hit (`MAP1`…, only for `map`), `hit` (deduced, see `hits.csv`), `source`: name of `source_id` in the [public UID list](#names-from-the-public-uid-list), without its `DestructionInput_` prefix (`Shell_MidRadius_2m`, `Bullet_DMR`, `Falling`…) |
| `technique/hits.csv` | deduced: the holes of one shot, blow or blast. `hit` (`H1`…), `t`, centre `x`, `y`, `z`, direction `dir_x`, `dir_y`, `dir_z`, `surface` (`wall` or `floor`), `through` (`true` if it goes through), `cause`, `holes` (rows of `holes.csv`), `width` in metres along the wall (0 for one hole), `on`, `object`, `source` (as in `holes.csv`, for the hole that gives the cause) |
| `technique/panels.csv` | fixed parts of the map that have a hole or a state: `panel`, centre `x`, `y`, `z`, and `normal_x`, `normal_y`, `normal_z`, the direction through the wall. Two panels hit by the same blast, back to back, make a hole through the wall |
| `technique/map_states.csv` | `t`, `x`, `y`, `z`, `yaw`, `state`, `panel`: raw state of fixed parts of the map such as hatches (`32768` = intact) |
| `impacts.csv` | bullet and blast marks: `t`, `x`, `y`, `z`, `target` (the player hit) |
| `technique/effects.csv` | `t`, `t_end`, `effect` (`E1`…), `effect_id`, `kind` (`frag`, `stun`, `impact`, `smoke`, `fire`, `gas`, `swarm`, `laser` or empty), `x`, `y`, `z`, `object` and `player` (deduced: the object that disappears where the effect starts, and its owner) |
| `technique/effect_points.csv` | points of a cloud (gas, fire, swarm): `t`, `effect`, `x`, `y`, `z` |
| `pings.csv` | `t`, `player`, `kind` (`yellow`, `red` or `smart`), `x`, `y`, `z` |
| `posture.csv` | `t`, `player`, `stance`, `lean` (`-1`, `0`, `1`), `ads` (aims down sights), `gait`, `movement`. One row per change |
| `actions.csv` | Y11S3 and Y11S4 (Y11S4 probable): `t`, `player`, `action` (`throw`, `deploy`, `drone`, `ability`, `none`), `phase` (`take_out`, `hold`, `release`, `placing`, `put_away`, or the game's number), `item_id`, `item` (gadget or ability name, empty if not named yet). One row per change |
| `watching.csv` | camera or drone a living player looks at: `t`, `player`, `object`, and `x`, `y`, `z` for a camera of the map. All empty = back to the character |
| `inventory.csv` | `t`, `player`, `slot`, `count` (rounds in the weapon, or gadgets left), `reserve`, `max` |
| `reloads.csv` | `t`, `t_end`, `player`, `slot` |
| `equipped.csv` | `t`, `player`, `slot` (`primary_weapon`, `secondary_weapon`, `gadget_launcher`, or empty for anything else), `slot_code` of the game |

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
file says, but three things are deduced: the `player` of a shot is the nearest living
player to its start (less than 2.5 m, otherwise empty), the `kind` of an effect comes
from the events seen at the same time, and `broken` comes from the shape of the update.
The game writes traces while a weapon fires, not one per bullet: we keep one per weapon
every 0.1 s, so do not count bullets with `shots.csv`, use `inventory.csv`. `-hz` also
limits the rows of a moving object. Original damage of the map (first second) is left
out of `holes.csv` and `impacts.csv`. An object that was created attached to another
one has no row in `object_states.csv`, because its position is relative.

### Names from the public UID list

Many ids of the game are object UIDs. The export names some of them with the list
`uidToName.txt` of [ArtemisDevGroup/Chisel](https://github.com/ArtemisDevGroup/Chisel)
(MIT License, see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)), kept in
`format/uids.csv` (H-1100 to H-1104 in the [registry](data/HYPOTHESES.md)). Named this
way: the loadout in `players.csv`, weapons, gadgets and weapon attachments in
`objects.name`, and the source of the holes (`holes.source`, `hits.source`). `round.json`
gives them the confidence `probable`. The list is from 2024 and keeps only objects seen
in at least two matches: weapons and gadgets added later have no name. On 79 Y11S1 and
30 Y11S3 rounds, 50 to 60 % of the weapons and 35 to 41 % of the gadgets of the loadout
get a name, and 97 % of the holes.

### Deduced columns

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
  the nearest wins, an object with an owner first and Wamai's Mag-NET last: it pulls a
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
    than 0.1 s apart.
  - `kona`: a gain of 20 less than 2.5 m from a Kona Station, then the gains of 1 that
    follow every 0.3 s.
  - `doc`: a gain up to `max_health` + 20 that is none of these, with Doc in the side
    (his stim before Y11S4).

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
- **`sounds.kind`**: 3 footstep sounds. On the Y11S1 to Y11S3 competition rounds, 88
  to 92 % of `step_walk_run`, 89 to 96 % of `step_sprint` and 75 to 76 % of
  `step_crouch` come while `posture.csv` gives that gait (19 to 37 % with the same
  test 15 s later).
- The `player` of a shot and the `kind` of an effect are deduced too (see above).

### Rebuild a round from these files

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

You must bring the map: the files have no floor plan, no walls, no room names and no
floors, only the name of the map and positions. Line up your own plan with a few known
positions. The bomb site is in `round.json` (`site`), as the game names its two rooms.

### Report a bug

The data can be wrong in places: please tell us, so it can be fixed.
[Open an issue](https://github.com/SorrowXXX/r6-rec-reverse/issues/new) for example for:

- a wrong or missing name (weapon, gadget, operator, map);
- a wrong distance, position or direction;
- an event, an object or an owner that is missing, or at the wrong time;
- a file that is skipped or a command that fails.

Please give the season and the map (`round.json`), the file and the line, and what you
saw in the game at that time. If you know the right name of an id, tell us too.
**Do not post a `.rec` file, `identity.json` or a player name.** Write `P3`, not the name.

### Privacy

By default, the files contain no player name, account id, team name, date or source
file name. With `-with-identity`, each round folder also gets `identity.json`: the
name, account id and profile id of `P1`…, the team names, the date, the match id and
who recorded the replay. The other files do not change. This is personal data of
every player: keep it for yourself, and delete these files before you share.

The terminal does show file names, which contain the date, so be careful when you
share a screenshot. Someone who was in the match can still recognise it from the
map, the score and the operators.

### Limits

- The export was checked the most on Y11S1 (79 rounds). For another season you get a
  warning, and data can be missing. Old files without a time table are skipped.
- Y11S3 was tested on 38 competition rounds (6 matches, 6 maps) and on 47 rounds of
  custom games (some are the same): all the files give 10 players with positions. It
  stays `probable`, because `confirmed` is kept for Y11S1. Ranked Y11S3 matches were
  not tested.
- Quick test on 3 rounds each: Y10S4 gives kills, deaths, bans and positions. Y10S1
  gives kills and deaths, but no positions and no bans.
- Y11S4 was only tested with synthetic data.
- A file that cannot be read is skipped with a message, and the others continue.
- Who downed a player, who revives, who plants the defuser and `plant_started` exist from Y11S3
  only. Y11S1 files do not have them in the part we read: there, `plant_started` and
  `disable_started` are deduced (see above).
- A `revive` is a player who was down and is alive again. It is always `probable`.
  We found 7 in 79 Y11S1 rounds and 3 in 79 Y11S3 rounds. The 3 Y11S3 ones are also
  in the game's own event list, and the reviver stands less than 1 m away. Finka's
  ability also gives a `revive`, from a distance: seen once in Y11S1, the player got
  up with 30 health instead of 20.
- A `plant_started` without `planted` is a plant that was not finished.
- Which team made a ban is not exported.
- A kill and the matching death are two separate events. Their times can differ by
  some hundredths of a second.
- A player who kills themself appears as `player` and `target` of the same `kill`.
- A player who leaves can get a `death` without a `kill`. It is marked `probable`.
- Sometimes a player is missing from the file header. Their team, side and
  operator are then empty.
- Map names are the names of `format/catalogs.go`, for example `BorderY10`.
- Not exported: the names of the loadout items and sounds, and the shape of holes.
- 79 rounds give about 119 MB of files, half of it in `sounds.csv`.

## How to help

You do not need to know reverse engineering:

- **Record a test replay.** In a custom game, do one simple action at a precise
  time (crouch, reload, throw a drone…). That is the fastest way to understand
  what is left. The list is in
  [docs/CONTROLLED_REPLAYS.md](docs/CONTROLLED_REPLAYS.md).
- **Have replays from another season?** Open an issue.
- **Found a mistake?** [Report it](#report-a-bug).

**Never post a `.rec` file publicly.** It contains the names of every player in
the match. Share it only with their agreement.

---

# For developers

| File | Content |
|---|---|
| [docs/STATUS.md](docs/STATUS.md) | coverage numbers and known issues |
| [docs/FORMAT.md](docs/FORMAT.md) | the format specification |
| [data/HYPOTHESES.md](data/HYPOTHESES.md) | every hypothesis, its evidence and its status |
| [data/hashes.csv](data/hashes.csv) | named hashes |

## Layout

```
rec/                 open a .rec: V4/V7/V8 container, frame time table, zstd decompression
                     (header and fallback adapted from r6-dissect, MIT)
format/              exact parsers: prelude + channels, HUDChannel operations & operator bans,
                     ControllerChannel player table (Y11S1, Y11S3, Y11S4), player life timeline,
                     EntityChannel player/drone movement, posture and last hit,
                     TimelineChannel typed events, WorldChannel round phases,
                     player positions and aim
internal/rectest/    synthetic data for the tests only
cmd/coverage/        byte-level coverage of one or many replays (grammars + knowledge base in rules.go)
cmd/recexport/       export replays to JSON and CSV, without player names
cmd/recdump/         print a replay's layout, optionally write the decompressed stream
docs/STATUS.md       coverage numbers and known issues
docs/FORMAT.md       the format specification
docs/CONTROLLED_REPLAYS.md   custom-game protocols that would settle the remaining fields
data/HYPOTHESES.md   every hypothesis tested so far, with its evidence and status
data/hashes.csv      named hashes (hash, name, value, context, status)
```

## Usage

Requires Go 1.23+.

```bash
go run ./cmd/recdump -o round.bin path/to/Match-…-R01.rec
go run ./cmd/coverage -top 30 path/to/replay-folder
go run ./cmd/recexport -o result path/to/replay-folder
```

`coverage` walks folders recursively, aggregates the results, and prints the
channels, the record types and property hashes that are still not understood,
and the largest framed-only runs. `-json report.json` writes the full report;
`-shuffle` runs the anti-chance control (a grammar must not accept shuffled data).

## How the work is done

Each pass follows the same loop: measure coverage, propose hypotheses, have a
separate validator re-test each one with its own scripts on at least 20 rounds
from at least 3 matches, integrate only what is validated, then measure again.
The passes so far were run with a team of AI agents (Claude Code) directed by
the maintainer. The registry in `data/HYPOTHESES.md` records what was validated,
what is only probable and what was rejected.

## Contributing

- Pick a framed area from the coverage report or a `probable` row in
  `data/HYPOTHESES.md`, and bring evidence that holds on many rounds.
- Name hashes: `crc32("SomeFieldName")` with Python's `zlib.crc32`; see
  `data/hashes.csv` for the `uncertain` ones to confirm.
- Record a controlled replay from `docs/CONTROLLED_REPLAYS.md`.
- Replays from other seasons are welcome: results so far cover Y11S1, Y11S3 and Y11S4.

Do not commit `.rec` files.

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
