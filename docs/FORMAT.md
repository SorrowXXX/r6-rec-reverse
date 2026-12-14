# R6 Siege `.rec` format

> This specification started in [wnc-replay/replay-tool](https://github.com/wnc-replay/replay-tool)
> (`docs/BINARY_FORMAT.md`) and was extended by the reverse-engineering passes of
> this repository. Some sections still mention that analyzer's source files and
> JSON fields (`dissect/…`, `analysis/…`, `healthUpdates`, …); they are kept as
> history. Hypothesis ids (H-xxx) refer to [[`data/HYPOTHESES.md`](../data/HYPOTHESES.md)](../data/HYPOTHESES.md).


## File Structure

`.rec` files use zstd compression. Modern replays (Y8S4+) use chunked compression
with multiple zstd frames. Older replays are a single zstd stream.

After decompression, the binary contains (analyzer view: the patterns its
listeners look for; the byte-exact layout is the file model below):

1. **Header magic** — version identifier and game metadata
2. **Player data** — triggered by pattern `22 07 94 9B DC` (one per player)
3. **Operator swap data** — pattern `22 A9 26 0B E4` (attacker swaps during prep)
4. **Spawn points** — pattern `AF 98 99 CA`
5. **Game state replication stream** — the bulk of the file

> **Validation key.** Statements tagged *validated* were re-tested by an
> independent validator on **22 rounds from all 12 matches** of the Y11S1
> corpus (ground truth = analyzer JSON on 20 of them; the 2 others used to
> crash the analyzer, fixed in pass 1). *Probable* statements passed the same
> tests only partly, or were not tested against ground truth. Hypothesis ids
> (H-xxx) refer to [`data/HYPOTHESES.md`](../data/HYPOTHESES.md), decisions (D-x) to
> the maintainers' decision log (not published). The byte-level coverage tool `cmd/coverage`
> implements every grammar below.
>
> **Pass 2 (tag "pass 2").** Re-tested by an independent validator on **24
> rounds from 12 matches**: the 8 sample rounds (5 matches) and 16 rounds of
> the 7 other matches of the corpus (all Y11S1_Alpha03 Bomb matches; match
> identifiers are not published). The analyzer
> JSON was never used as ground truth in pass 2 (it was wrong for 33 % of the
> player ↔ entity pairs, H-220); the truths are the account id64 written in
> the pawn records, the pawn freezing after a death, crawling during a DBNO,
> the killfeed messages of the stream, `MatchDeaths`, the round timer, ammo
> drops, `IsAiming` and the foot geometry. "24 rounds" below means this set.

### File model: prelude + sections (pass 1, Y11S1; section names pass 2)

The decompressed stream is **not** "header + records + tail": it is a prelude
followed by a list of **sections** that read to the last byte of the file
(validated, H-300a: 22/22 rounds; 79/79 rounds with `cmd/coverage`).

```
prelude  = x blocks [len u32][u32 0][payload]      one block per section (x = number of sections, 10 or 11)
           u32 0
           (N u32, x u32, u32 0)                    N = tick of the last entry of every section
section  = [hash u32][a u32][b u32][u8 0][cnt u32][u32 0]  then cnt entries
entry    = [tick u32][len u32][flags u32 = 0][payload: len bytes]
           first entry = (t0, 0, 0) start marker ; last entry = (N, 0, 0) end marker
```

- `x` is found without guessing: exactly one value in 1..40 makes the prelude
  end on `0, (N, x, 0)` (22/22 rounds).
- Each prelude block is the **initial state** of one section and reads with
  that section's grammar (probable, H-300b: 174/228 blocks attributed to
  exactly one grammar, no duplicates; unread forms: `0x35C4A4AC` variants,
  `0xC1C2B926` `02 00…` blocks). Block order varies between files.
- `a`, `b` in the section header: not studied. Ticks: ≈ 220–247 per second
  (measured against the round timer), not calibrated.
- The pass-0 "14-byte frame marker" is an entry header `[tick][len][0]` plus
  the `[u16 n]` record count of an entity-record entry. The pass-0 "0.3 %
  record-stream desync" was sections `0x35C4A4AC` / `0x1C78F6E3`.
- Do not rely on section order (it varies); use the hash.

Section hashes are `crc32("<Name>Channel")` (H-110, validated on 24 rounds:
11/11 exact CRC32, the same stem with 5 other suffixes matches 0/55; content
consistent for Entity, HUD and Controller, probable for Sound and FX).

| Section | Name | Content | Grammar | Size (79 rounds) | Status |
|---------|------|---------|---------|-----------------:|--------|
| `0xE3C4A520` | `EntityChannel` | entity records | `[u16 n]` + n records (below) | 3 552 MB | framing validated (H-001); bodies H-200..H-231 |
| `0xD354FE63` | `SoundChannel` | per-entity state lists; list 0 = sound start, list 7 = sound end | H-307, H-330, H-331 | 494 MB | framing validated, 100 % of bytes; list 7 validated (pass 2) |
| `0x3D6AEEF5` | `FXChannel` | effect instances (create / destroy / set parameter) | H-311, H-327..H-329 | 143.5 MB | framing validated, 100 %; list 7 structure and colours validated (pass 2) |
| `0x0BDD8FA9` | `HUDChannel` | property operation stream of the HUD view models (kills, score, ammo, health…) | H-301..H-306 | 52.7 MB | validated, 100 % of bytes |
| `0x35C4A4AC` | `ControllerChannel` | one element per account: pawn, observed entity | H-326 | 7.8 MB | validated (pass 2, 99.979 % of bytes) |
| `0x6F97875F` | `DecalChannel` | `[u32 n][n × 82 B][u32]` (ids, 4 × 1.0, XYZ, quaternion) | H-314 | 4.8 MB | probable (99.99 %) |
| `0xC1C2B926` | `MarkerChannel` | 59-byte located events `01 00` + XYZ + 1.0 + id64 + … | H-314 | 0.2 MB | probable (83 %) |
| `0x832DE4EE` | `TimelineChannel` | `[u32 n][n × 57 B]`, cumulative list of account ids + refs | H-314 | 0.1 MB | probable (100 %) |
| `0x1C78F6E3` | `WorldChannel` | 3–7 bytes of state | H-314 | < 0.1 MB | probable |
| `0xF43A4E01` | `CameraEffectChannel` | `[u32 n][n × (0x163EF7B1, u32 0x13, id64)][u32 0]` (some files) | H-314 | < 0.1 MB | probable (78 %) |
| `0x67425EBE` | `DeferredChannel` | always empty | — | — | 22/22 |

Prelude (H-332, validated on 24 rounds): exactly one `FXChannel` block per
round (21 × mask `0x3B`, 3 × `0xBB` = `0x3B` + bit 7, list 7 present); the
"second block of the `0x3D6AEEF5` form" of pass 1 is this block. The
`ControllerChannel` block (`f` = `0x39` / `0xF9`) reads with H-326 (24/24).

#### `HUDChannel` `0x0BDD8FA9` — property operation stream and its prelude block (validated, 22 rounds / 12 matches)

```
payload = [u8 K = 4]  K × channel                      (H-301: 13 901 877 / 13 901 877 bytes read)
channel = [u32 len] lots                               channel 0: class 0x09E48417 (one root per round)
lot     = 18 [ref8 root] [u32 class] [u32 n]  + n ops  channel 1: class 0x79366538 (killfeed)
                                                       channel 2: always empty
                                                       channel 3: class 0x1A2BABC1 (second kill stream)
```

| Op | Layout | Size | Meaning |
|----|--------|-----:|---------|
| `0x22` | `hash u8len val` | 6 + len | property of the current object |
| `0x23` | `ref8 hash u8len val` | 14 + len | property of an explicit object |
| `0x1A` | `hash ref8 hash2` | 17 | reference property, current object |
| `0x1B` | `ref8 hash ref8 hash2` | 25 | reference property, explicit object |
| `0x26` | `hash u32idx u8len val` | 10 + len | element of a value array |
| `0x1E` | `hash u32idx ref8 hash2` | 21 | element of a reference array |
| `0x18` | `ref8 class u32 n` | 17 | lot header |

- No other opcode occurs (H-302: 0 unknown opcode on 22 rounds; 79/79 with
  `cmd/coverage`). Bit 0 of an *operation* opcode means "explicit ref8";
  `0x18` carries a ref8 although its bit 0 is 0.
- `hash2` is the **class** of the target object: one hash2 per ref
  (2 999/2 999), null ref ⇔ hash2 = 0 (6 220/6 220) (H-305, validated).
- A `0x1E` run is always opened by `22/23 hash 01 01`; a `0x26` run by an op of
  the same hash and length 8 (`FF×8` or a `…65` string id) (H-304, validated:
  5 027/5 027 and 11 753/11 753).
- Killfeed ops (`KillerName`…) live only in channels 1 and 3; every
  `binaryFeedback` offset of the analyzer is an op start (146/146) (H-306,
  validated on 20 rounds / 12 matches). Kills can be read with this grammar
  instead of a 256-byte window.
- Probable (H-303): an op without ref applies to the last explicitly
  designated object (82 % class-consistent vs 10 % for the best control).
- The pass-0 "TLV" patterns (`22 hash len val`, ammo blocks, scoreboard,
  timer…) are special cases of these ops.
- Objects are HUD **view models** (pass 2, H-111, probable): the class
  (`hash2`, lot class) is `crc32("<Name>ViewModel")`, e.g. `MatchViewModel`
  `0x09E48417` (lot channel 0), `HudTickerViewModel` `0x79366538` (lot channel
  1), `PlayerViewModel` `0x97E85927`, `PlayerLifeViewModel` `0x3FC6980C`,
  `PlayerStatsViewModel` `0xA191A518`, `WeaponAmmoViewModel` `0x0BE199AF`,
  `MatchTimerViewModel` `0x210073FA`, `HudTickerItemViewModel` `0x47699D2B`
  (one killfeed message). 56 classes named; 6 of them carry a property whose
  meaning is validated (PlayerLife, Player, PlayerStats, MatchTimer,
  HudTickerItem, WeaponAmmo). A reference property is usually named
  `<X>VM` and points to `<X>ViewModel` (H-112, probable: 29/33 edges share a
  word with the target class, 7 % for permuted targets).
- The game **re-writes the messages already in the killfeed list** each time
  a new message is created (pass 2, H-324, validated: 93/93 re-writes fall on
  the creation tick of another message, 0/93 at +250 ticks). A message object
  seen again is never a new kill. The re-written message carries `Duration`
  `0x7F29E296` / `StartAnimation` `0xF32D7DF5` (the pass-0 "DBNO marker").

#### `SoundChannel` `0xD354FE63` (validated framing, 22 rounds / 12 matches)

```
payload = [u16 mask] ; for each set bit i (increasing): [u16 n] n × record_i
bit 0: 56 bytes + 2 × ([u8 k] + k × [u8 kind][38 bytes, none if kind = 0xFF])
bit 1: 24  [id8][x y z f32][u32 0]        positions (probable, H-308)
bit 2: 24  [id8][quaternion]               unit norm 2 105 720 / 2 105 720 (validated); owner meaning probable
bit 3: 16  [id8][hash][u32 enum or hash]
bit 4: 16  [id8][hash][f32]               float parameters (all hashes unnamed)
bit 5: 11 ; bit 6: 8 (u64 string id …65) ; bit 7: 12 [ref8][u16 a][u16 seq]
```

138 627 837 / 138 627 837 bytes read (H-307). Bit 0: `+0` owner ref;
`+28..+35` is not decoded: `+28` is `u8 0x00`, followed by 7 bytes of
uninitialized padding (H-309, pass 5, 1 098 215 `Y9S4`–`Y11S4` records). In
Y11S1 these bytes still hold the X / Y of the owner (within 1 m 137 216 /
137 425 sounds of player pawns, another player 493 / 137 425; 15 rounds / 11
matches); in Y11S3 they never do (0 / 592 222). `SoundEvent.PosXY` is deprecated
and left zeroed: use list 1.

Pass 2:

- **List 7 = end of a sound** (H-330, validated on 24 rounds): `[ref8][u16
  a][u16 seq]` closes the list-0 record with the same key (owner ref `+0`,
  `a` `+36`, `seq` `+38`) opened earlier: 375 500 / 375 500 (control seq + 1:
  13 %). A few list-0 records stay open at the end of the round.
- **List 0 = start of a sound** (H-331, probable):

```
+0 ref emitter | +8 u32 0 | +12 sound asset id A | +20 A' | +28 u8 0x00 + 7 B pad (H-309 falsified) | +36 u16 a | +38 u16 seq
+40 ref carrier | +48 u32 category | +52 u32 (3 ⇔ A ≠ A': 376 230 / 376 230) | extensions (2 %)
```

  Categories (probable, 24 rounds): 4 = player body / footstep noises
  (carrier = pawn 98.8 %), 1 = scenery objects hit by bullets (a shot within
  ±5 ticks 63 %, 13 % at +300 ticks), 10 = scenery impacts, 0 = projectiles,
  11, 9, 12, 14 rare.

#### `FXChannel` `0x3D6AEEF5` (validated framing, 22 rounds / 12 matches)

```
payload = [u8 mask] ; bits read in the order 0, 2, 3, 4, 5, 1, 6, 7: [u32 n] n × record
sizes: bit0 36, bit2 12, bit3 12, bit4 24, bit5 24, bit1 7,
       bit6 [u32][u32][u32 k][k × 16], bit7 typed by its first byte (1 → 34, 2 → 6, 3 → 41)
```

81 491 458 / 81 491 458 bytes read (H-311). The pass-0 "41-byte fixed record"
is kind 3 of bit 7.

Before Y8S2 the payload has no mask byte: the lists 0, 2, 3, 4, 5, 1, 6
are always present in that order with the same record sizes, and there
is no list 7 (H-481, probable; `DecodeFXSpawnsVersioned` selects by code).

List 7 is the life cycle of **effect instances** (pass 2, H-327, structure
validated on 24 rounds; meaning "render effect" not tested):

```
kind 1 (34 B) [01][u32 instance][u64 asset][ref8 r1][ref8 r2][u32][u8]                 create (r1/r2 = carrier)
kind 2 (6 B)  [02][u32 instance][u8 code 4/5]                                          destroy
kind 3 (41 B) [03][u32 instance][hash op][u8 type][15 B uninit SIMD pad][16 B value]   set a parameter (Pass 5 H-505)
```

*(Pass 5 correction, H-505: in kind 3, `+9` is a 1-byte `u8` type in `{0..3}` and
`+10..+24` is 15 B of uninitialized SIMD alignment padding — superseding the
Pass 2 `[u32 type][u32 h13][u64 target]` interpretation; the low 16 bits of
`h13` were process-constant stack residue across 6/6 Siege PIDs.)*

- Every destroy hits a live instance (937/937, code 4 or 5); every kind 3
  hits a created instance or one of the prelude block (1 658 632 / 1 658 632).
- Values (H-328, validated): `0x66B0F313` type 2 is a fixed RGBA8 colour, red
  (222, 19, 19, 255)/255 or purple (132, 19, 165, 255)/255 (100 %);
  `0x77EC438C` type 2 is that colour × an intensity k in ]0, 1] that pulses per
  target (209 185 / 209 263). Proposed meaning: pulsed highlight; the colour
  depends on the instance, not on the target's team. Not related to shots or
  damage.
- `0x77EC438C` types 0 / 1 (H-329, probable): `[u32 k ≤ 6][3 × f32]` (type 0)
  or `[vec3][0]` (type 1); meaning of k unknown.
- `h13` values share their low 16 bits (`…4F70`): not name CRCs (H-117).

#### `ControllerChannel` `0x35C4A4AC` (pass 2, H-326, validated on 24 rounds)

```
entry   = [u8 n] n × element
element = [id64 account][u8 f][u8 g]
          + [u8 h]                       if f&0x20
          + 2 bytes                      if f&0x18   (bits 0x10 and 0x08 always together)
          + 1 byte                       if f&0x40
          + ref8 observed entity         if f&0x80
          + 2 × f32                      if g&0x08
          + ref8 pawn (player entity)    if g&0x02
          + 8 bytes                      if g&0x04
          + [u32][id64 account][u8]      if g&0x10
```

- 2 292 766 / 2 293 249 bytes (99.979 %), 21 257 / 21 260 entries, prelude
  block 24/24 (the pass-1 grammar H-313 always read `h`: 94.2 % of the
  entries).
- `id64` is the **account id64** = the header player id = property
  `0xC845D4EE` of the player's `PlayerViewModel` (H-220, validated).
- The `g&0x02` ref is the player's **pawn** (240/243 against the pawn of the
  account; it is how the analyzer maps players to entities since pass 2).
- `f&0x80`: entity observed by this player (drone, gadget…), probable.
  Elements without `f&0x20` appear when the recording player is dead and during
  the reset (spectator entries, probable).

### Property Hash Naming

Property and slot hashes are **CRC-32 (IEEE, `zlib.crc32`) of the PascalCase field
name**. Examples:

| Hash | Name |
|------|------|
| `0x4EA45BC3` | `IsHeadshot` |
| `0xBA3C13D9` | `KillerName` |
| `0x700F19AC` | `VictimName` |
| `0x9B559835` | `Reinforcement` |
| `0xAFB455D8` | `SecondaryGadget` |

Unknown hashes can therefore be named by dictionary attack (H-100,
validated on 22 rounds / 12 matches: 157/174 PascalCase names hit an observed
hash, 0 for camelCase, `m_`, snake_case or `Class::Field` variants). The full
table of named hashes is at the end of this document. `crc32("PrimaryWeapon")`
= `0xC2CFDC64` is the right slot value (H-101).

## Players, life and deaths (pass 2)

### Player ↔ pawn entity (H-220, validated on 24 rounds)

```
PlayerViewModel object (HUDChannel):  ReplayUserName 0xDC9B9407 = name,  0xC845D4EE = account id64 (u64)
header player id                      = that account id64
ControllerChannel element [id64][f][g]…  with g&0x02  →  ref8 = pawn (EntityChannel entity, SPAWN size 494)
```

- 236 names, 236 distinct pawns; the account id64 written in the pawn's own
  records (group M&0x04, H-231) equals the id64 of the name for 234/234
  (control, names permuted: 0/234); the pawn is frozen after the death 167/171
  (control 80/171).
- The pre-pass-2 analyzer was wrong for 78/236 players (33 %): its fallback by
  init-block order (wrong 45/78 times) and its spawn-position swap (broke 5
  correct pairs). The analyzer now uses this rule; the old path is a last
  resort reported in `analysis.dataQuality["players.entityId"]`.

### PlayerLifeViewModel: health and life state (H-320, H-321 validated; H-322, H-325 probable)

```
PlayerViewModel  --PlayerLifeVM 0xC4DC5441-->   PlayerLifeViewModel 0x3FC6980C  (one per player)
                 --PlayerStatsVM 0x389B21EB-->  PlayerStatsViewModel 0xA191A518 (MatchScore, MatchKills, MatchDeaths)
PlayerLifeViewModel: Health 0xC9762625 (u32), MaxHealth 0x72A64911 (u32), PlayerLifeState 0xA5F688E7 (u32),
                     HealthRatio 0xFB9DBF08 (f32), 0xDAD23F01 = MaxHealth + 20, ExtraHealthRatio 0x7BCFAD80,
                     DBNOProgress 0xF9995E72, 0xD961FC99 (= 1, "hit"), 0x38DF5F91 (bool, unknown)
```

- H-320 (validated): 236/236 players have a life object and a stats object,
  all distinct. `ReplayUserName` can differ from the killfeed / header name
  (1 case in 24 rounds); the analyzer matches by account id64 first.
- `PlayerLifeState` (H-321, validated): 0 alive (Health > 20: 606/606 in Y11S3, 28 of them below 27),
  1 overheal (Health > MaxHealth: 7/7), 2 wounded (Health ≤ 20: 129/129; also
  the transient state of the reset and of a finish-off), 3 DBNO (the pawn
  crawls at 0.06–0.39 m/s vs 1.4–2.4 m/s before: 10/10), 4 dead (H-323).
  Sequences: 3 → 4 (29), 3 → 2 → 4 (9, the 4 within ≤ 15 ticks for 8),
  3 → 2 revive (2); one revive with Health = 0 is unexplained. Control
  (permuted life object): 87 % / 14 % / 33 %.
- H-322 (probable): the prelude carries the end state of the previous round;
  a reset happens 1.7–6.1 s (median 2.6 s) before the action start, explicit
  for the players whose state differs. At the first action tick PLS = 0 and
  Health = MaxHealth for 236/236 players. The analyzer's health series starts
  there.
- H-325 (probable): `0xDAD23F01` = MaxHealth + 20 (87/87),
  `ExtraHealthRatio` = (Health − MaxHealth) / MaxHealth (100/100),
  `0xD961FC99` = 1 written at 284/500 health drops (4/500 at +50 ticks, 0/129
  rises), `DBNOProgress` non-decreasing during a DBNO (12/12).

### Death time (H-323, validated on 24 rounds)

The death tick is the transition `PlayerLifeState → 4`:

- first killfeed message of the victim (`VictimName`, channel 1) within
  ±10 ticks: 171/173 (±1 s: 173/173; median 0, p10 −9, p90 +8);
- `MatchDeaths` + 1 within ±10 ticks: 173/174; number of transitions to 4 =
  number of `MatchDeaths` + 1 for 236/236 players;
- player block word `+0x004` 0 → 1 within −8…+1 tick: 172/172;
- pawn frozen after it 168/172 (control 15 s earlier: 8/168).

`Health` = 0 is written for only 79/174 deaths (45 %): this is why dating
deaths with `Health` failed in pass 1 (59 %). ±10 ticks ≈ ±40 ms (≈ 240–250
ticks per second).

### DBNO in the analyzer (H-324, validated) — fixed in pass 2

Before pass 2, the analyzer turned a kill into a DBNO when it met a killfeed
message flagged with `Duration` / `StartAnimation` (branch `isFinishOff` of
`dissect/feedback.go`; 74 "converted kill to DBNO" and 11 "synthesized DBNO"
in 16 logs). That flag marks a message **re-written** by the game (see
HUDChannel), so 67/80 published DBNOs fell on the death time (pawn frozen just
after 65/66), 42/80 kills took the time of another message, and 28/41 real
DBNOs (PLS → 3) were missing. The conversion is removed: a re-written message
is dropped when its victim already has a kill. Real DBNOs come from
`PlayerLifeState → 3` (probable).

### Rejected in pass 2

- **H-221 as stated** (the player block word `+0x004` dates the first event,
  DBNO or death): it dates the **death**. After a DBNO, only 5/38 transitions
  fall within ±10 ticks of PLS → 3 (median +64 ticks, max +3 102); 38/38 fall
  on the death. Survivors stay at 0 (59/59), never 1 → 0.
- **H-222** (the pawn records do not separate DBNO and death): the pawn crawls
  during a real DBNO (10/10) and `+0x004` changes at the death that follows a
  DBNO (38/38). Both statements came from the analyzer's DBNOs, which were
  deaths (H-324).

## Entity records (section `0xE3C4A520`)

```
entry payload = [u16 n] n × record
record        = [entity ref u64][size u32][archetype u32 0xFE8573xx][body: size-4 bytes]   (H-001)
```

Before the u32 switch the size field is u16 (H-480, probable):
`record = [entity ref u64][size u16][archetype u32][body: size-4 bytes]`.
u16 is measured up to code 8211379 (Y9S1) and u32 from code 8365666
(a Y9S2 beta build); `format.WalkEntitiesU16` and
`EntityRecordsInEntryForCode` select the layout.

Every entry is filled exactly (39 561 / 39 561 on 8 dumps; 100 % on 79 rounds
with `cmd/coverage`). Archetypes: `0x60` FC-UPDATE, `0x61` SPAWN, `0x62`
SPAWN-like object, `0x63` destruction (size 4, no body; the ref is never seen
again: 694/694). Entity class = the SPAWN `size` (494 player, 266, …),
including the SPAWN records of the prelude block (without them half of the
players have no class).

### FC-UPDATE body (H-200, probable: 95.0 % of the bytes framed to the last byte, 22 rounds / 12 matches)

```
body = [M u8]                    group mask; bits 0x01..0x02 rare (< 0.1 %)
       [M&0x80 ? transform]
       [M&0x40 ? P packet | polyline [u32 n] n × (XYZ f32, f32) | drone long form (class 0x16F69084)]
       [M&0x20 ? lists L (classes 494 and 266) | P packet (other classes)]
       [M&0x10 ? P packet]
       [M&0x08 ? D properties (player form or weapon form)]
       [M&0x04 ? pawn group (players only, pass 2, H-231)]
```

The pass-0 "u16 type code" is **M plus the first byte of the first group**
(e.g. `0x03B8` = M `0xB8` + transform sub-mask 3; `0x0630` = M `0x30` + 6
lists; `0x0410` = M `0x10` + P sub-mask 4). Group records by M only. Reversing
the group order breaks the parse (1/70 421).

**Transform** (H-201, H-202, validated, 22 rounds / 12 matches: 474 158 /
474 158 zero pads, 334 858 / 334 858 unit quaternions):

```
[S u8]  S&0x01: X Y Z f32 + u32 0   (16 B — the pass-0 "4-byte scalar before the quaternion" is this 0 word)
        S&0x02: qx qy qz qw f32     (16 B)
        S&0x04: u8 ; S&0x08: u16 ; S&0x10: attachment list (not decoded; projectiles M = 0xC0 / 0xE0)
```

Bit 0x80 of M means "transform", not "position": `0x02B8` has a transform
without position. The body quaternion is pure yaw; the aim (with pitch) is in
the D group, bit 1.

**Lists L** (H-203, validated, 22 rounds / 12 matches: Y ∈ {0, 0x0101} in
5 196 942 / 5 196 942 lists):

```
[nL u8]  nL × ( [X u16][a u8][cnt u8]  cnt × item  [Y u16] )
item = [type u8][hash u32][payload]
payload (H-204, probable — 100 % conforming, but the ref targets are unknown):
  0x00: XYZ, f32 1.0, quaternion, f32 weight in [0,1]   (36 B)
  0x04: XYZ, f32 1.0, quaternion, u32 0xFFFFFFxx         (36 B)
  0x03: u16 idx, ref u64 F0, u32 0, f32 1.0               (18 B)
  0x07: u16 idx, ref u64 F0, u32 0, u32 0xFFFFFFxx        (18 B)
  0x0B: u16 idx, ref u64 F0, u32 0, f32, f32              (22 B)
```

The pass-0 "bone count 6/7/8" is nL. Item hashes named by exact CRC32:
`0x58988870` LeftFoot, `0x9B14362C` RightFoot, `0xB675F36C` LeftHand,
`0x75F94D30` RightHand (see "Bone Data"), and (pass 2, H-115, validated on
8 rounds / 8 matches) `0xB95094E1` LeftToeBase, `0x42BE0FCB` RightToeBase:
type `0x00` items whose position is 0.148 m (constant bone length, p10 = p90)
from the foot of the same side (99.3 %; other side: median 0.64 m) and lower
than it (99.5 %). Mixamo naming.

**Item refs** (pass 2, H-227, validated on 24 rounds): the ref8 of an item
`0x03` / `0x07` / `0x0B` is always the **parent field** (`+0x29`) of a SPAWN:
6 619 228 / 6 619 228 (control ref + 1: 0.07 %). Either the parent of the
carrier's own SPAWN (pawn: 4 593 428), or the parent of another entity, which
is then unique (1 399 001 for pawns; hands → weapon `0xF8017953` or entity
`0x24A9CE56`, i.e. the object held, probable).

**Key byte a, weights and fixed offsets** (pass entity-4, H-1000..H-1006,
Y11S1 and Y11S3, validated on held-out rounds; the key is `[X u8][0][a u8]`
in both seasons):

- `a` of the hand lists X = 2 `[07:RightHand 07:LeftHand]` and X = 1
  `[07:LeftHand 07:RightHand]`, and of the world-frame feet list X = 0, Y = 0
  `[00:LeftFoot 00:RightFoot]`: 3 = the pawn is closer than a distance T to
  the recorded point of view, 0 = farther. T is a property of the recording
  seat (about 15.7-15.95 m in Y11S1, 17.65-18.65 m for a Y11S3 player,
  11.0 m for a Y11S3 spectator), not a constant of the format.
- Weight (last f32) of the world-frame feet: key (0, 3) fade in
  sin(π/2 · t / 0.30 s) then exactly 1.0; key (0, 0) with Y = 0 fade out
  1 − sin(π/2 · t / 0.20 s). The toes `LeftToeBase` / `RightToeBase` of the
  key (0, 1), Y = 0, carry the same weight as the feet of the same update.
- `SOCKET_ATT_Gun3rd` (`0x02325860`) XYZ on the key (2, 2): one of three
  fixed offsets set by the object held, (0, 0, 0), (0, 0.01, 0) or
  (0, −0.05, 0.03).
- Kiba Barrier (SPAWN chain `0x9A86604C, 0xC09B72AE, 0x24A9CE56,
  0x85637E76`), list X = 1, a = 1, Y = 0 of 36 type `0x00` items `Bone036`
  … `Bone001`: XYZ on the ray at 10° · (k − 1) in the plane of the entity's
  Transform, u32 0 instead of f32 1.0, quaternion = q_Transform ⊗
  Rz(10° · (k − 1) − 90°), weight = linear ramp 0 → 1 in 1.30 s.

**P packet** (H-206, probable, 22 rounds / 12 matches):

```
[S u8]  S&4: [u16 len][hash u32][len-4 bytes]        fixed-size block per hash
        S&8: [u8 n] n × [hash u32][u32 1][f32]        only hash seen: 0xA5B2F3A5, n = 1
```

Blocks: `0x42D554AB` (player, 717 bytes, word 0 = `0x02B5`: 716 824 / 716 824),
`0xAA075363` (class 266, 72 bytes), `0xF288B395`, `0x190A55AD`, `0xECBB4B55`,
… Content opaque, except in the player block (H-207, probable, 20 rounds / 12
matches): `+0x140` f32 horizontal speed (m/s; ratio to ground truth median
1.04), `+0x034` (copied at `+0x144`) movement direction, `+0x030` target
speed. Offsets are counted after the block hash.

Pass 2:

- `S&2` (H-231, probable): `[u8 n]` n × (u32 value, u32 category), read
  **before** the `S&4` block; category `0x039758B9` appears at the death
  (animation tags, probable). `S&0x10` and `S&0x01` are not decoded.
- Player block words (24 rounds; offsets after the block hash):

| Word | Meaning | Status |
|------|---------|--------|
| `+0x004` | 0 → 1 at the **death** (PLS → 4 within −8…+1 tick: 172/172; survivors 0: 59/59; never 1 → 0) | validated (H-221 corrected) |
| `+0x064` → 6, `+0x0AC` 0 → 2, `+0x0B4` → 5, `+0x254` f32 1.0 → 0.0 | change at the death (172, 146, 144, 146 / 172) | probable |
| `+0x03C` | last hit zone: ∈ {1, 17} ⇔ headshot 133/133 (rule found afterwards on the same data) | probable (H-223) |
| `+0x128` | = 5 ⇒ headshot 42/43 | probable (H-223) |
| `+0x150`, `+0x10C`, `+0x154` | ADS: `IsAiming` = 1 ⇒ `+0x150` = 1 91.6 %, = 0 ⇒ 2 87.1 % | probable (H-224) |
| `+0x0B0`, `+0x0FC` | lean (−90 / 0 / 90) and its flag; no ground truth | probable (H-224) |
| `+0x198` | yaw angular speed, opposite sign (corr. −0.596, n = 240 194) | probable (H-225) |
| `+0x0BC` | ≠ 0 only for Blackbeard, Blitz, Clash (shield) | probable (H-226) |
| `+0x050`, `+0x088`, `+0x298`, `+0x29C` | ≠ 0 only for Blackbeard, Blitz, Buck, IQ, Nomad | probable (H-226) |
| `+0x0A4`, `+0x0A8`, `+0x220`, `+0x230` | ≠ 0 only in attack (28 operators) | probable (H-226) |
| `+0x078` | object in hand (1, 2, 3, 4, 9, 0xB) | probable (H-226) |
| `+0x118` | melee word: 0 outside a blow; 5, 6 or 7 during a knife, punch, kunai, shield or hammer blow (0.84 s; hammer 1.5 s), contact 0.25 s after it turns non-zero (hammer 0.55 s). Same word at `+0x114` in Y11S2 (`0x93FD52AC`) and `+0x120` in Y11S3 (`0x2405010A`). 4 557 / 4 570 blows of the destruction data (melee, punch, sledgehammer causes) and 12 / 12 melee kills on 725 Y11S1 to Y11S3 rounds; blind (357 Y11S3 rounds): 2 191 / 2 192 melee hits explained by a blow | validated (H-1620, H-1621) |
| `+0x08C`, `+0x098`, `+0x0CC` | name hashes `Undefined`, `Started`, `Finished` `0x5F39C96A`, `Intro`, `Outro` `0xD39CCF1A` | names probable (H-116); **not a round state**: `+0x098` cycles Undefined → Started → Finished → Undefined in ≈ 5 s mid-round (63 changes) |

- Weapon block `0xAA075363` (H-228, probable, strong): `+0x00` = 0x10 and
  `+0x14` = 0x30 (100 %); `+0x04` = weapon state (0 idle, 4 ↔ 5 at each shot,
  3 after a burst, `0x23` → 1 → 2 reload probable); `+0x08` f32 = duration of
  the state (in 4/5: interval between shots, 220–1 016 rounds/min). Shots
  (transitions to 4/5) 8 555 vs 8 601 `TotalAmmo` drops; a drop with a shot
  within ±20 ticks 98.3 % both ways (control +300 ticks: 34 %).

**D properties, player** (H-208, probable; bit 1 validated, 22 rounds / 12 matches):

```
[u32 mask] fields in this order of bits: 1, 3, 4, 5, 6, 7, 8, 10, 19, 20, 15, 16 ; then [u8 n][n bytes]
bit 1: 16 aim quaternion (yaw = transform yaw, median 0.001°, p90 0.15°; pitch p10/p90 −6.9°/+8.7°)
bit 3, 4, 7, 8: 4 ; bit 5: 8 ; bit 6: 19 ; bit 10: 24 ; bit 15, 16: 1
bit 19: [u32 n] n × (hash, f32) ; hash = 0xDB16A235 (790 771 items) or 0x72803565 (2 807)
bit 20: 8 (0xA644FE30 + f32)
```

The order is **not** the increasing bit order: the one-byte fields of bits 15 and
16 come after bits 19 and 20. Earlier versions of this document and of
`cmd/coverage` read them in increasing order. Both orders consume the same number
of bytes when bit 19 is absent, so the group still ended exactly, with the bit 20
hash 1 or 2 bytes off in 31 252 of 248 100 groups (12.6 %, 79 rounds). With the
order above, the hash is in place in 249 244 / 249 244 groups, and 1 247 more
groups read exactly. Control, with bits 3 and 4 moved last instead: in place in
183 419 groups only. `cmd/coverage` now also rejects a group whose bit 20 hash is
not `0xA644FE30`. The relative order of bits 15 and 16 is not established, as both
are one byte long.

**D properties, weapons** (H-212, probable; class read from the last hash of
the SPAWN class chain, `0xF8017953`, sizes 266 and 262): `[u8 n]` n ×
`[u8 tag][value]`, tag 0x02 / 0x03 → 2 bytes, 0x04 → 6 bytes, and (pass 2,
H-229, probable) 0x06 → 46 bytes, 0x0A → 14, 0x09 → 10:

```
0x06 (46): u16, origin XYZ f32, f32 1.0, unit direction f32 × 3, f32 0, f32, f32 distance, u32   shot trace
0x0A (14): u16, u32, f32 (≈ 9.37), f32
0x09 (10): u16, ref8 F0
```

231 712 / 234 726 records read exactly (98.7 %, 91.0 % without the new tags).
Trace origin 1.28 m (median) from the nearest pawn (random pawn: 14.65 m);
direction norm 1.0000. Sent far more often than shots (121 k traces for
≈ 10 k shots). The first f32 after the direction is longer and its meaning is
unknown; the second one is the distance to the impact (H-229, probable: ends
within 0.3 m of a decal in 80.1 % of the Y11S1 traces and 79.6 % in Y11S3,
against 13.5 % and 11.9 % for the first). Tag 0x02 is followed by 4 × id64 when
its second byte is 0x10, and tag 0x0A has 8 more bytes when its u32 is 8
(framing only).

**Drones** (class `0x16F69084`, SPAWN 154; pass 2, H-230, validated on 24
rounds): long form of the 0x40 group, 120 bytes:

```
[ref8 = own entity][u8 0][f32 60.0][01 00 01][8 × id64 (40 bits)][15 × 0][XYZ f32][13 × 0]
```

The f32 is 65.0 in a few drone records, and for one object per map created with
archetype `0x62` in spectator recordings. That object jumps between the players:
probably the spectator camera, and the f32 its field of view.

27 185 / 27 291 conforming (99.6 %); XYZ within 0.5 m of the transform
position 27 259 / 27 271. The 8 id64 are **not** player accounts (0/218 328).
The same 80 bytes follow `01 00 80 00` in the transform attachment list.
Short forms (16, 17, 27, 35 bytes) are not decoded.

**Pawn group M&0x04** (pass 2, H-231, probable): `[u8 mask]` then bit0 u8
(0–4), bit1 u8, bit3 u32 (= 4), bit2 account id64, bit4 u8, in that order, at
the end of the record. Forms `0x0F` (15 B) and `0x07` (11 B) when the pawn is
created, `0x10` (`10 00`) 0–9 ticks after the death marker. The id64 is the
account of the pawn's player 234/241.

### SPAWN body (H-210, validated: 8 613 / 8 613, 22 rounds / 12 matches)

```
+0x00 ref u64 (echo)    +0x08 u32 0    +0x0C XYZ f32    +0x18 quaternion
+0x28 u8 flags {0,1,3}  +0x29 parent ref u64 (0 or F0)
+0x31 [u32 n] n × class hash
      asset id u64 ; u32 0 ; [u32 m] m × (value u64, slot hash u32, category u32)
      17-byte tail (u64 id or 0, then 9 × 0)
size = 90 + 4n + 16m
```

The SPAWN "counter" (494, 146, …) is the record size, a function of (n, m).
Player (494): n = 5, m = 24 equipment pairs (see "Slot auxHashes"). The pass-0
"hashA at +60" falls inside the asset id when n = 1.

Archetype `0x62` (H-211, probable): 127-byte body = SPAWN body (n = 1, class
`0x351CA56E`, m = 0) + full transform `[S=0x1F][XYZ+pad][quat][u8 1][u16
0x8000][u8 0]`. About 17 records per round (in the prelude block) have class
`0x725A7F58` or `0x2959F6D0` instead (2 883 / 3 260 conforming).

### Object UIDs (H-1100..H-1104)

Many 64-bit little-endian values of the streams are UIDs of game objects:
weapons, gadgets, weapon attachments, skins, FX, decals, destruction inputs,
animations. `format.LookupUID` names them from `format/uids.csv`, built from
the public list `uidToName.txt` of ArtemisDevGroup/Chisel (MIT, 2024, see
`THIRD_PARTY_NOTICES.md`). Only UIDs seen in at least two matches of the
reference replays are kept. The list dates from 2024: newer objects (for
example PMR90A2, Reaper MK2, XK23) and many weapon-slot UIDs are missing.

- **Identity (H-1100, validated on 52 held-out rounds, 14 matches):** the
  values are real UIDs, not chance. A round holds 373 (Y11S1) and 400 (Y11S3)
  distinct UIDs (median), against 0 to 17 with shuffled bytes or a
  transformed UID list. 96 % of the occurrences are in `EntityChannel`, then
  `FXChannel`, `DecalChannel`, the prelude and `HUDChannel`.
- **Weapons (H-1101, validated):** the `PrimaryWeapon` / `SecondaryWeapon`
  pair values of a player SPAWN are `InstanceOf-<weapon>` UIDs of the
  operator's loadout (568 / 568). The kill-feed weapon is one of the killer's
  two named weapons (219 / 227; the 8 others are weapons missing from the list).
- **Attachments (H-1102, validated):** in the SPAWN pairs
  `[value u64][key u32][category u32 = 0]`, the value of the keys `Sight`,
  `Grip`, `Barrel`, `Magazine`, `Underbarrel`, `WeaponSkin` and
  `WeaponAttachmentSkinSet` is a UID of the matching type
  (`WeaponAttachmentSight`, …; 10 463 agreements, 0 disagreements). A value of
  0 is probably an empty slot. `WeaponAttachmentSkin` UIDs are never pair values;
  they sit 16 bytes after an attachment UID, probably in the 17-byte tail of
  the attachment's own SPAWN (probable).
- **Gadgets (H-1103, validated):** an operator's unique gadget UID only
  appears in rounds where that operator is played (169 / 169; 0 of 2 468 in
  the control).
- **Impacts (H-1104, probable):** `FX_Impact_<Material>` (`FXChannel`) and
  `DecalInfo_<Material>_DecalInfo-{Blocked,Penetrated,Exit}`
  (`DecalChannel`) of the same position agree on the material in 81 to 88 %
  of the cases (21 % at random). The meaning "material hit" has no ground
  truth in the replay.

Coverage: the SPAWN pairs above and the SPAWN asset ids that are named
`Weapon` or `Gadget` UIDs are `decoded`. Any
other named UID of at least 2^33 is `probable` (object known, role of the
field not known). UIDs below 2^33 have the form `[u32][u32 1]` and are not
marked, because they cannot be told apart from a 32-bit value followed by a 1.

## Movement Packets (analyzer view)

### FC-UPDATE (Position/Rotation)

**Archetype**: `0xFE857360` (LE bytes: `60 73 85 FE`)

```
Offset from pattern (i = first byte of pattern):
  -12..-9   Entity ref low 32b (u32 LE, F0-prefix for game entities)
   -8..-5   Entity ref high 32b — always 0 (the engine's u64 id is sparse)
   -4..-1   Packet size (u32 LE)
    0.. 3   Pattern [60 73 85 FE]
    4.. 5   Type field (u16 LE, bitfield)
   +6..+7   Echo of entity ref low 16b
    8+      Payload
```

> **NOTE**: an earlier revision of this doc placed the entity ref at
> `-16..-13` and the packet size at `-8..-5`. Those positions hold zero /
> arbitrary bytes; the real layout matches `dissect/movement.go`
> (`r.b[i-12:i-8]` for ref, `r.b[i-4:i]` for size).

**Type field bits** (pass-0 reading, superseded by "FC-UPDATE body" above):
- byte[0] is the group mask M; byte[1] is already data (transform sub-mask,
  list count…). Bit 7 of M means "transform present", **not** "position
  present" (`0x02B8` has no position).
- Type `0x0880`: drone view marker (no position data)
- `0x03xx` types: transform sub-mask 3 = position + quaternion; the "4 bytes
  before the quaternion" are the 0 word of the position vector (H-201).

**Position types** (with XYZ): `0x03B8`, `0x01B0`, `0x01B8`, `0x01C0`, `0x1Fxx`
**Property-only types** (no XYZ): `0x0440`, `0x0130`, `0x0420`, `0x0630`

### SPAWN Records

**Archetype**: `0xFE857361` (LE bytes: `61 73 85 FE`)

```
Offset from pattern (i = first byte of pattern):
  -12..-9   Entity ref low 32b (u32 LE)
   -8..-5   Entity ref high 32b — always 0
   -4..-1   Counter (u32 LE)
   +4..+7   Echo of entity ref low 32b
   +8..+11  Always 0
  +60..+63  hashA (u32 LE) — gadget/sub-type identifier
  +64..+67  hashB (u32 LE) — paired with hashA for some counter=146 entities
```

> **Pass 1**: see "SPAWN body" above for the full layout (H-210, validated).
> With n = 1 the analyzer's hashA / hashB fall inside the asset id u64: they
> identify the asset, they are not a free-standing hash pair.

> **NOTE**: an earlier revision of this doc placed the counter at `+8..+9` as
> a `u16`. Those bytes are always zero (high 16 bits of the entity-ref echo);
> the real counter is the u32 at `-4..-1`, matching `dissect/movement.go`
> (`r.b[i-4:i]`). Counters use the full 32-bit width — values up to 494
> appear in normal replays, so a `u16` read happens to truncate the field.

**Counter values** observed across 79 Y11S1 replays (31 038 SPAWN records,
by descending population):

| Counter | Per-match avg | Mapped meaning | Source |
|--------:|--------------:|----------------|--------|
| `98`  | 54.7 | projectile / VFX (paired with `266`) | distribution analysis |
| `94`  | 30.6 | unknown — not classified | – |
| `142` | 44.5 | secondary gadget (impact, claymore, jammer, …) | `dissect.classifySpawnCounters` |
| `130` | 43.9 | barricade (door / window / hatch reinforcement) | `dissect.classifySpawnCounters` |
| `146` | 35.4 | deployed gadget | `dissect.classifySpawnCounters` |
| `138` | 33.8 | primary weapon (or Azami Kiba, by spawn hash) | `dissect.classifySpawnCounters` |
| `126` | 33.5 | Alibi Prisma — and other counter-126 carriers | `dissect.classifySpawnCounters` |
| `254` | 29.8 | secondary weapon | `dissect.classifySpawnCounters` |
| `122` | 22.2 | unknown — short hashA values (`0x0000XXXX`) suggest spawn-point indices | – |
| `266` | 20.0 | projectile / VFX phase 2 (same hashA as `98`) | distribution analysis |
| `154` | 15.1 | player-controlled drone | `dissect.classifySpawnCounters` |
| `494` | 10.0 | player entity (one per loadout slot) | `dissect.classifySpawnCounters` |
| `150` | 5.7  | deployable secondary equipment (shield, …) | `dissect.classifySpawnCounters` |
| `158`/`162`/`110`/`90` | <0.1 | rare — undecoded | – |

> **`__9A` vs `__16` family pattern** (counter=142): every gadget hash with
> the `9A` low byte is a *placed* utility (jammer, battery, canister, kiba);
> every hash with the `16` low byte is a *thrown* explosive (C4 =
> `0x2D1E3B16`, plus 7 unmapped `XXXX_XX16` siblings). The low byte appears
> to be a class tag in the underlying name hash — useful as a fallback
> classifier when the exact gadget is not yet identified.

### SPAWN Gadget Identification (+60 / +64 from archetype)

| Counter | hashA @+60 | hashB @+64 | Gadget |
|---------|------------|------------|--------|
| 142 | `0x2D1E3A9A` |  | Mute Jammer |
| 142 | `0x2D1AAB9A` |  | Frost Welcome Mat |
| 142 | `0xD2F8F39A` |  | Bandit Battery |
| 142 | `0xFC72B39A` |  | Goyo Canister |
| 142 | `0x2D1E3B16` |  | Nitro Cell |
| 146 | `0x133B519A` | `0x0CC9B9B2` | Thunderbird Kóna Station |
| 146 | `0x133B519A` | `0x4F01B6B2` | Melusi Banshee |
| 146 | `0x133B519A` | `0x2D1C4FB2` | Jäger ADS |
| 146 | `0x1CA56E9A` | `0x2D1DAE35` | Mira Black Mirror |
| 138 | `0x9B72AE9A` |  | Azami Kiba Barrier |
| 150 | `0x1CA56E9A` |  | Deployable Shield |
| 126 | hash @+56: `0x45324600` |  | Alibi Prisma |

Resolved gadget name is exposed as `entities[].spawnGadgetName` in the JSON output.

### Gadget Inventory Counts

Late-file inventory records carry per-gadget primary/secondary counts:

```
[0x22 marker] [hash u32 LE] [0x04 type byte] [count u32 LE]
```

| Hash | Field |
|------|-------|
| `0x4FBDD114` | Primary gadget count — pass-1 name `Ammo`, followed by `MaxAmmo` `0xDC43B23E` (probable) |
| `0x44186B66` | Secondary gadget count — pass-1 name `Count`, u32 0..8 with sentinel `0xFFFFFFFF` (probable) |

Entity attribution: scan backward up to 128 bytes for a `0x22` or `0x23` marker
followed by an F0-prefix uint32 — that's the WEAPON / GADGET entity ref (not
the player entity ref directly; resolve via library `Loadouts.Primary/.Secondary`
entity refs). Exposed as `analysis.gadgetInventory[]` in JSON output.

## Bone Data — the "head / chest" bones are the feet (H-205, validated, 22 rounds / 12 matches)

The two byte signatures the analyzer reads are items of the player **list
group** (see "Lists L" above), not head and chest bones:

| Signature | Item | Proof |
|-----------|------|-------|
| BMA `02 00 70 88 98 58` | `cnt = 2`, type `0x00`, hash `0x58988870` = crc32("LeftFoot") | exact CRC32 |
| BMB `00 2C 36 14 9B` | end of the previous item, type `0x00`, hash `0x9B14362C` = crc32("RightFoot") | exact CRC32 |

Payload (36 bytes after the hash, item type `0x00`, H-204):

```
[0:12]  X Y Z f32   — foot position (list X=0,a=0: local frame; list X=0,a=3: world frame)
[12:16] f32 1.0
[16:32] quaternion  — foot orientation (NOT an aim direction)
[32:36] f32 weight in [0, 1]
```

- World-space feet (list X=0, a=3) sit 0.36 m (median horizontal distance)
  from the root point and 0.11 m above it (n = 163 140 × 2); no item is ever at
  head height (~1.5 m). In the local frame, z median 0.11 m.
- The analyzer's former `hoX…hqW` / `coX…cqW` JSON fields equal the LeftFoot /
  RightFoot items in 98.8 % of frames (pass-1 decoder, 1 round). They are now
  published as `lfoX…lfqW` / `rfoX…rfqW`.
- `leftFootYaw` / `leftFootPitch` (formerly `headAimYaw` / `headAimPitch`,
  body quat × BMA quat) are a foot orientation, not an aim. The aim quaternion of a player is bit 1 of the
  player D group (H-208).
- Other named items: `0xB675F36C` LeftHand, `0x75F94D30` RightHand (type
  `0x07`, attached to another entity — weapon?).
- The former statement "R6 replays persist only head and chest bones" is wrong:
  a player record carries a set of lists (feet in two frames, hands, other
  transforms), see H-203.

### Two Bone Extraction Implementations

| Aspect | `dissect/movement.go` (streaming) | `analysis/bone.go` (batch) |
|--------|-----------------------------------|----------------------------|
| Trigger | Inline after each FC-UPDATE packet | Post-hoc full-buffer pass |
| Attach to | The just-appended PositionUpdate | Nearest position frame by binary offset |
| Entity resolve | Implicit (last PU's entity) | Backward scan for `60 73 85 FE` → entity ref at `-12` |
| BMB window | 10 bytes after BMA Section A | Same: `[BMAstart+36, BMAstart+46]` |
| Per-binary scan cost | O(packets) | O(bytes) for BMA hits + O(500) backward per hit |
| Coverage on R06 (25 619 player frames) | n/a (library doesn't expose to analysis) | 87.6% per frame |

## Ammo Events

**Pattern**: `77 CA 96 DE` (4 bytes)

```
  -8..-5   Weapon entity ID (u32 LE, F0-prefix)
  -4..-1   Zero padding (00 00 00 00)
   0.. 3   Pattern [77 CA 96 DE]
   4+       TLV fields (repeating)
```

**TLV field format**: `[04] [value u32 LE] [22 or 23] [hash u32 LE]` (10 bytes each)

**Property hashes** (pass-1 names, H-104, probable — 22 rounds / 12 matches:
`0 ≤ TotalAmmo − AmmoLeft ≤ MagazineSize + 1` in 11 587 / 11 587 cases):
| Hash | Name | Meaning |
|------|------|---------|
| `0x29C80A40` | `TotalAmmo` | Decrements by one per shot (pass-0 "current magazine") |
| `0x3E6D5B6D` | `AmmoLeft` | **Reserve**: drops by one magazine on reload (pass-0 "loaded" was wrong) |
| `0xAA4BBC34` | `MagazineCount` | Number of magazines (pass-0 "reserve") |
| `0x0A44F556` | `MagazineSize` | Magazine capacity |
| `0x219E95DE` | — | Grand total (pass-0 reading, not re-tested) |
| `0x653E26DD` | — | Running total (pass-0 reading, not re-tested) |

The `77 CA 96 DE` pattern and the `[04][u32][22|23][hash]` "TLV fields" are
the end / start of consecutive operations of the property stream (`… u8len=4
val4` followed by the next `22` / `23` op).

## Weapon Init Blocks

**Pattern**: `5F 85 CC 85` (last 5% of binary)

Two sub-types:
- **Type A**: byte at +4 = `0x1A`, weapon EID at +9
- **Type B**: byte at +4 = `0x22` and +5 = `0x14`, weapon EID at +16

Weapon EIDs are F0-prefix, matching ammo events. Two team clusters: DEF at ~98.5%, ATK at ~99%.

## Equipment Loadout

16-byte records in the header area (first 25% of file):

```
[GameID u64 LE] [auxHash u32 LE] [category u32 LE]
```

Categories:
- `0x16` / `0x18`: operator (solo/ranked)
- `0x0A`: weapon
- `0x03`: gadget

### Slot auxHashes (CRC32 of slot name)

These 16-byte records are the m equipment pairs of the player SPAWN body
(H-210). Slot keys validated (H-101, 22 rounds / 12 matches): 220 / 220 player
SPAWNs carry the four CRC values below, and the hex values listed by earlier
revisions of this doc (`0xC2C7C124`, `0x651572EE`, `0x70DAB934`) never occur.
The decimal values used by the analyzer were always the right ones.

| auxHash (decimal) | auxHash (hex) | Slot | Category |
|-------------------|---------------|------|----------|
| `3268402276`      | `0xC2CFDC64`  | PrimaryWeapon | `0x0A` |
| `1696241262`      | `0x651A966E`  | MeleeWeapon (session-variable IDs) | `0x0A` |
| `1893246388`      | `0x70D8A5B4`  | SecondaryWeapon (canonical IDs — preferred) | `0x0A` |
| `2606078005`      | `0x9B559835`  | Reinforcement (defender wall reinforcement) | `0x03` |
| `2947831256`      | `0xAFB455D8`  | SecondaryGadget (universal throwable / utility) | `0x03` |
| `497232904`       | `0x1DA32C08`  | **PrimaryGadget** (signature gadget — Bandit's SHOCK WIRE, etc.; not "OperatorGadget") | `0x03` |

The 24 pair keys of a player are constant: weapons `0x0A` (Primary, Secondary,
Melee, `0x3FAFE46C` unnamed), gadgets `0x03` (PrimaryGadget, SecondaryGadget,
TertiaryGadget `0x8B142041`, Drone `0x2F4A3E60`, RappelGadget `0xE8097618`,
Reinforcement), cosmetics `0x00` (Uniform `0x3991402B`, Headgear `0xC3CEE486`,
CharacterSet `0xB11FC381`, OperatorCardBackground `0x4EEE953C`,
OperatorCardPortrait `0xBAAD6C77`, …) and `0xD801464E` in category `0x02`.
Drone / RappelGadget are filled on the attack side, Reinforcement on the
defense side (≈ 87 %; the exceptions suggest player entities swapped in the
ground truth).

Per-player loadout block ≈ 506 bytes; defender blocks come first, then attackers. The
`MeleeWeapon` slot stores session-variable weapon IDs (`0x38C8D6___` family) that change
per match. The `SecondaryWeapon` slot stores canonical hashes that resolve to weapon names
via `gameItemNames` — always prefer `SecondaryWeapon` over `MeleeWeapon`.

### Ammo Hash2 slot identifiers

The Hash2 field in `AmmoUpdate` records identifies which slot the update is for:

| Hash2 | Slot |
|-------|------|
| `0x00000000` | Primary weapon |
| `0x29C80A40` | Secondary weapon |
| `0xAA4BBC34` | Throwable / grenade |
| `0x653E26DD` | Operator-specific gadget |

## Timer Ticks

**Pattern**: `1F 07 EF C9 04 [seconds u32 LE]`

Countdown timer (seconds remaining). Prep phase: counts down ~44s. Action phase: counts down ~180s.

## Kill Events

**Kill indicator**: `22 D9 13 3C BA` (5 bytes)

```
+0         Attacker username length (1 byte)
+1..+N     Attacker username (ASCII)
+N+1..+N+15  Skip 15 bytes
+N+16      Target username length (1 byte)
+N+17..+M  Target username (ASCII)
+M+1..+M+56  Skip 56 bytes
+M+57      Headshot flag (0 or 1)
```

**"DBNO marker"** `22 96 E2 29 7F` = op `0x22` of `Duration` `0x7F29E296`.
**It is not a DBNO marker** (pass 2, H-324, validated on 24 rounds): it is
carried by a killfeed message the game re-writes when another message is
created. `analysis.binaryFeedback` still emits a `dbno` event when it is within
±256 bytes of a kill (flagged unreliable in `dataQuality`); the dissect
library no longer converts kills into DBNOs. Real DBNOs: `PlayerLifeState → 3`
of the victim's `PlayerLifeViewModel` (see "Players, life and deaths").

### Kill TLV Hashes

After the kill indicator, TLV fields with these hashes:

| Hash | Meaning |
|------|---------|
| `0xD13DA88D` | **Attacker team index + 1** (u32) — `1` for team 0, `2` for team 1. **Validated** 220 / 220 (20 rounds / 12 matches): this is the team field |
| `0x3187B853` | **Victim team index + 1** (u32) (decoded R06) |
| `0x70DE98C1` | `KillerColor` (u32: 1 or 2) — **not** team + 1 (115 / 220): a per-round colour of the killer's team (consistent within a round 440 / 440, the 2 teams always differ). Probable |
| `0x700F19AC` | `VictimName` (string) |
| `0x507B2E78` | `VictimColor` (u32) — same remark as `KillerColor`. Probable |
| `0x4EA45BC3` | **Headshot flag (u8: 0x01)** — `IsHeadshot` |
| `0x65DD6CF8` | **Canonical weapon hash for this kill** (u64) — consistent across kills with same weapon |
| `0x41B24805` | `Index` (u32, values 0..2) — not a cumulative kill count. Probable |
| `0x7F29E296` | `Duration` (f32, always 5.0 in the Y11S1 corpus) — pass-0 "DBNO marker". Probable |
| `0xF32D7DF5` | `StartAnimation` (always 1) — pass-0 "DBNO finish flag". Probable |
| `0x56B4E07A` | DBNO knocker team (u32) |
| `0xD241FB6C` | DBNO finisher team (u32) |

### Extended Kill TLVs

Additional TLV fields. Present from Y9S2+ (one or two TLVs absent in Y9S1). Scanned in a 256-byte window around each kill marker. Each TLV: marker (`0x22` or `0x23`) + hash u32 LE + type byte + value. Type bytes: `0x01`=u8, `0x04`=u32, `0x08`=u64.

Distributions verified across **402 kills** from **85 replays** spanning Y9S1, Y9S2_Beta01, Y10S3_Alpha02, Y11S1_Alpha03.

| Hash | Type | Decoded Meaning |
|------|------|-----------------|
| `0x790009E3` | u64 | `Message` — localized-string id (high byte `0x65`, 106 / 106) or `FF×8` (probable, H-108) |
| `0x8F0292B5` | u8  | Reserved — always `0` across all 402 kills |
| `0x5BC4BC84` | u32 | **Y11-introduced kill metadata** — pre-Y11 always `1`; in Y11S1 splits 61%/39% between `1`/`2`. Specific semantics undecoded — possible candidates: wallbang flag, DBNO-finish flag, marked-target kill, or new Y11 mechanic |
| `0x37BF3E90` | u32 | Always `1` — kill-type marker |
| `0xD13DA88D` | u32 | **AttackerTeam + 1** (`1`=team 0, `2`=team 1) |
| `0x3187B853` | u32 | **VictimTeam + 1** |
| `0x0B64ADA5` | u32 | Reserved — always `0` across all 402 kills |
| `0x65DD6CF8` | u64 | **Canonical weapon hash** — same value across all kills with the same weapon |
| `0x4EA45BC3` | u8  | **Headshot flag** — corroborates the byte-offset headshot bit |

#### Sub-stream Kill TLVs (PR #5 — 4 new) — decoded semantics

| Hash | Type | Field | Meaning |
|------|------|-------|---------|
| `0x6C463718` | u32 | `roundTimeMs` | **`TimerInMilliseconds`, a countdown** in ms (−1 000 ms per second 4 004 / 4 025, pass 2, H-113), not "ms since round start" |
| `0xC9527BDD` | f32 | `killDamage` | **`PreviousHealthRatio`** — the `HealthRatio` before the lot (376 / 387 vs 11 / 387 for the control). Probable. Not a damage value |
| `0xFB9DBF08` | f32 | `killRange` | **`HealthRatio` = Health / MaxHealth** — validated 852 / 854 (20 rounds / 12 matches). Not a range |
| `0xA5F688E7` | u32 | `hitZone` | **`PlayerLifeState`** (probable): 0 ⇒ health > 0 (268 / 268), 2 / 3 / 4 around DBNO and deaths, same distribution for headshots and body shots. **Not a hit zone** |

> The JSON fields are now `previousHealthRatio`, `healthRatio` and
> `playerLifeState` (formerly `killDamage`, `killRange`, `hitZone`).

#### Sub-stream Duplicate Records (PR #4)

Y11S1 emits each kill TWICE — once in the primary stream and once in a parallel
sub-stream that carries additional metadata. Instead of skipping the duplicate
(as older code did), the scanner now merges TLVs from the duplicate into the
first event by key `(type, attacker, target)`:

| Hash | Type | Field | Meaning |
|------|------|-------|---------|
| `0x2219EC10` | u8  | `substreamFlag` | `1` = this record was produced by the secondary sub-stream |
| `0xEDB81094` | u32 | `extraEnumA` | observed `0..4` |
| `0x694D0B82` | u32 | `extraEnumB` | observed `0..3` |
| `0xC470472F` | u32 | `extraEnumC` | observed `2..5` — pass-1 name `KillCount` (probable) |

### Per-Entity TLV Catalogue (0x23 marker)

Beside the kill-record TLVs, the binary stream carries a large catalogue of
per-entity property updates encoded as
`0x23 [ref8] [hash u32 LE] [type] [value]` — the `0x23` operation of the
property stream (H-302; the "type" byte is the value length). The entity ref is the F0-prefix
id of the SPAWN entity (or a sub-entity that does not get its own SPAWN —
common for world-state and animation sub-objects).

Hashes that occurred more than 1 000 times across a 79-replay corpus, with
the value type observed and our best current interpretation. Items marked
**probable** match a clear value pattern but have not been cross-validated
against game behaviour; treat them as hints, not contracts.

| Hash | Type | Occurrences | Distinct entities | Probable meaning |
|------|------|------------:|------------------:|------------------|
| `0xA374F4B6` | u32 | 697 184 | 1 369 | `SpreadPixelAmount` of `WeaponReticleViewModel`: reticle spread in pixels, 0 to about 250, grows and shrinks smoothly (H-577; not a tick counter) — **probable** |
| `0x6C463718` | u32 | 337 182 | 79 (one per replay) | `TimerInMilliseconds` of `MatchTimerViewModel`: round **countdown** in ms (pass 2, H-113, probable; also re-used as kill TLV `roundTimeMs`) |
| `0xA80080B0` | u8 | 76 146 | 3 294 | Boolean flag — active/inactive state — **probable** |
| `0xD373835C` | f32 | 68 591 | 942 | Animation lerp 0..1 — **probable**. Pass-1 name: `ProgressRatio` (probable). |
| `0x54E5D055` | f32 | 69 725 | 138 | Animation lerp 0..1 — **probable**. Pass-1 name: `RefillRatio` (probable). |
| `0xCA9998AF` | u64 | 27 515 | 1 667 | Sentinel `0xFFFFFFFFFFFFFFFF` — points to SPAWN system. Pass-1 name: `LocationName` (probable). On a `LocationViewModel`, element 0 of the array (op `0x26`) is the name of the room of a player, in Y11S1 and Y11S2 (H-1900, probable). |
| `0xC13FD73B` | u8 | 25 454 | 4 810 | Boolean flag — visibility / replication-side — **probable**. Pass-1 name: `IsEquipped` (probable). |
| `0xC1406A0D` | f32 | 22 898 | 3 766 | Values cluster 88..110, sometimes 0 — possibly speed scalar or anim timer. Pass-1 name: `Angle` (probable). |
| `0x0AD3AA3E` | u64 | 14 317 | 2 850 | Entity ref (parent / owner) — **probable**. Pass-1 name: `UniqueID` (probable). |
| `0x6252FDFF` | u32 | 13 122 | 6 382 | Small enum 0/1/2 — **probable** state field. Pass-1 name: `State` (probable). |
| `0xC9EF071F` | u32 | 12 944 | 79 (one per replay) | `TimerInSeconds`: round countdown in whole seconds (the analyzer's timer ticks) |
| `0x2477AC66` | u32 | 12 819 | 1 398 | Small enum 0..3 — **probable**. Pass-1 name: `EquippedWeaponType` (probable). |
| `0xEC0D4FF6` | f32 | 10 477 | 20 (one per 20/79 replays) | f32 0..1 lerp — candidates: defuser progress, drone deploy anim |
| `0xD48DDCA4` | u8 | 10 065 | 789 | Boolean flag — **probable**. Pass-1 name: `CanFire` (probable). |
| `0xA436B096` | f32 | 9 557 | 73 | Animation lerp 0..1 — **probable** |
| `0x88BE9E0E` | u64 | 8 655 | 7 482 | "Session item id" — families `0x1F1E397...`, `0x516BC...` — session-scoped instance IDs |
| `0xAFB7ACBC` | u8 | 8 363 | 1 679 | Always `1` — sub-stream presence marker — **probable** |
| `0x804FDAEC` | u32 | 6 837 | 948 | Small counter — **uncertain**. Pass-1 name: `MatchScore` (probable). |
| `0xD55F88F8` | u8 | 6 508 | 1 001 | Boolean flag — **probable**. Pass-1 name: `IsReloading` (probable). |
| `0x78B46D4F` | u8 | 6 175 | 941 | Boolean flag — **probable**. Pass-1 name: `IsAiming` (probable). |
| `0x4E254E7C` | u64 | 26 | 21 | **Operator role-portrait id** — matches `roleImage` of player-header records — **probable** |

## Health Property

> **Warning (D-4, H-310).** `0x4171D3C3` is **not player health** (validated
> on 22 rounds / 12 matches). It is a float parameter of list 4 of section
> `0xD354FE63`, carried by 70–154 non-F0 ids per round and never by a player
> ref (0 F0 id on 22 / 22 rounds), most of them with one value, 0.0. The
> analyzer's `healthUpdates` attach these records to players by byte
> proximity: they are artefacts (up to 18 "health = 0" for the same player)
> and must not be used as player health. Player health is `Health`
> `0xC9762625` / `MaxHealth` `0x72A64911` / `HealthRatio` `0xFB9DBF08` in the
> property stream (one health object per player, linked from the player
> object by property `0xC4DC5441`; 20 / 20 rounds). Pass 2: deaths are dated
> by `PlayerLifeState → 4`, not by `Health` (written at only 45 % of the
> deaths); the analyzer publishes the series as `analysis.playerLife` (see
> "Players, life and deaths").

**Hash**: `0x4171D3C3` (in post-80% region)

Record format: `[ref8 8B] [hash 4B] [value f32 4B]` = 16 bytes

Values: `0.0` (dead), `100.0` (full), intermediates = damage taken.

**Co-located properties** (same ref8 block) — pass-0 readings. All are
unnamed `[id8][hash][f32]` records of `0xD354FE63` list 4; their meaning is
not established:
| Hash | Meaning |
|------|---------|
| `0x848F67CF` | Time-related float |
| `0xF634093A` | Hit/tick counter |
| `0x475BB68B` | Damage rate — **decoded as hit type** |
| `0xC2D846F8` | Max health (0 or 100) |

**Damage-rate → hit-type decoding** (exposed as `healthUpdate.hitType`):

| Damage rate value | Decoded `hitType` |
|-------------------|-------------------|
| `0.067` (±0.005) | `"dot"` — gas/poison/bleed tick |
| `0.133` (±0.005) | `"bullet"` — direct firearm hit |
| other | `""` — unknown / not applicable |

## Scoreboard

| Pattern | Field |
|---------|-------|
| `EC DA 4F 80` | Cumulative score (u32) |
| `1C D2 B1 9D` | Kill count (u32) |
| `4D 73 7F 9E` | Assist count (u32) |

Offset -18 from pattern: marker `0x23`; offset -17 to -14: 4-byte player ID.

## Camera Frames

**Signature**: `[0xa5b2f3a5] [0x01] [varies 4B] [0x02] [qx qy qz qw]`

Entity ID: scan forward after quaternion for archetype `0xFE857360`, entity ref at -12 from archetype.

> **Pass 1 (H-209, validated on 20 rounds / 12 matches): false pattern.**
> `A5B2F3A5 01000000 f32` is the `S&8` item `[hash][u32 1][f32]` of a P packet
> (334 596 / 334 596 signatures), and `02000000 + quat` is the player D group
> with mask 2 (96.2 %; the other 3.8 % have no bit 1 and the pattern reads a
> false quaternion). The quaternion is the **aim of the entity of the same
> record** (yaw within 0.01° median of that entity's transform), not of the
> recording player (median 89.6°, < 5° in 3.2 %); the forward scan may also
> pick the ref of the next record. The f32 of the item is not the pitch
> (correlation 0.005). `cameraFrames` are therefore per-player aim samples:
> the analyzer now attributes each one to the entity of the record that
> contains it (`entityRef`, `playerIndex`). Check on 2 rounds: yaw vs the
> owner's track, median 0.0° / p90 4–7° (was 66–82° / 157°).
> `spectatorPeriods` was built on the old assumption and has been removed.

## Game Actions

| Pattern (10 bytes) | Action |
|---|---|
| `46 00 00 00 00 00 00 00 04 35` | Reinforce complete |
| `50 00 00 00 00 00 00 00 04 3F` | Gadget deployed |

## Defuser Timer Ticks

**Pattern**: `22 A9 C8 58 D9` (defuser timer event)

Each occurrence is a frame of plant/defuse progress. The library now emits one `DefuserTick`
per call with state derived from `r.planted` and `r.defuserDisabling`:

| State | Condition |
|-------|-----------|
| `planting` | `!r.planted` |
| `disabling` | `r.planted && (r.defuserDisabling \|\| timer increased vs prev)` |
| `planted_idle` | `r.planted` and not disabling |

Tick fields: `timeInSeconds`, `time` (mm:ss), `rawValue` (current timer), `prevValue` (previous timer), `state`.

## FC-UPDATE Flag Fingerprints

The 2-byte type code at `patternStart + 4` doubles as a behavioural classifier
when accumulated across an entity's packet stream.

| Flag | Meaning |
|------|---------|
| `0x0280` | Grapple line projectile |
| `0x07C0` | Impact grenade (also appears in thrown set) |
| `0x1FC0` | Impact init (first-flag-only) |
| `0x0380` | Thrown projectile (one of three present) |
| `0x3FC0` | Thrown projectile (final flag) |
| `0x1FE0` | Barricade — confirms counter=130 entity |
| `0x0440` | Property-only packet — used for gadget fingerprinting |
| `0x03C0` | Pairs with 0x0440 size to discriminate Lesion vs Kaid |

**Projectile sub-type classifier**: if an entity's flag set contains
`{0x0380, 0x07C0, 0x3FC0}` → thrown projectile.
If only `0x0280` → grapple. If `{0x1FC0, 0x07C0}` → impact grenade.

**0x0440 packet-size discriminator** for Alibi / Lesion / Kaid:

| 0x0440 dominant size | `0x03C0` present | Frame count | Identified |
|----------------------|------------------|-------------|------------|
| 24 | — | > 200 | Alibi Prisma |
| 21 | yes | — | Lesion Gu Mine |
| 21 | no | — | Kaid Rtila Electroclaw |

## Other Patterns

| Pattern | Purpose |
|---------|---------|
| `22 07 94 9B DC` | Player data record |
| `22 A9 26 0B E4` | Attacker operator swap |
| `AF 98 99 CA` | Spawn point data |
| `59 34 E5 8B 04` | Match feedback (kill/DBNO/death) |
| `22 A9 C8 58 D9` | Defuser timer (per-frame tick) |

---

## Usage Recipes

> **Pass 1 warning.** The recipes "world-space aim", "per-shot bullet
> direction", "geometrically validate headshot" and "recover recording player
> POV" rely on the "head bone" (the LeftFoot item, H-205) and on
> `cameraFrames` (false pattern, H-209): they do not give an aim direction.
> The aim quaternion is bit 1 of the player D group (H-208). "Classify hit
> type per health event" and the HP timeline of "track entity lifecycle" rely
> on `0x4171D3C3`, which is not player health (H-310).

### Reconstruct Exact World-Space Aim Per Frame
1. Read `frame.headQX/QY/QZ/QW` (head bone quat in body-local space)
2. Read `frame.qx/qy/qz/qw` (body quat from `0x03xx` packet) — or reconstruct
   from `frame.yawDeg / pitchDeg` using ZXY Euler if the body quat is zero
3. `head_world = body_quat × head_local_quat` (Hamilton product)
4. Extract yaw/pitch from `head_world` using the formulas in the bone section
5. Result: pixel-level aim direction accounting for lean / nod / crouch

### Build Per-Shot Bullet Direction Vector
1. Each `libraryShots[i]` carries `headQX/QY/QZ/QW` at the moment of fire
2. Compute `head_world` quat as above
3. Rotate the game's forward axis (e.g. `(0, 1, 0)`) by `head_world` →
   3D bullet direction vector from the shooter's eye

### Correlate Kill → Shot
1. Parse kill event → get attacker username + `timeSecs`
2. Find the attacker's last `libraryShots[i]` with `timeSecs <= killTime`
3. Shot carries `x/y/z` (shooter pos) + head quat (aim direction)
4. Victim's `playerTrack.frames[nearest_time].x/y/z` = victim pos at death
5. Result: full kill geometry — where the shot came from, which direction,
   where the victim was

### Geometrically Validate Headshot
1. Compute shooter's world-space head aim (as above)
2. Compute victim's head-world position:
   ```
   victimHead = victim.frames[t].xyz + rotate(victim.frame.headOffXYZ, victim.frame.bodyQuat)
   ```
3. Cast a ray from shooter eye along aim direction
4. If the ray intersects a sphere of radius ~0.15m around `victimHead` →
   geometric headshot
5. Cross-validate with `binaryFeedback[].headshotByte` (`0x4EA45BC3`)

### Track Entity Lifecycle (Drone / Gadget / Barricade)
1. Parse SPAWN record → entity ref + counter
2. Look up counter table to get type label
3. Look up `+60` (and `+64` for counter-146) hash for specific gadget name
4. Read every FC-UPDATE for that entity ref → full position history
5. `entityTrack.healthEvents` → HP timeline; HP=0 → destruction event
6. Final `entityTrack.spawnGadgetName` is the identified gadget

### Classify Hit Type per Health Event
1. `healthUpdate.damageRate` is the raw f32 from hash `0x475BB68B`
2. Decoded `healthUpdate.hitType`:
   - `"bullet"` (0.133 ±0.005) — direct firearm hit
   - `"dot"` (0.067 ±0.005) — gas/poison/bleed tick
   - `""` — unknown / no rate recorded
3. Lets you separate Smoke gas / Lesion mines / bleeding from direct shots

### Per-Player Aim
1. `analysis.cameraFrames[]` holds aim samples attributed to the record entity
   (`entityRef`, `playerIndex`), from D group bit 1 (H-208/H-209)
2. They are NOT the recording player's camera; the recording player POV is
   still undecoded

### Round Timeline (Elapsed from Tick Anchors)
1. Timer ticks: pattern `1F 07 EF C9 04 [seconds u32 LE]` (countdown)
2. Phase gap > 5 s between ticks = new phase (prep → action)
3. `elapsed = phaseStartCountdown - currentCountdown`
4. For events with `binOffset`: interpolate piecewise linearly between adjacent
   tick anchors to get `elapsed`. Fall back to `roundDuration - countdown` for
   events whose offsets are outside the tick range (Y11S1 health stream lives
   below the first tick anchor; see `AssignHealthTimes`)

---

## Named hashes (pass 1)

Names are CRC32 of the PascalCase name (H-100). Source: `data/hashes.csv`;
the same list feeds `cmd/coverage/rules.go`. Names marked "doubtful" there
(dictionary hits of mixed words) are not listed. A consistent type and value
range is necessary but not sufficient: only tests of meaning against ground
truth validate a name.

### Validated against ground truth (22 rounds / 12 matches; 20 with ground truth)

| Hash | Name | Evidence |
|------|------|----------|
| `0xC2CFDC64` | `PrimaryWeapon` (slot) | 220 / 220 player SPAWNs (H-101) |
| `0x651A966E` | `MeleeWeapon` (slot) | idem |
| `0x70D8A5B4` | `SecondaryWeapon` (slot) | idem |
| `0x1DA32C08` | `PrimaryGadget` (slot) | idem |
| `0x9B559835` | `Reinforcement` (slot) | defenders 85 / 96 vs attackers 13 / 91 |
| `0xAFB455D8` | `SecondaryGadget` (slot) | pass 0 |
| `0xFB9DBF08` | `HealthRatio` | = Health / MaxHealth, 852 / 854 (H-102) |
| `0xD13DA88D` | killer team + 1 (unnamed) | 220 / 220 (D-3) |
| `0x4EA45BC3` | `IsHeadshot` | pass 0 |
| `0xBA3C13D9` | `KillerName` | pass 0; killfeed channels 1 and 3 only (H-306) |
| `0x700F19AC` | `VictimName` | pass 0 |
| `0x58988870` / `0x9B14362C` | `LeftFoot` / `RightFoot` (list items) | H-205 |
| `0xB675F36C` / `0x75F94D30` | `LeftHand` / `RightHand` (list items) | exact CRC32 |

Also cross-checked by the validator but kept "probable" by decision D-1:
`ReplayUserName` `0xDC9B9407` (192 / 198), `ObservedPlayerName` `0x2847E85B`
(1 445 / 1 446), `MatchKills` `0x9DB1D21C` (186 / 192), `MatchDeaths`
`0x725D9CCD` (189 / 192), `OperatorName` `0x8F18CC63` (184 / 192),
`KillerColor` / `VictimColor` (a colour, not the team). In `cmd/coverage`,
hashes whose meaning the analyzer already parsed and that pass 1 did not
contradict (scoreboard, player record, timer, spawn point…) keep the
"decoded" level.

### Probable (type and value range consistent; meaning not cross-validated)

Probable slot names: `Drone` `0x2F4A3E60`, `RappelGadget` `0xE8097618`,
`TertiaryGadget` `0x8B142041`, `Uniform` `0x3991402B`, `Headgear`
`0xC3CEE486`, `CharacterSet` `0xB11FC381`, `OperatorCardBackground`
`0x4EEE953C`, `OperatorCardPortrait` `0xBAAD6C77`.

| Hash | Name | Hash | Name | Hash | Name |
|------|------|------|------|------|------|
| `0x01820DFD` | `IsDeployed` | `0x05ABF5B3` | `IsInfinite` | `0x08F439FF` | `IsDefuserStarted` |
| `0x09CAAEDE` | `IsOwner` | `0x0A44F556` | `MagazineSize` | `0x0AD3AA3E` | `UniqueID` |
| `0x0AE4FE76` | `VoteState` | `0x0F5C6611` | `DeployedCount` | `0x104B8E5C` | `ResourceStatus` |
| `0x1127D6B3` | `IsElite` | `0x11B51A34` | `ScanCooldown` | `0x133AE83C` | `HasGauge` |
| `0x16FF9C78` | `DetectionZonePosition` | `0x17525B9E` | `MaxTier` | `0x18FCD47D` | `PlayerPlatform` |
| `0x1A8B9A95` | `IsAvailable` | `0x2477AC66` | `EquippedWeaponType` | `0x2847E85B` | `ObservedPlayerName` |
| `0x29C80A40` | `TotalAmmo` | `0x29F229E0` | `WallMaxCount` | `0x2C5859B4` | `IsBot` |
| `0x2CECF817` | `Type` | `0x2E4CD7C7` | `CooldownStatus` | `0x30D2D709` | `DeviceState` |
| `0x30EF638D` | `IsPrimaryWeapon` | `0x3106A3BE` | `DisplayedHealth` | `0x3308E6AF` | `CanInteract` |
| `0x33DF4ED9` | `IsRappeling` | `0x36B8CEE7` | `PlatformPlayerID` | `0x3D35120B` | `IsEnemy` |
| `0x3D4324F5` | `IsLethal` | `0x3E633AE3` | `IsBlocked` | `0x3E6D5B6D` | `AmmoLeft` |
| `0x3F44C40B` | `HackStatus` | `0x41B24805` | `Index` | `0x44186B66` | `Count` |
| `0x457AEBA0` | `GadgetName` | `0x46A751AF` | `CurrentTier` | `0x484CB451` | `InteractionText` |
| `0x49B9C705` | `ProfileType` | `0x4A6A6FB3` | `IsAttacker` | `0x4CF6B9B5` | `IsSelected` |
| `0x4E640825` | `CurrentRoundIndex` | `0x4FBDD114` | `Ammo` | `0x4FDC6133` | `ActionID` |
| `0x5016F6EB` | `ActiveReticle` | `0x507B2E78` | `VictimColor` | `0x50A168D0` | `IsDisabled` |
| `0x5438EED9` | `IsConnecting` | `0x54E5D055` | `RefillRatio` | `0x55F8688D` | `HasDefuser` |
| `0x57034B6C` | `GrenadeType` | `0x59493B0C` | `ShellState` | `0x596972C5` | `HackCriticalDistance` |
| `0x5AD5B3B8` | `DroneMaxCount` | `0x5B23B652` | `ShieldState` | `0x5B35A4C7` | `OverlayType` |
| `0x5B4093CD` | `ActiveMarkers` | `0x6252FDFF` | `State` | `0x63A6A169` | `TotalCookingTime` |
| `0x65F0F32F` | `HackedItemCount` | `0x675EC68C` | `Disclaimer` | `0x67FBCFDA` | `ScanChargesAvailable` |
| `0x6C4335CA` | `HasLeft` | `0x70DE98C1` | `KillerColor` | `0x7242F48D` | `CurrentOperatorIcon` |
| `0x725D9CCD` | `MatchDeaths` | `0x72A64911` | `MaxHealth` | `0x7300948E` | `IsActive` |
| `0x76064063` | `DroneDeployedCount` | `0x78B46D4F` | `IsAiming` | `0x790009E3` | `Message` |
| `0x7BF1ACFE` | `UsesNickname` | `0x7ECDBC7D` | `GadgetIcon` | `0x7F29E296` | `Duration` |
| `0x804FDAEC` | `MatchScore` | `0x82FAC0D0` | `IsLegendary` | `0x831A1DF8` | `IsCritical` |
| `0x8485355B` | `DroneState` | `0x87B26BAF` | `SquadStatus` | `0x87C40DAC` | `DetectionZoneSize` |
| `0x8801B1A6` | `ObservedOperatorIcon` | `0x8F18CC63` | `OperatorName` | `0x90D07624` | `IsDroneActive` |
| `0x94D35E2C` | `HasCounter` | `0x9787C28F` | `GadgetType` | `0x9A52D8F5` | `IsRefilling` |
| `0x9B814FCB` | `ResourceProgressRatio` | `0x9CE0E389` | `GameModeType` | `0x9DB1D21C` | `MatchKills` |
| `0x9E2E594D` | `HackedGadgetIcon` | `0x9E7F734D` | `MatchAssists` | `0x9E86393A` | `IsVisible` |
| `0x9F305CD3` | `MaxCount` | `0xA06FEEB9` | `ScanProgressRatio` | `0xA24D3709` | `IsCooking` |
| `0xA2A7AB58` | `ShowTargetLocation` | `0xA2CFA3C2` | `DroneCount` | `0xA5F688E7` | `PlayerLifeState` |
| `0xA7E8EB9D` | `Location` | `0xA9319941` | `HackProgressRatio` | `0xA9A2612E` | `TeamColor` |
| `0xAA4BBC34` | `MagazineCount` | `0xAAA817BB` | `CanShoot` | `0xAADC3D32` | `ResultType` |
| `0xAB11F11E` | `Timer` | `0xAB241D84` | `MatchPlacementLabel` | `0xB23048FE` | `HasCooldown` |
| `0xB4AF9BBE` | `OperatorIcon` | `0xB5D53960` | `BanState` | `0xB5F44CC8` | `CooldownRatio` |
| `0xB8C0C92D` | `HackDistance` | `0xC13FD73B` | `IsEquipped` | `0xC1406A0D` | `Angle` |
| `0xC43218CC` | `SelectedWeaponType` | `0xC470472F` | `KillCount` | `0xC5A686E5` | `Icon` |
| `0xC9527BDD` | `PreviousHealthRatio` | `0xC9762625` | `Health` | `0xCA9998AF` | `LocationName` |
| `0xCEFCC5F5` | `PlayersVoteCount` | `0xD01DD053` | `IsShieldEquipped` | `0xD21DB7B6` | `PlayerSlotType` |
| `0xD2C0DF13` | `MaxPreparations` | `0xD34F09BB` | `TimerState` | `0xD373835C` | `ProgressRatio` |
| `0xD48DDCA4` | `CanFire` | `0xD55F88F8` | `IsReloading` | `0xD5ACCB53` | `TargetLocation` |
| `0xD88FA697` | `IsHudActive` | `0xDB303EE4` | `TriggeredTrapCount` | `0xDC43B23E` | `MaxAmmo` |
| `0xDC9B9407` | `ReplayUserName` | `0xDCE9C4BC` | `IsInteracting` | `0xDF924EF3` | `ActiveTrapCount` |
| `0xE1034947` | `IsScreenActive` | `0xE105AAA9` | `IsDeployable` | `0xE1F4B047` | `CurrentStatus` |
| `0xE3BA4741` | `CookingTime` | `0xE5D5FDCC` | `IsBlinking` | `0xE64A7EF3` | `SelectedIndex` |
| `0xE9068CE5` | `DefuserInteractionType` | `0xEA0CE4E7` | `HasDuration` | `0xEAF7576F` | `Title` |
| `0xEB28D56F` | `ActiveReticleType` | `0xEB7FA3E9` | `DefuserInteractionProgress` | `0xEE3FCD0D` | `IsReady` |
| `0xF0AE3B1B` | `IsAimed` | `0xF1E2874C` | `IsExtended` | `0xF2E1E039` | `Height` |
| `0xF32D7DF5` | `StartAnimation` | `0xF3944B39` | `HideAmmoLeft` | `0xF4F41083` | `MatchPlacement` |
| `0xF5DD782A` | `WeaponReticleType` | `0xF62AA42C` | `VotingType` | `0xF81C1A0B` | `IsPierceable` |

## Named hashes (pass 2)

Source: `data/hashes.csv` (187 names, all exact CRC32) and the validator's
report on 24 rounds. An exact CRC32 is necessary but not sufficient (the 5
wrong pass-1 names also had one); the evidence is the name families
(…Channel, …ViewModel, …VM), the reference edges and the properties whose
meaning a truth validates.

### Validated (24 rounds / 12 matches)

| Hash | Name | Evidence |
|------|------|----------|
| `0xE3C4A520` … `0xF43A4E01` | 11 section names `<Name>Channel` | H-110 (see the file model table) |
| `0xC9762625` | `Health` | PLS states consistent with Health (H-321); HealthRatio = Health / MaxHealth (pass 1) |
| `0x72A64911` | `MaxHealth` | idem |
| `0xA5F688E7` | `PlayerLifeState` | enum 0..4, death = 4 (H-321, H-323) |
| `0x725D9CCD` | `MatchDeaths` | +1 at PLS → 4: 173/174 (H-323) |
| `0xC4DC5441` | `PlayerLifeVM` | player → life object 236/236 (H-320) |
| `0x389B21EB` | `PlayerStatsVM` (name probable) | player → stats object 236/236 (H-320) |
| `0xC845D4EE` | account id64 (unnamed) | = header player id; pawn rule 234/234 (H-220) |
| `0xB95094E1` / `0x42BE0FCB` | `LeftToeBase` / `RightToeBase` (list items) | foot geometry (H-115) |

Corrections: `TimerInMilliseconds` `0x6C463718` is a **countdown** (H-113);
the player-block words carrying `Undefined` / `Started` / `Finished` /
`Intro` / `Outro` are **not** a round state (H-116). `PlayerLifeState` was
already renamed from "hitZone" in pass 1.

### Probable

Classes of HUD objects, `crc32("<Name>ViewModel")` (H-111):

| Hash | Name | Hash | Name | Hash | Name |
|------|------|------|------|------|------|
| `0x02C6BEEB` | `HackingDroneDetailViewModel` | `0x09E48417` | `MatchViewModel` | `0x0A69449F` | `GadgetViewModel` |
| `0x0BE199AF` | `WeaponAmmoViewModel` | `0x0E9AE64D` | `GrimReticleViewModel` | `0x12C6B1D2` | `TeamViewModel` |
| `0x133A205E` | `ControllableCameraViewModel` | `0x210073FA` | `MatchTimerViewModel` | `0x22778671` | `OperatorDetailViewModel` |
| `0x23131A68` | `BlitzInteractionsViewModel` | `0x23C1CD9D` | `OperatorCardPortraitElementViewModel` | `0x2E4E2674` | `GadgetDetailViewModel` |
| `0x3156A3FF` | `GrimKawanWeaponViewModel` | `0x3FC6980C` | `PlayerLifeViewModel` | `0x426A31A4` | `TeamSpawnLocationVoteViewModel` |
| `0x47699D2B` | `HudTickerItemViewModel` | `0x4F3DD833` | `FriendlyFireFeedbackViewModel` | `0x5360EEBE` | `BulletproofCameraViewModel` |
| `0x55261262` | `DroneInventoryItemViewModel` | `0x57418949` | `DangerIndicatorsViewModel` | `0x597A6B9F` | `GrenadeIndicatorItemViewModel` |
| `0x62E18AFF` | `EffectsViewModel` | `0x67DE8278` | `GameObjectViewModel` | `0x685A7998` | `OperatorCardDetailViewModel` |
| `0x68C0F2D3` | `RoundsHistoryItemViewModel` | `0x69642CED` | `SpawnLocationVoteViewModel` | `0x6BE4022B` | `OperatorBanningViewModel` |
| `0x6E365D35` | `MarkerDataViewModel` | `0x79366538` | `HudTickerViewModel` | `0x7BB59F57` | `PlayerLoadoutViewModel` |
| `0x82A1EE22` | `DangerIndicatorItemViewModel` | `0x85CC855F` | `InventoryItemDetailViewModel` | `0x8849C2B6` | `MaverickReticleViewModel` |
| `0x88EEDF38` | `OperatorCardElementViewModel` | `0x8BB448C3` | `StaticReticleViewModel` | `0x8E43EFAE` | `HibanaInteractionsViewModel` |
| `0x92E76521` | `GadgetLoadoutStateViewModel` | `0x96518335` | `DocInteractionsViewModel` | `0x97E85927` | `PlayerViewModel` |
| `0xA191A518` | `PlayerStatsViewModel` | `0xA88D01F6` | `RoundsHistoryViewModel` | `0xA9A2B4C9` | `FragGrenadeReticleViewModel` |
| `0xBE899C9E` | `EffectItemViewModel` | `0xC4EB30B4` | `DroneInfoViewModel` | `0xC9797E72` | `EffectIndicatorItemViewModel` |
| `0xDE4B2ACA` | `TextureViewModel` | `0xE02BAA0E` | `WeaponViewModel` | `0xE60C3641` | `LocationViewModel` |
| `0xE639483B` | `HackingDroneViewModel` | `0xF36B21B2` | `DefuserInteractionViewModel` | `0xF4B8C227` | `AmaruReticleViewModel` |
| `0xF63E74A4` | `HibanaReticleViewModel` | `0xF68158C4` | `WeaponReticleViewModel` | `0xF959C6CD` | `HackingDroneInfoViewModel` |
| `0xFAF85FEC` | `WeaponDetailViewModel` | `0xFFEE7620` | `OperatorInfoViewModel` |  |  |

Properties (H-112 references "…VM", H-113 values, H-325):

| Hash | Name | Hash | Name | Hash | Name |
|------|------|------|------|------|------|
| `0x00DE4B70` | `LevelProgression` | `0x016DEE40` | `AssociatedVM` | `0x039758B9` | `Operators` |
| `0x109F2030` | `TeamName` | `0x13B42D95` | `WallStateList` | `0x16579CD1` | `GameObjectVM` |
| `0x1AB28332` | `OperatorInfo` | `0x22747CC0` | `Messages` | `0x25F36D5D` | `HasHitIndicators` |
| `0x29AA7AA5` | `Detail` | `0x2A042DC1` | `RoundsHistory` | `0x2BA12793` | `PrimaryWeaponVM` |
| `0x2ED0C5D7` | `Operator` | `0x302C7AA8` | `PlayersVM` | `0x306896D5` | `ShowHackedGadgetIcon` |
| `0x326B457E` | `RoundsHistoryVM` | `0x33CB7D0A` | `GameModeViewModel` | `0x34C6389B` | `WorldWeaponVM` |
| `0x39E5D1E8` | `PlayerLoadoutVM` | `0x3C8A7831` | `DangerIndicatorsVM` | `0x49EC7D97` | `SpawnLocationVoteVM` |
| `0x49FA10B0` | `GadgetStates` | `0x4DDB34EE` | `Texture` | `0x4E1DCAA6` | `GameModeName` |
| `0x50161C95` | `TeamVM` | `0x5C23374C` | `EffectsVM` | `0x5E5679CF` | `GrimReticleType` |
| `0x667AA21D` | `LocalPlayerTeamVM` | `0x6ACB69B6` | `IsEquippedEvent` | `0x70F8082E` | `EffectIndicatorsVM` |
| `0x7291F53E` | `MarkerType` | `0x7677D3C9` | `DroneStateList` | `0x7BCFAD80` | `ExtraHealthRatio` |
| `0x80229E37` | `OperatorVM` | `0x83409903` | `SecondaryWeaponVM` | `0x8562838A` | `Reticle` |
| `0x86BA476F` | `HitIndicatorsVM` | `0x872827D8` | `ControllableCamerasVM` | `0x895EF590` | `TeamSpawnLocationVoteVM` |
| `0x8ED4EF7A` | `SortedPlayers` | `0x9181A950` | `GadgetStateList` | `0x9729027C` | `WorldPosition` |
| `0x9DD9F75E` | `FriendlyFireFeedbackVM` | `0xA24F989A` | `SpawnedDronesVM` | `0xA684E3FC` | `IsPrimaryAmmo` |
| `0xC4283015` | `MaxHackedItemCount` | `0xC68869CD` | `EnemyTeamVM` | `0xC6EEF0DD` | `HibanaReticleType` |
| `0xC72F2AB6` | `OperatorCard` | `0xC7A0D64C` | `OperatorAbilityVM` | `0xCA8DC027` | `GameModeInteractionVM` |
| `0xD1D14B6E` | `OperatorBanningVM` | `0xD2328680` | `Foreground` | `0xD261B018` | `DronesVM` |
| `0xD67FD11E` | `PrimaryAmmoVM` | `0xD961FC99` | `hit flag (unnamed)` | `0xDA242EFC` | `DangerIndicatorType` |
| `0xDAD23F01` | `MaxHealth + 20 (unnamed)` | `0xE25C2191` | `ShowHackingDistance` | `0xE35E9490` | `BackTexture` |
| `0xE733C242` | `DroneStates` | `0xE97CA1C2` | `StaticReticleType` | `0xEA971725` | `IsInventoryReady` |
| `0xEED1A8C2` | `HackingDroneInfo` | `0xF26A5B2C` | `MarkerDataVM` | `0xF335B780` | `Background` |
| `0xF7B590D8` | `SecondaryGadgetVM` | `0xF9995E72` | `DBNOProgress` | `0xFBC3463E` | `MatchTimerVM` |
| `0xFC189648` | `MidTexture` | `0xFC9154BD` | `MatchVM` | `0xFEBFF314` | `GrenadeIndicatorsVM` |
| `0xFF1B67B0` | `CooldownProgressRatio` |  |  |  |  |

SPAWN pair keys (H-114): `WeaponSkin` `0x02302D3D`, `ProjectileSkin` `0x0D5A8D79`, `Charm` `0x40FCADEE`, `GadgetPropSkin` `0x433ED9B4`, `Sight` `0x486B73A0`, `Parameters` `0x49CE4B2E`, `Underbarrel` `0x6490DD28`, `MVPData` `0x76F16CA7`, `Grip` `0x94C8A274`, `Barrel` `0x9DCD3281`, `Skin` `0xA24BC720`, `WeaponSet` `0xAF5106DC`, `Magazine` `0xCEFA4DB2`, `AnimationParameters` `0xEF1C7C37`.

Hashes with no name found (H-117, > 2.5 G candidates): entity classes of the
SPAWN chains (`0x8FC28A7A`, `0xF8017953`, `0x16F69084`…), P blocks
(`0x42D554AB`, `0xAA075363`…), 20 list items, the keys of the SoundChannel
and FXChannel lists (Wwise FNV-1 does not match either).

---

## Pass 3 additions (Y11S4 cross-season compatibility, remaining channels & semantics)

Measured on **11 `Y11S4_Alpha05` rounds (3 matches, 2 game modes, 618.4 MB decompressed)**; every grammar stays backwards-compatible with Y11S1 and passes `-shuffle` (`0.000 %` exact on Entity/HUD/Controller/Decal/Timeline/Marker/World).

### Season drift (Y11S1 → Y11S4)

| Area | Y11S1 | Y11S4 | Notes |
|---|---|---|---|
| Player SPAWN size | `494` (`n=5, m=24`) | `478` (`n=5, m=23`) | Dispatch on class hash `0x8FC28A7A` instead of SPAWN size (H-235) |
| Weapon SPAWN size | `266` / `262` | `250` / `234` / `238` | Dispatch on class hash `0xF8017953` (H-235) |
| `ControllerChannel` bitmask | `f&0x40` 1 B, `f&0x80` obs, `g&0x08` 2×f32, `g&0x02` pawn, `g&0x04` spec, `g&0x10` `[u32 n][n×9 B]` | `f&0x40` obs, `g&0x04` 2×f32, `g&0x01` pawn, `g&0x02` spec, `g&0x08` `[u32 n][n×9 B]` | 1-byte `f&0x40` removed; bits above `f&0x20` shifted right by 1 (preserving wire order: 2×f32 before pawn); `f&0x18` splits into `f&0x08` (1 B) + `f&0x10` (1 B) (H-333) |
| Player D-group (`M&0x08`) | bit 6 = 19 B, bits 7..20 (bits 15, 16 written after 19, 20) | bit 6 removed, bits 7..20 shifted to 6..19 (bits 14, 15 written after 18, 19) | Bit 19/18 = list (`0xDB16A235`, `0x72803565`), bit 20/19 = `0xA644FE30` + f32 (H-208, H-235) |
| Weapon D-group (`gD266`) | tag `0x06` = 46 B, `0x09` = 10 B | tag `0x06` = 62 B (+16 B pad), `0x09` = 18 B (+8 B pad) | H-236 (Y11S4 only, Pass B pending) |
| Player / Weapon P-block | `0x42D554AB` (717 B) / `0xAA075363` (72 B) | `0x1DA01F18` (722 B) / `0x3D215B63` (88 B) | Hashes are structural schema hashes; `+0x000 = len − 24` (H-237, H-238) |
| `TimelineChannel` | `[u32 n][n × 57 B]` | `[u32 n]` + typed events (`0x01` 62 B, `0x05` 53 B, `0x09` 9 B, `0x0A` 26 B) | H-334 (Pass B pending) |

### Newly decoded structures & corrections

- **Transform attachment list (`S&0x10`, H-232, framing validated / meaning probable)**: `[u8 cnt]` + `cnt` items `[u32 kind]`:
  - `kind 0` (38 B, or 102 B when trailing bytes are `01 00` + 64 B): `[u32 0][ref8 parent][ref8 child][4 × u32 bone/socket hash][u8][u8]` — e.g. `LeftForeArm` (`0x89B93A80`) → `Root` (`0xB6C65665`) (H-121, probable).
  - `kind 1` (84 B): `[u32 1][ref8 parent][ref8 child][16 × f32 4×4 matrix]` (identity in Y11S1).
  - `kind 2` (4 B): detach; `kind 3` (4 B): flag.
- **P-packet (`gPacket`, H-233, `S&0x10` & `len=0` framing validated; `S&0x01` probable)**: `S&0x01` = 1 B flag before `S&0x02` (does not apply in several non-player/non-drone classes); `S&0x04` allows `len = 0` (empty block); `S&0x10` = `[u8 n]` + `n × 15 B` (`[u16][u64][f32][u8]`). Explains many short drone `M=0x40` records.
- **Camera item `0xA5B2F3A5` (`f32`, H-234, probable)**: aim pitch angular velocity (`-d(pitch)/dt`, deg/s; `r = -0.631` in Y11S1, `r = -0.7725` in Y11S4).
- **Player block Y11S4 `0x1DA01F18` (722 B, H-237, probable until Pass B)**: candidate words `+0x0E4` f32 = aim pitch in degrees (`r = +0.9957`), `+0x28C` u32 = reload flag (`r = +0.9794` vs HUD `IsReloading`), `+0x280` f32 = reload blend weight `[0, 1]`; plus shifted speed (`+0x030`, `+0x148`), direction (`+0x034`, `+0x14C`), lean (`+0x094`), ADS (`+0x158`/`+0x15C`), yaw rate (`+0x1A0`), and death markers (`+0x004`, `+0x060`, `+0x08C`, `+0x098`, `+0x25C`).
- **Drone `M&0x20` (H-236, Y11S4 only, probable until Pass B)**: `[u8 mask]` with `0x01` = 16 B drone camera quaternion, `0x02` = `[id64 driver][u32 4]`, `0x04/0x08/0x20` = 1 B flags (reads only 44.8 % of Y11S1 drone `M&0x20` records tested). Pawn `M&0x40` = 12 B (`3 × u32`). Held prop class `0x24A9CE56` carries standard `gLists` on `M&0x20`.
- **`SoundChannel` Lists 1, 2, 5 (H-336, validated for player pawns & List 5 link)**: For **player pawns**, List 1 XYZ = emitter position (`< 1 m` 99.80 % in Y11S1; 4th word not always 0), and **List 2 is NOT a quaternion** (`7 454 208 / 7 454 208`) — it is the **3D unit forward vector `(fx, fy, fz, 0) = rotate((0,1,0), entity_quat)`** (`< 15°` 99.91 % in Y11S1; drones probable, other classes weak). List 5 (11 B) = `[f32][u16 a][u16 seq][3 B]` referencing an active List 0 sound (`18 339 / 18 339` in Y11S1; `f32` meaning open).
- **`FXChannel` Lists 0–6 (H-338, framing & List 5 quat validated; meaning probable)**: `0` create (36 B: `[u64 asset][u64 owner][u32 fx_id][16 B]`), `1` **end of FX instance** (7 B: `167 227 / 167 227` in Y11S1, no params after), `2`/`3` u32/f32 param (12 B), `4` world XYZ (24 B; trailing word 0 in 79.9 %, matches decal in 15.6 %), `5` unit quaternion (24 B, validated), `6` point array (`[u32 fx_id][u32 param][u32 k][k × (XYZ, 1.0)]`).
- **`ControllerChannel` spectated account (H-333, validated)**: `g&0x04` (Y11S1) / `g&0x02` (Y11S4) is the **spectated player's account id64** when dead (`528 / 528` dead observers and `411 / 411` living players in Y11S1).
- **`TimelineChannel` (H-334, probable until Pass B)**: Y11S4 cumulative scrubber timeline — `0x01` kill (62 B), `0x05` DBNO (53 B), `0x09` phase start (9 B), `0x0A` round/objective event (26 B).
- **`WorldChannel` (H-335, validated)**: `[u8 mask]` (`&1` `u32 duration_ms` = 45 s prep / 180 s action / 3 s or 12 s end, `&2` `u8` 0-based **round index** — 79 / 79 in Y11S1, 11 / 11 in Y11S4, `&4` `u16 phase`: `0x0004` prep, `0x0008` action, `0x0010` end, rarely `0`). The action duration is written at the tick of `Clock.ActionStart`; phase `0x0008` is at the same tick in 68 / 79 Y11S1 and 34 / 47 Y11S3 rounds, and always within 1 s.
- **`DecalChannel` (H-337, framing validated / meaning probable)**: 82 B = `[u64 target][u64 asset][4 × f32 (93.3 % 1.0)][XYZ impact][vec3 surface normal][3 × f32 (96.4 % 0)][vec3 scale][2 B flags]`; impact XYZ within 1 m of weapon shot trace `origin + range * dir` in 95.1 % of Y11S1 hits.
- **`CameraEffectChannel` (H-339, probable)** & **`MarkerChannel` (H-340, probable)**: `CameraEffectChannel` carries `[u32 n_end][n_end × 16 B][u32 n_start][n_start × 16 B]` (`76 / 76` entries in 18 Y11S1 rounds); `MarkerChannel` carries `[u16 n][n × 55 B][u16 m][m × 42 B]` (`2 064 / 2 064` Y11S1 entries; `315 / 315` Y11S4 entries with `m = 0`).

### Named hashes (pass 3/4, H-118..H-121, H-342)

- **Validated (`decoded` in `data/hashes.csv`, confirmed by values on Y11S1)**: `OnlinePlayerID` `0xC845D4EE`, `BadgeIcon` `0xD51469DA`, `HeroTeam` `0x5ECAFF18`, `Team0Bans` `0x234C1E56`, `Team1Bans` `0x1E2C37E6`.
- **Probable**: `WeaponAttachmentSkinSet` `0x33E7DDEF` (8th weapon attachment key), `LeftForeArm` `0x89B93A80`, `Root` `0xB6C65665`, 9 ViewModel classes (`RamInteractionsViewModel`, `DocPatchViewModel`, `RadarGadgetViewModel`, `ShellLifeViewModel`, `ControllableShellViewModel`, `HudRadarMinimapViewModel`, `RadarMinimapMarkerViewModel`, `HudHackingGadgetViewModel`, `GadgetThreatIndicatorItemViewModel`), `SmallPortrait` `0xE40B26A9` (`PlayerViewModel` in Y11S1, 299 / 299), `StartFadeOut` `0x4C7ECCFE`, `RadarThreatIndicator` `0xE6A14C0A`, and class-verified HUD properties/refs (full list with status in `data/hashes.csv`; `ArchetypeDownOpacity` and `FloresSoftHealth` marked `wrong`; 9 constant/unlinked rows kept `uncertain`).

### Additional Pass 3/4 structures (H-238, H-239, H-341, H-342)

- **P-block two-sub-block layout (H-238, Y11S1 sizes validated / Y11S4 probable until Pass B)**: Both Player and Weapon P-blocks serialize as `[u32 len1][len1 B state/floats][u32 len2][len2 B = (len2/8) × u64 asset IDs]`:
  - Y11S1 (validated 100 % of 2.5 M player + 2.5 M weapon blocks): Player `0x42D554AB` (717 B = `0x02B5` + `0x10`), Weapon `0xAA075363` (72 B = `0x10` + `0x30`).
  - Y11S4 (probable until Pass B): Player `0x1DA01F18` (722 B = `0x02BA` + `0x10`), Weapon `0x3D215B63` (88 B = `0x20` + `0x30`, with `+0x0C` shot interval, `+0x18` elapsed, `+0x1C` equip, `+0x20` reload). Candidate Y11S4 Player Block fields: `+0x104` stance ratio (`+1.0` stand / `0.0` crouch / `-1.0` prone), `+0x188` (`vz`), `+0x208` (health scalar), `+0x074`/`+0x068`/`+0x070` (weapon ready blend); 55 of 180 u32 words are identically `0x00000000` across 97 315 blocks.
- **`Lists L` root `0x02325860` & structural constants (H-239, constants & root quat validated / root pos probable)**: `0x02325860` (type `0x04`, `X=2, a=2`) has identity rotation always and `(0,0,0)` in 98.04 % of cases (1–6 cm fixed offset on some pawns); `u32 0`, `weight ∈ [0,1]`, and `Y ∈ {0, 0x0101}` hold 100 %, and `f32 1.0` holds 99.99 % in Y11S1.
- **`SoundChannel` List 3/4 ↔ Player D-group audio parameters (H-341, probable)**: List 4 hashes `0xA644FE30` and `0xDB16A235` are the same float parameter hashes replicated in Player D-group bits 20/19 (Y11S1) and 19/18 (Y11S4) (`0xA644FE30` speed `r = 0.615` in Y11S1, `r = +0.635` vs D bit 19 in Y11S4).
- **Operator bans in `HUDChannel` (H-342, validated)**: `MatchViewModel` → `OperatorBanningVM` (`0xD1D14B6E`) → `OperatorBanningViewModel` (`0x6BE4022B`) carries two arrays `Team0Bans` (`0x234C1E56`) and `Team1Bans` (`0x1E2C37E6`) of class `0x04B2B2C7`. Active bans have `BanState` (`0xB5D53960`) `= 3` (`344 / 344` in Y11S1, `0 / 344` played in the same round), `ResultType` (`0xAADC3D32`) `= 1`, `HeroTeam` (`0x5ECAFF18`), `TeamColor` (`0xA9A2612E`), and `Operator` (`0x2ED0C5D7`) → `OperatorDetailViewModel` (`IsAttacker` `0x4A6A6FB3`, `OperatorPortraitSmall` `0x79A41321`, `OperatorInfo → BadgeIcon` `0xD51469DA`). Parsed by `format.OperatorBans(ops)` (deduplicating prelude vs post-side-swap updates).

---

## Pass 4 additions (draft contribution — V7/V8 container, Y8S1–Y11S3 schemas, RealBlast, Wwise & HUD catalog)

> **Status & provenance note.** Built on top of Pass 3 (`origin/main`), the items below come from three sources documented per hypothesis in `data/HYPOTHESES.md`: **replays** (including 49 `Y11S3_Alpha04` rounds and public `r6-dissect` community corpora), **engine disassembly** (`ControllerChannel` Y11S3 non-numeric wire order / `E+0x28` gap, `HUDChannel` `0x19` explicit-receiver header & `receiver_cache` reset), and **game files** (Wwise v154 SoundBanks, Forge sound-notify / equipment tables, and UI ViewModel property bindings). All new semantic marks in `cmd/coverage` remain `probable` pending independent validation on replays, and `-shuffle` stays at `0.0%` decoded.

### Dissect V7 / V8 container envelope (`rec/container.go`, H-400)

The uncompressed prefix before the zstd frames in Y8S4+ (Dissect v8) is a 6-section container ending at exact EOF:

```text
1. Header:     "dissect\0" | version u32 (=8) | label Str64 | first_frame u32 | last_frame u32
               metadata_count u64 | metadata_count x (key Str64, val Str64) | opaque_header u64
2. Time table: time_count u32 | time_count x (frame u32, seconds f64)        [12 B each]
3. Aux table:  aux_count u32  | aux_count x (f0 u32, f1 u64, f2 u64)         [20 B each]
4. History:    history_count u32 | rows (24 B) | Directory + BasePayloads
5. Registry:   registry_count u32 | rows (key u64, kind u32, first u32, last u32, flag u8, id u32 = 25 B)
               | Directory + BasePayloads ([payload_len u64][payload])
6. Blocks:     block_count u64 | headers (block_key u32, id u32 = 8 B)
               | Directory + BlockPayloads ([first u32][last u32][stream_count u64] + streams)
```

Each Directory entry is 36 bytes (`[id u32][offset u64][size u64][size_copy u64][u32][u32]`). Each backing starts with `mode u32` (`0` = direct uncompressed range export; `1` = contiguous `200VRPMC` zstd envelopes). This explains the pass-1 file model (`H-300`): prelude blocks are registry `BasePayload`s with deterministic channel hashes in `registry_meta`; `(0, N, x, 0)` is `BlockPayload`'s `[first_frame u32][last_frame u32][stream_count u64]`; section `(a, b)` is `stream.key u64`; entry `flags=0` is the high u32 of `size u64`; and `frame` indexes the Frame Time Table (`seconds f64`).

The Y6S1 files (code 6185636) use an earlier envelope, V4 (H-482, probable): the same concatenated 256 KiB zstd frames and trailer table, but a different trailer magic (`49 CC D5 76 F4 05 5A 22`), a frame time table of `(seconds f64, frame u32)` pairs, no history section, and per-entity streams under kind `0x97324344` instead of a merged EntityChannel; the V4 entity records themselves are H-483 (spawn, probable) and H-484 (updates, framed).

### `ControllerChannel` 3-season bit layouts (Y11S1 / Y11S3 / Y11S4, H-411)

| Field | Y11S1 | Y11S3 | Y11S4 |
|---|---|---|---|
| one-byte fields | `08 10 20 40` | `08 10 20 40 80` | `08 10 20` |
| observed entity (8 B) | `0x0080` | `0x0100` | `0x0040` |
| *(unobserved 8 B gap)* | `0x0100` | `0x0200` (`E+0x28`) | `0x0080` |
| pawn ref (8 B) | `0x0200` | `0x0400` | `0x0100` |
| spectated account (8 B) | `0x0400` | `0x0800` | `0x0200` |
| 2 × f32 (8 B, before pawn) | `0x0800` | `0x1000` | `0x0400` |
| list (`4 + 9N` B) | `0x1000` | `0x2000` | `0x0800` |

Across 34 non-empty `Y11S3_Alpha04` rounds (30 full 10-player + 4 solo rounds), the Y11S3 layout reads **32 630 / 32 630** entries exact and recovers **304 / 304** player pawn refs (`10/10` on every full round; Y11S1 & Y11S4 recover `0 / 304`). Both `format.ControllerElems` and `cmd/coverage` use file-wide `format.DetectControllerLayout` scoring `(distinct accounts with pawn matching an EntityChannel player SPAWN, exact entries)` instead of per-entry fallback.

### Multi-season schemas, RealBlast, Wwise & auxiliary extensions (H-401..H-414)

- **Multi-season player animation schemas (`format.AnimSchemas`, H-401)**: 9 verified schemas covering Y8S1–Y11S4 TS (`0x42D554AB` adds `+0x01C` `stanceU32`, `+0x0D4` ground `pitch` valid when `+0x064 loco == 0`, `+0x0E8` `stanceF32`, `+0x1D8` `adsBlend`).
- **RealBlast destruction (`format.DecodeRealBlastHoles`, H-402)**: static-entity `0xFE857360` multi-group payloads (`u32 groups` at offset 5/42/8, `0xFE` skip or 108 B header with `src_uid` + 3×3 `cut_rot`, plus `n × 40 B` local hole records `[XYZ, rb_flag, unit dir, 0, htype, hscale]`; legacy pre-Y10S4 `DecodeRealBlastHolesLegacy` also provided).
- **Rappel rope polyline (`format.DecodeRopeUpdate`, H-404)**: in `gPolyline` `(x, y, z, w)`, `w` encodes vertex role (`0=anchor, 1=roof lip, 3=harness, 2/4=released`).
- **`SoundChannel` 38 B Wwise extensions (H-408)**: each non-`0xFF` 38-byte list-0 extension slot begins with `[wwise_event_id u32][pad u32][max_dist_sq f32]` (slot 0 = 3P, slot 1 = 1P), matching Wwise v154 SoundBank (`BKHD`/`HIRC`) Event IDs and Forge sound-notify definitions (`0x09F7D990` / `0xA26278FD`; 664 distinct Event IDs observed across 49 `Y11S3_Alpha04` rounds).
- **`DecalChannel` freeze zones (H-412)**, **`MarkerChannel` 112 B extended stride (H-413)**, **`TimelineChannel` Y11S1 41 B / Y11S2 / kinds `0x02`/`0x03`/`0x07` (H-414)**, and **79-operator + Y10/Y11 map/weapon/gadget catalogs (`format/catalogs.go`)** (compiled from public `r6-dissect` catalogs + game Forge asset metadata).
- **`HUDChannel` command serializer invariants (disassembly, H-406/H-407)**: bits `0xC0` are forbidden (`0x01` explicit `receiver u64`, `0x02` `property_hash u32`, `0x04` array index `u32`, `0x08` `target u64`, `0x10` `type_raw u32`, `0x20` `val_len u8 + bytes`). Header commands satisfy `(flags & ^0x01) == 0x18` (`0x18` implicit 13 B or `0x19` explicit receiver 21 B), and `receiver_cache` resets to `0` before `header_cmd` and again before `property_cmds`. Pooled ticker (`HudTickerItemViewModel` dedup on `Index == 0` + `StartFadeOut`), reload (`IsReloading` rising edge), and defuser state helpers live in `format/hud_state.go`.

---

## Pass 5 additions (23-component ECS dispatch, Pass B validation, P-blocks, Sound/FX/HUD & Y8S1–Y11S4 matrix)

Independently validated across **49 `Y11S4_Alpha05` rounds (7 matches, 3 004.8 MB decompressed)** and **38 valid historical fixtures (`Y8S1`–`Y11S3`, 2 891.1 MB decompressed; 87 valid replays across 10 eras)** with `-shuffle` anti-chance controls (`0.0 %` decoded, `EntityChannel 0.000 %`).

### 1. Full 23-component ECS SPAWN-chain dispatch (`EntityChannel`, H-500, H-508)

Every `0x60` update bitmask `M` maps MSB-first with **`bit 0x80` = implicit Transform (`gTransform`)**, followed by **`bit (6 - i) → comp[i]`** over the entity's ordered SPAWN component chain `comp[0..n-1]` (recorded from both `0x61` SPAWN and `0x62` static spawns; e.g., on players `0x40 → 0xF7D56BD9` 12 B, `0x20 → 0x24A9CE56` Lists L, `0x10 → 0xB2133B51` P-packet, `0x08 → 0xDDA8C5A6` Player D, `0x04 → 0x8FC28A7A` pawn account). Implementing all 23 component handlers parses **7 604 795 / 7 604 795 (100.0000 %)** of `Y11S4` `EntityChannel` records (`7 517 131 / 7 517 131` with SPAWN chain exact in `gUpdateECS` with `0` fallbacks; `59 499` map-resident entities without an in-stream SPAWN via `gUpdate`; `0` `markRealBlast` fallback; `20 028` `0x61` + `6 215` `0x62` + `1 922` `0x63`; `0` unparsed):

- **Core components**: implicit `gTransform` (`bit 0x80`; `S&0x10 kind=0 a==1` appends a **64-byte row-vector 4×4 SE(3) rigid matrix**, `613/613`, H-503), `0xF7D56BD9` 12-byte pawn/gadget aux (`gCompF7D5`), `0x24A9CE56` Lists L (adds 6th item type `0x08` = 40 B `Bone_Turret`, H-502), `0xB2133B51` P-packet (supports `sb == 0xFF` & 3-type `S&0x08`), `0xDDA8C5A6` Player D (Y11S1 / Y11S2 bit 20 / Y11S4), `0xF8017953` Weapon D (Y10S4–Y11S2 vs Y11S3–Y11S4), `0x00F6E547` Drone (`Y10S4`–`Y11S4` masked), `0x725A7F58` Camera (8 configs), `0x351CA56E` RealBlast (`104 B` `Y8S1`–`Y11S3` vs `105 B` `Y11S4` + `0xFE` collapse), `0xEB0B476D` Rappel rope polyline, `0x8FC28A7A` Pawn account (8 B), `0x9A86604C` Gadget/interactable, `0x16F69084` Drone state.
- **Bomb & Defuser state machine (`0x2959F6D0`, `format.DecodeBombDefuserState`, H-508)**: `[u8 mask & 0x0F]` + 1 B per set bit (`0x01` active site on 2/8 map bombs, `0x02` round flag, `0x04` site `1=A / 2=B`, `0x08` global broadcast bitfield: `0x01` discovered, `0x02` planted, `0x04` disabled, `0x08` dropped) + `[u8 0]`.
- **10 additional rare components**: `0xAF749C59`, `0x85637E76`, `0x296924D7`, `0x23A2C6C1`, `0x2ED4A9C9`, `0x4C3413CE`, `0xAB88D908`, `0xB05392D0`, `0x2744CADD`, `0xC76B6FA3`.

### 2. P-block schema formula, weapon-player clock mirror & padding guardrails (H-237, H-238, H-501)

- **Universal two-sub-block framing**: `7 113 339 / 7 113 339 (100.0000 %)` of non-empty `Y11S4` P-blocks satisfy `[u32 n1][n1 B][u32 n2][n2 B]` with `n1 + n2 + 8 == len_after_hash` and `n2 % 8 == 0`.
- **Schema hash formula (`Y9S1+`)**: `format.ComputeAnimSchemaHash(N) = CRC32_IEEE(bytes(16 * N))` matches all `14/14` `Y11S4` P-block hashes and `7/9` historical player `AnimSchemas` (`Y9S1` `0x8827FBFF` through `Y11S4` `0x1DA01F18`; pre-`Y9S1` `0x1A0F3C42` and `0x9FF38C8F` precede this scheme).
- **Weapon–player synchronization (`format.DecodeWeaponAnimState`, `format.DecodePlayerAnimStateY11S4`)**: Weapon `0x3D215B63` `+0x18` (normalized action progress) is bit-exact with Player `0x1DA01F18` `+0x280` (`99.9800 %`); Weapon `+0x04` alternates `4 ↔ 5` on every shot (`99.95 %` within `±80 ms` of Weapon D `0x06` trace).
- **Padding guardrails**: Upper 3 bytes of 1-byte player P-block fields (stained lanes `+0x018`, `+0x058/+0x059`, `+0x29C..+0x29F`) and the all-zero 16-byte `n2` tail (`+0x2C2..+0x2D2`) remain strictly `framed`; inner `(n1, n2)` headers are validated against exact schema sizes before marking fields.
- **`S&0x08` 3-type rule**: `typ 0` (1 B bool, `0x197AF380`), `typ 1` (4 B f32, `0xA5B2F3A5` = `-d(pitch)/dt`, `r = -0.8113`, `probable`), `typ 2` (4 B u32, `0x93166CD7`, `probable`).
- **`format.DetectAnimBlob` (Fix B1)** scans `[len1 u16][schemaHash u32][len2 u32]` (plus trailing `n2 == 16` check for 28 B deltas) directly without requiring `0x4CB9B20C` (`Faction` P2 tag, absent from `99.50 %` of deltas). `LocoName(6)` is `"dead"` (Fix B11) and `HitSide` is `1=front, 2=back, 3=left, 4=right, 6=gadget_blast` (Fix B12).

### 3. `Lists L`, `SoundChannel`, `FXChannel`, small channels & API migration notes (H-309, H-408..H-414, H-502..H-507)

- **`Lists L` (`0x24A9CE56`, H-502)**: At `(X=0, a=0)`, trailer `Y = 0x0101` selects local-frame feet and `Y = 0x0000` selects world-frame feet. Verified IEEE CRC-32 sockets: `SOCKET_ATT_Gun3rd` (`0x02325860`), `SOCKET_ATT_MGHolster` (`0x6FA387E3`), `SOCKET_ATT_MGHolsterSide` (`0xFB24C4BB`), `SOCKET_ATT_PistolHolster` (`0x8E904DC4`), `Bone_Turret` (`0x63F4F838`, type `0x08` 40 B), and Azami Kiba Barrier's 36-bone rig `Bone001..Bone036`.
- **`SoundChannel` (`0xD354FE63`, H-309 rejected, H-408, H-504)**:
  - **List 0 `+28..+35` is NOT emitter `(X, Y)`**: across `1 098 215` `Y9S4`–`Y11S4` records, `+28` is `0x00` (`100 %`) followed by 7 B of uninitialized stack/struct padding (strictly `framed`; `SoundEvent.PosXY` is deprecated and left zeroed).
  - **Extension slots**: `kn ∈ {0, 1}` (`0 / 2 847 813` violations); `+0` Wwise event ID, `+8` `max_dist_sq`, and `+16` authored `duration_sec` match Wwise banks `16 554 / 16 565 (99.934 %)`.
  - **List 3 (`SetSwitch`) & List 4 (`SetRTPCValue`)**: lowercase Wwise FNV-1 hashes — `sw_physic_mat` (`0x1C73C779`, 43 enums; `hardwoodfloor_nb` `51 191/51 766 = 98.889 %` & `wood_gen_nb` `30 642/32 700 = 93.706 %` kept `probable`), `sw_w_caliber` (`0xAB5DF464`, 5/5 enums: `light`/`med` `decoded`, others `< 20r` `probable`), `sw_f_nav_weapontype` (`0xC856C2C9`, 5/5 enums), `sw_physic_matdebris` (`0xE23C7634`, 6/7 enums), `sw_physic_impact_velocity` (`0x5AE9D507`, 2/2 enums), `gp_f_mobility` (`0xDB16A235` = operator armor `{0, 50, 100}`, `449/449` direct pawns), `gp_f_characterspeed` (`0xA644FE30`), `gp_f_shield` (`0x72803565`), `gp_s_w_silencer` (`0x22564766`), `gp_s_w_triggerrate` (`0x475BB68B`), `gp_s_zotocanister` (`0x122FA52C`).
- **`FXChannel` (`0x3D6AEEF5`, H-505)**:
  - **List 7 `kind = 3` (41 B)**: `+9` is a **1-byte `u8` value type in `{0..3}`** (`0 / 1 398 044` violations); **`+10..+24` is 15 B of uninitialized SIMD alignment padding** (strictly `framed`; `h13` low 16 bits are process-constant stack residue).
  - **List 5 impact 3-quaternion law**: `0xB20CBA99` (`FX_IMPACTDIRECTION`), `0x5EE5E952` (surface normal), and `0xD096B6C7` (reflected ray) satisfy `reflect(qB2·Z, q5E·Z) = qD0·Z` on `72 109 / 72 109 (100.000 %)`.
  - **7 verified FX CRC-32 parameter names**: `FX_COLOR`, `FX_TEAMCOLOR`, `FX_PARTICLE_COLOR`, `FX_IMPACTDIRECTION`, `FX_RADIUS_RATIO`, `FX_PARTICLE_VELOCITY` (`≥ 20r/3m` `decoded`), and `FX_BULLET_TRACER_DIRECTION` (`11r/6m`, `probable`).
- **Small channels & API migration notes (`format/channels.go`, `format/entity.go`, H-412..H-414, H-507)**:
  - `DecalChannel` `+56..+67` unit grazing tangent (`1 118/1 118`) and `+24` stretch; `MarkerChannel` 42 B secondary keyed lifecycle (`45/45`); `CameraEffectChannel` Dokkaebi Logic Bomb (`0x13163EF7B1`, pre-`Y11S2`) vs Jegeo Payload (`0`, `Y11S2+`, `format.DecodeCameraEffectChannel`); `DeferredChannel` allows 4-byte zero payload in `Y9S1`.
  - **Intentional parser behavior corrections (migration notes)**: (1) `BulletRay.DistM` now prefers primary impact distance `ImpactM` (`+38`) when positive (falling back to `RangeM` at `+34`, both exposed explicitly); (2) `DecodeTimelineY11S2` now requires all 5 subtables (adding the 36 B Defuser list, Fix B3) and `TimelineChannel` `kind = 0x03` suicide is 41 B (Fix B14) with file-wide layout selection + plausibility checks rejecting Y11S1 41 B kill collisions; (3) `SoundEvent.PosXY` is deprecated and left zeroed (H-309 falsified).

### 4. Cross-season schema cutover matrix (`Y8S1`–`Y11S4`, 87 valid replays, H-510)

| Channel / Structure | `Y8S1` (V7) | `Y8S2` (V7) | `Y9S1` (V8) | `Y9S4`–`Y10S1` | `Y10S4` | `Y11S1` | `Y11S2` | `Y11S3` | `Y11S4` |
|---|---|---|---|---|---|---|---|---|---|
| Entity record size | `u16` | `u16` | **`u16`** | `u32` | `u32` | `u32` | `u32` | `u32` | `u32` |
| `SoundChannel` L0/L5/L6 | `37B/1s, 8/4` | `53B/2s, 8/4` | `53B/2s, 8/4` | `56B/2s, 11/8` | `56B/2s, 11/8` | `56B/2s, 11/8` | `56B/2s, 11/8` | `56B/2s, 11/8` | `56B/2s, 11/8` |
| `FXChannel` mask / L0 | Hdrless / `24B` | `2B` / `24B` | `1B` / `24B` | `1B` / `24B` | `1B` / `24B` | `1B` / `36B` | `1B` / `36B` | `1B` / `36B` | `1B` / `36B` |
| `ControllerChannel` | Absent | Absent | Absent | Absent | `Y11S1` | `Y11S1` | **`Y11S3`** | `Y11S3` | `Y11S4` |
| `TimelineChannel` | Absent | Absent | Absent | Absent | `57B/41B` | `57B/41B` | **`5-list`** | Typed (`0x03=41B`) | Typed (`0x03=41B`) |
| `MarkerChannel` L1 | `112B` | `55B` | `55B` | `55B` | `55B` | `55B` | `55B` | `55B` | `55B` |
| `CameraEffect` kind | Absent | Absent | Absent | `0x13163EF7B1` | Absent | `0x13163EF7B1` | **`0`** | `0` | `0` |
| Player D (`0xDDA8C5A6`) | Legacy | Legacy | Legacy | Legacy | Legacy | `Y11S1` (bit 6) | **`S4 + bit 20`** | `S4` | `S4` |
| Weapon D (`0xF8017953`) | Legacy | Legacy | Legacy | Legacy | `46B/10B` | `46B/10B` | `46B/10B` | **`62B/18B`** | `62B/18B` |
| RealBlast header (after `op`) | `104B` | `104B` | `104B` | `104B` | `104B` | `104B` | `104B` | `104B` | **`105B`** |
| Drone `0x00F6E547` | `21B` | `21B` | `22B` | `36B` | **Masked** | Masked | Masked | Masked | Masked |

## Y11S3 retest

47 `Y11S3_Alpha04` rounds (4 matches, spectator recordings). Results per
hypothesis are at the end of `data/HYPOTHESES.md`. Corrections to the passes above:

- **Player block Y11S3 `0x2405010A`** (718 B after the hash; H-401), offsets
  after the hash: `+12` death flag (256 at the death, validated), `+24` stance
  u32, `+40` damage type, `+44` target speed, `+52` hit side (1 front, 2 back,
  3 left, 4 right, probable), `+56` hit zone (1 or 17 = head, validated),
  `+60` locomotion, `+132` lean, `+140` gait, `+220` aim pitch (validated when
  locomotion is 0), `+244` stance f32, `+248` and `+416` yaw speed, `+324`
  speed, `+344` ADS flag, `+480` ADS blend. The rest is probable.
- **Finding the player block**: `[len1 u16][hash u32][len2 u16]` is enough. The
  marker `0x4CB9B20C` is missing from about 99 % of the blocks.
- **Class hash is not enough to find players**: deployed objects (Flores drones
  among them) end their class chain with the player hash `0x8FC28A7A`, and others
  with the weapon hash, with only a few loadout slots (`m`). Players have 23 or 24.
- **Weapons, group 0x20**: lists, or a P packet carrying the weapon block.
- **`TimelineChannel`**: kinds `0x02` (team kill), `0x03` (suicide) and `0x07`
  (revive) use the layouts of H-414. Entries are written before the action and
  hold later events: only the tick inside each event dates it.
- **`MarkerChannel`**: the id at `+16` is the player account only when `+32` is
  0. For kind 6 it is the marked enemy pawn. `+36` is the side (3 or 4).
- **`DecalChannel` freeze zone** (29 B): `[u8 1][u32 index][u32 0][u32 1][XYZ][f32]`,
  the f32 (3.2 in Y11S3, 3.0 in Y11S1) is probably a radius. The 13-byte form
  removes a zone by index.
- **Defuser**: `IsDefuserStarted` is not always written back to 0 on a disable;
  see `DefuserState.DisabledTick`.

## Pass 6: actions in the Y11S3 player block

Same block and same offsets (after the hash) as in the Y11S3 retest. Evidence: "Pass 6" in
`data/HYPOTHESES.md`. Code: `format.DecodeY11S3PlayerActions` on the block found
by `DetectAnimBlob`.

| Offset | Type | Meaning | Level |
|---|---|---|---|
| `+32` | u32 | rappel: 0 default, 1 on rappel, 2 not on rappel but earlier | validated for 2, else probable |
| `+48`, `+328` | f32 | body yaw − direction of movement, degrees | probable |
| `+60` | u32 | adds to Pass 5: 1 interaction with an object, 4 vault, 5 phone (drones, cameras), 14 revive | probable |
| `+64`, `+68` | u32, u32 | item action: category (1 throw, 7 drone launch, 8 place or deploy) and phase (1 take out, 2 hold, 3 release, 12 placing, 13 put away) | release of categories 1 and 7 and the plant validated, else probable |
| `+72` | u32 | id of the item being handled, 0 = none. 207 reinforcement, 213 defuser, 300 drone; icons in `ItemIcons` | validated |
| `+96` | u32 | id of the object being picked up, 213 = disabling the defuser | probable |
| `+104` | u32 | observation tool: 1 raising, 2 in use, 3 lowering | 2 ⇒ in use validated |
| `+112` | u32 | hands: 2 reloading, 9 weapon state 6, 11 something other than a firearm | validated for 2 and 9 as relations |
| `+128` | u32 | weapon swap: 1 putting away, 2 drawing | relation validated |
| `+176` | u32 | rappel phase: 9 not on rappel, 3 moving, 1 still | 9 and 3 validated |
| `+196`, `+228` | f32, u32 | duration (s) and phase of an interaction | probable |
| `+200` | u32 | during a revive: 0 reviver, 3 or 4 revived player. Not specific: also 3 or 4 while crawling (see `+168` and `+200` below) | probable |
| `+428`, `+608` | u32, u32 | weapon class; fire mode (0 automatic, 3 semi-automatic or pump) | fixed per weapon validated, names probable |
| `+520`, `+532` | u8 | 1 from the first rappel on. The 3 upper bytes are not initialised | relation validated |
| `+584` | f32 | duration (s) of the action of the held weapon, stale when its state is 0 | validated when the state is not 0 |
| `+604` | u32 | 1 and 2 alternate shot after shot | relation validated |
| `+648` | u32 | reload: 0 none, 1 empty magazine, 2 rounds left, 3 shell by shell, 5 end of the shell loop | "not 0" and 2 validated; 1, 3 and 5 follow the weapon state, names probable |
| `+702`..`+717` | | always zero | validated |

Rows added by pass entity-6 (Y11S3 only; 357 held-out rounds from 28 matches in five builds, offsets after the hash, the same in every build unless said; hex offsets in brackets; evidence: "H-1300..H-1307" in `data/HYPOTHESES.md`):

| Offset | Type | Meaning | Level |
|---|---|---|---|
| `+160` (`+0x0A0`) | u32 | ladder: 0 none yet in the round, 1 mounting (about 0.41 s), 7 climbing, 6 ladder left (kept to the next one); 2 and 5 are rarer | 0, 1, 6, 7 validated; 2 and 5 probable |
| `+316` (`+0x13C`) | u32 | 0 until the first ladder and during the exit by the top (about 1.0 s); 1, 3, 4, 6 are mounting or exit states | 0 validated (double meaning); others probable |
| `+320` (`+0x140`) | f32 | ladder angle, 0 until the first ladder | 0 validated; non-zero not tested |
| `+424` (`+0x1A8`) | u32 | 0 until an ability charge is used (Blackbeard, Oryx); 1, 2, 4, 6, 7, 9, 10 = an action episode after a charge was used (8 never seen) | 0 and the set validated; each value alone probable |
| `+508` (`+0x1FC`) | u32 | ladder: 1 the last one was mounted from the bottom, 0 none yet (or mounted from the top, probable) | 0 and 1 validated |
| `+636` (`+0x27C`) | u32 | ability ammunition of Zofia and Capitão: `0xC2C7460E` no change yet, 1 secondary, 0 primary again; sentinel for the other operators | validated for the three values |
| `+664` (`+0x298`) byte 0 | u8 | 1 for 0.5 s from the entry of the Dokkaebi tablet state 3 in the HUD, 0 otherwise. Bytes 1 to 3 not tested | validated for byte 0 |
| `+168`, `+200` (`+0x0A8`, `+0x0C8`) | u32, u32 | equal. 0 until the DBNO crawl of the round; with locomotion `+60` = 7 (DBNO) 3 = crawling, 4 = lying still, no delay; with locomotion 14 (revive in progress) 3 is kept up to 2.7 s after the HUD flag changes | 0 validated (H-963); 3 and 4 validated for locomotion 7 only |
| `+208` (`+0x0D0`) | u32 | 1 once the pawn has started a revive of a team mate as the reviver (completed or cancelled), kept to the end of the round; 0 before | validated |
| `+224` (`+0x0E0`) | f32 | 0 until the pawn takes part in an animated revive, then one float shared by the two pawns of the pair | 0 validated; non-zero not tested |
| `+212` (`+0x0D4`) | u32 | `0x51BAC044` after a cancelled revive (one case in the set) | probable |
| `+448` (`+0x1C0`) | u32 | non-zero while the pawn is pushed back (26 episodes, internal relations not exact) | probable |
| `+640` (`+0x280`) or `+644` (`+0x284`) | f32 | progress 0 to 1 of the timed action of the weapon in hand (the same value as `+0x018` of the weapon block); at `+640` in the builds 9879602, 9883691, 9918362, at `+644` in 9950954 and 9966156. The other word is 0 (u32 1 for Kali in the old builds). Dead (`+60` = 6): last value kept | 0 validated outside death; non-zero validated when hands `+112` is 4 or 9; probable otherwise |
| `+300` (`+0x12C`) byte 0 | u8 | 1 pulse when a hit is received (not every hit: 10 % cost no health) | probable |
| `+172` (`+0x0AC`) byte 0 | u8 | 1 pulse, near a change of the equipped slot | framed (0 and 1) |
| 46 bytes (list in H-1361) | | padding that depends on the recording client, one value per round and client | framed |
| `+20`, `+216`, `+460` (byte 0 of each), `+476`, `+477` | u8 | always 0 | constant |
| `+232` (`+0x0E8`) byte 0 | u8 | always 1 | constant |

- The update rate is not constant: about 20 Hz in some rounds, 30 Hz in others.
  Use the frame time table, and do not assume a fixed delay between two blocks.
- **Revive**: both players switch to `+60` = 14 at the same time. The timeline event
  (kind `0x07`) and the change of `PlayerLifeState` from 3 to 2 come when the reviver
  leaves that state, after 2.7 s; the revived player leaves it 0.9 s later. An
  interrupted revive writes no event. `PlayerLifeState` 3 → 2 alone is not a revive: it
  was also seen once 0.03 s before a death.
- **SPAWN of a player**: the asset id identifies the operator (`OperatorSpawnAssets`).

### Weapon block Y11S3 `0x3D215B63` (88 B after the hash, n1 = 32, n2 = 48)

Offsets after the hash, the same in the five Y11S3 builds (held-out set of pass entity-6; evidence in `data/HYPOTHESES.md`, H-1200, H-1201, H-1202, H-1340, H-1341). The Y11S4 block has the same hash and its own labels.

| Offset | Type | Meaning | Level |
|---|---|---|---|
| `+0x004` | u32 | weapon state: 0 idle, 2, 3, 30, 31 reload, 4, 5, 35 fire, 6 pump, 7, 9 shell by shell, 13, 33 put away | validated (H-740) |
| `+0x008`, `+0x00C`, `+0x010` | u32 | always 0 (14 149 706 / 14 149 706 held-out blocks) | constant |
| `+0x014` | f32 | nominal duration (s) of the state in progress for the states 4, 5, 6, 12, 13, 33 | validated for those states |
| `+0x018` | f32 | progress 0 to 1 of the timed action, a copy of the player word (`+640` or `+644`) | probable (the copy has no truth of its own) |
| `+0x01C` | f32 | duration (s) of the last reload, 0 when there is none (never reloaded, stowed or the carrier is dead); non-zero is the small or the large value of the model (H-1341) | 0 validated; non-zero probable |
| `+0x020` | u32 | non-zero on 0.3 to 0.6 % of the blocks, meaning unknown | framed |
| `+0x028`..`+0x057` | 6 x u64 | animation clip ids of the weapon in hand; all zero = stowed (except 4 models) | validated when non-zero (H-860), zero decoded by model (H-1200) |

### Player block Y11S4 `0x1DA01F18`: words checked on 208 rounds (H-1720..H-1779)

Offsets after the hash. Found on 131 rounds, judged blind on 77 rounds of other matches, one
build. Only the values listed are decoded; the others keep the level of the general table.
Evidence and rejected readings: `data/HYPOTHESES.md`.

| Offset | Type | Meaning |
|---|---|---|
| `+0x004` | u8 | 0 alive, not 0 dead |
| `+0x020` | u32 | situation at the last hit: 0 on foot or never hit, 4 already down |
| `+0x024` | u32 | 1 on a rope head up, 0 head down or no rope yet, 2 off the rope after the first one |
| `+0x028`, `+0x02C`, `+0x038` | u32 | last hit: type (0 none or a bullet), weapon class (0, 1, 3 to 6), side (0 never hit) |
| `+0x034`, `+0x14C` | f32 | direction of movement relative to the body, degrees (loco 0) |
| `+0x044` | u32 | id of the item in hand (28 ids, `itemIDsY11S4`) |
| `+0x04C`, `+0x07C` | u32 | mounted gadget: 1 hand shield, 8 launcher of Nomad in hand; 0 none, 3 in hand |
| `+0x064` | u32 | 2 watches a camera or a drone, 0 does not |
| `+0x06C`, `+0x09C` (u8) | u32 | hand shield held in front; the pawn has one |
| `+0x070`, `+0x08C` | u32 | hands: 2 reload; weapon swap: 0 none |
| `+0x080`, `+0x238` (u8) | u32 | vault: 1, 2 over, 3 up on a ledge; the other side is at least 1 m lower |
| `+0x098`, `+0x0B4` | u32 | gait: 0 still, 4 sprint; 0 still, 2 moving (loco 0) |
| `+0x0A0`, `+0x140`, `+0x144`, `+0x1FC` | u32 | ladder: 0 none yet; 6 after one (`+0x140`); 1 left by its top (`+0x1FC`) |
| `+0x0A8`, `+0x0C4` | u32 | 0 not down this round |
| `+0x0B0` | u32 | 9 not on a rope; 1, 3, 4, 13, 14 on a rope |
| `+0x0BC`, `+0x0CC`, `+0x0D0`, `+0x0D4`, `+0x0E0` | u32 | Logic Bomb call and revive: the value "none" |
| `+0x084`, byte `+0x1E1` | u32, u8 | E-HEAL Monitor: 1 none; the MBZ-19 is in hand |
| `+0x100` | f32 | torso twist, aim yaw minus body yaw, degrees clockwise (loco 0, 4, 7) |
| `+0x114` | f32 | 0 has never aimed this round |
| `+0x120`, `+0x200`, `+0x204` | u32 | melee: 5, 6, 7 strike in progress; 0 none; 0 no strike yet this round |
| `+0x138` | u32 | 1 the recorded view is not through his eyes |
| `+0x148` | f32 | speed, m/s (loco 0) |
| `+0x1AC`, `+0x264` | u32 | held weapon: handling class, fixed by the model; 0 automatic, 3 single shot |
| `+0x1E4`, bytes `+0x1F0`, `+0x234` | i32, u8 | -1 off the rope, 0 no rope yet; has deployed a rope |
| `+0x208`, `+0x25C` | f32 | 1.0 not hit yet, 0.5 hit; 1.0 alive, 0.0 dead (no hand shield) |
| `+0x228`, `+0x230` | f32 | rope anchor: distance (m) and direction (degrees, less the quarter turn of the wall) |
| `+0x260` | u32 | shot: 0 none, 1 and 2 firing, 3 back to rest |
| `+0x268`, `+0x26C` | f32 | 0.133 / 0.700 no knife strike yet, 0.233 / 0.600 at least one |
| `+0x290` | f32 | 0 no reload cut short with the magazine out |
| `+0x2A0`, `+0x2A4` | f32 | mounted gadget: progress and duration (s) of the take out or put away |
| `+0x088`, `+0x090` | f32 | 0 no rope taken yet this round |
| `+0x0D8`, `+0x16C` | f32 | item phase: duration (s) and progress; 0.97 or more, it ran to its end |
| `+0x174`, `+0x17C`, `+0x180` | u32, f32, f32 | last object placed: support (0 wall or none), height (m, probable), distance less the nominal one (m); `+0x180` is 0 when nothing was placed |
| `+0x18C`, `+0x190` | u32, f32 | 0 no fall yet this round; height of the last fall, m |
| `+0x22C` | u32 | in a vault: 0 aims to the left of the body, 2 to the right |

Weapon block `0x3D215B63` in Y11S4: `+0x01C` is the word `+0x290` of the player, `+0x020` is the
nominal duration of the last reload (0 not reloaded yet), and the six u64 at `+0x028` are zero for
a weapon that is not in hand, except FMG-9, MBZ-19 and XK23.

`+0x00C` is the nominal duration (s) of the state in progress for the states 4, 5, 6, 12, 13 and 33
(Y11S3 has it at `+0x014`).

### Lists, weapon D and rope in Y11S4 (H-1850..H-1868)

- **Feet list**, key (0, a): the trailer is `0x0101` when the feet are in the frame of the pawn and 0
  when they are in the world. In the world frame the weight of the feet and toes fades in with a sine
  of 0.30 s and out in 0.20 s.
- **Hand lists**: byte a is 3 when the pawn is within about 15.75 m of the recorded point of view, 0
  beyond. The limit moves when the point of view aims.
- **Weapon D, tag `0x04`**: `[0 u8][u8 aims][f32 aim]`, 1.0 when the aim is established and 0.0 when the
  bearer does not aim. Tag `0x03`: 0 does not aim.
- **Rope `0xEB0B476D`**: w = 0 anchor at the start of the rappel, w = 3 harness, w = 2 and 4 end of the
  rappel (null XYZ). w = 1 is the top point of the rope (probable).
- **Sockets**: `0x83D81C2B` `SOCKET_ATT_RightShoulderButt`, `0x092BA12D` `SOCKET_FX_Muzzle`,
  `0x8750526E` `SOCKET_ATT_BackSight`, `0x4A1A5A79` `SOCKET_ATT_FrontSight`.

### Other channels in Y11S4 (H-1780..H-1810)

- **`ControllerChannel`**: the 3 low bits of the first flag byte are 1 for a living player, 0 or 2
  for a dead one. The byte present with `0x20` is 255 for every player but the recorder.
- **`SoundChannel` list 0** (56 B): `+40` is the entity that carries the sound, `+48` its category
  (1 weapon, 4 player). Sound ids with one known cause: crouches, stands up, leans, stops leaning,
  has just lost health (`soundIDsY11S4`).
- **`SoundChannel` lists 3 and 4**: type of the weapon in hand `0xC856C2C9`, armour `0xDB16A235`,
  time between two shots `0x475BB68B`, emitter seen from the recorder `0x9AD37751` (0 himself,
  1 team mate, 2 enemy), side of the emitter `0x51E1C244` (0 attack, 1 defence). The last two were
  labelled as distances and zones before.
- **`DecalChannel`**: `+0` is the entity that was hit, when it is one; the other values are the map.

### Positions and directions of the sounds, Y11S3 and Y11S4 (H-1820..H-1838)

`SoundChannel` list 1 is `[u64 object][f32 x, y, z]…` and list 2 `[u64 object][f32 x, y, z]…` (a unit
vector). What they say depends on the object:

| object | position (list 1) | direction (list 2) |
|---|---|---|
| spawned entity that is not attached | the entity | its +Y axis |
| pooled, linked to a weapon | the place of the weapon on its bearer | flat: heading of the body. Tilted, weapon in hand and ready: the aim |
| pooled, weapon parameters but no link | the place of a weapon on a player | the same |
| pooled, sound of category 10 without a carrier | an effect of the `FXChannel` | open |
| pooled, others | the body of a player | flat: heading of the body |
| pooled, surface switch `0x5AE9D507` | open | open |
| map object (id below 2^40) | open | open |

The engine recycles the pooled objects. An object is linked to the weapon that carries its last
list 0 sound, until a list 3 switch or one of the list 4 parameters `0xA644FE30`, `0x1F68B577`,
`0x51E1C244`. The parameters `0x475BB68B`, `0x1C53D90C`, `0xB1EE8E2C`, `0x33502672`, `0xF634093A`
belong to a weapon.

A weapon says where it is in its own updates: `[u64 player][u64 weapon][4 x u32]`. The first u32 is
`0x02325860` for a weapon in hand, and `0x6FA387E3`, `0x8E904DC4`, `0xFB24C4BB`, `0x88BE4F87` or
`0x41712CC8` for a stowed one.

Open: direction of a stowed weapon, of a weapon that reloads or of a sprinting player, sounds of
attached entities and of surfaces.

## Combat, weapons and world for `recexport` (H-1600..H-1671)

Parsers changed in `format/` by this pass. Evidence and blind checks: H-1600..H-1611,
H-1630..H-1641 and H-1660..H-1671 in `data/HYPOTHESES.md`.

**Last hit in the player animation table** (`DecodeLastHit`, `DecodeDeathReaction`).
Y11S2 (`0x93FD52AC`) now reads like Y11S3: damage class `+44`, side `+56`, zone `+60`
(Y11S1 and Y11S4: `+48`, `+60`, `+64`). Y11S2 death marker: `+16` = 256 with the
locomotion word `+68` = 6. The words change at a loss of health; a loss with no change
repeats the previous hit. Zones: 1 and 17 head, 2 to 7 arms, 8 to 10 torso and pelvis,
11 to 16 legs. Side: 1 front, 2 back, 3 left, 4 right, 6 blast.

**Correction to Pass 6**: the class word `+428` is not one value per weapon (84 of 105
weapons have several values on the blind rounds). Its meaning is unknown; `recexport`
writes it as a raw code.

**Weapon in hand** (`IsWeaponChain`, `DecodeWeaponUpdate`, `format/weapons.go`). An
entity whose SPAWN chain ends with `ClassWeapon`, with only `F7D56BD9` (12 B),
`24A9CE56` (lists) and `B2133B51` (P packet) before it. A `0x60` update reads with the
H-500 dispatch: transform, the 12-byte group, the lists, the P packet (weapon block),
then the weapon D group (`F8017953`), which ends the record. The D group is tried with
the Y11S3+ tag sizes first, then with the older ones. Tag `0x0A` of the D group:

| Field | Type | Meaning |
|---|---|---|
| flags | u16 | `0x1000`: four u64 ids follow |
| ids | 4 × u64 | only when `flags & 0x1000` |
| code | u32 | 0 = one round fired |
| | u32 | unknown |
| seconds | f32 | with code 0: time between two rounds (60 / rate of fire); the shortest time allowed for a weapon not fired in automatic mode |

The holder of a weapon is the player whose pawn reference is followed by the weapon's
own reference in one of its updates (H-1632).

**Player SPAWN table**: key `0x3FAFE46C` (category `0x0A`) is the weapon that fires
the operator's ability (`SlotGadgetWeapon`), 0 for operators without one (H-1639).

**RealBlast hole group** (`RealBlastHole.SourceRef`). At `+33` of each group header
(68 bytes before the hole-count sentinel) is the entity reference of what dealt the
damage: a player's pawn, or a grenade, charge or BU-GI, which may have just left the
world. A u32 0 follows 8 bytes later, then the source UID at `+49` (H-1666). A group
whose first byte is `0xFE` instead of a header (`Collapsed`) is a part of the entity
that falls whole: a piece of a map panel, a barricade or a reinforcement (H-1668).

**No hole size.** The FXChannel parameter `0x4AB8E3F1` (kind 3) on the debris effect of
an impact is a vector of 4 bytes on a 1/255 lattice, constant for a class of material,
whatever the weapon and the distance: it is not a size. A hole has only its source
class and its `scale`, which falls in steps with the shooter's distance (H-1669).

**Animation lists of a player update** (`PlayerAnimLists`, `format/anim.go`): the lists
group L (H-203) of player updates holds the animation graph states. A melee blow shows
as state `07 75F94D30` in slot `0x0B`, or two nodes `0B 75FC5A8B` with state
`07 B675F36C` in slot `0x02` (0.80 s). It misses many blows (Skopós, shields, some
players): `recexport` uses the melee word above instead (H-1624, not exported).
