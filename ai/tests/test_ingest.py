import pytest
from pipeline.catalog_pipeline.normalize import Rejected

from ai.catalog import product_document
from ai.index import Index
from ai.ingest import prepare
from ai.schemas import Product

from .conftest import FIXTURES, KNOWLEDGE, HashEncoder, write_procthor

ROW = dict(external_id="X1", name="Тестовый диван", category="sofa", price_kzt=150000, width_cm=201, depth_cm=95,
           height_cm=88, url="https://market.kz/test/x1", collected_at="2026-12-01T10:00:00Z")


def test_catalogue_centimetres_become_metres_exactly():
    product = Product.model_validate(product_document("market_kz", ROW).metadata)
    assert (product.width, product.depth, product.height) == (2.01, .95, .88)
    assert product.id == "market_kz:X1" and product.price_kzt == 150000


@pytest.mark.parametrize("change,error", [
    ({"width_cm": ""}, ValueError),            # missing dimension: never guessed
    ({"width_cm": 2000}, Rejected),            # implausible: likely millimetres entered as centimetres
    ({"price_kzt": 0}, Rejected),
    ({"price_kzt": "12.5"}, ValueError),
    ({"url": "https://mebel.kz/x"}, ValueError),  # another store's link
    ({"store": "mebel_kz"}, ValueError),
    ({"external_id": " "}, ValueError),
])
def test_invalid_catalogue_rows_are_rejected(change, error):
    with pytest.raises(error):
        product_document("market_kz", {**ROW, **change})


def test_market_export_json_reports_rejections():
    docs, report = prepare("market_kz", FIXTURES / "market_kz_export.json", 100)
    assert report["accepted"] == len(docs) == 9
    assert sum(report["rejected"].values()) == 3
    assert all(d.collection == "catalog" and d.source == "market_kz" for d in docs)
    assert report["missing"]["material"] >= 1  # tracked, not invented


def test_market_export_csv():
    docs, report = prepare("market_kz", FIXTURES / "market_kz_export.csv", 100)
    assert [d.source_id for d in docs] == ["C-1", "C-2"]
    assert docs[0].metadata["material"] == "ЛДСП" and docs[1].metadata["color"] is None
    assert report["rejected"] == {"implausible_dimensions": 1}


def test_limit_bounds_the_snapshot():
    docs, _ = prepare("market_kz", FIXTURES / "market_kz_export.json", 2)
    assert len(docs) == 2


def test_unreadable_file_keeps_no_partial_snapshot(tmp_path):
    docs, report = prepare("market_kz", tmp_path / "missing.json", 100)
    assert docs == [] and any(k.startswith("file:") for k in report["rejected"])


def test_simmc_dialogues_keep_provenance():
    docs, _ = prepare("simmc", FIXTURES / "simmc_furniture.json", 100)
    assert [d.source_id for d in docs] == ["dev:7:0"]  # the empty system turn is rejected
    assert docs[0].metadata["kind"] == "human-wizard-of-oz"
    docs, _ = prepare("simmc2", FIXTURES / "simmc2_mixed.json", 100)
    assert [d.source_id for d in docs] == ["devtest:2:0"]  # fashion dialogue skipped
    assert docs[0].metadata["kind"] == "simulated-human-paraphrased"


def test_procthor_patterns_use_object_facing(tmp_path):
    docs, report = prepare("procthor", write_procthor(tmp_path / "procthor"), 100)
    assert report["accepted"] == 4  # bed+nightstand, coffee table+sofa, coffee table+tv stand, sofa+tv stand
    sofa_tv = next(d for d in docs if d.source_id == "LivingRoom:sofa:tv_stand")
    assert sofa_tv.metadata["kind"] == "aggregated-procedural" and sofa_tv.metadata["pair"] == ["sofa", "tv_stand"]
    assert sofa_tv.text == ("living room layouts: 20 of 20 procedurally generated ProcTHOR living rooms contain "
                            "a sofa and a tv stand. In 20 of them the sofa faces the tv stand. "
                            "In 20 of them the tv stand faces the sofa.")


def test_procthor_needs_a_minimum_and_reports_broken_houses(tmp_path):
    docs, report = prepare("procthor", write_procthor(tmp_path / "few", houses=5), 100)
    assert docs == [] and report["accepted"] == 0  # fewer than 20 rooms per pattern
    docs, report = prepare("procthor", write_procthor(tmp_path / "broken", broken=2), 100)
    assert report["accepted"] == 4 and sum(report["rejected"].values()) == 2


def test_design_guidance_is_marked_as_project_guidance():
    docs, _ = prepare("design", KNOWLEDGE, 100)
    assert len(docs) == 4 and {d.metadata["kind"] for d in docs} == {"project-guidance"}


def test_index_replace_is_per_source_and_rejects_empty(tmp_path):
    index = Index(tmp_path / "i.sqlite", HashEncoder())
    docs, _ = prepare("market_kz", FIXTURES / "market_kz_export.json", 100)
    index.replace("market_kz", docs)
    index.replace("market_kz", docs[:3])
    assert index.counts() == {"market_kz": 3}
    with pytest.raises(ValueError):
        index.replace("market_kz", [])
    with pytest.raises(ValueError):
        index.replace("mebel_kz", docs)
