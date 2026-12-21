"""InstructScene fetch, pattern aggregation, spacing statistics and the solver prior. No network."""
import io
import json
import math
import zipfile
from pathlib import Path

import numpy as np
import pytest

from ai import layout_stats
from ai.datasets import instruct_corpus
from ai.fetch_instructscene import extract, fetch, target
from ai.geometry import anchor, as_placed, place
from ai.ingest import prepare
from ai.schemas import Product, Room

LABELS = ["armchair", "coffee_table", "multi_seat_sofa", "tv_stand", "double_bed", "nightstand", "pendant_lamp"]
INDEX = {name: i for i, name in enumerate(LABELS)}


def boxes(objects, room="livingroom"):
    """npz bytes for objects given as (label, x, z, angle, (half_x, half_y, half_z))."""
    buffer = io.BytesIO()
    np.savez(buffer, scene_uid=np.array("scene"), scene_type=np.array(room),
             class_labels=np.eye(len(LABELS))[[INDEX[o[0]] for o in objects]],
             jids=np.array([f"jid-{i}" for i in range(len(objects))]),
             translations=np.array([[o[1], .4, o[2]] for o in objects]),
             angles=np.array([[o[3]] for o in objects]), sizes=np.array([o[4] for o in objects]))
    return buffer.getvalue()


def relations(rows):
    buffer = io.BytesIO()
    np.save(buffer, np.array(rows, dtype=np.int64))
    return buffer.getvalue()


LIVING = [("multi_seat_sofa", 0, 0, 0.0, (1.0, .4, .45)), ("coffee_table", 0, 1.2, 0.0, (.5, .2, .3)),
          ("tv_stand", 0, 3.0, math.pi, (.8, .25, .2)), ("pendant_lamp", 0, 1, 0.0, (.2, .2, .2))]
BEDROOM = [("double_bed", 0, 0, 0.0, (.9, .5, 1.0)), ("nightstand", 1.15, -.8, 0.0, (.25, .3, .2))]


def write_corpus(root: Path, scenes=10):
    for room, objects, rels in (("livingroom", LIVING, [[1, 2, 0], [3, 6, 0], [0, 0, 3]]),
                                ("bedroom", BEDROOM, [[1, 6, 0]])):
        (root / room).mkdir(parents=True, exist_ok=True)
        (root / room / "dataset_stats.txt").write_text(json.dumps({"class_labels": LABELS}), encoding="utf8")
        for n in range(scenes):
            folder = root / room / f"scene-{n}"
            folder.mkdir(exist_ok=True)
            (folder / "boxes.npz").write_bytes(boxes(objects, room))
            (folder / "relations.npy").write_bytes(relations(rels))
    return root


class Local:
    """The range interface of fetch_instructscene.Http over bytes in memory."""

    def __init__(self, data: bytes):
        self.data, self.size, self.calls = data, len(data), 0

    def read(self, start, end):
        self.calls += 1
        return self.data[start:end]


def archive():
    buffer = io.BytesIO()
    with zipfile.ZipFile(buffer, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("InstructScene/threed_front_livingroom/dataset_stats.txt", json.dumps({"class_labels": LABELS}))
        for n in range(2):
            base = f"InstructScene/threed_front_livingroom/room-{n}/"
            z.writestr(base + "boxes.npz", boxes(LIVING))
            z.writestr(base + "relations.npy", relations([[1, 2, 0]]))
            z.writestr(base + "models_info.pkl", b"never fetched")
            z.writestr(base + "rendered_scene_256.png", b"x" * 5000)
        z.writestr("InstructScene/threed_front_livingroom/room-9/boxes.npz", boxes(LIVING))  # no relations
        z.writestr("InstructScene/threed_front_bedroom/../../evil/boxes.npz", b"bad")
    return buffer.getvalue()


def test_fetch_takes_only_layout_files_and_resumes(tmp_path):
    source = Local(archive())
    report = fetch(source, tmp_path, ("livingroom",))
    files = sorted(p.relative_to(tmp_path).as_posix() for p in tmp_path.rglob("*") if p.is_file())
    assert files == ["SOURCE.json", "livingroom/dataset_stats.txt", "livingroom/room-0/boxes.npz",
                     "livingroom/room-0/relations.npy", "livingroom/room-1/boxes.npz",
                     "livingroom/room-1/relations.npy"]
    assert report["scenes"] == {"livingroom": 2} and report["fetched"] == 5
    again = fetch(source, tmp_path, ("livingroom",))
    assert again["kept"] == 5 and again["fetched"] == 0
    assert fetch(Local(archive()), tmp_path / "one", ("livingroom",), limit=1)["scenes"] == {"livingroom": 1}


def test_fetch_rejects_corrupt_members_and_unsafe_names(tmp_path):
    data = bytearray(archive())
    info = next(i for i in zipfile.ZipFile(io.BytesIO(bytes(data))).infolist() if i.filename.endswith("boxes.npz"))
    payload = info.header_offset + 30 + len(info.filename) + 20
    data[payload] ^= 0xFF
    with pytest.raises(Exception):
        extract(Local(bytes(data)), info)
    for name in ("InstructScene/threed_front_bedroom/../../evil/boxes.npz", "/etc/boxes.npz",
                 "InstructScene/threed_front_bedroom/a/models_info.pkl"):
        with pytest.raises(ValueError):
            target(tmp_path, name)


def test_corpus_patterns_count_pairs_once_per_scene(tmp_path):
    root = write_corpus(tmp_path, scenes=3)
    rows = list(instruct_corpus(root, minimum=3))
    pairs = {(r["room_type"], tuple(r["pair"])): r for r in rows}
    assert set(pairs) == {("livingroom", ("coffee_table", "sofa")), ("bedroom", ("bed", "nightstand"))}
    sofa = pairs["livingroom", ("coffee_table", "sofa")]
    assert sofa["scenes"] == 3 and sofa["total"] == 3 and sofa["predicates"] == {"in front of": 3}
    assert not list(instruct_corpus(root, minimum=4))  # below the minimum
    docs, report = prepare("instruct", write_corpus(tmp_path / "ten"), 100)
    assert report["accepted"] == 2 and docs[0].metadata["kind"] == "aggregated-derived"
    assert docs[0].text == "bedroom layouts: 10 of 10 InstructScene bedrooms record a spatial relation between a bed and a nightstand."
    assert "in front of" not in docs[1].text  # scene-axis predicates are not presented as facing relations


def test_a_broken_scene_is_rejected_without_dropping_the_rest(tmp_path):
    root = write_corpus(tmp_path, scenes=11)  # 10 readable scenes still meet the minimum
    (root / "livingroom" / "scene-0" / "relations.npy").write_bytes(b"not numpy")
    docs, report = prepare("instruct", root, 100)
    assert report["accepted"] == 2 and sum(report["rejected"].values()) == 1


def test_measures_follow_object_facing():
    objects = [dict(kind=k, position=[x, .4, z], angle_rad=a, half=list(h))
               for k, x, z, a, h in [("sofa", 0, 0, 0, (1, .4, .45)), ("coffee_table", 0, 1.2, 0, (.5, .2, .3)),
                                     ("tv_stand", 0, 3, math.pi, (.8, .25, .2)), ("armchair", 1.5, 1.2, 0, (.4, .4, .4)),
                                     ("bed", 5, 0, math.pi / 2, (.9, .5, 1)), ("nightstand", 5.8, -1.15, 0, (.25, .3, .2))]]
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
    root = write_corpus(tmp_path / "corpus", scenes=40)
    report = layout_stats.build(root)
    assert report["angle_sign"] == 1 and report["table_in_front_share"] == 1.0
    assert report["scenes"] == {"bedroom": 40, "livingroom": 40}
    gap = report["measures"]["coffee_table_gap"]
    assert gap["n"] == 40 and gap["median"] == pytest.approx(1.2 - .45 - .3)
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
    assert data["revision"] and "CC BY-NC-SA" in data["license"] and sum(data["scenes"].values()) > 5000
    assert set(layout_stats.load()) == set(layout_stats.BOUNDS)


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
    assert "InstructScene: median 0.25 m" in table.relationships[0] and "100 pairs" in table.relationships[0]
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
