# What you can get from a replay

## Confirmed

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

## Probable

It reads well and the values make sense, but the meaning still has to be
validated independently.

| Information | Details |
|---|---|
| Revives | who revives whom, and when (16 cases seen so far, all consistent) |
| Actions in Y11S4 | item in hand and its name, throws, deploys, abilities, reloads, drone or camera view (208 rounds, 30 matches, one recorder) |
| Heals | who heals whom, from where and by how much: Doc's E-HEAL Monitor, Kóna Station, Finka, revives |
| Ladder and crawling | on a ladder: mounting, climbing, still, sliding; down: crawling or still (Y11S3 and Y11S4) |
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
| Vaults, climbs and falls | when, and the height of a fall |
| Effects on a player | blinded, concussed, in gas or burning, and for how long |

## Not yet

- Most of what is stored about players besides the list above (weapon block fields are mapped on Y11S4, but several D-group fields remain framed-only).
- What most operator abilities do, in detail (a first set of operator-specific words in the player block has been isolated on Y11S4).
- Exact bone-level hit zones beyond head vs torso vs arms/legs.

## Which seasons?

| Season | State |
|---|---|
| Y11S1 | measured here, on 79 rounds |
| Y11S3 | measured here, on 191 rounds recorded by a spectator (latest figures on 47 of them) |
| Y11S4 | measured here, on 208 rounds from 30 matches recorded by a player (one game build) |
| Y6S1, Y7S4, Y8S1, Y8S2, Y8S4, Y9S1, Y9S2, Y10S3 | every channel is read, reported by a contributor on 1 to 10 rounds per season ([figures](STATUS.md#accounted-bytes-per-season)); not checked on a second set of files |
| Y8S1 to Y11S3 | reported by a contributor on 38 rounds, not re-checked by the maintainer |

## Good to know

- The `recexport` command writes the main information to files, see
  [Export your replays](EXPORT.md). The rest is read by separate Go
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
