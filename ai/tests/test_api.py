import pytest
from fastapi.testclient import TestClient

from ai import api
from ai.config import Settings
from ai.index import Unavailable

from .conftest import ROOM, MockProvider, extracted, need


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
    cheap = client.get("/v1/catalog", params={"q": "sofa", "max_price": 150000}).json()
    assert cheap and all(r["price_kzt"] <= 150000 for r in cheap)
    assert client.get("/v1/catalog", params={"q": ""}).status_code == 422
    assert client.get("/v1/catalog", params={"q": "x", "category": "lamp"}).status_code == 422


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
