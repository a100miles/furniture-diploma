"""Product family id: one model in one size, regardless of colour or fabric.

The store encodes the variant after the model name. Three cut rules, earliest wins:
1. a size token ("93x195", "2-97x205"): everything after it is a finish or a print;
2. a fabric word ("Велюр", "Букле", ...): the colour follows it;
3. otherwise trailing colour/finish words are dropped from the end.
The dimensions are appended so that sizes of one model get different families.
"""

from __future__ import annotations

import re

from .text import clean_name, slugify

SIZE_TOKEN = re.compile(r"^(\d+(?:[.,]\d+)?-)?\d+[xх]\d+$", re.IGNORECASE)

# Fabric and upholstery words seen in names and in the `material` column.
FABRIC_WORDS: frozenset[str] = frozenset({
    "велюр", "букле", "рогожка", "шенилл", "вельвет", "экокожа", "мех", "трикотаж",
    "шерсть", "textile", "флок", "кожа", "искусственный",
})

# Colour and finish words (lower case, split on "-" and "/") seen in the tails of
# names. Includes the store `color` values and finer shades, plus wood/print words.
COLOR_WORDS: frozenset[str] = frozenset({
    "белый", "латте", "серый", "бежевый", "бежевая", "графитовый", "оливковый",
    "черный", "чёрный", "светло", "терракотовый", "терракотвый", "дуб", "молочный",
    "зеленый", "зелёный", "синий", "серо", "барбера", "натуральный", "розовый",
    "мятный", "древесный", "золотистый", "коричневый", "желтый", "жёлтый", "орех",
    "ореx", "бордовый", "голубой", "береза", "темно", "темный", "карини", "хром",
    "xром", "кремовый", "глянец", "пихтовый", "пиxтовый", "красный", "оранжевый",
    "ясень", "лиловый", "аквамарин", "бургундский", "сонома", "молочно", "горчичный",
    "карамельный", "песочный", "керамика", "прозрачный", "кофейный", "пекан",
    "антрацитовый", "светлый", "пепельный", "изумрудный", "фиолетовый", "ирландский",
    "серебристый", "капучино", "бирюзовый", "сливочный", "черно", "мокко", "графит",
    "фисташковый", "табачный", "ocean", "светлое", "темное", "дерево",
})


def _is_color_token(token: str) -> bool:
    parts = [p for p in re.split(r"[-/]", token.lower()) if p]
    return bool(parts) and all(p in COLOR_WORDS or p in FABRIC_WORDS for p in parts)


def model_name(name: str) -> str:
    """Name with the colour/fabric/finish tail removed (see module docstring)."""
    tokens = clean_name(name).split(" ")
    cut = len(tokens)
    for i, tok in enumerate(tokens):
        if i < 2:  # never cut inside the leading type words
            continue
        if SIZE_TOKEN.match(tok):
            cut = i + 1
            break
        if tok.lower() in FABRIC_WORDS:
            cut = i
            break
    kept = tokens[:cut]
    if cut == len(tokens):
        while len(kept) > 2 and _is_color_token(kept[-1]):
            kept.pop()
        # "Темно-бежевая керамика/Орех": a colour phrase may end in a plain word.
        # Handled by COLOR_WORDS containing the finish words; nothing more to do.
    return " ".join(kept)


def family_id(store: str, name: str, dims_mm: tuple[int, int, int]) -> str:
    """Stable ASCII id: "<store>:<model slug>:<w>x<d>x<h>"."""
    w, d, h = dims_mm
    return f"{store}:{slugify(model_name(name))}:{w}x{d}x{h}"
