import json

import httpx
import pytest

from ai import dev
from ai.designer import Core, purpose, scale, tastes
from ai.geometry import problems
from ai.index import Index, Unavailable
from ai.ingest import prepare
from ai.schemas import Intent
from ai.service import recommend

from .conftest import FIXTURES, KNOWLEDGE, HashEncoder, MockProvider, extracted, need, request
from .test_service import placed

ROWS = [("sofa", "S1", "Диван прямой бежевый", 200, 90, 85, 200000), ("sofa", "S2", "Диван прямой черный", 200, 90, 85, 150000),
        ("coffee_table", "T1", "Журнальный столик", 100, 60, 45, 50000)]


@pytest.fixture
def store(tmp_path):
    """A small mebel_kz snapshot: the designer knows only this store."""
    file = tmp_path / "mebel.json"
    file.write_text(json.dumps([
        dict(store="mebel_kz", external_id=key, category=category, name=name, width_cm=w, depth_cm=d, height_cm=h,
             price_kzt=price, url=f"https://mebel.kz/product/{key.lower()}", scraped_at="2026-10-23T17:11:41+00:00")
        for category, key, name, w, d, h, price in ROWS]), encoding="utf8")
    index = Index(tmp_path / "aula.sqlite", HashEncoder())
    for source, path in (("mebel_kz", file), ("design", KNOWLEDGE), ("simmc", FIXTURES / "simmc_furniture.json")):
        docs, report = prepare(source, path, 100)
        assert docs, report
        index.replace(source, docs)
    return index


def item(key="S1", x=2.0, z=.45, rotation=0, **changes):
    category, _, _, w, d, h, _ = next(r for r in ROWS if r[1] == key)
    return dict(product_id=f"mebel_kz:{key}", category=category, x=x, z=z, rotation=rotation, width=w / 100, depth=d / 100,
                height=h / 100, reasons=[f"{category} stands against back wall."], **changes)


GOOD = [item(), item("T1", z=1.7)]


class Scripted:
    def __init__(self, *designs, error=None):
        self.answer, self.error, self.bodies = [{"items": d} for d in designs], error, []

    def available(self):
        return self.error is None

    def designs(self, body):
        self.bodies.append(body)
        if self.error:
            raise self.error
        return {"designs": self.answer, "problems": []}


def run(store, settings, designer, query="a cosy living room", intent=None, **changes):
    cfg = settings.model_copy(update={"source": "mebel_kz"})
    return recommend(request(query, **changes), store, MockProvider(intent or extracted(missing=["category"])), cfg, designer)


def test_a_named_room_is_furnished_as_a_checked_set(store, settings):
    designer = Scripted(GOOD)
    res = run(store, settings, designer, "a cosy living room, 800 000 tenge", budget=1_000_000)
    assert res.status == "validated_set" and res.question is None
    assert [r.product.id for r in res.results] == ["mebel_kz:S1", "mebel_kz:T1"]
    assert not problems(request().room, [], placed(res.results))
    assert res.results[0].placement.relationships == ["sofa stands against back wall."]
    body = designer.bodies[0]
    assert body["purpose"] == "living_room" and body["budget_kzt"] == 800000
    assert set(body["taste"]) == {"mebel_kz:S1", "mebel_kz:S2", "mebel_kz:T1"}
    assert all(0 <= v <= 1 for v in body["taste"].values())


@pytest.mark.parametrize("query", ["a cosy living room with a rug", "гостиная с ковром до 800 000 тенге"])
def test_a_rug_in_the_sentence_does_not_stop_the_design(store, settings, query):
    res = run(store, settings, Scripted(GOOD), query, budget=1_000_000)
    assert res.status == "validated_set" and res.question is None
    assert any("not in the catalogue yet" in w for w in res.warnings)


def test_a_whole_room_leaves_out_what_the_shopper_does_not_want(store, settings):
    designer = Scripted(GOOD)
    assert run(store, settings, designer, "a living room, nothing black").status == "validated_set"
    assert set(designer.bodies[0]["taste"]) == {"mebel_kz:S1", "mebel_kz:T1"}  # the black sofa is not offered


@pytest.mark.parametrize("bad", [
    [item(x=.2)],                          # outside the room
    [item(), item("T1", z=.6)],            # overlap
    [{**item(), "product_id": "mebel_kz:S9"}],  # unknown product
    [{**item(), "width": 1.5}],            # another size than the listing
    [{**item(), "rotation": 45}],
])
def test_a_design_that_fails_a_check_is_skipped_whole(store, settings, bad):
    assert [r.product.id for r in run(store, settings, Scripted(bad, GOOD)).results] == ["mebel_kz:S1", "mebel_kz:T1"]
    assert run(store, settings, Scripted(bad)).status == "empty"


def test_a_design_over_the_budget_is_refused(store, settings):
    assert run(store, settings, Scripted(GOOD), budget=210000).status == "empty"


def test_without_the_designer_the_question_remains(store, settings):
    res = run(store, settings, Scripted(error=Unavailable("The room designer is not running.")))
    assert res.status == "clarify" and "Which furniture" in res.question
    assert res.warnings == ["The room designer is not running."]


def test_a_small_bedroom_is_tried_for_one_person(store, settings):
    designer = Scripted()
    assert run(store, settings, designer, "спальня").status == "empty"
    assert [b["occupants"] for b in designer.bodies] == [2, 1]


@pytest.mark.parametrize("query,room_type,expected", [
    ("cosy living room", None, "living_room"), ("уютная гостиная до 800 000 тенге", None, "living_room"),
    ("обставь спальню", None, "bedroom"), ("қонақ бөлме", None, "living_room"), ("home office", None, "office"),
    ("рабочий кабинет", None, "office"), ("something nice", "living room", "living_room"), ("something nice", None, None),
    ("kids bedroom", None, None), ("кухня-гостиная", "living room", None), ("living room and bedroom", None, None),
])
def test_the_room_is_read_from_the_words(query, room_type, expected):
    assert purpose(request(query), Intent(**extracted(room_type=room_type), language="en")) == expected


@pytest.mark.parametrize("changes", [dict(category="Sofas"), dict(intent=extracted(spatial=["by the window"]))])
def test_filters_and_positions_still_ask(store, settings, changes):
    designer = Scripted(GOOD)
    assert run(store, settings, designer, **changes).status == "clarify" and not designer.bodies


@pytest.mark.parametrize("query,intent", [
    ("уютная гостиная до 800 000 тенге", extracted(needs=[need("sofa"), need("coffee_table")])),
    ("living room for watching TV", extracted(spatial=["near TV"])),
])
def test_pieces_and_positions_the_user_never_wrote_do_not_stop_the_design(store, settings, query, intent):
    designer = Scripted(GOOD)
    res = run(store, settings, designer, query, intent=intent)
    assert res.status == "validated_set" and len(designer.bodies) == 1
    assert not res.intent.needs and not res.intent.spatial


@pytest.mark.parametrize("query,intent", [
    ("диван в гостиную", extracted(needs=[need("sofa")])),
    ("a couch for the living room", extracted(needs=[need("sofa")])),
    ("living room, TV on the left wall", extracted(spatial=["TV on the left wall"])),
])
def test_written_pieces_and_positions_are_kept(store, settings, query, intent):
    designer = Scripted(GOOD)
    res = run(store, settings, designer, query, intent=intent)
    assert not designer.bodies
    assert [n.category for n in res.intent.needs] == [n["category"] for n in intent["needs"]]
    assert res.intent.spatial == intent["spatial"]


def test_a_failed_go_build_is_reported(monkeypatch, settings, capsys):
    monkeypatch.setattr(dev.shutil, "which", lambda name: name)
    monkeypatch.setattr(dev.subprocess, "run", lambda *a, **k: dev.subprocess.CompletedProcess(a, 1))
    assert dev.build_core(settings) is None
    assert "did not compile" in capsys.readouterr().out


def test_a_mood_read_as_a_constraint_does_not_stop_the_design(store, settings):
    res = run(store, settings, Scripted(GOOD), intent=extracted(constraints=["cosy"]))
    assert res.status == "validated_set" and any("constraints manually" in w for w in res.warnings)


def test_taste_prefers_the_words_of_the_request(store):
    scores = scale(tastes(request("черный диван гостиная"), store, 10**6, 100))
    assert scores["mebel_kz:S2"] == 1 and scores["mebel_kz:S1"] == 0


def test_core_reports_a_stopped_service(monkeypatch):
    def refuse(*args, **kwargs):
        raise httpx.ConnectError("refused")
    monkeypatch.setattr(httpx, "get", refuse)
    monkeypatch.setattr(httpx, "post", refuse)
    assert Core("http://127.0.0.1:1").available() is False
    with pytest.raises(Unavailable, match="room designer"):
        Core("http://127.0.0.1:1").designs({})
