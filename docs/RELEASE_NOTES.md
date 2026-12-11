`recexport` turns Rainbow Six Siege replays (`.rec`) into CSV and JSON files,
without any player name. Windows: unzip, then drag your `MatchReplay` folder onto
`recexport.exe`. Instructions: [Export your replays](https://github.com/SorrowXXX/r6-rec-reverse#export-your-replays).

**What is new in v0.2.2**

- `players.csv` names almost the whole loadout: on 357 recent rounds, 99.8 % of
  the primary weapons, 99.9 % of the secondary weapons, 99.3 % of the abilities
  and 98.6 % of the secondary gadgets (59 %, 50 %, 34 % and 41 % in v0.2.1).
  The new names were deduced from replays, for the weapons and gadgets the
  public UID list does not name ([how](https://github.com/SorrowXXX/r6-rec-reverse/blob/main/docs/EXPORT.md#deduced-loadout-names)).
- New columns at the end of `players.csv`: `primary_weapon_level`,
  `secondary_weapon_level`, `primary_gadget_level`, `secondary_gadget_level`.
  They say where each name comes from: `list`, `validated`, `deduced` or `probable`.

The other files and columns are the same as in v0.2.1.

**Checking the files**

- These files were built by GitHub Actions from the tagged commit, with Go 1.26.1.
- `SHA256SUMS.txt` lists the hash of every binary and zip.
- Provenance: `gh attestation verify <file> --repo SorrowXXX/r6-rec-reverse`
- Rebuild: `scripts/build-release.sh` with Go 1.26.1 gives the same binaries.
- The program reads replays, writes one new folder and never uses the network.

Independent fan project, not affiliated with Ubisoft.
