from pathlib import Path

import pytest
from fastapi.testclient import TestClient

from ai import api
from ai.config import Settings
from ai.index import Unavailable
from ai.ingest import prepare

from .conftest import ROOM, build_index, MockProvider, extracted, need


@pytest.fixture
def client(index, monkeypatch, tmp_path):
    monkeypatch.setattr(api, "settings", Settings(data=tmp_path, source="market_kz"))
    provider = MockProvider(extracted(needs=[need("sofa", colors=["beige"]), need("coffee_table")]))
    api.app.dependency_overrides = {api.get_index: lambda: index, api.get_provider: lambda: provider}
    yield TestClient(api.app)
    api.app.dependency_overrides = {}


def body(**changes):
    return {"query": "beige sofa and a coffee table", "room": ROOM, "budget": 600000, **changes}


def test_health_reports_model_and_index(client):
    data = client.get("/v1/health").json()
    assert data["ready"] and data["model_available"] and data["counts"]["market_kz"] == 9
    assert data["source"] == "market_kz" and data["index_error"] is None


def test_health_survives_a_missing_index_and_model(client):
    def broken():
        raise Unavailable("Cannot load E5. Check model.onnx and tokenizer.json.")

    api.app.dependency_overrides[api.get_index] = broken
    api.app.dependency_overrides[api.get_provider] = lambda: MockProvider(up=False)
    data = client.get("/v1/health").json()
    assert data == {**data, "ready": False, "model_available": False, "counts": {},
                    "index_error": "Cannot load E5. Check model.onnx and tokenizer.json."}
    model = client.get("/v1/health/model").json()
    assert model["available"] is False and "Start the local Qwen server" in model["detail"]


def test_catalogue_search_and_filters(client):
    rows = client.get("/v1/catalog", params={"q": "диван", "category": "sofa", "limit": 2}).json()
    assert len(rows) == 2 and all(r["category"] == "sofa" and r["id"].startswith("market_kz:") for r in rows)
    cheap = client.get("/v1/catalog", params={"q": "furniture", "max_price": 150000}).json()
    assert cheap and all(r["price_kzt"] <= 150000 for r in cheap)
    assert client.get("/v1/catalog", params={"q": "sofa", "max_price": 150000}).json() == []  # no beds instead
    assert client.get("/v1/catalog", params={"q": ""}).status_code == 422
    assert client.get("/v1/catalog", params={"q": "x", "category": "lamp"}).status_code == 422


def found(client, q, **params):
    return [r["id"].partition(":")[2] for r in client.get("/v1/catalog", params={"q": q, **params}).json()]


def test_the_catalogue_search_understands_the_words_without_a_model(client):
    assert found(client, "a couch, but not beige") == ["T-SOFA-2"]
    assert found(client, "диван до 200 тысяч тенге") == ["T-SOFA-2"]
    assert found(client, "серый диван")[0] == "T-SOFA-2" and found(client, "бежевый диван")[0] in ("T-SOFA-1", "T-SOFA-3")
    # Two pieces take turns. A plain "table" is a coffee table or a desk.
    assert [k.split("-")[1] for k in found(client, "диван и столы")][:4] == ["SOFA", "TABLE", "SOFA", "TABLE"]
    # Without a piece the look still counts, and digits alone are only a search text.
    assert found(client, "что-нибудь зелёное")[0] == "T-CHAIR-1"
    assert client.get("/v1/catalog", params={"q": "160"}).status_code == 200
    # Furniture aula does not have brings no lookalike, but it does not spoil the rest of the sentence.
    assert found(client, "Do you sell dining tables?") == found(client, "нужна люстра") == []
    assert found(client, "a grey sofa and a dining table")[0] == "T-SOFA-2" and found(client, "a beige sofa to match my rug")
    assert found(client, "dining tables", category="coffee_table")


def test_the_category_filter_wins_over_the_words(client):
    assert found(client, "a white sofa", category="coffee_table")[0] == "T-TABLE-1"  # the white one


def test_product_lookup_by_stable_id(client):
    row = client.get("/v1/products/market_kz:T-TABLE-1").json()
    assert (row["width"], row["depth"], row["height"], row["price_kzt"]) == (1.0, .6, .45, 45000)
    assert client.get("/v1/products/market_kz:missing").status_code == 404
    assert client.get("/v1/products/shop:1").status_code == 404
    assert client.get("/v1/products/nocolon").status_code == 422


def test_recommendations_contract(client):
    res = client.post("/v1/recommendations", json=body())
    data = res.json()
    assert res.status_code == 200 and data["status"] == "validated_set"
    first = data["results"][0]
    assert set(first) == {"product", "reasons", "placement", "reference"}
    assert first["placement"]["validation"] == "validated" and first["product"]["url"].startswith("https://market.kz/")
    assert data["intent"]["language"] == "en" and data["references"]


@pytest.mark.parametrize("change", [
    {"query": "12345"}, {"query": ""}, {"room": {**ROOM, "width": .5}}, {"budget": 0}, {"budget": 1.5},
    {"style": "baroque"}, {"unexpected": True},
])
def test_invalid_requests_are_rejected(client, change):
    assert client.post("/v1/recommendations", json=body(**change)).status_code == 422


def test_unavailable_model_or_catalogue_is_503(client, monkeypatch, tmp_path):
    api.app.dependency_overrides[api.get_provider] = lambda: MockProvider(fail={"Extracted"})
    res = client.post("/v1/recommendations", json=body())
    assert res.status_code == 503 and "timed out" in res.json()["detail"]
    monkeypatch.setattr(api, "settings", Settings(data=tmp_path, source="mebel_kz"))
    assert client.get("/v1/catalog", params={"q": "sofa"}).status_code == 503


def test_layout_places_known_products_and_reports_unknown(client):
    data = client.post("/v1/layout", json={"room": ROOM, "product_ids": [
        "market_kz:T-TABLE-1", "market_kz:T-SOFA-2", "market_kz:missing"]}).json()
    assert data["status"] == "partial" and data["unplaced"] == ["market_kz:missing"]
    assert [p["item_id"] for p in data["placements"]] == ["market_kz:T-SOFA-2", "market_kz:T-TABLE-1"]
    assert data["placements"][1]["relationships"][0].startswith("in front of sofa")
    full = client.post("/v1/layout", json={"room": ROOM, "product_ids": ["market_kz:T-BED-1"]}).json()
    assert full["status"] == "validated_set"
    huge = client.post("/v1/layout", json={"room": ROOM, "product_ids": ["market_kz:T-SOFA-3"]}).json()
    assert huge["status"] == "empty" and huge["unplaced"] == ["market_kz:T-SOFA-3"]


def test_cors_allows_the_vite_dev_origin(client):
    res = client.options("/v1/recommendations", headers={
        "Origin": "http://localhost:5173", "Access-Control-Request-Method": "POST",
        "Access-Control-Request-Headers": "content-type"})
    assert res.headers["access-control-allow-origin"] == "http://localhost:5173"


def test_layout_arranges_pieces_given_by_size_and_kind(client):
    pieces = [{"id": "uid-table", "category": "coffee_table", "width": 1.1, "depth": .6, "height": .42},
              {"id": "uid-sofa", "category": "sofa", "width": 2.1, "depth": .9, "height": .82},
              {"id": "uid-huge", "category": "wardrobe", "width": 4.9, "depth": 4.9, "height": 2}]
    data = client.post("/v1/layout", json={"room": ROOM, "pieces": pieces}).json()
    assert data["status"] == "partial" and data["unplaced"] == ["uid-huge"]
    assert [p["item_id"] for p in data["placements"]] == ["uid-sofa", "uid-table"]
    assert data["placements"][1]["relationships"][0].startswith("in front of sofa")
    mixed = client.post("/v1/layout", json={"room": ROOM, "pieces": pieces[1:2],
                                            "product_ids": ["market_kz:T-TABLE-1"]}).json()
    assert mixed["status"] == "validated_set" and len(mixed["placements"]) == 2


@pytest.mark.parametrize("body", [{}, {"pieces": []},
                                  {"pieces": [{"id": "a", "category": "sofa", "width": 1, "depth": 1, "height": 1}] * 2},
                                  {"pieces": [{"id": "a", "category": "lamp", "width": 1, "depth": 1, "height": 1}]}])
def test_layout_rejects_empty_duplicate_or_unknown_pieces(client, body):
    assert client.post("/v1/layout", json={"room": ROOM, **body}).status_code == 422


class LayoutProvider:
    def __init__(self, **extra):
        self.extra = extra

    def generate(self, task, data, schema):
        return schema.model_validate(dict(open_center=False, wishes=[
            dict(category="sofa", location="right_wall", relation="none", target=None),
            dict(category="coffee_table", location="any", relation="in_front_of", target="sofa"),
        ], **self.extra))


def test_instruction_prioritizes_the_requested_wall_but_respects_door_and_bounds(client):
    api.app.dependency_overrides[api.get_provider] = lambda: LayoutProvider()
    pieces = [dict(id="table", category="coffee_table", width=1., depth=.55, height=.44),
              dict(id="seat", category="sofa", width=1.8, depth=.8, height=.85)]
    room = dict(width=5., length=5., height=2.7, doors=[dict(wall="right", width=1., offset=2.5)])
    data = client.post("/v1/layout", json=dict(room=room, pieces=pieces,
                       instructions="Sofa on the right with the coffee table in front.")).json()
    assert data["status"] == "validated_set"
    sofa, table = data["placements"]
    assert sofa["item_id"] == "seat" and sofa["rotation"] == 90
    assert sofa["x"] == pytest.approx(4.6)
    assert .9 <= sofa["z"] <= 4.1 and abs(sofa["z"] - 2.5) >= 1.4 - 1e-6
    assert table["x"] < sofa["x"] and abs(table["z"] - sofa["z"]) < .11


def test_plan_checks_model_choices_prices_and_room_size(client):
    api.app.dependency_overrides[api.get_provider] = lambda: LayoutProvider(
        style="loft", choices=["fake", "sofa", "sofa", "large"])
    options = [dict(id="sofa", name="Sample", finish="Oak", price_kzt=150000, styles=["loft"],
                    category="sofa", width=2., depth=.8, height=.8),
               dict(id="large", name="Large", finish="Wood", price_kzt=5000, styles=[],
                    category="bed", width=4.8, depth=4.7, height=.9)]
    data = client.post("/v1/plan", json=dict(room=ROOM, instructions="Loft seating",
                       budget=160000, options=options)).json()
    assert data["style"] == "loft" and data["status"] == "partial"
    assert [p["item_id"] for p in data["placements"]] == ["sofa"]
    assert data["unplaced"] == ["large"] and len(data["warnings"]) == 2


def test_quick_layout_never_calls_qwen_and_unrelated_instructions_do_not_move_items(client):
    body = dict(room=ROOM, pieces=[dict(id="s", category="desk", width=1.25, depth=.6, height=.75)])
    assert client.post("/v1/layout", json=body).json()["status"] == "validated_set"
    api.app.dependency_overrides[api.get_provider] = lambda: LayoutProvider()
    assert client.post("/v1/layout", json={**body, "instructions": "Move the sofa."}).status_code == 422


def test_plan_places_repeated_samples_as_separate_non_overlapping_pieces(client):
    api.app.dependency_overrides[api.get_provider] = lambda: LayoutProvider(style=None, choices=["stand", "stand"])
    options = [dict(id="stand", name="Night", finish="Oak", price_kzt=20000, styles=[],
                    category="nightstand", width=.45, depth=.4, height=.55)]
    data = client.post("/v1/plan", json=dict(room=ROOM, instructions="Two nightstands",
                       budget=50000, options=options)).json()
    assert data["status"] == "validated_set" and [p["item_id"] for p in data["placements"]] == ["stand", "stand"]
    a, b = data["placements"]
    assert (a["x"], a["z"]) != (b["x"], b["z"])


def test_store_selection_applies_to_browse_and_ai_search(client, tmp_path):
    index = build_index(tmp_path / "local.sqlite")
    docs, _ = prepare("lifedeco_kz", Path(__file__).parents[2] / "pipeline/data/lifedeco_kz.csv", 100)
    index.replace("lifedeco_kz", docs)
    api.app.dependency_overrides[api.get_index] = lambda: index
    assert client.get("/v1/health").json()["counts"]["lifedeco_kz"] == 16
    rows = client.get("/v1/catalog", params={"q": "диван", "source": "lifedeco_kz",
                                            "category": "sofa", "max_price": 500000}).json()
    assert rows and all(r["price_kzt"] <= 500000 and r["source"] == "lifedeco_kz" for r in rows)
    assert client.get("/v1/products/" + rows[0]["id"]).json() == rows[0]
    result = client.post("/v1/recommendations", json=body(source="lifedeco_kz")).json()
    assert result["source"] == "lifedeco_kz" and result["results"]
    assert all(row["product"]["source"] == "lifedeco_kz" for row in result["results"])
    assert client.get("/v1/catalog", params={"q": "диван", "source": "unknown"}).status_code == 422
    assert client.get("/v1/health").json()["source"] == "market_kz"
