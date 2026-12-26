import unittest

from enrich.family import family_id, model_name
from enrich.pipeline import enrich_item

from .helpers import make_row


def fam(name, sc, w, d, h):
    return enrich_item(make_row(name, sc, w, d, h))[0]["family_id"]


class FamilyTests(unittest.TestCase):
    def test_model_name_strips_fabric_and_colour(self):
        self.assertEqual(model_name("Диван прямой Слипсон-П Велюр Молочный"), "Диван прямой Слипсон-П")
        self.assertEqual(model_name("Кровать Ева 160 Велюр Латте"), "Кровать Ева 160")
        self.assertEqual(model_name("Кровать Шелтон 160 Молочный"), "Кровать Шелтон 160")
        self.assertEqual(model_name("Журнальный стол Дарби-1 Оливковый"), "Журнальный стол Дарби-1")
        self.assertEqual(model_name("Журнальный стол Ладога Темно-бежевая керамика/Орех"), "Журнальный стол Ладога")
        self.assertEqual(model_name("Распашной шкаф Тайрон 3-140x200 Флори"), "Распашной шкаф Тайрон 3-140x200")
        self.assertEqual(model_name("Консоль Мекку 100х45 Темно-бежевая керамика/Орех"), "Консоль Мекку 100х45")

    def test_colour_variants_share_a_family(self):
        a = fam("Диван прямой Слипсон-П Велюр Молочный", "Прямые диваны", 220, 110, 95)
        b = fam("Диван прямой Слипсон-П Рогожка Серый", "Прямые диваны", 220, 110, 95)
        c = fam("Диван прямой Слипсон-П Букле Светло-серый/Синий", "Прямые диваны", 220, 110, 95)
        self.assertEqual(a, b)
        self.assertEqual(a, c)
        self.assertEqual(a, "mebel_kz:divan-pryamoj-slipson-p:2200x1100x950")

    def test_prints_of_one_wardrobe_share_a_family(self):
        a = fam("Распашной шкаф Тайрон 3-140x200 Флори", "Шкафы распашные", 140, 50, 200)
        b = fam("Распашной шкаф Тайрон 3-140x200 Джунгли", "Шкафы распашные", 140, 50, 200)
        self.assertEqual(a, b)

    def test_different_sizes_do_not_share_a_family(self):
        a = fam("Диван прямой Слипсон Велюр Серый", "Прямые диваны", 212, 96, 100)
        b = fam("Диван прямой Слипсон Велюр Серый", "Прямые диваны", 220, 110, 95)
        self.assertNotEqual(a, b)

    def test_different_models_do_not_share_a_family(self):
        a = fam("Кровать Ева 160 Велюр Латте", "Кровати", 174, 219, 108)
        b = fam("Кровать Ева 140 Велюр Латте", "Кровати", 154, 219, 108)
        c = fam("Кровать Лайтси 160 Велюр Латте", "Кровати", 174, 219, 108)
        self.assertEqual(len({a, b, c}), 3)

    def test_family_ids_are_ascii(self):
        f = fam("Стол Леванте-3 120x60 Графитовый/Черный", "Столы компьютерные и письменные", 120, 60, 82)
        self.assertTrue(f.isascii())
        self.assertTrue(f.startswith("mebel_kz:"))


if __name__ == "__main__":
    unittest.main()
