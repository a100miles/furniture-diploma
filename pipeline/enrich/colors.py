"""Store colour name -> display hex.

Values copied from backend/app/store_catalog.py (not imported: the pipeline must
stand alone). Keys are lower case; lookups fold case.
"""

from __future__ import annotations

from typing import Optional

COLOR_HEX: dict[str, str] = {
    "бежевый": "#d8c3a5",
    "серый": "#9a9a9a",
    "зеленый": "#6b8f5e",
    "белый": "#f2f2f0",
    "коричневый": "#7a5236",
    "оранжевый": "#d9823b",
    "черный": "#2b2b2b",
    "синий": "#34508a",
    "молочный": "#efe8dc",
    "оливковый": "#7d7f45",
    "красный": "#a8322d",
    "светлое дерево": "#c9a77c",
    "терракотовый": "#b5583c",
    "желтый": "#e0b93f",
    "розовый": "#d9a0a8",
    "голубой": "#8fb8d8",
    "графитовый": "#474a4f",
    "темное дерево": "#5a3d2b",
    "бордовый": "#6d1f2c",
    "мятный": "#a8d5c2",
    "кремовый": "#f1e6c8",
    "горчичный": "#c49a2c",
    "фиолетовый": "#6c4f8a",
}


def color_hex(color_name: Optional[str]) -> Optional[str]:
    """Hex for a store colour name, or None when the name is missing or unknown."""
    if not color_name:
        return None
    key = color_name.strip().lower().replace("ё", "е")
    return COLOR_HEX.get(key)
