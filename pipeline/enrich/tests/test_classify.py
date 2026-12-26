import unittest

from enrich.classify import classify
from enrich.pipeline import enrich_item

from .helpers import make_row

# (source_category, name, w_cm, d_cm, h_cm, expected type) - real names from mebel.kz.
CASES = [
    ("Прямые диваны", "Диван прямой Слипсон-П Велюр Молочный", 220, 110, 95, "sofa.straight"),
    ("Угловые диваны", "Диван угловой Льери Букле Бежевый", 230, 175, 87, "sofa.corner"),
    ("Модульные диваны", "Диван модульный Нолан 4 Шенилл Серый", 243, 161, 77, "sofa.modular"),
    ("Модульные диваны", "Кресло модульное Полан Велюр Молочный", 122, 100, 95, "sofa.module"),
    ("Кушетки", "Кушетка Данго Рогожка Оливковый", 175, 100, 76, "sofa.daybed"),
    ("Кушетки", "Диван прямой Мона Велюр Синий", 138, 74, 77, "sofa.straight"),
    ("Офисные диваны", "Диван прямой Эрвин-3 Экокожа Серый", 177, 83, 70, "sofa.office"),
    ("Кресла", "Кресло Тилар Рогожка Белый", 75, 80, 76, "armchair"),
    ("Кресла", "Кресло-кровать Льери Мини Велюр Горчичный", 105, 92, 85, "armchair"),
    ("Кресла офисные", "Кресло Пайпел Букле Молочный", 68, 79, 74, "armchair"),
    ("Компьютерные кресла", "Офисное кресло Эльнор Велюр Темно-серый/Черный", 58, 59, 78, "office_chair"),
    ("Кровати", "Кровать Ева 160 Велюр Латте", 174, 219, 108, "bed.double"),
    ("Кровати", "Кровать Амалия 90 Велюр Светло-серый", 110, 228, 81, "bed.single"),
    ("Детские кровати", "Детская кровать Дебби-2 80 Вельвет Бежевый", 100, 180, 72, "bed.kids"),
    ("Детские кровати", "Кровать двухъярусная Тони Белый", 92, 202, 185, "bed.bunk"),
    ("Журнальные столики", "Журнальный стол Джексон Белый", 78, 77, 50, "coffee_table"),
    ("Тумбы прикроватные", "Тумба прикроватная Ивейн 1-42x52 Оливковый", 42, 35, 52, "nightstand.floor"),
    ("Тумбы прикроватные", "Тумба прикроватная подвесная Ивейн 4-42x15 Белый", 42, 35, 15, "nightstand.wall_hung"),
    ("Детские тумбы", "Тумба прикроватная Велди 44x40 Белый", 44, 42, 40, "nightstand.floor"),
    ("Шкафы распашные", "Распашной шкаф Шелтон 4-183x240 Графитовый", 183, 50, 240, "wardrobe.hinged"),
    ("Шкафы распашные", "Шкаф навесной Енссон 1-35x166 Латте", 35, 32, 166, "console.wall"),
    ("Шкафы-купе", "Шкаф-купе Беррингтон 2-120x210 Графитовый", 120, 60, 210, "wardrobe.sliding"),
    ("Угловые шкафы", "Угловой распашной шкаф Кимбол 80-50x200 Дуб Барбера/Черный", 80, 50, 200, "wardrobe.corner"),
    ("Детские шкафы", "Шкаф детский Трикси 2-71x190 Мишки", 71, 50, 190, "wardrobe.kids"),
    ("Гардеробные системы", "Модуль для гардероба Хелен 2.1-120x240 Белый", 120, 40, 240, "wardrobe.system"),
    ("Шкафы-витрины", "Витрина Монблан 2-93x195 Грань Белый", 93, 40, 195, "cabinet.display"),
    ("Стеллажи", "Стеллаж Кейн 1-112x149 Дуб Золотистый", 112, 35, 149, "shelving.open"),
    ("Стеллажи для игрушек в детскую комнату", "Стеллаж детский Финни 78x78 Терракотовый", 78, 37, 78, "shelving.kids"),
    ("Комоды", "Тумба Тайрон 165x93 Гранд", 165, 40, 93, "dresser"),
    ("Столы компьютерные и письменные", "Письменный стол Крейн-3 90x50 Белый/Черный", 90, 50, 78, "desk.standard"),
    ("Столы компьютерные и письменные", "Консоль Дигарс 63x21 Белый", 63, 30, 21, "console.wall"),
    ("Столы компьютерные и письменные", "Стол детский Арчи 120x60 Белый", 120, 60, 78, "desk.kids"),
    ("Детские столы", "Письменный стол Велди 150x140 Белый", 150, 140, 78, "desk.kids"),
    ("Тумбы под телевизор", "ТВ-тумба Листел 120x55 Черный", 120, 40, 55, "tv_stand.floor"),
    ("Тумбы под телевизор", "ТВ-тумба подвесная Кимбол 200x37 Латте/Черный", 199, 40, 37, "tv_stand.wall_hung"),
    ("Пуфы", "Пуф Вигге Велюр Голубой", 85, 82, 67, "unknown"),
    ("Столы компьютерные и письменные", "Офисная тумба Марлон Латте", 40, 50, 49, "unknown"),
]


class ClassifyTests(unittest.TestCase):
    def test_real_names_per_source_category(self):
        for sc, name, w, d, h, expected in CASES:
            with self.subTest(name=name):
                got = classify(sc, name, (w * 10, d * 10, h * 10))
                self.assertEqual(got.type_id, expected)

    def test_direct_source_rule_has_full_confidence(self):
        got = classify("Шкафы-купе", "Шкаф-купе Тебар 2-160x240 Латте", (1600, 600, 2400))
        self.assertEqual(got.confidence, 1.0)

    def test_keyword_fallback_is_less_certain(self):
        got = classify("Новая категория", "Диван угловой Тест Велюр Серый", (2500, 1600, 900))
        self.assertEqual(got.type_id, "sofa.corner")
        self.assertLess(got.confidence, 1.0)

    def test_unmatched_is_unknown(self):
        got = classify("Новая категория", "Лампа настольная", (300, 300, 500))
        self.assertEqual((got.type_id, got.confidence), ("unknown", 0.0))

    def test_bed_class_uses_headboard_width(self):
        self.assertEqual(classify("Кровати", "Кровать А 140", (1399, 2100, 900)).type_id, "bed.single")
        self.assertEqual(classify("Кровати", "Кровать А 140", (1400, 2100, 900)).type_id, "bed.double")
        # a swapped record must not change the class
        self.assertEqual(classify("Кровати", "Кровать А 140", (2100, 1400, 900)).type_id, "bed.double")

    def test_zero_width_space_in_name(self):
        got = classify("Тумбы под телевизор", "ТВ-тумба​ подвесная Х 100x30", (1000, 300, 300))
        self.assertEqual(got.type_id, "tv_stand.wall_hung")

    def test_contradiction_between_name_and_category_needs_review(self):
        row = make_row("ТВ-тумба Тест 120x55 Белый", "Тумбы прикроватные", 120, 40, 55)
        product, reasons = enrich_item(row)
        self.assertIn("needs_review", product["flags"])
        self.assertTrue(any("contradictory" in r for r in reasons))

    def test_role_comes_from_taxonomy(self):
        p, _ = enrich_item(make_row("Шкаф навесной Енссон 1-35x166 Латте", "Шкафы распашные", 35, 32, 166))
        self.assertEqual((p["type"], p["role"]), ("console.wall", None))
        p, _ = enrich_item(make_row("Кресло Тилар Рогожка Белый", "Кресла", 75, 80, 76))
        self.assertEqual(p["role"], "armchair")

    def test_unknown_needs_review(self):
        p, reasons = enrich_item(make_row("Пуф Вигге Велюр Голубой", "Пуфы", 85, 82, 67))
        self.assertEqual(p["type"], "unknown")
        self.assertIn("needs_review", p["flags"])
        self.assertTrue(reasons)


if __name__ == "__main__":
    unittest.main()
