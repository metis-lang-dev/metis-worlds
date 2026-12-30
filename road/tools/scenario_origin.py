"""scenario_origin.py: where each scenario of the catalog comes from, under which licence, and whether it is still what its original gives.

    python road/tools/scenario_origin.py check                          # CI: no scenario without origin, licence and hash; needs no dataset
    python road/tools/scenario_origin.py inventory [--root DIR]         # write road/catalog/inventory.csv; with --root read the originals too
    python road/tools/scenario_origin.py notice                         # write the NOTICE of every converted scenario
    python road/tools/scenario_origin.py convert CACHE --root DIR       # convert the originals again (needs netconvert 1.18.0 and road/.venv-cr)
    python road/tools/scenario_origin.py rebuild CACHE [ID ...]         # compare the catalog with that conversion, file by file

commonroad-sumo chooses the type of a merged edge, and so its speed and priority, by the order of a Python set: the result depends on
PYTHONHASHSEED. The inventory's hash_seed is the seed that gives the stored net; `convert` uses it.

DIR is $COMMONROAD_ROOT (road/setup-commonroad.sh). The sources, their licences and the known gaps: road/catalog/sources.json.
An original is never edited and not stored here: the inventory has its hash and place. The directory beside a card is generated.
A change of ours to a card is ID.patch beside it, or a `patches` entry in a card that is written by hand from code.
"""
import argparse
import collections
import csv
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

ROAD = Path(__file__).resolve().parents[1]
CATALOG = ROAD / "catalog"
TABLE = CATALOG / "inventory.csv"
UPSTREAM = ["repository", "commit", "path", "sha256", "author", "licence", "data_source", "data_terms", "format"]
KEPT = UPSTREAM + ["hash_seed"]
FIELDS = ["id", "card", "source"] + UPSTREAM + ["converter", "hash_seed", "conversion_loses", "patches", "sets", "sumo", "exerciser", "same_map", "generated_sha256"]
HEX = re.compile(r"[0-9a-f]{64}")


def sources():
    return json.loads((CATALOG / "sources.json").read_text())


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def cards():
    """{path relative to the catalog: the card}."""
    import yaml
    loader = getattr(yaml, "CSafeLoader", yaml.SafeLoader)
    return {str(p.relative_to(CATALOG)): yaml.load(p.read_text(), Loader=loader) for p in sorted(CATALOG.rglob("*.yaml"))}


def table():
    with TABLE.open(newline="") as f:
        return list(csv.DictReader(f))


def generated(d):
    """One hash over the files of a generated directory. NOTICE is left out: it is made from the inventory."""
    h = hashlib.sha256()
    for p in sorted(q for q in d.rglob("*") if q.is_file() and q.name != "NOTICE"):
        h.update(("%s %s\n" % (p.relative_to(d).as_posix(), sha256(p.read_bytes()))).encode())
    return h.hexdigest()


# ---------------------------------------------------------------- one row
def header(data):
    """The author, source and version a CommonRoad file states in its first element."""
    import xml.etree.ElementTree as ET
    head = re.search(rb"<commonRoad[^>]*>", data).group().decode()
    return ET.fromstring(head[:-1].rstrip("/") + "/>").attrib


def data_behind(text, reg):
    return [d for d in reg["data"] if re.search(d["match"], text or "")]


def losses(doc, card):
    """What the conversion of a CommonRoad file to a SUMO net and a card does not keep, counted from cr.json."""
    out = []
    opposite = sum(1 for la in doc["lanelets"] if la["adj_left"] is not None and la["adj_left_same"] is False)
    if opposite:
        out.append("opposite-lane relation of %d lanelets (in cr.json only)" % opposite)
    if doc.get("edges_missing"):
        out.append("%d edges merged by netconvert" % len(doc["edges_missing"]))
    if doc.get("foe_gaps"):
        out.append("%d conflicts missing in the junction tables" % len(doc["foe_gaps"]))
    if doc.get("lights_dropped"):
        out.append("traffic lights")
    note = str(card["map"].get("route_note") or "")
    if "no route" in note or "no goal edge" in note:
        out.append("connection to the goal")
    if len(doc["planning"]) > 1:
        out.append("%d further planning problems (in cr.json only)" % (len(doc["planning"]) - 1))
    if len(doc["planning"][0]["goals"]) > 1:
        out.append("%d further goals (in cr.json only)" % (len(doc["planning"][0]["goals"]) - 1))
    kinds = collections.Counter(o["type"] for o in doc["obstacles"] if o["type"] in ("bus", "motorcycle", "taxi"))
    if kinds:
        out.append("obstacle kinds " + ", ".join("%s %d" % k for k in sorted(kinds.items())))
    if doc.get("interactive"):
        out.append("upstream's own SUMO net and routes")
    return "; ".join(out)


def net_shape(d):
    text = next(d.glob("*.net.xml")).read_text()
    return sha256(re.sub(r"<!--.*?-->", "", text, flags=re.S).encode())


def status(card, host):
    v = (card.get("verdict") or {}).get(host)
    return v if isinstance(v, str) else (v or {}).get("status", "")


def build(root, runner=None, towns=None):
    """The rows. The upstream columns come from the originals (ROOT: the CommonRoad checkouts, RUNNER: a git clone of
    scenario_runner, TOWNS: a directory of TownXX.xodr); without them they are kept from the present table."""
    reg, rows, maps = sources(), [], collections.defaultdict(list)
    old = {(r["card"], r["id"]): r for r in table()} if TABLE.is_file() else {}
    sets = {}
    for name in ("baseline-100", "subset-25"):
        with (ROAD / "planner" / "sets" / (name + ".csv")).open(newline="") as f:
            sets[name] = {r["sha256"]: r for r in csv.DictReader(f)}
    seen = set()
    for path, c in cards().items():
        r = dict.fromkeys(FIELDS, "")
        r.update({k: old.get((path, c["scenario"]), {}).get(k, "") for k in KEPT})
        r.update(id=c["scenario"], card=path, sumo=status(c, "sumo"), exerciser=status(c, "exerciser"))
        src, member = c["source"], [c.get("set", "working")]
        patches = ["%s: %s" % (p["what"], p["why"]) for p in c.get("patches") or ()]
        d = CATALOG / path[:-len(".yaml")]
        if src["suite"] == "commonroad":
            up, doc = reg["sources"]["commonroad-scenarios"], json.loads((d / "cr.json").read_text())
            r.update(source="CommonRoad " + ("interactive" if doc["interactive"] else "recorded"), repository=up["url"], commit=up["commit"],
                     path=src["code"].split("/", 1)[1], sha256=doc["sha256"], licence=up["spdx"],
                     converter="cr_convert.py v%d; commonroad-sumo %s; commonroad-io %s; netconvert 1.18.0" % (
                         doc["version"], doc["converter"]["commonroad-sumo"], doc["converter"]["commonroad-io"]),
                     conversion_loses=losses(doc, c), generated_sha256=generated(d))
            if root:
                data = (Path(root) / src["code"]).read_bytes()
                if sha256(data) != doc["sha256"]:
                    raise SystemExit("%s: the original has another hash than the converted one" % c["scenario"])
                a = header(data)
                r.update(author=a["author"], data_source=a["source"], format="CommonRoad " + a["commonRoadVersion"],
                         data_terms="; ".join("%s: %s" % (x["name"], x["terms"]) for x in data_behind(a["source"], reg)))
                r["hash_seed"] = r["hash_seed"] or "0"              # cr_convert.py's own; `rebuild` proves it
            patch = CATALOG / (path[:-len(".yaml")] + ".patch")
            if patch.is_file():
                patches.append("%s: %s" % (patch.name, patch.read_text().splitlines()[0].partition("Reason: ")[2]))
            maps[net_shape(d)].append(r)
            member += [n for n, by in sets.items() if doc["sha256"] in by]
            seen.add(doc["sha256"])
        elif src["suite"] in ("lb1", "lb2"):
            if runner:
                rev, f = src["pin"].split()[-1], src["code"].split(":")[0]
                data = subprocess.check_output(["git", "-C", runner, "show", "%s:%s" % (rev, f)])
                holders = re.findall(rb"Copyright \(c\) [\d-]+ (.+)", data)
                r.update(commit=subprocess.check_output(["git", "-C", runner, "rev-parse", rev], text=True).strip(), path=f, sha256=sha256(data),
                         author="; ".join(dict.fromkeys(["CARLA"] + [h.decode().strip() for h in holders])))
            r.update(source="CARLA ScenarioRunner", licence=reg["sources"]["scenario_runner"]["spdx"], converter="by hand from the scenario's code",
                     conversion_loses="see the card's comments", repository=reg["sources"]["scenario_runner"]["url"], format="ScenarioRunner Python")
        else:
            r.update(source="ours", licence="Apache-2.0", repository=reg["sources"]["metis-worlds"]["url"], format="scenario card",
                     author="metis-worlds")
        r.update(patches="; ".join(patches), sets=" ".join(member))
        rows.append(r)
    for same in maps.values():
        for r in same:
            r["same_map"] = same[0]["id"] if len(same) > 1 else ""
    for sha in sorted({s for by in sets.values() for s in by} - seen, key=lambda s: next(by[s]["id"] for by in sets.values() if s in by)):
        names = [n for n, by in sets.items() if sha in by]
        b = sets[names[0]][sha]
        r = dict.fromkeys(FIELDS, "")
        r.update(id=b["id"], source="CommonRoad interactive" if "/interactive/" in b["path"] else "CommonRoad recorded",
                 repository=b["repo"], commit=b["commit"], path=b["path"], sha256=sha, author=b["author"], licence=b["licence"],
                 data_source=b["data_source"], format=b["format"], sets=" ".join(names),
                 data_terms="; ".join("%s: %s" % (x["name"], x["terms"]) for x in data_behind(b["data_source"], reg)))
        rows.append(r)
    for net in sorted((ROAD / "maps").glob("*.net.xml")):                 # the towns the cards play on
        town = net.name[:-len(".net.xml")]
        r = dict.fromkeys(FIELDS, "")
        r.update({k: old.get(("maps/" + net.name, town), {}).get(k, "") for k in KEPT})
        xodr = Path(towns or "") / (town + ".xodr")
        if towns and xodr.is_file():
            r.update(sha256=sha256(xodr.read_bytes()), path="CarlaUE4/Content/Carla/Maps/OpenDrive/%s.xodr" % town,
                     commit="release 0.9.16" if town in ("Town01", "Town02", "Town03") else "release 0.9.15")
        r.update(id=town, card="maps/" + net.name, source="CARLA town", repository=reg["sources"]["carla"]["url"], author="CARLA project",
                 licence=reg["sources"]["carla"]["spdx"], format="OpenDRIVE", converter="maps/build.sh; netconvert 1.18.0",
                 patches="parking and bidirectional lanes get the driving speed (lane_speeds.py)", generated_sha256=sha256(net.read_bytes()))
        rows.append(r)
    return rows


# ---------------------------------------------------------------- NOTICE
def notice(r, reg):
    up = reg["sources"]["commonroad-scenarios"]
    lines = ["CommonRoad scenario %s, converted for metis-worlds" % r["id"], "", "SPDX-License-Identifier: %s" % r["licence"], up["copyright"],
             "Authors: %s" % r["author"], "Data source, as the file states it: %s" % (r["data_source"] or "none stated")]
    for d in data_behind(r["data_source"], reg):
        lines.append("Underlying data: %s. Terms: %s (%s)." % (d["credit"], d["terms"], d["from"]))
    lines += ["", "Original: %s" % r["path"], "Repository: %s, commit %s" % (r["repository"], r["commit"]), "SHA-256: %s" % r["sha256"],
              "", "Changes: converted to a SUMO net, cr.json and one file per moving obstacle (%s)." % r["converter"],
              "Not kept: %s." % (r["conversion_loses"] or "nothing known")]
    if r["patches"]:
        lines.append("Changed by metis-worlds in the card: %s" % r["patches"])
    lines += ["", "The licence text of the repository:", "", ""]
    return "\n".join(lines) + (CATALOG / up["text"]).read_text()


# ---------------------------------------------------------------- check
def check():
    reg, bad = sources(), []
    rows, have = table(), cards()
    by_card = {r["card"]: r for r in rows if r["card"]}
    if len(by_card) != sum(1 for r in rows if r["card"]):
        bad.append("a card has two rows")
    for s, up in reg["sources"].items():
        if up.get("text") and sha256((CATALOG / up["text"]).read_bytes()) != up["sha256"]:
            bad.append("%s: the licence text was changed" % s)
    known = {up["spdx"] for up in reg["sources"].values()}
    for path in have:
        if path not in by_card:
            bad.append("%s: no row in inventory.csv (scenario_origin.py inventory --root DIR)" % path)
    for r in rows:
        path, name = r["card"], r["card"] or r["id"]
        if r["source"] != "ours":
            for k in ("repository", "path", "commit", "author"):
                if not r[k] and r["id"] not in reg["gaps"]:
                    bad.append("%s: no %s" % (name, k))
            if not HEX.fullmatch(r["sha256"]) and r["id"] not in reg["gaps"]:
                bad.append("%s: no hash of the original" % name)
        if not r["licence"] or (path and r["licence"] not in known):
            bad.append("%s: licence %r is not one of sources.json" % (name, r["licence"]))
        if path.startswith("maps/"):
            if not (ROAD / path).is_file() or sha256((ROAD / path).read_bytes()) != r["generated_sha256"]:
                bad.append("%s: not the net of the inventory" % name)
            continue
        if not path:
            continue
        if path not in have:
            bad.append("%s: a row without a card" % name)
            continue
        c, d = have[path], CATALOG / path[:-len(".yaml")]
        if (r["sumo"], r["exerciser"]) != (status(c, "sumo"), status(c, "exerciser")) or r["sets"].split()[0] != c.get("set", "working"):
            bad.append("%s: the verdict or the set moved, the inventory did not (scenario_origin.py inventory)" % name)
        if r["source"] == "ours":
            if c["source"]["suite"] != "ours":
                bad.append("%s: not ours" % name)
            continue
        if path.startswith("ours/"):
            bad.append("%s: ours/ holds only our own scenarios" % name)
        if r["source"].startswith("CommonRoad"):
            if json.loads((d / "cr.json").read_text())["sha256"] != r["sha256"]:
                bad.append("%s: cr.json is from another original" % name)
            if c["source"]["code"].split("/", 1)[1] != r["path"] or r["commit"] not in c["source"]["pin"]:
                bad.append("%s: the card names another source" % name)
            if not r["hash_seed"].isdigit():
                bad.append("%s: no hash_seed: the conversion cannot be repeated" % name)
            if generated(d) != r["generated_sha256"]:
                bad.append("%s: the generated files were changed by hand" % name)
            patch = CATALOG / (path[:-len(".yaml")] + ".patch")
            if patch.is_file() and not re.match(r"Reason: \S", patch.read_text()):
                bad.append("%s: the patch does not begin with its reason" % patch.name)
            if patch.is_file() != (patch.name in r["patches"]):
                bad.append("%s: the inventory and the patch file disagree" % name)
            if not (d / "NOTICE").is_file() or (d / "NOTICE").read_text() != notice(r, reg):
                bad.append("%s: NOTICE is missing or not the inventory's" % name)
    for sub in sorted(p for p in CATALOG.iterdir() if p.is_dir() and p.name not in ("commonroad", "licenses")):
        n = sub / "NOTICE"
        if not n.is_file() or "SPDX-License-Identifier:" not in n.read_text():
            bad.append("%s: no NOTICE with an SPDX id" % sub.name)
    for b in bad:
        print(b)
    print("%d scenarios, %d cards, %d faults; known gaps: %s" % (len(rows), len(have), len(bad), ", ".join(sorted(reg["gaps"]))))
    return 1 if bad else 0


# ---------------------------------------------------------------- rebuild
def convert(cache, root, python):
    """Each original converted with its stored hash seed."""
    failed = 0
    for r in table():
        if r["card"].startswith("commonroad/"):
            src = Path(root) / "scenarios" / r["path"]
            env = dict(os.environ, PYTHONHASHSEED=r["hash_seed"])
            p = subprocess.run([python, str(ROAD / "tools" / "cr_convert.py"), str(src), "--root", root, "--cache", cache, "--force"],
                               env=env, capture_output=True, text=True)
            if p.returncode:
                failed += 1
                print("%s: %s" % (r["id"], p.stderr.strip().splitlines()[-1:]))
    print("converted into %s, %d failed" % (cache, failed))
    return 1 if failed else 0


MEASURED = ("set", "verdict", "exercises")          # from runs and the harvest, not from the original: taken from the present card


def rebuilt(sid, cache, out):
    """The card and directory the importer makes today from the conversion in CACHE, with the present card's measured fields."""
    import yaml
    sys.path.insert(0, str(ROAD / "tools"))
    import cr_import as I
    now = yaml.safe_load((CATALOG / "commonroad" / (sid + ".yaml")).read_text())
    path = I.card(sid, cache, out, force=True)
    new = yaml.safe_load(path.read_text())
    m = re.search(r"mechanism \w+ \(([^)]*)\)", now.get("exercises", ""))
    if m and m.group(1) in I.TAG_FROM_MECHANISM:
        new["tags"] = sorted((set(new["tags"]) | {I.TAG_FROM_MECHANISM[m.group(1)]}) & I.VOCAB)
    for k in MEASURED:
        if k in now:
            new[k] = now[k]
    keys = ["card", "set"] + [k for k in new if k not in ("card", "set")]
    path.write_text(yaml.safe_dump({k: new[k] for k in keys if k in new}, sort_keys=False, allow_unicode=True, width=140))
    return path


def rebuild(cache, ids, write_patches=False):
    base, differ = CATALOG / "commonroad", []
    ids = ids or sorted(p.stem for p in base.glob("*.yaml"))
    with tempfile.TemporaryDirectory() as tmp:
        for sid in ids:
            path, d, why = rebuilt(sid, cache, tmp), base / sid, []
            patch = base / (sid + ".patch")
            if write_patches:
                p = subprocess.run(["diff", "-u", "--label", "a/%s.yaml" % sid, "--label", "b/%s.yaml" % sid, str(path), str(base / (sid + ".yaml"))],
                                   capture_output=True, text=True)
                if p.stdout:
                    kept = patch.read_text().partition("--- a/")[0] if patch.is_file() else "Reason: \n\n"
                    patch.write_text(kept + p.stdout)
            if patch.is_file():
                subprocess.run(["patch", "-s", str(path), str(patch)], check=False)
            if path.read_bytes() != (base / (sid + ".yaml")).read_bytes():
                why.append("card")
            new = Path(tmp) / sid
            names = {str(p.relative_to(x)) for x in (new, d) for p in x.rglob("*") if p.is_file()} - {"NOTICE"}
            why += [n for n in sorted(names) if not ((new / n).is_file() and (d / n).is_file() and (new / n).read_bytes() == (d / n).read_bytes())]
            if why:
                differ.append(sid)
                print("%s: %s" % (sid, ", ".join(why[:6])))
    print("%d scenarios rebuilt, %d identical, %d differ" % (len(ids), len(ids) - len(differ), len(differ)))
    gaps = sources()["gaps"]
    print("not listed as a known gap: %s" % (", ".join(s for s in differ if s not in gaps) or "none"))
    return 1 if [s for s in differ if s not in gaps] else 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    sub.add_parser("check")
    for n in ("inventory", "notice"):
        q = sub.add_parser(n)
        q.add_argument("--root")
        q.add_argument("--runner", help="a git clone of scenario_runner")
        q.add_argument("--towns", help="a directory of CARLA's TownXX.xodr")
    v = sub.add_parser("convert")
    v.add_argument("cache")
    v.add_argument("--root", required=True)
    v.add_argument("--python", default=str(ROAD / ".venv-cr" / "bin" / "python"))
    r = sub.add_parser("rebuild")
    r.add_argument("cache")
    r.add_argument("ids", nargs="*")
    r.add_argument("--write-patches", action="store_true", help="store the present card's difference as ID.patch; then add its reason")
    a = ap.parse_args(argv)
    if a.cmd == "check":
        return check()
    if a.cmd == "rebuild":
        return rebuild(a.cache, a.ids, a.write_patches)
    if a.cmd == "convert":
        return convert(a.cache, a.root, a.python)
    rows = build(a.root, a.runner, a.towns)
    if a.cmd == "notice":
        reg = sources()
        for row in rows:
            if row["card"].startswith("commonroad/"):
                (CATALOG / row["card"][:-len(".yaml")] / "NOTICE").write_text(notice(row, reg))
    with TABLE.open("w", newline="") as f:
        w = csv.DictWriter(f, FIELDS, lineterminator="\n")
        w.writeheader()
        w.writerows(rows)
    print("%d rows in %s" % (len(rows), TABLE.relative_to(ROAD.parent)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
