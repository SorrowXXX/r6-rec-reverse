#!/usr/bin/env python3
"""Build cmd/recexport/room_cells.txt: the room at each place of a map (H-1904).

Usage: room_cells.py <output file> <export folder>...

The folders are recexport exports of Y11S1 and Y11S2 replays, where the game
writes the room of each player (H-1900). A map is kept if at least two matches
show it. Only the map, the cells and the room names are written: no player, no
match and no time.
"""
import collections
import csv
import math
import os
import sys

COARSE, FINE, HEIGHT = 1.0, 0.5, 1.5  # metres
MIN_MATCHES, MIN_FINE = 2, 3


def rows(path):
    with open(path, newline="", encoding="utf8") as f:
        yield from csv.DictReader(f)


def cell(x, y, z, size):
    return math.floor(z / HEIGHT), math.floor(y / size), math.floor(x / size)


def winner(rooms):
    """The room seen most often; the first by name if equal, to be reproducible."""
    return min(rooms, key=lambda r: (-rooms[r], r))


def lines(letter, cells, ids):
    """One line per (z, y): the runs of cells with the same room, as x:room or x:room*length."""
    by_line = collections.defaultdict(dict)
    for (z, y, x), room in cells.items():
        by_line[z, y][x] = ids[room]
    for (z, y), line in sorted(by_line.items()):
        runs = []
        for x in sorted(line):
            if runs and runs[-1][0] + runs[-1][2] == x and runs[-1][1] == line[x]:
                runs[-1][2] += 1
            else:
                runs.append([x, line[x], 1])
        yield " ".join([letter, str(z), str(y)] + [f"{x}:{r}" + (f"*{n}" if n > 1 else "") for x, r, n in runs])


def main(out, folders):
    new = lambda: collections.defaultdict(lambda: collections.defaultdict(collections.Counter))
    coarse, fine, matches = new(), new(), collections.defaultdict(set)
    for folder in folders:
        for r in rows(os.path.join(folder, "rounds.csv")):
            for p in rows(os.path.join(folder, r["folder"], "positions.csv")):
                if p["room"] and p["x"]:
                    at = [float(p[c]) for c in "xyz"]
                    coarse[r["map"]][cell(*at, COARSE)][p["room"]] += 1
                    fine[r["map"]][cell(*at, FINE)][p["room"]] += 1
                    matches[r["map"]].add((folder, r["match"]))
    with open(out, "w", encoding="utf8", newline="\n") as f:
        f.write("# The room at each place of a map, learned on Y11S1 and Y11S2 replays (H-1904).\n"
                "# Written by scripts/room_cells.py, do not edit.\n"
                "# map <name>, then its rooms (room <name>, numbered from 0), then the cells:\n"
                "# c = 1 m, f = 0.5 m (only where its room is not the one of the 1 m cell);\n"
                "# <c|f> <z / 1.5 m> <y> <x>:<room>[*<number of cells>]...\n")
        for m in sorted(coarse):
            if len(matches[m]) < MIN_MATCHES:
                print(f"{m}: left out, {len(matches[m])} match", file=sys.stderr)
                continue
            big = {c: winner(q) for c, q in coarse[m].items()}
            small = {}
            for c, q in fine[m].items():
                if sum(q.values()) >= MIN_FINE and winner(q) != big[c[0], c[1] // 2, c[2] // 2]:
                    small[c] = winner(q)
            names = sorted(set(big.values()) | set(small.values()))
            ids = {n: i for i, n in enumerate(names)}
            f.write(f"map {m}\n" + "".join(f"room {n}\n" for n in names))
            for letter, cells in (("c", big), ("f", small)):
                for line in lines(letter, cells, ids):
                    f.write(line + "\n")
            print(f"{m}: {len(matches[m])} matches, {len(names)} rooms, {len(big)} + {len(small)} cells", file=sys.stderr)


if __name__ == "__main__":
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    main(sys.argv[1], sys.argv[2:])
