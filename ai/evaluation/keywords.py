"""Reading a request without a language model: a word list and two patterns.

This is the baseline a language model has to beat. Colours, materials and styles go to the
nearest piece in the same part of the sentence.
"""
import re

from ..lexicon import COLORS, MATERIALS, STYLES, clean, find
from ..schemas import Extracted

MONEY = re.compile(r"(?<![\d.,])(\d+(?:[ ,\u00a0\u202f]\d{3})*)\s*(тыс\.?|k|млн)?\s*(?:₸|тенге|теңге|тг\b|tenge\b|kzt\b)", re.I)
PIECES = [  # specific names first; each match is cut out, so "coffee table" is not also a table
    ("coffee_table", r"(coffee|cocktail) tables?|(журнальн|кофейн)\w+ стол\w*|(журнал|кофе) үстел\w*"),
    ("office_chair", r"(office|computer|desk) chairs?|(офисн|компьютерн)\w+ кресл\w+|кресл\w+ для работы|(кеңсе|компьютер) кресло\w*"),
    ("nightstand", r"night ?stands?|bedside tables?|прикроватн\w+ (тумб|стол)\w*|тумбочк\w+|(кереует|төсек) жанындағы \w+"),
    ("tv_stand", r"(tv|media) (stands?|units?|consoles?|cabinets?)|тв.?тумб\w*|тумб\w+ под (тв|телевизор)\w*|(теледидар|тв) тумба\w*"),
    ("bookshelf", r"book ?(shel\w+|cases?)|shel(f|ves|ving)( units?)?|стеллаж\w*|книжн\w+ (шкаф|полк)\w*|кітап (сөре|шкаф)\w*"),
    ("desk", r"((writing|computer) )?desks?|(письменн|компьютерн|рабоч)\w+ стол\w*|(жазу|компьютер) үстел\w*"),
    ("wardrobe", r"wardrobes?|closets?|шкаф\w*|гардероб\w*"),
    ("armchair", r"((arm|easy|lounge|accent) ?)?chairs?|кресл\w+"),
    ("sofa", r"sofas?|couch(es)?|диван\w*|соф[аыу]"),
    ("bed", r"beds?|кроват\w+|кереует\w*|төсек\w*"),
]
TWO = re.compile(r"\b(two|два|две|пар[ау]|екі|2)\b")
SIZE = re.compile(r"(\d+(?:[.,]\d+)?)\s*(?:м|m)?\s*(?:x|х|×|by|на)\s*(\d+(?:[.,]\d+)?)")


def read(text: str) -> Extracted:
    said = clean(text)
    found, rest = [], said
    for kind, pattern in PIECES:
        for m in re.finditer(rf"(?<!\w)(?:{pattern})(?!\w)", rest):
            found.append((m.start(), m.end(), kind))
        rest = re.sub(rf"(?<!\w)(?:{pattern})(?!\w)", lambda m: "·" * len(m[0]), rest)
    found.sort()
    needs = []
    for i, (start, end, kind) in enumerate(found):
        # From the piece before, or the start of this part, up to the piece after.
        left = max(found[i - 1][1] if i else 0, *(said.rfind(c, 0, start) + 1 for c in ".?!;"))
        right = min([found[i + 1][0] if i + 1 < len(found) else len(said)] + [p for c in ".?!;" if (p := said.find(c, end)) >= 0])
        after = re.split(r",| and | и | және ", said[end:right])[0]
        near = said[left:start] + " " + after
        needs.append(dict(category=kind, quantity=2 if TWO.search(said[left:start]) else 1, colors=find(COLORS, near)[:5],
                          materials=find(MATERIALS, near)[:5], style=next(iter(find(STYLES, near)), None)))
    size, money = SIZE.search(MONEY.sub(" ", said)), MONEY.search(said)
    sides = [float(v.replace(",", ".")) for v in size.groups()] if size else [None, None]
    amount = int(re.sub(r"\D", "", money[1])) * {"т": 1000, "k": 1000, "м": 1_000_000}.get((money[2] or " ")[0], 1) if money else None
    return Extracted(room_type=None, width_m=sides[0], length_m=sides[1], height_m=None, budget_kzt=amount or None, needs=needs[:6],
                     spatial=[], existing_furniture=[], constraints=[], missing=[] if needs else ["category"])
