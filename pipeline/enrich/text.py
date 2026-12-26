"""Small text helpers shared by the classifier and the family builder."""

from __future__ import annotations

import re

_INVISIBLE = dict.fromkeys(map(ord, "​‌‍﻿ "), " ")


def clean_name(name: str) -> str:
    """Replace zero-width and no-break spaces (present in the store data) and squeeze blanks."""
    return re.sub(r"\s+", " ", name.translate(_INVISIBLE)).strip()


def norm(name: str) -> str:
    """Lower-cased clean name; the form every keyword rule matches against."""
    return clean_name(name).lower().replace("ё", "е")


_TRANSLIT = {
    "а": "a", "б": "b", "в": "v", "г": "g", "д": "d", "е": "e", "ж": "zh", "з": "z",
    "и": "i", "й": "j", "к": "k", "л": "l", "м": "m", "н": "n", "о": "o", "п": "p",
    "р": "r", "с": "s", "т": "t", "у": "u", "ф": "f", "х": "h", "ц": "c", "ч": "ch",
    "ш": "sh", "щ": "sch", "ъ": "", "ы": "y", "ь": "", "э": "e", "ю": "yu", "я": "ya",
}


def slugify(text: str) -> str:
    """ASCII slug (transliterated Russian). Why: stable, readable family ids."""
    out = []
    for ch in text.lower().replace("ё", "е"):
        if ch in _TRANSLIT:
            out.append(_TRANSLIT[ch])
        elif ch.isascii() and ch.isalnum():
            out.append(ch)
        elif ch == ".":
            out.append("-")
        else:
            out.append("-")
    return re.sub(r"-+", "-", "".join(out)).strip("-")
