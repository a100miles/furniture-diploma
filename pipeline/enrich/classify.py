"""Product type classification.

Order of evidence (strongest first):
1. the store's own `source_category`, optionally refined by a name keyword;
2. name keywords alone, when the source category is not in the table;
3. nothing -> "unknown".

All rules are data (tables below), the functions only interpret them.
"""

from __future__ import annotations

import re
from dataclasses import dataclass, field
from typing import Optional

from .text import norm

# --- Rule tables ---------------------------------------------------------

# source_category -> type id, used when no refinement applies.
SOURCE_TYPE: dict[str, str] = {
    "Прямые диваны": "sofa.straight",
    "Угловые диваны": "sofa.corner",
    "Модульные диваны": "sofa.modular",
    "Кушетки": "sofa.daybed",
    "Офисные диваны": "sofa.office",
    "Кресла": "armchair",
    # Lounge armchairs sold with the office sofas (Pajpel, Ervin), not swivel chairs.
    "Кресла офисные": "armchair",
    "Компьютерные кресла": "office_chair",
    "Кровати": "bed.single",  # refined by width, see classify_bed
    "Детские кровати": "bed.kids",
    "Журнальные столики": "coffee_table",
    "Тумбы прикроватные": "nightstand.floor",
    "Детские тумбы": "nightstand.floor",
    "Шкафы распашные": "wardrobe.hinged",
    "Шкафы-купе": "wardrobe.sliding",
    "Угловые шкафы": "wardrobe.corner",
    "Детские шкафы": "wardrobe.kids",
    "Гардеробные системы": "wardrobe.system",
    "Шкафы-витрины": "cabinet.display",
    "Стеллажи": "shelving.open",
    "Стеллажи для игрушек в детскую комнату": "shelving.kids",
    "Комоды": "dresser",
    "Столы компьютерные и письменные": "desk.standard",
    "Детские столы": "desk.kids",
    "Тумбы под телевизор": "tv_stand.floor",
    # The taxonomy has no pouf type; a pouf is not an armchair either.
    "Пуфы": "unknown",
}

# Refinements: (source_category, name substring, type id, confidence).
# First match wins. Name substrings are lower case, "ё" folded to "е".
SOURCE_REFINEMENTS: list[tuple[str, str, str, float]] = [
    ("Детские кровати", "двухъярус", "bed.bunk", 1.0),
    ("Кровати", "двухъярус", "bed.bunk", 0.9),
    ("Тумбы прикроватные", "подвесн", "nightstand.wall_hung", 1.0),
    ("Детские тумбы", "подвесн", "nightstand.wall_hung", 1.0),
    ("Тумбы под телевизор", "подвесн", "tv_stand.wall_hung", 1.0),
    # 71 "Kushetki" are named "Диван прямой ..." and are ordinary small straight sofas.
    ("Кушетки", "диван прямой", "sofa.straight", 0.8),
    # A single armchair module among the modular sofas is not a complete sofa.
    ("Модульные диваны", "кресло модульное", "sofa.module", 0.9),
    # Wall cabinets hide among hinged wardrobes (35-106 cm wide, 30-35 cm deep).
    ("Шкафы распашные", "шкаф навесной", "console.wall", 0.7),
    # Wall shelves and consoles hide among the desks.
    ("Столы компьютерные и письменные", "консоль", "console.wall", 0.9),
    # Drawer pedestals under a desk are not desks and the taxonomy has no type for them.
    ("Столы компьютерные и письменные", "офисная тумба", "unknown", 0.9),
    ("Столы компьютерные и письменные", "детск", "desk.kids", 0.85),
]

# Name keywords for items whose source_category is not in SOURCE_TYPE.
# Ordered: specific before generic. (substring, type id, confidence)
NAME_KEYWORDS: list[tuple[str, str, float]] = [
    ("диван угловой", "sofa.corner", 0.7),
    ("угловой диван", "sofa.corner", 0.7),
    ("диван модульный", "sofa.modular", 0.7),
    ("кресло модульное", "sofa.module", 0.7),
    ("кушетка", "sofa.daybed", 0.7),
    ("диван", "sofa.straight", 0.6),
    ("офисное кресло", "office_chair", 0.7),
    ("компьютерное кресло", "office_chair", 0.7),
    ("кресло", "armchair", 0.7),
    ("двухъярус", "bed.bunk", 0.7),
    ("детская кровать", "bed.kids", 0.7),
    ("кровать", "bed.single", 0.7),
    ("шкаф-купе", "wardrobe.sliding", 0.7),
    ("угловой распашной шкаф", "wardrobe.corner", 0.7),
    ("шкаф навесной", "console.wall", 0.6),
    ("шкаф детский", "wardrobe.kids", 0.7),
    ("распашной шкаф", "wardrobe.hinged", 0.7),
    ("витрина", "cabinet.display", 0.7),
    ("стеллаж детский", "shelving.kids", 0.7),
    ("стеллаж", "shelving.open", 0.7),
    ("журнальный стол", "coffee_table", 0.7),
    ("тумба прикроватная подвесная", "nightstand.wall_hung", 0.7),
    ("тумба прикроватная", "nightstand.floor", 0.7),
    ("тв-тумба подвесная", "tv_stand.wall_hung", 0.7),
    ("тв-тумба", "tv_stand.floor", 0.7),
    ("консоль", "console.wall", 0.6),
    ("стол детский", "desk.kids", 0.7),
    ("письменный стол", "desk.standard", 0.7),
    ("стол", "desk.standard", 0.5),
    ("комод", "dresser", 0.7),
]

# Family (type id prefix before the dot) that a name keyword suggests; used only to
# detect contradictions between the store category and the product name.
NAME_FAMILY_HINTS: list[tuple[str, str]] = [
    ("диван", "sofa"),
    ("кушетка", "sofa"),
    ("кресло-кровать", "armchair"),
    ("кресло модульное", "sofa"),
    ("офисное кресло", "office_chair"),
    ("кресло", "armchair"),
    ("кровать", "bed"),
    ("шкаф", "wardrobe"),
    ("витрина", "cabinet"),
    ("стеллаж", "shelving"),
    ("журнальный стол", "coffee_table"),
    ("тумба прикроватная", "nightstand"),
    ("тв-тумба", "tv_stand"),
    ("пуф", "pouf"),
]

# Type families that may legitimately differ from the name hint.
COMPATIBLE_FAMILIES: set[tuple[str, str]] = {
    ("console", "wardrobe"),  # "Шкаф навесной" is mapped to console.wall
    ("sofa", "armchair"),  # "Кресло модульное"
    ("armchair", "sofa"),
}


@dataclass
class Classification:
    type_id: str
    confidence: float
    reasons: list[str] = field(default_factory=list)
    contradiction: bool = False


def type_family(type_id: str) -> str:
    """First dotted segment of a type id ("sofa.corner" -> "sofa")."""
    return type_id.split(".", 1)[0]


def classify_bed(width_mm: int, depth_mm: int) -> str:
    """Double from 1400 mm width, else single. Uses the shorter side: the headboard
    side is the width, and a swapped record must not change the bed class."""
    return "bed.double" if min(width_mm, depth_mm) >= 1400 else "bed.single"


def has_word(name: str, keyword: str) -> bool:
    """True when `keyword` occurs at the start of a word ("стол" must not match "настольная")."""
    return re.search(r"(?<!\w)" + re.escape(keyword), name) is not None


def _name_family_hint(name: str) -> Optional[str]:
    for kw, fam in NAME_FAMILY_HINTS:
        if has_word(name, kw):
            return fam
    return None


def classify(source_category: str, name: str, dims_mm: tuple[int, int, int]) -> Classification:
    """Assign a type id with a confidence in [0, 1].

    `dims_mm` is (width, depth, height) in mm as recorded; only bed width uses it here.
    """
    n = norm(name)
    sc = source_category or ""
    result: Optional[Classification] = None

    for cat, sub, tid, conf in SOURCE_REFINEMENTS:
        if cat == sc and has_word(n, sub):
            result = Classification(tid, conf, [f"source_category '{cat}' + name '{sub.strip()}'"])
            break

    if result is None and sc in SOURCE_TYPE:
        tid = SOURCE_TYPE[sc]
        reason = f"source_category '{sc}'"
        if sc == "Кровати":
            tid = classify_bed(dims_mm[0], dims_mm[1])
            reason += " + bed width"
        conf = 1.0
        if tid == "unknown":
            conf = 0.0
            reason += " has no matching taxonomy type"
        result = Classification(tid, conf, [reason])

    if result is None:
        for kw, tid, conf in NAME_KEYWORDS:
            if has_word(n, kw):
                if tid == "bed.single":
                    tid = classify_bed(dims_mm[0], dims_mm[1])
                result = Classification(tid, conf, [f"name keyword '{kw}'"])
                break

    if result is None:
        return Classification("unknown", 0.0, ["no source_category or name rule matched"])

    # Contradiction: the name says one furniture family, the category another.
    hint = _name_family_hint(n)
    fam = type_family(result.type_id)
    if hint and result.type_id != "unknown" and hint != fam and (fam, hint) not in COMPATIBLE_FAMILIES and (hint, fam) not in COMPATIBLE_FAMILIES:
        result.contradiction = True
        result.reasons.append(f"name suggests '{hint}' but type is '{result.type_id}'")
    return result
