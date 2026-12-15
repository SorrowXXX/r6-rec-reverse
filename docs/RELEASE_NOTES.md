`recexport` turns Rainbow Six Siege replays (`.rec`) into CSV and JSON files,
without any player name. Windows: unzip, then drag your `MatchReplay` folder onto
`recexport.exe`. Instructions: [Export your replays](https://github.com/SorrowXXX/r6-rec-reverse#export-your-replays).

**Using a script on these files? Some tables of the round folders change in v0.4.0: see
"Files that change" below.**

**What is new in v0.4.0**

- **Faster.** The rounds of a match are now read in parallel. On our test computer (8 rounds
  at a time), one match goes from 2.8 to 0.7 s and 208 rounds from 17 to 8 s. A folder of
  many small matches gains less, about 15 to 25 %. It uses more memory: 1.7 GB for one match
  instead of 0.6 GB, about 2.1 GB for a large folder.
- **Smaller and easier to read.** A round takes about 30 % less space, with more data in it.
  Everything about a kill is now in one table.
- **Every bullet, and more hits with their author.** `shots.csv` kept one shot every 0.1 s and
  lost 20 to 26 % of them. It now has one row per bullet, so `damage.csv` finds 12 to 18 %
  more hits, and 35 % fewer wounds have no author in `wounds.csv`.
- **Two tables with new information** in each round folder, for the four Y11 seasons:
  - `player_effects.csv`: who is blinded, concussed, in gas or burning, for how long, by what
    (stun grenade, Candela, Blitz, Ela, Zofia, Echo, Smoke, fire...) and by whom.
  - `moves.csv`: each vault, climb and fall, with the height.
- **Two tables that are easier to read**: the data was already in `technique/`, spread over
  several files.
  - `reinforcements.csv`: one row per wall or hatch reinforced: by whom, where, and if it was
    finished or stopped.
  - `map_hazards.csv`: the fire extinguishers and gas pipes that go off. They had no name
    before; who shot them and how many players they hit is new.
- **Summary tables**: five new totals in `players.csv` (`reinforcements`, `blinded`,
  `concussed`, `enemies_blinded` and `enemies_concussed`), and `credited_to` in `kills.csv`:
  the player who gets the kill on the scoreboard when someone else finishes.
- **The room of each player**, by name (`1F Bar`, `EXT Garden`): `room` in
  `positions.csv`, `player_room` and `target_room` in `kills.csv`.
  - Y11S1 and Y11S2: read in the file, as the game names it.
  - Y11S3 and Y11S4: the files no longer name the rooms, so the room is deduced from the
    position, on 10 maps: Bank, Border, Chalet, Club House, Consulate, Fortress, Kafe
    Dostoyevsky, Lair, Nighthaven Labs and Oregon. On 129 Y11S2 rounds kept apart for the
    test, 98.2 % of the positions get the room that the game gives. The errors are mostly
    near the doors. Oregon was learned on fewer rounds (96.4 %).
  - Villa and Outback have no room in Y11S3 and Y11S4: the columns stay empty there, and
    `round.json` says so. Do you have Y11S1 or Y11S2 replays on these two maps or on
    Oregon? They would help: [open an issue](https://github.com/SorrowXXX/r6-rec-reverse/issues)
    (never post a `.rec` file publicly: it contains the names of every player).
- **Abilities, drones and cameras: what the game knows about them**, for the four Y11
  seasons. Only one new table; the rest goes into the tables that already said the same
  kind of thing, so a round folder does not get a file per topic.
  - `gauges.csv` (new): the gauges of the abilities of 25 operators and of their drones,
    as the game shows them: cooldown, charge, refill, battery (Lion's scan, Deimos's
    DeathMark, Solid Snake's battery, the Shock Drones of Twitch, Echo's Yokai...).
  - `player_effects.csv` also lists the effects that the game shows on each player, and who
    gives them: jammed by Mute, scanned by Lion, tracked by Deimos, in Grim's bees, in
    Fenrir's Dread Mine, hit by Thorn's Razorbloom, seen by Solid Snake's radar, healed by Doc,
    boosted by Finka, and about 15 more, with the game's number of the effect and its counter.
    It also tells what happens to each player's drones and cameras: destroyed, in Mozzie's
    warning zone, hacking a gadget with Brava's drone, losing its signal, a camera that
    connects.
  - `watching.csv`: **where the player looks** through each camera and drone, `yaw` and
    `pitch` in degrees, as in `positions.csv`, with a row at each change of direction.
    Checked on the pings made through a camera, which go where the centre of the screen
    points: less than 1° off for the cameras of the map, Black Eye, Evil Eye and
    Bulletproof Camera, about 5° for drones (their camera is above their position). Empty
    for Echo's Yokai and for a camera on a floor that looks straight up. The width of the
    view is not in the files.
  - `events.csv`: every revive started, `revive_try`, and whether it worked (`done` or
    `stopped`); `downs.csv` counts them in `revive_tries`.
  - `actions.csv`: what players pick up (`pickup`: their drone, Black Eye, Shock Wire, the
    defuser...).
  - `pings.csv`: the marks of Solis (`scan`), the team that sees each ping (`channel`) and
    what a smart ping points at (`target_object`: barbed wire, camera, drone...).
  - `reloads.csv`: `type`, an empty magazine, a partial reload, or shell by shell.
  - `reinforcements.csv`: `left`, how many reinforcements the defense has left after each one.
  - `technique/effects.csv`: the name of the effect (Frag Grenade, Candela, Jäger's
    interceptions, Kapkan's traps, Wamai's catches...), its operator and the player.
- **`technique/sounds.csv`: three new columns.** `material` is the floor of a footstep or
  the surface that is hit (`concrete`, `carpet`, `metalgrill`...). `weapon_family` is the
  weapon in hand of the player who makes the sound (`rifle`, `smg`, `lmg`, `handgun` or
  `shotgun`). Both are nearly always empty for shots: the game does not write them there.
  `range_m` is the distance at which the game stops a sound, for about 2 % of the sounds.

Files that change:

- **`kills.csv` in each round folder** replaces `kill_details.csv` and the round's
  `trades.csv`: weapon slot, body part, rappel, trade and delay are on the row of the kill.
  The `kills.csv` of all rounds gets the same columns, added at the end.
- **The round's `damage.csv` is gone.** `wounds.csv` has the same hits: `player` is the one
  who is hit (`target` in `damage.csv`) and `by` the author. It gets the `cause` and the
  impact `x`, `y`, `z`. The `damage.csv` and `trades.csv` of all rounds stay.
- **`technique/sounds.csv` has one row per noise.** The game plays several sounds at once for
  one step or one impact. `sound_id` becomes `sound_ids`, and `layers` counts them.
- **`round.xlsx` no longer has the tables of the `technique` folder.** They stay as CSV files.

Changes to existing data, for every season:

- `damage_dealt` rises by 6 to 8 % and `hits` by 8 to 12 % in `players.csv`, because more hits
  have an author. `bullets_fired` rises by up to 1 %: it left out the shots fired while loading
  a shotgun shell by shell. `ammo_spent` in `weapons.csv` follows.
- The health lost in the preparation phase is now in `health.csv`, `wounds.csv` and
  `damage_taken`.
- A shot goes to the player who holds the weapon, not to the one next to them. A few hits
  change author.
- `openings.csv`: the holes made by Sledge's hammer and Buck's Skeleton Key have a size. It
  was 0 x 0.
- `events.csv`: the player who plants or disables the defuser is named in every season.
- `rappels.csv`: a player who looks at a drone or a camera from their rope is still on it. The
  table ended their stay there: one row in seven was a false cut. `end` no longer mixes up
  `window` (swings in, by a window or over the rail of a balcony) and `released`.
- `credited_to`, for a kill and in `downs.csv`, was sometimes wrong or empty when
  two kills came at almost the same moment.
- The suicides of Y11S3 and Y11S4 are now a `kill` with the same `player` and `target`, and
  its weapon. They were only a `death` before. A suicide, in any season, no longer counts in
  the `kills` of `players.csv`. It still counts in the `kills` of `rounds.csv`.
- The score of a player who leaves and comes back no longer stops at their return, and a
  cancelled round no longer shows a death for everyone.
- `kind` in `technique/effects.csv` has two new values, `fire_extinguisher` and `gas_pipe`.
- New kinds of rows in existing tables: `revive_try` in `events.csv`, `pickup` in
  `actions.csv`, `scan` in `pings.csv`, the effects of the game and the drone and camera
  states in `player_effects.csv`, the changes of direction in `watching.csv`. A script that
  counts the rows of these tables should filter on the type.
- In the other tables, the new columns are the last ones, and no column is removed or renamed.
- `format_version` in `round.json` is now 0.4.

Every table was checked against the others on 1 340 rounds of the four seasons: the kills
and deaths agree with the scoreboard of the game for every player. Some bullets leave no
trace in the file, so a few hits still have no author.

The rooms, the sound columns, the new tables, the effects of the game, the gauges and the
directions of view are `probable` or `deduced`, not `confirmed`. Each name was found on one
set of rounds and checked on another one: see the confidence levels in `round.json` and the
[details](https://github.com/SorrowXXX/r6-rec-reverse/blob/main/docs/EXPORT.md).

Thanks to the user who compared the export with their own recordings (shots, damage), to
tutlouise (suicides), pdrillin/stratdata and Holdi601/3DHeat-Ext-R6 (rooms) and
nicktstewart/r6-dissect (sounds): these additions started from their work.

**Checking the files**

- These files were built by GitHub Actions from the tagged commit, with Go 1.26.1.
- `SHA256SUMS.txt` lists the hash of every binary and zip.
- Provenance: `gh attestation verify <file> --repo SorrowXXX/r6-rec-reverse`
- Rebuild: `scripts/build-release.sh` with Go 1.26.1 gives the same binaries.
- The program reads replays, writes one new folder and never uses the network.

Independent fan project, not affiliated with Ubisoft.
