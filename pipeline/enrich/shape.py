"""Footprint shape: a plain rectangle, or an L made of two rectangles.

Rectangles are given in the item's local frame with the chaise on the right (+x) and
the back at z = -d/2, exactly as spec/conventions.md section 1 requires.
"""

from __future__ import annotations

import re
from typing import Optional

from .text import norm

FLAG_SHAPE_ASSUMED = "shape_assumed"

# Depth from which a modular composition is assumed to contain a chaise or return.
MODULAR_L_MIN_DEPTH_MM = 1400
# From this depth a modular composition is more likely a U or a square than an L.
# The footprint must never claim floor the product really occupies, so such items
# keep their bounding box.
MODULAR_L_MAX_DEPTH_MM = 2300
# Depth given to the main run. Real seat runs are 850-1050 mm deep; taking the top of
# that range keeps the assumed footprint on the safe (larger) side.
SEAT_MM = 1000
# An L is only assumed when at least this much depth remains for the chaise.
CHAISE_MIN_DEPTH_MM = 400
# Chaise width as a share of the total width, clamped to this range (mm).
CHAISE_WIDTH_SHARE = 0.4
CHAISE_WIDTH_MM = (800, 1100)

_LEFT = re.compile(r"\b(лев(ый|ая|ое|ое)|левосторон\w*|лев\.)(?=\W|$)")
_RIGHT = re.compile(r"\b(прав(ый|ая|ое)|правосторон\w*|прав\.)(?=\W|$)")


def round10(value: float) -> int:
    """Round half up to a multiple of 10 (Python's round() is banker's rounding)."""
    return int(value / 10 + 0.5) * 10


def detect_chaise_side(name: str) -> str:
    """"left"/"right" when the name states the corner side, else "either".

    The store writes the side as an adjective ("угол левый", "левый угол"). Words are
    matched whole so that the collection "Леванте" is not read as "левый".
    The stated corner side is taken as the chaise side.
    """
    n = norm(name)
    left, right = bool(_LEFT.search(n)), bool(_RIGHT.search(n))
    if left and not right:
        return "left"
    if right and not left:
        return "right"
    return "either"


def l_shape_rects(w: int, d: int) -> Optional[list[list[int]]]:
    """Two rectangles of an L-shaped sofa inside [-w/2, w/2] x [-d/2, d/2], or None
    when the sofa is too shallow to tell a chaise from the seat, or the chaise would be
    as wide as the sofa. The caller then keeps the bounding box, which is always safe."""
    seat = SEAT_MM
    cw = round10(min(max(CHAISE_WIDTH_SHARE * w, CHAISE_WIDTH_MM[0]), CHAISE_WIDTH_MM[1]))
    if d - seat < CHAISE_MIN_DEPTH_MM or cw >= w:
        return None
    hw, hd = w // 2, d // 2
    main = [-hw, -hd, hw, -hd + seat]
    chaise = [hw - cw, -hd + seat, hw, hd]
    return [main, chaise]


def wants_l_shape(type_id: str, d: int) -> bool:
    if type_id == "sofa.corner":
        return True
    return type_id == "sofa.modular" and MODULAR_L_MIN_DEPTH_MM <= d < MODULAR_L_MAX_DEPTH_MM


def build_shape(type_id: str, name: str, w: int, d: int) -> tuple[dict, float, list[str]]:
    """Return (shape, confidence, flags).

    Confidence: 1.0 for types that are rectangles by definition; lower for assumed
    L-shapes (a modular composition might be a U or a plain run) and for a fallback.
    """
    if not wants_l_shape(type_id, d):
        if type_id != "sofa.modular":
            return {"kind": "rect"}, 1.0, []
        # Shallow modular sofas are straight runs (likely); very deep ones have an
        # unknown shape, so the bounding box is a deliberate over-estimate.
        return {"kind": "rect"}, (0.8 if d < MODULAR_L_MIN_DEPTH_MM else 0.4), []
    rects = l_shape_rects(w, d)
    if rects is None:
        return {"kind": "rect"}, 0.3, []
    conf = 0.5 if type_id == "sofa.modular" else 0.7
    shape = {"kind": "L", "rects_mm": rects, "chaise": detect_chaise_side(name)}
    return shape, conf, [FLAG_SHAPE_ASSUMED]
