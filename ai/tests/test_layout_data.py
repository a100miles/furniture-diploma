"""ProcTHOR fetch, spacing statistics and the solver prior. No network."""
import gzip
import hashlib
import json
import math

import pytest

from ai import layout_stats
from ai.fetch_procthor import blob, fetch, pointer
from ai.geometry import anchor, as_placed, place
from ai.schemas import Product, Room

from .conftest import write_procthor


class Reply:
    def __init__(self, content: bytes):
        self.content = content
        self.text = content.decode("utf8", "replace")

    def raise_for_status(self):
        pass

    def json(self):
        return json.loads(self.content)


class Client:
    """Serves the URLs fetch_procthor asks for from memory and counts downloads."""

    def __init__(self, files: dict[str, bytes], tamper: str | None = None):
        self.files, self.tamper, self.downloads = files, tamper, []

    def get(self, url):
        name = url.rsplit("/", 1)[-1].split("?")[0]
        if "api.github.com" in url:
            return Reply(json.dumps({"sha": blob(self.files[name])}).encode())
        if "raw.githubusercontent.com" in url and name.endswith(".gz"):
            data = self.files[name]
            return Reply(f"version https://git-lfs.github.com/spec/v1\noid sha256:"
                         f"{hashlib.sha256(data).hexdigest()}\nsize {len(data)}\n".encode())
        self.downloads.append(name)
        data = self.files[name]
        return Reply(data[:-1] + b"x" if name == self.tamper else data)


def files():
    return {f"{s}.jsonl.gz": gzip.compress(f"{{\"split\": \"{s}\"}}\n".encode()) for s in ("train", "val", "test")} | {
        "asset-database.json": b'{"Sofa": []}'}


def test_pointer_and_blob_hashes():
    assert pointer("version https://git-lfs.github.com/spec/v1\noid sha256:abc\nsize 12\n") == ("abc", 12)
    with pytest.raises(ValueError):
        pointer("not a pointer")
    assert blob(b"hello\n") == "ce013625030ba8dba906f756967f9e9ca394464a"  # git hash-object


def test_fetch_verifies_and_keeps_existing_files(tmp_path):
    client = Client(files())
    report = fetch(client, tmp_path)
    assert sorted(client.downloads) == ["asset-database.json", "test.jsonl.gz", "train.jsonl.gz", "val.jsonl.gz"]
    assert json.loads((tmp_path / "SOURCE.json").read_text())["license"].startswith("Apache-2.0")
    again = Client(files())
    fetch(again, tmp_path)
    assert again.downloads == [] and report["files"]["val.jsonl.gz"]["status"] == "fetched"


def test_fetch_rejects_tampered_files(tmp_path):
    with pytest.raises(ValueError):
        fetch(Client(files(), tamper="val.jsonl.gz"), tmp_path / "a")
    with pytest.raises(ValueError):
        fetch(Client(files(), tamper="asset-database.json"), tmp_path / "b")
    assert not (tmp_path / "a" / "val.jsonl.gz").exists()


def test_measures_follow_object_facing():
    objects = [dict(kind=k, position=[x, .4, z], angle_rad=a, half=list(h))
               for k, x, z, a, h in [("sofa", 0, 0, 0, (1, .4, .45)), ("coffee_table", 0, 1.2, 0, (.5, .2, .3)),
                                     ("tv_stand", 0, 3, math.pi, (.8, .25, .2)), ("armchair", 1.5, 1.2, 0, (.4, .4, .4)),
                                     ("bed", 5, 0, math.pi / 2, (.9, .5, 1)), ("nightstand", 4.2, -1.15, 0, (.25, .3, .2))]]
    found = layout_stats.measure(objects)
    assert found["coffee_table_gap"] == [pytest.approx(1.2 - .45 - .3)]
    assert found["tv_sofa_distance"] == [pytest.approx(3.0)]
    assert found["armchair_table_distance"] == [pytest.approx(1.5)]
    # Bed turned 90°: its right axis is -z, its half width .9 lies along z; nightstand depth .2 along z.
    assert found["nightstand_bed_gap"] == [pytest.approx(1.15 - .9 - .2)]
    # A sofa turned away has no table in front of it.
    objects[0]["angle_rad"] = math.pi
    assert layout_stats.measure(objects)["coffee_table_gap"] == []


def test_build_detects_angle_convention_and_load_filters(tmp_path):
    report = layout_stats.build(write_procthor(tmp_path / "procthor", houses=40))
    assert report["angle_sign"] == 1 and report["sofa_tv_facing_share"] == 1.0
    assert report["rooms"] == {"Bedroom": 40, "LivingRoom": 40}
    m = report["measures"]
    assert m["coffee_table_gap"]["n"] == 40 and m["coffee_table_gap"]["median"] == pytest.approx(.2)
    assert m["tv_sofa_distance"]["median"] == pytest.approx(3.0)
    assert m["nightstand_bed_gap"]["median"] == pytest.approx(.1)
    path = tmp_path / "stats.json"
    path.write_text(json.dumps(report), encoding="utf8")
    loaded = layout_stats.load(path)
    assert set(loaded) == {"coffee_table_gap", "tv_sofa_distance", "nightstand_bed_gap"}  # no armchairs
    report["measures"]["coffee_table_gap"]["n"] = 5
    report["measures"]["nightstand_bed_gap"]["median"] = -.05
    path.write_text(json.dumps(report), encoding="utf8")
    loaded = layout_stats.load(path)
    assert "coffee_table_gap" not in loaded and loaded["nightstand_bed_gap"]["target"] == 0
    assert layout_stats.load(tmp_path / "missing.json") == {}


def test_committed_statistics_keep_provenance():
    data = json.loads(layout_stats.PATH.read_text(encoding="utf8"))
    assert data["revision"] and "Apache-2.0" in data["license"] and sum(data["rooms"].values()) > 30000
    # Coffee tables and armchairs are rare in ProcTHOR: those measures keep the prototype constants.
    assert set(layout_stats.load()) == {"tv_sofa_distance", "nightstand_bed_gap"}


ROOM = Room(width=5, length=4, height=2.7)


def product(category, width, depth, height, key):
    return Product(id=f"market_kz:{key}", source="market_kz", external_id=key, category=category, name=key,
                   price_kzt=1000, width=width, depth=depth, height=height, url=f"https://market.kz/test/{key}",
                   collected_at="2026-12-01T10:00:00Z")


def gap(stats):
    sofa_product, table_product = product("sofa", 2.0, .9, .85, "S"), product("coffee_table", 1.0, .6, .45, "T")
    sofa = as_placed(sofa_product, place(ROOM, sofa_product, [], [], stats))
    table = place(ROOM, table_product, [anchor(sofa)], [], stats)
    along = abs(table.z - sofa.z) if sofa.rotation in (0, 180) else abs(table.x - sofa.x)
    return along - .45 - .3, table


def test_spacing_prior_moves_the_table_to_the_observed_gap():
    stats = {"coffee_table_gap": dict(n=100, median=.25, target=.25, p25=.15, p75=.35)}
    prototype, _ = gap({})
    observed, table = gap(stats)
    assert prototype == pytest.approx(.45, abs=.06)
    assert observed == pytest.approx(.25, abs=.06)
    assert "ProcTHOR: median 0.25 m" in table.relationships[0] and "100 pairs" in table.relationships[0]
    assert table.validation == "validated"


def test_prior_is_zero_when_the_data_agrees_with_the_prototype():
    """The prior swaps constants only: equal targets give exactly the prototype layout."""
    from ai.geometry import PRIORS
    same = {m: dict(n=100, median=c, target=c, p25=c, p75=c) for m, _, _, c in PRIORS.values()}
    pieces = [product("sofa", 2.2, .95, .85, "1"), product("coffee_table", 1.1, .6, .45, "2"),
              product("armchair", .8, .8, .85, "3"), product("tv_stand", 1.6, .4, .5, "4"),
              product("bed", 1.6, 2.0, .9, "5"), product("nightstand", .45, .4, .5, "6")]
    def layout(stats):
        placed = []
        for piece in pieces:
            spot = place(Room(width=7, length=6, height=2.7), piece, [anchor(p) for p in placed], [], stats)
            placed.append(as_placed(piece, spot))
        return [(p.x, p.z, p.rotation) for p in placed]
    assert layout(same) == layout({})
