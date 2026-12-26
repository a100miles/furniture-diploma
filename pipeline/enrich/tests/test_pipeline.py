import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path

from enrich.__main__ import main
from enrich.colors import color_hex
from enrich.pipeline import enrich_all, enrich_item
from enrich.report import build_report

from .helpers import make_row, validate_product
from .test_classify import CASES

DATA_DIR = Path(__file__).resolve().parents[2] / "data"


def sample_rows() -> list[dict]:
    rows = []
    for i, (sc, name, w, d, h, _) in enumerate(CASES):
        rows.append(make_row(name, sc, w, d, h, external_id=str(1000 + i)))
    rows.append(make_row("Диван прямой Пайпел Букле Графитовый", "Офисные диваны", 87, 160, 74, external_id="2000", material="букле"))
    rows.append(make_row("Диван прямой Тест Велюр Серый", "Прямые диваны", 800, 90, 85, external_id="2001", color=None))
    return rows


class SchemaTests(unittest.TestCase):
    def test_sample_products_validate(self):
        for row in sample_rows():
            product, _ = enrich_item(row)
            self.assertEqual(validate_product(product), [], row["name"])

    def test_checker_catches_problems(self):
        good, _ = enrich_item(make_row("Кресло Тилар Рогожка Белый", "Кресла", 75, 80, 76))
        bad = dict(good, extra=1)
        self.assertTrue(validate_product(bad))
        bad = dict(good, color_hex="#FFF")
        self.assertTrue(validate_product(bad))
        bad = dict(good, dims_mm=[751, 800, 760])
        self.assertTrue(validate_product(bad))
        bad = dict(good, type="sofa.nonsense")
        self.assertTrue(validate_product(bad))
        bad = {k: v for k, v in good.items() if k != "family_id"}
        self.assertTrue(validate_product(bad))
        sofa, _ = enrich_item(make_row("Диван угловой Льери Букле Бежевый", "Угловые диваны", 230, 175, 87))
        sofa["shape"]["rects_mm"][1][2] += 10  # sticks out of the bounding box
        self.assertTrue(validate_product(sofa))

    def test_copy_through_and_colour(self):
        row = make_row("Диван прямой Пайпел Букле Графитовый", "Офисные диваны", 87, 160, 74, material="букле", color="Графитовый")
        p, _ = enrich_item(row)
        self.assertEqual(p["id"], f"mebel_kz-{row['external_id']}")
        self.assertEqual((p["color_name"], p["color_hex"], p["material"]), ("Графитовый", "#474a4f", "букле"))
        self.assertEqual(p["price_kzt"], 100000)
        self.assertEqual(p["scraped_at"], row["scraped_at"])
        p, _ = enrich_item(make_row("Кресло Тилар Рогожка Белый", "Кресла", 75, 80, 76, color=None))
        self.assertNotIn("color_name", p)
        self.assertNotIn("color_hex", p)
        self.assertNotIn("material", p)

    def test_colour_lookup_folds_case(self):
        self.assertEqual(color_hex("СЕРЫЙ"), "#9a9a9a")
        self.assertIsNone(color_hex("Радужный"))
        self.assertIsNone(color_hex(None))

    def test_generated_output_validates_if_present(self):
        path = DATA_DIR / "mebel_kz.enriched.json"
        if not path.exists():
            self.skipTest("generated output not present")
        products = json.loads(path.read_text(encoding="utf-8"))
        errs = [e for p in products for e in validate_product(p)]
        self.assertEqual(errs[:5], [])
        unknown = sum(1 for p in products if p["type"] == "unknown")
        self.assertLess(unknown / len(products), 0.03)


class DeterminismTests(unittest.TestCase):
    def test_same_input_same_bytes(self):
        rows = sample_rows()
        with tempfile.TemporaryDirectory() as tmp:
            src = Path(tmp) / "raw.json"
            src.write_text(json.dumps(rows, ensure_ascii=False), encoding="utf-8")
            outs = []
            for i in range(2):
                out, rep = Path(tmp) / f"o{i}.json", Path(tmp) / f"r{i}.json"
                with contextlib.redirect_stdout(io.StringIO()):
                    main(["--in", str(src), "--out", str(out), "--report", str(rep)])
                outs.append((out.read_bytes(), rep.read_bytes()))
            self.assertEqual(outs[0], outs[1])

    def test_report_counts(self):
        products, reasons = enrich_all(sample_rows())
        rep = build_report(products, reasons)
        self.assertEqual(rep["total_products"], len(products))
        self.assertEqual(sum(rep["type_counts"].values()), len(products))
        self.assertEqual(rep["dimension_swaps_fixed"], 1)
        self.assertEqual(rep["unknown_count"], rep["type_counts"]["unknown"])
        self.assertLessEqual(len(rep["needs_review_items"]), 30)
        self.assertEqual(sum(rep["family_size_distribution"].values()), rep["family_count"])
        self.assertNotIn("null", rep["usable_per_role"])
        self.assertEqual(rep["usable_total"], sum(rep["usable_per_role"].values()))


if __name__ == "__main__":
    unittest.main()
