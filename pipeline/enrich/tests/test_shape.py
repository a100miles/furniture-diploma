import unittest

from enrich.pipeline import enrich_item
from enrich.shape import build_shape, detect_chaise_side, l_shape_rects

from .helpers import make_row


class ShapeTests(unittest.TestCase):
    def test_l_shape_construction(self):
        # w=2300 d=1750: seat 1000, cw=clamp(920, 800, 1100)=920
        rects = l_shape_rects(2300, 1750)
        self.assertEqual(rects, [[-1150, -875, 1150, 125], [230, 125, 1150, 875]])

    def test_chaise_width_clamped_and_seat_capped(self):
        # w=4210: 0.4*w=1684 -> clamp 1100; d=2410: seat 1000
        rects = l_shape_rects(4210, 2410)
        self.assertEqual(rects[1][2] - rects[1][0], 1100)
        self.assertEqual(rects[0][3] - rects[0][1], 1000)
        # w=1630: 0.4*w=652 -> clamp 800
        self.assertEqual(l_shape_rects(1630, 1600)[1][2] - l_shape_rects(1630, 1600)[1][0], 800)

    def test_shallow_corner_sofa_keeps_bounding_box(self):
        # 1100 deep leaves 100 mm behind a 1000 mm seat: too little to assume a chaise,
        # and a thinner seat would claim floor the sofa really covers.
        self.assertIsNone(l_shape_rects(2200, 1100))
        self.assertIsNone(l_shape_rects(2200, 1390))
        self.assertIsNotNone(l_shape_rects(2200, 1400))
        shape, _, flags = build_shape("sofa.corner", "Диван угловой X", 2200, 1100)
        self.assertEqual((shape, flags), ({"kind": "rect"}, []))

    def test_very_deep_modular_keeps_bounding_box(self):
        # 2430 x 2430 is more likely a U or a square than an L
        shape, conf, flags = build_shape("sofa.modular", "Диван модульный Нолан 5", 2430, 2430)
        self.assertEqual((shape, flags), ({"kind": "rect"}, []))
        self.assertLess(conf, 0.5)
        self.assertEqual(build_shape("sofa.modular", "X", 2430, 2290)[0]["kind"], "L")

    def test_degenerate_falls_back_to_rect(self):
        self.assertIsNone(l_shape_rects(2200, 400))  # shallower than the seat
        self.assertIsNone(l_shape_rects(700, 1600))  # chaise as wide as the sofa
        shape, conf, flags = build_shape("sofa.corner", "Диван угловой X", 2200, 400)
        self.assertEqual(shape, {"kind": "rect"})
        self.assertEqual(flags, [])
        self.assertLess(conf, 0.5)

    def test_rects_are_inside_bounding_box_and_touch(self):
        for w, d in ((1630, 1600), (2300, 1750), (4210, 2410), (2200, 1400), (3000, 3000)):
            main, chaise = l_shape_rects(w, d)
            for x0, z0, x1, z1 in (main, chaise):
                self.assertTrue(-w // 2 <= x0 < x1 <= w // 2 and -d // 2 <= z0 < z1 <= d // 2)
            self.assertEqual(main[3], chaise[1])  # chaise starts where the seat ends
            self.assertEqual((main[3] - main[1]) % 10, 0)  # seat is a multiple of 10
            self.assertEqual((chaise[2] - chaise[0]) % 10, 0)  # chaise width too

    def test_corner_sofa_is_l_with_flag(self):
        p, _ = enrich_item(make_row("Диван угловой Льери Букле Бежевый", "Угловые диваны", 230, 175, 87))
        self.assertEqual(p["shape"]["kind"], "L")
        self.assertEqual(p["shape"]["chaise"], "either")
        self.assertIn("shape_assumed", p["flags"])
        self.assertIn("shape", p["confidence"])

    def test_modular_depth_threshold(self):
        p, _ = enrich_item(make_row("Диван модульный Нолан 4 Шенилл Серый", "Модульные диваны", 243, 161, 77))
        self.assertEqual(p["shape"]["kind"], "L")
        p, _ = enrich_item(make_row("Диван модульный Нолан 3 Шенилл Серый", "Модульные диваны", 243, 81, 77))
        self.assertEqual(p["shape"], {"kind": "rect"})
        self.assertNotIn("shape_assumed", p["flags"])
        p, _ = enrich_item(make_row("Диван модульный Т 1 Велюр Серый", "Модульные диваны", 300, 140, 80))
        self.assertEqual(p["shape"]["kind"], "L")  # 1400 mm is included

    def test_other_types_stay_rect(self):
        p, _ = enrich_item(make_row("Диван прямой Слипсон-П Велюр Молочный", "Прямые диваны", 220, 110, 95))
        self.assertEqual(p["shape"], {"kind": "rect"})

    def test_chaise_side_from_name(self):
        self.assertEqual(detect_chaise_side("Диван угловой Х Велюр угол левый"), "left")
        self.assertEqual(detect_chaise_side("Диван угловой Х правый угол"), "right")
        self.assertEqual(detect_chaise_side("Диван угловой Х левый правый"), "either")
        self.assertEqual(detect_chaise_side("Диван угловой Леванте Велюр"), "either")
        self.assertEqual(detect_chaise_side("Диван угловой Льери Букле"), "either")


if __name__ == "__main__":
    unittest.main()
