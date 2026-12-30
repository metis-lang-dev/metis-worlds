"""scenario_origin.py: the committed catalog passes, and each kind of fault is refused. No dataset and no SUMO needed."""
import csv
import hashlib
import shutil
import sys
from pathlib import Path

import pytest

ROAD = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROAD / "tools"))
import cr_convert  # noqa: E402
import scenario_fetch  # noqa: E402
import scenario_origin as O  # noqa: E402

CR, SR = "ZAM_Tjunction-1_310_T-1", "Accident"


@pytest.fixture
def small(tmp_path, monkeypatch):
    """A catalog of one CommonRoad card and one ScenarioRunner card, with their rows."""
    cat = tmp_path / "catalog"
    (cat / "commonroad").mkdir(parents=True)
    (cat / "scenario-runner").mkdir()
    for f in ("sources.json", "licenses", "commonroad/%s" % CR):
        (shutil.copytree if (O.CATALOG / f).is_dir() else shutil.copy)(O.CATALOG / f, cat / f)
    for f in ("commonroad/%s.yaml" % CR, "commonroad/%s.patch" % CR, "scenario-runner/%s.yaml" % SR, "scenario-runner/NOTICE"):
        shutil.copy(O.CATALOG / f, cat / f)
    rows = [r for r in O.table() if r["id"] in (CR, SR)]
    monkeypatch.setattr(O, "CATALOG", cat)
    monkeypatch.setattr(O, "TABLE", cat / "inventory.csv")

    def write(**change):
        with O.TABLE.open("w", newline="") as f:
            w = csv.DictWriter(f, O.FIELDS)
            w.writeheader()
            w.writerows([dict(r, **change) if r["id"] == CR else r for r in rows])
    write()
    return cat, write


def test_the_committed_catalog_passes():
    assert O.check() == 0


def test_a_small_catalog_passes(small):
    assert O.check() == 0


@pytest.mark.parametrize("field", ["sha256", "licence", "repository", "commit", "path", "author", "hash_seed"])
def test_a_row_without_origin_licence_or_hash_is_refused(small, field):
    small[1](**{field: ""})
    assert O.check() == 1


def test_a_card_without_a_row_is_refused(small, capsys):
    shutil.copy(small[0] / "scenario-runner" / (SR + ".yaml"), small[0] / "scenario-runner" / "New.yaml")
    assert O.check() == 1 and "New.yaml: no row" in capsys.readouterr().out


def test_a_hand_edit_of_a_generated_file_is_refused(small, capsys):
    net = next((small[0] / "commonroad" / CR).glob("*.net.xml"))
    net.write_text(net.read_text().replace("speed=", "speed= ", 1))
    assert O.check() == 1 and "changed by hand" in capsys.readouterr().out


def test_a_missing_notice_is_refused(small):
    (small[0] / "commonroad" / CR / "NOTICE").unlink()
    assert O.check() == 1


def test_a_changed_licence_text_is_refused(small):
    f = small[0] / "licenses" / "commonroad-scenarios.txt"
    f.write_text(f.read_text() + "x")
    assert O.check() == 1


def test_fetch_takes_only_the_file_with_the_hash(tmp_path):
    (tmp_path / "A.xml").write_text("other version")
    row = {"id": "A", "path": "x/A.xml", "sha256": hashlib.sha256(b"original").hexdigest(), "url": ""}
    assert scenario_fetch.original(row, [tmp_path]) is None
    (tmp_path / "x").mkdir()
    (tmp_path / "x" / "A.xml").write_text("original")
    assert scenario_fetch.original(row, [tmp_path]) == b"original"


def test_the_header_loses_its_date_and_paths_only(tmp_path):
    f = tmp_path / "n.net.xml"
    f.write_text('<?xml version="1.0"?>\n\n<!-- generated on 2026 by X\n<a value="/home/x"/>\n-->\n\n<net><!-- kept --></net>\n')
    cr_convert.plain_header(f)
    assert f.read_text() == '<?xml version="1.0"?>\n\n<net><!-- kept --></net>\n'
    assert cr_convert.source_path("/r/scenarios/a.xml", "/r") == "scenarios/a.xml"
