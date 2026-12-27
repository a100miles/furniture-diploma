"""Real end-to-end checks: local Qwen server, E5 ONNX, the persistent index and the Mebel.kz snapshot.

Run from the repository root with the server started:
    python -m pytest ai/tests -m live
Skipped automatically when a resource is missing. Mebel.kz is used here by explicit opt-in.
"""
import pytest
from fastapi.testclient import TestClient

from ai import api
from ai.config import Settings
from ai.lexicon import COLORS, find
from ai.provider import Qwen

pytestmark = pytest.mark.live
LIVE = Settings(source="mebel_kz", timeout=180)
ROOM = {"width": 5, "length": 4, "height": 2.7}


@pytest.fixture(scope="module")
def client():
    files = [LIVE.data / name for name in ("aula.sqlite", "model.onnx", "tokenizer.json")]
    if not all(f.is_file() for f in files):
        pytest.skip("Index or E5 files missing in .aula")
    if not Qwen(LIVE).available():
        pytest.skip(f"Qwen server with alias {LIVE.model} not reachable at {LIVE.base_url}")
    previous = api.settings
    api.settings = LIVE
    api.get_index.cache_clear()
    api.app.dependency_overrides = {}
    if not api.get_index().counts().get("mebel_kz"):
        pytest.skip("No mebel_kz snapshot indexed")
    yield TestClient(api.app)
    api.settings = previous
    api.get_index.cache_clear()


def grounded(results):
    """Every returned product must equal its indexed catalogue record."""
    index = api.get_index()
    for result in results:
        product = result["product"]
        stored = index.get("catalog", [(product["source"], product["external_id"])])
        record = stored[(product["source"], product["external_id"])].metadata
        assert {k: product[k] for k in ("price_kzt", "width", "depth", "height", "url", "name")} == \
               {k: record[k] for k in ("price_kzt", "width", "depth", "height", "url", "name")}


def test_live_health(client):
    data = client.get("/v1/health").json()
    assert data["ready"] and data["model_available"] and data["counts"]["mebel_kz"] > 0


def test_live_english_set(client):
    res = client.post("/v1/recommendations", json={
        "query": "Find a beige Scandinavian sofa and a coffee table for my 4 by 5 metre living room. "
                 "My budget is 300,000 tenge.", "room": ROOM, "budget": 600000})
    data = res.json()
    assert res.status_code == 200, data
    assert data["intent"]["language"] == "en" and data["budget_kzt"] == 300000
    assert {n["category"] for n in data["intent"]["needs"]} == {"sofa", "coffee_table"}
    assert data["status"] == "validated_set"
    assert sum(r["product"]["price_kzt"] for r in data["results"]) <= 300000
    assert {r["product"]["category"] for r in data["results"]} == {"sofa", "coffee_table"}
    grounded(data["results"])
    print("\nEN", [(r["product"]["id"], r["product"]["name"], r["product"]["price_kzt"]) for r in data["results"]],
          data["advice"])


def test_live_russian_request(client):
    res = client.post("/v1/recommendations", json={
        "query": "Найди бежевый диван для гостиной до 550 000 тенге", "room": ROOM, "budget": 600000})
    data = res.json()
    assert res.status_code == 200, data
    assert data["intent"]["language"] == "ru" and data["budget_kzt"] == 550000
    assert [n["category"] for n in data["intent"]["needs"]] == ["sofa"]
    assert data["status"] == "individual" and data["results"]
    assert all(r["product"]["price_kzt"] <= 550000 for r in data["results"])
    assert any(reason.startswith("Цвет · ") for r in data["results"] for reason in r["reasons"])
    grounded(data["results"])
    print("\nRU", [(r["product"]["id"], r["product"]["name"], r["product"]["price_kzt"]) for r in data["results"]],
          data["advice"])


def test_live_ambiguous_request_asks(client):
    data = client.post("/v1/recommendations", json={"query": "something nice", "room": ROOM, "budget": 600000}).json()
    assert data["status"] == "clarify" and data["question"]


def test_live_a_colour_that_is_ruled_out(client):
    data = client.post("/v1/recommendations", json={"query": "диван, только не белый и не бежевый, до 400 000 тенге",
                                                    "room": ROOM, "budget": 600000}).json()
    assert data["intent"]["avoid"] == ["white", "beige"] and data["results"]
    assert all(find(COLORS, r["product"]["color"]) not in (["white"], ["beige"]) for r in data["results"])
    grounded(data["results"])


def test_live_furniture_outside_the_catalogue_is_not_replaced(client):
    data = client.post("/v1/recommendations", json={"query": "Do you sell dining tables?", "room": ROOM, "budget": 600000}).json()
    assert data["status"] == "clarify" and "not in the catalogue" in data["question"] and not data["results"]
