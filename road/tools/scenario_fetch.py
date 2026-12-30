"""scenario_fetch.py: put the ORIGINAL files of a scenario list into a directory, each proven by its SHA-256.

    python road/tools/scenario_fetch.py road/planner/sets/baseline-100.csv --out DIR [--from DIR ...]

The list is a CSV with the columns id, sha256, path and url. A file is taken from the first --from directory that has it (a
checkout holding `path`, or a flat directory holding ID.xml), else downloaded from its url. A file with another hash is never
written: ids are not unique across versions of CommonRoad, so the hash, not the id, names the scenario. Exit 1 when one is missing.
"""
import argparse
import csv
import hashlib
import sys
import urllib.request
from pathlib import Path


def original(row, roots=()):
    """The bytes of the row's original, or None. Only bytes with the row's hash are returned."""
    for root in roots:
        for f in (Path(root) / row["path"], Path(root) / (row["id"] + ".xml")):
            if f.is_file():
                data = f.read_bytes()
                if hashlib.sha256(data).hexdigest() == row["sha256"]:
                    return data
    if row.get("url"):
        with urllib.request.urlopen(row["url"], timeout=60) as r:
            data = r.read()
        if hashlib.sha256(data).hexdigest() == row["sha256"]:
            return data
    return None


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("list")
    ap.add_argument("--out", required=True)
    ap.add_argument("--from", dest="roots", action="append", default=[])
    a = ap.parse_args(argv)
    out = Path(a.out)
    out.mkdir(parents=True, exist_ok=True)
    missing = []
    with open(a.list, newline="") as fh:
        rows = list(csv.DictReader(fh))
    for row in rows:
        try:
            data = original(row, a.roots)
        except OSError as e:
            data = None
            print("%s: %s" % (row["id"], e), file=sys.stderr)
        if data is None:
            missing.append(row["id"])
        else:
            (out / (row["id"] + ".xml")).write_bytes(data)
    print("%d of %d originals in %s" % (len(rows) - len(missing), len(rows), out))
    for sid in missing:
        print("missing or another hash: %s" % sid)
    return 1 if missing else 0


if __name__ == "__main__":
    sys.exit(main())
