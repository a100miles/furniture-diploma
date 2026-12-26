"""ProcTHOR fetch and spacing statistics. No network."""
import gzip
import hashlib
import json
import math

import pytest

from ai import layout_stats
from ai.fetch_procthor import blob, fetch, pointer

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


def test_build_reads_designers_rooms(tmp_path):
    def piece(category, x, z, rotation, w, d):
        return dict(category=category, x=x, z=z, rotation=rotation, width=w, depth=d, height=.5)
    row = dict(kind="living room", pieces=[piece("sofa", 2, .45, 0, 2, .9), piece("coffee_table", 2, 1.5, 0, 1, .6),
                                           piece("tv_stand", 2, 3.2, 180, 1.6, .4)])
    path = tmp_path / "train.jsonl"
    path.write_text((json.dumps(row) + "\n") * 5, encoding="utf8")
    report = layout_stats.build(path)
    assert report["angle_sign"] == 1 and report["split"] == "train" and report["rooms"] == {"living room": 5}
    assert report["measures"]["coffee_table_gap"]["median"] == pytest.approx(.3)
    assert report["measures"]["tv_sofa_distance"]["median"] == pytest.approx(2.75)


def test_committed_statistics_keep_provenance():
    data = json.loads(layout_stats.PATH.read_text(encoding="utf8"))
    assert data["revision"] and "CC BY-NC 4.0" in data["license"] and data["split"] == "train"
    # Designers' rooms have what ProcTHOR lacks: enough coffee tables and armchairs.
    assert all(m["n"] > 1000 for m in data["measures"].values())
