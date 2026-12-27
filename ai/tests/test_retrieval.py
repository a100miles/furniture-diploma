import sqlite3

import pytest

from ai.index import Index, Unavailable
from ai.ranking import rank
from ai.schemas import Document, Need

from .conftest import HashEncoder, need, request


def test_search_filters_collection_source_and_category(index):
    hits = index.search("beige sofa диван бежевый", "catalog", 3, source="market_kz", category="sofa")
    assert hits and all(d.metadata["category"] == "sofa" and d.source == "market_kz" for d, _ in hits)
    assert [score for _, score in hits] == sorted((score for _, score in hits), reverse=True)
    assert index.search("sofa", "catalog", 3, source="mebel_kz") == []


def test_a_listing_whose_title_names_another_piece_comes_last(index, tmp_path):
    [sample] = index.get("catalog", [("market_kz", "T-TABLE-1")]).values()
    names = ("Офисная тумба письменный стол", "Консоль письменный стол", "Письменный стол Марлон", "Стол-тумба Элвуд")
    store = Index(tmp_path / "store.sqlite", HashEncoder())
    store.replace("market_kz", [Document(source="market_kz", source_id=str(n), collection="catalog", text=name, metadata={
        **sample.metadata, "id": f"market_kz:{n}", "source": "market_kz", "external_id": str(n), "category": "desk", "name": name}) for n, name in enumerate(names)])
    found = lambda text: rank(store, "market_kz", request(text), Need(**need("desk")), 10**9, 10)
    order = [c.product.name for c in found("письменный стол")]
    assert set(order[2:]) == set(names[:2])
    assert ["category" in c.facts for c in found("письменный стол")] == [True, True, False, False]
    assert found("узкая консоль")[0].product.name == names[1]  # named by the shopper, so it is what they want


def test_knowledge_collections_carry_provenance(index):
    spatial = index.search("coffee table sofa", "spatial", 5)
    assert spatial and {d.metadata["kind"] for d, _ in spatial} == {"aggregated-procedural"}
    dialogue = index.search("grey sofa fabric", "dialogue", 1)
    assert dialogue[0][0].metadata["kind"] == "human-wizard-of-oz"


def test_counts_and_exact_lookup(index):
    assert index.counts()["market_kz"] == 9
    found = index.get("catalog", [("market_kz", "T-SOFA-1"), ("market_kz", "nope")])
    assert list(found) == [("market_kz", "T-SOFA-1")]


def test_vectors_from_another_encoder_are_ignored(index, tmp_path):
    other = HashEncoder()
    other.name = "different-model"
    assert Index(index.path, other).counts() == {}


def test_missing_or_corrupt_index_is_actionable(tmp_path):
    with pytest.raises(Unavailable, match="Index missing"):
        Index(tmp_path / "none.sqlite", HashEncoder()).counts()
    bad = tmp_path / "bad.sqlite"
    sqlite3.connect(bad).close()
    with pytest.raises(Unavailable, match="Cannot read index"):
        Index(bad, HashEncoder()).counts()


def test_missing_embedding_files_are_actionable(tmp_path):
    from ai.index import E5
    with pytest.raises(Unavailable, match="Cannot load E5"):
        E5(tmp_path)
