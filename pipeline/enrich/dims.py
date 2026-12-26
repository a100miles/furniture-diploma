"""Dimension conversion, plausibility ranges and swap detection.

Convention (spec/conventions.md section 1): dims_mm = [w, d, h]; w runs along the wall
the item backs onto, d into the room; w and d are even. For beds the headboard side
is the width, so a bed is narrower than it is deep.
"""

from __future__ import annotations

from typing import NamedTuple, Optional

FLAG_SWAPPED = "dims_swapped_fixed"
FLAG_OUTLIER = "dims_outlier"


class Range(NamedTuple):
    """Inclusive plausible range in mm for width, depth and height."""
    w: tuple[int, int]
    d: tuple[int, int]
    h: tuple[int, int]


# One table for all plausible ranges. Each row is the observed data range (min..max
# over mebel.kz, 4 084 items) widened to what the type can physically be.
# Why disjoint w/d ranges matter: swap detection only fires when the recorded
# (w, d) is out of range and the swapped pair is in range.
PLAUSIBLE_MM: dict[str, Range] = {
    # Sofas: data W 1220-3700, D 580-1260 (straight).
    "sofa.straight": Range((1100, 4000), (550, 1300), (600, 1100)),
    "sofa.corner": Range((1500, 4500), (1000, 3000), (600, 1100)),
    "sofa.modular": Range((1500, 5000), (700, 3600), (600, 1100)),
    "sofa.module": Range((600, 2000), (600, 1500), (600, 1100)),
    "sofa.daybed": Range((1000, 2200), (500, 1200), (500, 1000)),
    "sofa.office": Range((1200, 3000), (600, 1100), (600, 1100)),
    "armchair": Range((550, 1400), (550, 1200), (550, 1200)),
    "office_chair": Range((400, 900), (400, 900), (600, 1400)),
    # Beds: headboard side is the width, so d is always the larger side.
    "bed.double": Range((1400, 2600), (1800, 2600), (200, 1500)),
    "bed.single": Range((700, 1399), (1800, 2600), (200, 1500)),
    "bed.kids": Range((700, 1500), (1500, 2400), (300, 2000)),
    "bed.bunk": Range((700, 1200), (1800, 2400), (1400, 2000)),
    "coffee_table": Range((200, 1800), (200, 1300), (200, 800)),
    "nightstand.floor": Range((300, 700), (300, 600), (300, 800)),
    "nightstand.wall_hung": Range((200, 700), (200, 550), (100, 500)),
    "wardrobe.hinged": Range((300, 3000), (300, 700), (1500, 3000)),
    "wardrobe.sliding": Range((800, 4000), (400, 800), (1800, 2800)),
    "wardrobe.corner": Range((600, 1500), (400, 1500), (1800, 2800)),
    "wardrobe.kids": Range((500, 2500), (300, 700), (600, 2800)),
    "wardrobe.system": Range((400, 3000), (300, 700), (1800, 3000)),
    "cabinet.display": Range((300, 1500), (300, 600), (800, 2400)),
    "shelving.open": Range((250, 2500), (200, 600), (500, 2600)),
    "shelving.kids": Range((300, 2500), (250, 600), (500, 2600)),
    "desk.standard": Range((700, 2200), (400, 1500), (600, 1000)),
    "desk.kids": Range((600, 1800), (400, 1500), (400, 1300)),
    "console.wall": Range((300, 2000), (200, 600), (100, 2400)),
    "dresser": Range((500, 2000), (300, 600), (500, 1300)),
    "tv_stand.floor": Range((500, 3200), (250, 650), (250, 1000)),
    "tv_stand.wall_hung": Range((800, 3200), (250, 600), (100, 600)),
}


def to_even(value: int) -> int:
    """Round up to the next even integer, so the bounding box centre is integral."""
    return value if value % 2 == 0 else value + 1


def cm_to_mm(cm: float) -> int:
    """Centimetres to integer millimetres, rounded to the nearest mm."""
    return int(round(cm * 10))


def _within(value: int, bounds: tuple[int, int]) -> bool:
    return bounds[0] <= value <= bounds[1]


def in_range(type_id: str, w: int, d: int, h: int) -> Optional[bool]:
    """True/False against the type's range, None when the type has no range."""
    rng = PLAUSIBLE_MM.get(type_id)
    if rng is None:
        return None
    return _within(w, rng.w) and _within(d, rng.d) and _within(h, rng.h)


def resolve_dims(type_id: str, width_cm: float, depth_cm: float, height_cm: float) -> tuple[tuple[int, int, int], list[str]]:
    """Convert to mm, fix a swapped width/depth and report flags.

    Returns ((w, d, h), flags). Flags: `dims_swapped_fixed` when the swapped pair
    fits the type's range and the recorded pair does not; `dims_outlier` when
    neither does.
    """
    w, d, h = cm_to_mm(width_cm), cm_to_mm(depth_cm), cm_to_mm(height_cm)
    flags: list[str] = []
    verdict = in_range(type_id, w, d, h)
    if verdict is False:
        if in_range(type_id, d, w, h):
            w, d = d, w
            flags.append(FLAG_SWAPPED)
        else:
            flags.append(FLAG_OUTLIER)
    return (to_even(w), to_even(d), h), flags


def outlier_detail(type_id: str, w: int, d: int, h: int) -> str:
    """Human-readable list of dimensions outside the range, for the report."""
    rng = PLAUSIBLE_MM.get(type_id)
    if rng is None:
        return ""
    parts = []
    for label, value, bounds in (("w", w, rng.w), ("d", d, rng.d), ("h", h, rng.h)):
        if not _within(value, bounds):
            parts.append(f"{label}={value} not in {bounds[0]}..{bounds[1]}")
    return ", ".join(parts)
