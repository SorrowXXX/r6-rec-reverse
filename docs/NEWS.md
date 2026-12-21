# News

- **22 December 2026: recexport v0.5.0.** `format_version` is 0.5.
  - The `damage.csv` of all rounds has every loss of health with a known author, and no longer
    only the bullets: explosions, fire, gas, gadgets, blows, and the shots found by the kill
    feed. Two new columns, `cause` and `weapon`. The rows of a player against the other team now
    add up to his `damage_dealt`. 38 to 66 % more rows. **A script that counts bullets must
    keep the rows whose `cause` is `bullet`.**
  - The weapon of a bullet is known for more than 99 % of the hits in `wounds.csv` and
    `damage.csv`, up from 54 to 63 %.
  - Skopós: her two bodies are followed. Her positions, aim and shots were missing or wrong
    while she was in the second one.
  - `bullets_fired`, `inventory.csv` and `ammo_spent` were too low, sometimes 0, for Skopós and
    for a player who came back after a disconnection.
  - New column `same_as` in `rounds.csv`: a round recorded by two players of the same game is
    marked, so that totals do not count it twice.
  - Checked on the game update of 15 December 2026 (Y11S4.1): 64 rounds, nothing to change in
    the reading. Observation Blocker is named for Thorn.
  - `player_effects.csv` has the same order of rows at each run.
  - `data/hashes.csv` can have two names for one hash: the one to leave out has the status
    `wrong` (38 hashes).
- **15 December 2026: recexport v0.4.0.** `format_version` is 0.4.
  - Smaller folders, about 30 % less space per round than v0.3.0, and easier to read. **This
    changes files that scripts may read**:
    - each round has a `kills.csv` with everything about a kill, in place of
      `kill_details.csv` and of the round's `trades.csv`. The `kills.csv` of all rounds has
      the same columns, after `match` and `round`;
    - the round's `damage.csv` is gone: `wounds.csv` has the same hits, with two new things,
      the `cause` and the impact `x`, `y`, `z`. `damage.csv` and `trades.csv` of all rounds
      stay;
    - `technique/sounds.csv` has one row per noise, and no longer one per sound played
      together: `sound_id` is now `sound_ids`, and `layers` counts them;
    - `round.xlsx` no longer has the tables of the `technique` folder, which stay as CSV files.
  - New columns: the room of each player, `room` in `positions.csv`, `player_room` and
    `target_room` in `kills.csv`. In Y11S1 and Y11S2 it is the name written by the game
    (`1F Bar`, `EXT Garden`). Y11S3 and Y11S4 files have no room name: there it is deduced
    from the position, on 10 maps (not on Villa and Outback), and right for 98.2 % of the
    positions on 129 test rounds. In `technique/sounds.csv`: `material`, the floor of a
    footstep or the surface of an impact, and `weapon_family`, the weapon in hand of the
    player who makes the sound. In `kills.csv`: `credited_to`, the player who gets the kill
    on the scoreboard when someone else finishes. Five more totals in the summary
    `players.csv`.
  - New tables in each round folder: `player_effects` (who is blinded, concussed, gassed or
    burned, by what and by whom) and `moves` (vaults, climbs, falls). Two more gather what was
    only in `technique/`: `reinforcements`, one row per wall or hatch, and `map_hazards`, the
    fire extinguishers and gas pipes that go off, now with a name and who shot them.
  - Faster: up to 3 times on one match.
  - Fixed after a user compared the export with their own recordings: `shots.csv` has one row
    per bullet (it kept one every 0.1 s and lost 20 to 26 % of the shots); the health lost in
    the preparation phase is exported; the openings made by Sledge's hammer and Buck's
    Skeleton Key have a size (it was 0 x 0).
  - Fixed after a check of every table against the others, on 1 340 rounds: the author of a
    bullet hit is found more often, also when the file has no impact; a shot goes to the
    player who holds the weapon, not to the one next to them; `bullets_fired` counts the shots
    fired while loading a shotgun shell by shell; the Skeleton Key, the Airjab, the Shock
    Drone and the Evil Eye have their own name or owner in `shots.csv`; the scoreboard of a
    player who leaves and comes back is no longer stopped at their return; the planter and the
    player who disables the defuser are named in every season; a cancelled round no longer
    shows a death for everyone.
  - Fixed in `rappels.csv`: a player who looks at a drone or a camera from their rope is still
    on it (one row in seven was a false cut), and `end` no longer mixes up `window` and
    `released`.
  - With both, compared with v0.3.0: 12 to 18 % more rows in `damage.csv`, 35 % fewer wounds
    without an author, 6 to 8 % more `damage_dealt` and 8 to 12 % more `hits`.
  - The suicides of Y11S3 and Y11S4 are a `kill` with the same `player` and `target`, and its
    weapon. They were only a `death` before. A suicide, in any season, no longer counts in the
    `kills` of the summary `players.csv`.
  - Abilities, drones and cameras. New table `gauges` (cooldown, charge, refill of the
    abilities of 25 operators and of their drones). The rest goes into the tables that already
    said the same kind of thing: in `player_effects`, the effects the game lists on each player
    and who gives them (jammed by Mute, scanned by Lion, tracked by Deimos, in Grim's bees, in
    Fenrir's Dread Mine, and about 25 more), the calls of Dokkaebi, and what happens to their
    drones and cameras (destroyed, in Mozzie's warning zone, hacking with Brava's drone, losing
    signal); in `watching`, where the player looks through each camera and drone (`yaw`,
    `pitch`); in `events`, the revives tried and whether they worked (`revive_try`), with their
    number in `downs`; in `actions`, what players pick up (`pickup`); in `pings`, the marks of
    Solis (`scan`), the team and the object of each ping; in `reloads`, the type of each reload
    (empty, partial, shell by shell); in `reinforcements`, the reinforcements left; in
    `technique/effects`, the names of the effects of grenades, breaches and abilities, with
    their operator (Jäger's interceptions, Kapkan's traps, Wamai's catches...); in
    `technique/sounds`, the range of a sound.
- **14 December 2026: decoding, no new `recexport`.** The share of the data whose meaning
  is confirmed goes from 23 % to 49 % in Y11S1 (79 rounds). It is 53 % in Y11S3 (47 rounds)
  and in Y11S4 (208 rounds). In Y11S1 about 9 of the 26 points are mostly structure
  (lengths, counts, ids) that is now checked at each reading, not new meaning. New or confirmed: falls, vaults, rappels from start to end,
  item and reload phases, state of the weapon, last hit, last object placed, and, in Y11S3
  and Y11S4, which player or object a sound comes from. The decoder (`coverage`) also reads
  eight older seasons, from Y6S1 to Y10S3: the work of a contributor, measured on 1 to
  10 rounds per season and not checked on a second set of files. The export is the same as
  in v0.3.0. Figures: [STATUS.md](STATUS.md).
- **13 December 2026: recexport v0.3.0.** Reads Y11S4 (Operation Vital Signal), tested on 208
  rounds. New table `heals.csv`: one row per heal, with its source, its author and the
  distance. It reads Doc's new E-HEAL Monitor and the revive by his Healing Patch, and the
  new Kóna Station effects. Names: MBZ-19, E-HEAL Monitor, the new loadouts,
  `RankedSoloDuo` match type (probable), and kills made with an ability. Fixed on Y11S4:
  the moment of death in the player block (hit zones were missing for many wounds), melee
  blows, ladder, crawling and ability columns. Changes to existing data, for every season:
  `damage_dealt`, `damage_taken` and `hits` in `players.csv` count every loss of health
  with a known author and the killing blow, not only the shots with an impact in the file
  (`damage_dealt` rises by 55 to 81 % on 334 test rounds, so do not compare these totals
  with an older export); `wounds.csv` gets the missing killing blows and more authors; the
  clock of a plant is the time left in the action phase (it was the defuser's timer); a
  player who leaves no longer gets a false death, and a replacement who leaves in turn is
  seen; a defuser disabled at the very end of the round is no longer missed;
  `head_down_s` in `rappels.csv` was too low when a player took the rope already head
  down; `kind` in `technique/sounds.csv` also names the sounds of a player who crouches,
  stands up, leans, stops leaning or loses health. `format_version` is 0.3.
- **11 December 2026: recexport v0.2.3.** New tables in each round: combat (`kill_details`, `downs`,
  `wounds`, `melee`, `clutches`, `score_changes`: hit zone, side and damage class,
  who gets the kill on the scoreboard, how each down ends, every melee blow), weapons (`weapons`,
  `technique/weapon_states`: holder, ammunition at the start, rounds fired, fire
  mode, attachments) and world (`defuser_carriers`, `defuser_actions`, `rappels`,
  `blasts`, `crossings`, `openings`: an estimate of the size and shape of each
  opening made in a wall, `technique/collapses`). New columns at the end of
  `players.csv`, `shots.csv`, `reloads.csv`, `actions.csv`, `holes.csv`, `hits.csv`,
  `pings.csv` and `impacts.csv`. Changes to existing data: Blackbeard's rifle is his
  primary weapon and the shields of Blitz, Montagne and Clash are written as primary
  weapons; one name per weapon, gadget and item in every file, the one the game shows (DP27, Breach Charge, Bearing 9, Volcán Canister…); 17 ability names in
  `actions.csv`; barricades broken in an update with holes are now `broken` in
  `object_states.csv`; a round won on time with no action-phase duration in the file
  is no longer `unknown`; a player missing from the file header gets a deduced
  operator, team and side; the `type_id` of weapon charms is left empty in
  `objects.csv`. Skins, finishes and charms are only in `identity.json`. Y11S3
  replays also get `ladder` and `crawling` in `posture.csv`, and `ability_ammo`,
  `ability_charge` and `tablet` in `actions.csv`.
- **11 December 2026: recexport v0.2.2.** `players.csv` names almost the whole
  loadout: on 357 recent rounds, 99.8 % of the primary weapons, 99.9 % of the
  secondary weapons, 99.3 % of the abilities and 98.6 % of the secondary gadgets,
  instead of about 35 to 60 %. The names the public UID list does not give were
  deduced from replays ([how](EXPORT.md#deduced-loadout-names)). Four new columns
  at the end of `players.csv` (`*_level`) say where each name comes from. The
  other files and columns do not change.
- **11 December 2026: recexport v0.2.1.** `recexport` is about 5 times
  faster (79 rounds: 22 s → 3 s), with the same files. New option `-no-xlsx` for
  scripts that only read the CSV and JSON files.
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
    [data/HYPOTHESES.md](../data/HYPOTHESES.md), H-480 to H-485, as `probable`.
- **8 December 2026**
  - `recexport.exe` for Windows: drag your `MatchReplay` folder onto it, nothing
    to install. See [Export your replays](EXPORT.md).
  - Each round now also gets a `round.xlsx` file, one sheet per table.
  - The fixed cameras of the map are exported.
  - Releases are built by GitHub from the public code and can be checked
    ([Is it safe?](EXPORT.md#is-it-safe)). Latest:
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
