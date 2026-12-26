import unittest

from enrich.dims import PLAUSIBLE_MM, resolve_dims, to_even
from enrich.pipeline import bottom_mm, enrich_item
from enrich.taxonomy import type_ids

from .helpers import make_row


class DimsTests(unittest.TestCase):
    def test_cm_to_mm_and_even(self):
        (w, d, h), flags = resolve_dims("sofa.straight", 220, 110, 95)
        self.assertEqual((w, d, h, flags), (2200, 1100, 950, []))
        self.assertEqual(to_even(2201), 2202)
        (w, d, _), _ = resolve_dims("sofa.straight", 220.15, 110.05, 95)
        self.assertEqual((w % 2, d % 2), (0, 0))

    def test_swap_detected_for_straight_sofa(self):
        # Real record: "Диван прямой Пайпел ..." stored as 87 x 160 cm.
        (w, d, h), flags = resolve_dims("sofa.office", 87, 160, 74)
        self.assertEqual((w, d, h), (1600, 870, 740))
        self.assertEqual(flags, ["dims_swapped_fixed"])

    def test_swap_through_pipeline_sets_flag_without_review(self):
        p, reasons = enrich_item(make_row("Диван прямой Пайпел Букле Графитовый", "Офисные диваны", 87, 160, 74))
        self.assertEqual(p["dims_mm"], [1600, 870, 740])
        self.assertIn("dims_swapped_fixed", p["flags"])
        self.assertNotIn("needs_review", p["flags"])
        self.assertEqual(reasons, [])

    def test_bed_not_swapped_when_already_correct(self):
        _, flags = resolve_dims("bed.double", 174, 219, 108)
        self.assertEqual(flags, [])

    def test_bed_swapped_when_headboard_is_the_long_side(self):
        (w, d, _), flags = resolve_dims("bed.double", 219, 174, 108)
        self.assertEqual((w, d), (1740, 2190))
        self.assertEqual(flags, ["dims_swapped_fixed"])

    def test_outlier_flags_and_review(self):
        p, reasons = enrich_item(make_row("Диван прямой Тест Велюр Серый", "Прямые диваны", 800, 90, 85))
        self.assertIn("dims_outlier", p["flags"])
        self.assertIn("needs_review", p["flags"])
        self.assertTrue(any("out of range" in r for r in reasons))

    def test_outlier_not_swapped_when_swap_does_not_help(self):
        _, flags = resolve_dims("sofa.straight", 50, 40, 85)
        self.assertEqual(flags, ["dims_outlier"])

    def test_unknown_type_has_no_range(self):
        _, flags = resolve_dims("unknown", 5, 5000, 5)
        self.assertEqual(flags, [])

    def test_range_table_uses_taxonomy_ids_and_is_sane(self):
        ids = type_ids()
        for tid, rng in PLAUSIBLE_MM.items():
            self.assertIn(tid, ids)
            for lo, hi in (rng.w, rng.d, rng.h):
                self.assertLess(lo, hi)

    def test_bottom_defaults(self):
        self.assertEqual(bottom_mm("sofa.straight", 900), 0)
        self.assertEqual(bottom_mm("nightstand.wall_hung", 150), 300)
        self.assertEqual(bottom_mm("tv_stand.wall_hung", 250), 300)
        self.assertEqual(bottom_mm("console.wall", 210), 750)
        self.assertEqual(bottom_mm("console.wall", 760), 0)  # console table on legs
        self.assertEqual(bottom_mm("console.wall", 1660), 740)  # tall wall cabinet


if __name__ == "__main__":
    unittest.main()
