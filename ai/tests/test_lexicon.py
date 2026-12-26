import pytest

from ai.lexicon import COLORS, MATERIALS, STYLES, canonical, detect_language, find


@pytest.mark.parametrize("text,language", [
    ("Find a beige Scandinavian sofa and a coffee table for my 4 by 5 metre living room.", "en"),
    # The Russian request previously classified as Kazakh by the model.
    ("Найди бежевый диван для гостиной до 550 000 тенге", "ru"),
    ("Мне нужен серый диван и кресло", "ru"),
    ("Маған жатын бөлмеге ақ кереует керек", "kk"),
    ("Қонақ бөлмеге сұр диван", "kk"),
    ("sofa диван", "ru"),
    ("IKEA sofa", "en"),
])
def test_language_is_detected_from_script(text, language):
    assert detect_language(text) == language


@pytest.mark.parametrize("value,key", [
    ("beige", "beige"), ("Бежевый", "beige"), ("бежевого", "beige"), ("бежевую", "beige"),
    ("gray", "grey"), ("Серый", "grey"), ("сұр", "grey"), ("зелёный", "green"),
    ("Светлое дерево", "light wood"), ("голубой", "light blue"), ("ақ", "white"),
])
def test_colours_normalize_across_languages(value, key):
    assert canonical(COLORS, value) == key


def test_model_names_are_not_mistaken_for_colours_or_materials():
    assert find(COLORS, "Диван Серена") == []
    assert find(COLORS, "Кровать Белла") == []
    assert find(MATERIALS, "Механизм еврокнижка") == []
    assert find(MATERIALS, "синтетика") == []


@pytest.mark.parametrize("value,key", [
    ("велюр", "velour"), ("велюровый", "velour"), ("Velour", "velour"), ("рогожка (фактурная однотонка)", "matting"),
    ("искусственный мех", "faux fur"), ("eco-leather", "eco-leather"), ("экокожа", "eco-leather"),
    ("кожаный", "leather"), ("деревянный", "wood"), ("дуб", "oak"), ("ЛДСП", "chipboard"),
])
def test_materials_normalize(value, key):
    assert canonical(MATERIALS, value) == key


def test_compound_values_and_listing_titles():
    assert find(COLORS, "серо-бежевый") == ["beige", "grey"]
    assert find(COLORS, "Диван угловой Стаус Велюр Бежевый") == ["beige"]
    assert find(MATERIALS, "Диван угловой Стаус Велюр Бежевый") == ["velour"]
    assert find(STYLES, "скандинавский стиль") == ["scandinavian"]


def test_unknown_values_stay_literal():
    assert canonical(COLORS, "  Хамелеон ") == "хамелеон"
    assert canonical(COLORS, None) is None
