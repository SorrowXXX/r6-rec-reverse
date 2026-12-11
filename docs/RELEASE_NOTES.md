`recexport` turns Rainbow Six Siege replays (`.rec`) into CSV and JSON files,
without any player name. Windows: unzip, then drag your `MatchReplay` folder onto
`recexport.exe`. Instructions: [Export your replays](https://github.com/SorrowXXX/r6-rec-reverse#export-your-replays).

**What is new in v0.2.1**

- About 5 times faster, with the same files: 79 rounds in about 3 s instead of
  22 s on a recent PC. Several matches are read at the same time and the files
  are written on every core; the export takes up to about 2 GB of memory.
- New option `-no-xlsx` for scripts that only read the CSV and JSON files.
- The `.xlsx` files are compressed faster (same sheets, files about 15 % bigger).

The folders, files and columns are the same as in v0.2.0.

**Checking the files**

- These files were built by GitHub Actions from the tagged commit, with Go 1.26.1.
- `SHA256SUMS.txt` lists the hash of every binary and zip.
- Provenance: `gh attestation verify <file> --repo SorrowXXX/r6-rec-reverse`
- Rebuild: `scripts/build-release.sh` with Go 1.26.1 gives the same binaries.
- The program reads replays, writes one new folder and never uses the network.

Independent fan project, not affiliated with Ubisoft.
