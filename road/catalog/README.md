# road/catalog: the scenario catalog (the card: road/docs/SCENARIO-CARD.md)

| path | what | edited by hand? |
|---|---|---|
| `inventory.csv` | one row per scenario: origin, hash, authors, licence, what the conversion loses, patches, sets, verdicts | no, `scenario_origin.py inventory` |
| `sources.json`, `licenses/` | the upstream sources, the exact licence texts, the data behind the scenarios, the known gaps | yes |
| `commonroad/<id>/` | generated from the original: net, `cr.json`, obstacles, NOTICE | no |
| `commonroad/<id>.yaml` | the card: generated, plus the measured verdict and set | only through a patch |
| `commonroad/<id>.patch` | our change to a generated card, its reason in the first lines | yes |
| `scenario-runner/` | cards written by hand from CARLA ScenarioRunner's code; each change to the source is a `patches` entry | yes |
| `ours/` | our own scenarios, nothing else | yes |

An original is never edited and not stored here. Its hash, repository, commit and path are in the inventory. The planner's lists `baseline-100.csv` and
`subset-25.csv` (`road/planner/sets/`) name originals the same way; `road/tools/scenario_fetch.py LIST --out DIR` fetches them.

    road/tools/scenario_origin.py check                       # CI
    road/tools/scenario_origin.py inventory                   # after a verdict, a set or a patch changed
    road/tools/scenario_origin.py inventory --root DIR        # after a new card; then `notice`
    road/tools/scenario_origin.py convert CACHE --root DIR    # the originals converted again
    road/tools/scenario_origin.py rebuild CACHE               # is the catalog what they give?

The runner: `road/tools/scenario_run.py` (run / check / verdict / batch / index).

    road/tools/scenario_run.py check road/catalog      # every card against its verdict; exit 1 on a move
    road/tools/scenario_run.py verdict road/catalog/commonroad/X.yaml  # measure and write the card's verdict (since: worlds, catalog)

The first three CommonRoad cards are hand-made from the harvest's clusters (george, step 2): the run-end rule
(ZAM_Tjunction-1_310_T-1, pass), the interactive traffic SUMO drives (DEU_Frankfurt-74_11_I-1, fail: a contact), a start
inside a junction (USA_Lanker-1_2_I-1-1, world: the initial state is in contact).

## The CommonRoad set (2026-11-06)

192 cards under `commonroad/`: george's three hand-made ones and 189 imported by `road/tools/cr_import.py` from the FINAL harvest round (worlds 13b7dac / catalog ef793dc, panzer): one card per mechanism cluster of the triage plus a stratified sample over country and map type; stored net, trajectories and NOTICE per card; SUMO verdicts as measured (73 pass, 57 soft, 15 fail, 47 world); `set: regression` 73, `working` 116 (SCENARIO-CARD.md §6c). The exerciser cannot play a stored net: these cards run in the nightly only.
