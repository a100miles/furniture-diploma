"""Enrichment of one raw row, and of a whole list."""

from __future__ import annotations

from typing import Any, Optional

from . import dims as dims_mod
from .classify import classify
from .colors import color_hex
from .family import family_id
from .shape import build_shape
from .taxonomy import role_of
from .text import clean_name

FLAG_NEEDS_REVIEW = "needs_review"
FLAG_ORDER = ["needs_review", "dims_swapped_fixed", "dims_outlier", "shape_assumed"]

# Below this type confidence a product is not used without a human check.
MIN_TYPE_CONFIDENCE = 0.6

# Mount height (mm) of wall-hung types. Documented defaults: bedside tables and TV
# units hang at 300 mm, consoles/shelves at 750 mm (above a desk or radiator).
WALL_HUNG_BOTTOM_MM: dict[str, int] = {
    "nightstand.wall_hung": 300,
    "tv_stand.wall_hung": 300,
    "console.wall": 750,
}
# Top of any wall-hung item stays under this height (mm); tall hung cabinets are lowered.
WALL_HUNG_MAX_TOP_MM = 2400
# A "console" at least this tall is a floor-standing table with legs, not a shelf.
FLOOR_CONSOLE_MIN_HEIGHT_MM = 600


def bottom_mm(type_id: str, height_mm: int) -> int:
    """0 for floor-standing types, else the mount height (see WALL_HUNG_BOTTOM_MM)."""
    default = WALL_HUNG_BOTTOM_MM.get(type_id)
    if default is None:
        return 0
    if type_id == "console.wall":
        if height_mm >= 1000:  # wall cabinet: keep its top under the ceiling zone
            return max(0, min(default, WALL_HUNG_MAX_TOP_MM - height_mm))
        if height_mm >= FLOOR_CONSOLE_MIN_HEIGHT_MM:  # console table on legs
            return 0
    return default


def _ordered_flags(flags: set[str]) -> list[str]:
    return [f for f in FLAG_ORDER if f in flags]


def enrich_item(row: dict[str, Any]) -> tuple[dict[str, Any], list[str]]:
    """Enrich one raw row. Returns (product, review_reasons).

    `review_reasons` is empty unless the product carries `needs_review`; it is kept out
    of the product (the schema has no field for it) and goes into the report.
    """
    pid = f"{row['store']}-{row['external_id']}"
    raw = tuple(row.get(k) for k in ("width_cm", "depth_cm", "height_cm"))
    if any(v is None or v <= 0 for v in raw):
        raise ValueError(f"{pid}: missing or non-positive dimension {raw}")

    name = clean_name(row["name"])
    raw_mm = tuple(dims_mod.cm_to_mm(v) for v in raw)
    cls = classify(row.get("source_category") or "", name, raw_mm)
    (w, d, h), flags_list = dims_mod.resolve_dims(cls.type_id, *raw)
    flags = set(flags_list)
    reasons: list[str] = []

    shape, shape_conf, shape_flags = build_shape(cls.type_id, name, w, d)
    flags.update(shape_flags)

    if cls.type_id == "unknown":
        reasons.append("unknown type: " + "; ".join(cls.reasons))
    if cls.contradiction:
        reasons.append("contradictory signals: " + "; ".join(cls.reasons[1:]))
    if cls.confidence < MIN_TYPE_CONFIDENCE and cls.type_id != "unknown":
        reasons.append(f"low type confidence {cls.confidence}")
    if dims_mod.FLAG_OUTLIER in flags:
        reasons.append("dimensions out of range: " + dims_mod.outlier_detail(cls.type_id, w, d, h))
    if reasons:
        flags.add(FLAG_NEEDS_REVIEW)

    product: dict[str, Any] = {
        "id": pid,
        "store": row["store"],
        "external_id": str(row["external_id"]),
        "name": name,
    }
    if row.get("url"):
        product["url"] = row["url"]
    product["image_urls"] = list(row.get("image_urls") or [])
    product["category"] = row["category"]
    product["source_category"] = row.get("source_category") or ""
    product["type"] = cls.type_id
    product["role"] = role_of(cls.type_id)
    product["dims_mm"] = [w, d, h]
    product["price_kzt"] = int(row["price_kzt"])
    if row.get("color"):
        product["color_name"] = row["color"]
        hx: Optional[str] = color_hex(row["color"])
        if hx:
            product["color_hex"] = hx
    if row.get("material"):
        product["material"] = row["material"]
    product["family_id"] = family_id(row["store"], name, (w, d, h))
    product["shape"] = shape
    product["bottom_mm"] = bottom_mm(cls.type_id, h)
    product["flags"] = _ordered_flags(flags)
    product["confidence"] = {"type": cls.confidence, "shape": shape_conf}
    if row.get("scraped_at"):
        product["scraped_at"] = row["scraped_at"]
    return product, reasons


def enrich_all(rows: list[dict[str, Any]]) -> tuple[list[dict[str, Any]], dict[str, list[str]]]:
    """Enrich every row in input order. Returns (products, {product id: review reasons})."""
    products: list[dict[str, Any]] = []
    reasons: dict[str, list[str]] = {}
    for row in rows:
        product, why = enrich_item(row)
        products.append(product)
        if why:
            reasons[product["id"]] = why
    return products, reasons
