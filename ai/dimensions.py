"""Printed room sizes on floor plans ("2.8 m x 4.4 m", "3450 x 2800", "9'2\" x 14'4\"") as a scale cue.

Pure text parsing and matching; the OCR engine lives in ai/floorplan.py. A label only counts when
it lies inside a recognised room and its two numbers agree with that room's drawn proportions.
"""
import math
import re
from dataclasses import dataclass

FOOT = .3048
INCH = .0254
# Agreement between the two axes of one label, and between labels, as a ratio.
AXIS_TOLERANCE = 1.3
LABEL_TOLERANCE = 1.25
ROOM_M = (1., 30.)

_METRIC = re.compile(
    r"(?<![\d.])(\d{1,5}(?:[.,]\d{1,3})?)\s*(mm|cm|m|мм|см|м)?\s*[x×хX*]\s*"
    r"(\d{1,5}(?:[.,]\d{1,3})?)\s*(mm|cm|m|мм|см|м)?(?![\d])", re.IGNORECASE)
_FEET = re.compile(
    r"(\d{1,2})\s*['’′`]\s*(\d{1,2})?\s*[\"”″°]?\s*[x×хX*]\s*(\d{1,2})\s*['’′`]\s*(\d{1,2})?\s*[\"”″°]?")
_DECIMAL_FEET = re.compile(r"(\d{1,2}(?:\.\d)?)\s*(?:ft|f)\s*[x×хX*]\s*(\d{1,2}(?:\.\d)?)\s*(?:ft|f)", re.IGNORECASE)


@dataclass
class Label:
    """Candidate readings of one printed size, in metres. Several when a decimal point may be lost."""
    text: str
    x: float  # centre of the text box, image pixels
    y: float
    readings: list[tuple[float, float]]
    metric: bool


def _metres(number: str, unit: str | None, other: str) -> list[float]:
    value = float(number.replace(",", "."))
    unit = (unit or "").lower()
    if unit in ("mm", "мм"):
        return [value / 1000]
    if unit in ("cm", "см"):
        return [value / 100]
    if unit in ("m", "м"):
        values = [value]
        # OCR often drops the point in "4.0 m": 40 m is no room, 4.0 m may be.
        if "." not in number and "," not in number and 10 <= value < 100:
            values.append(value / 10)
        return values
    # No unit: decide by magnitude, using the larger of the pair so 2800 x 900 stays in millimetres.
    scale = max(value, float(other.replace(",", ".")))
    if scale >= 500:
        return [value / 1000]
    if scale >= 100:
        return [value / 100]
    # Bare small numbers ("1x1", "2 x 3") are too often not sizes; metres need a decimal point.
    return [value] if "." in number or "," in number else []


def parse(text: str) -> tuple[list[tuple[float, float]], bool] | None:
    """Readings (a, b) in metres in printed order, and whether the label was metric."""
    compact = text.replace("\u00a0", " ")
    found = _METRIC.search(compact)
    if found:
        a, unit_a, b, unit_b = found.groups()
        unit_a, unit_b = unit_a or unit_b, unit_b or unit_a
        readings = [(x, y) for x in _metres(a, unit_a, b) for y in _metres(b, unit_b, a)]
        readings = [(x, y) for x, y in readings if all(ROOM_M[0] * .5 <= v <= ROOM_M[1] for v in (x, y))]
        if readings:
            return readings, True
    found = _FEET.search(compact)
    if found:
        fa, ia, fb, ib = (int(v) if v else 0 for v in found.groups())
        if ia < 12 and ib < 12:
            return [(fa * FOOT + ia * INCH, fb * FOOT + ib * INCH)], False
    found = _DECIMAL_FEET.search(compact)
    if found:
        return [(float(found[1]) * FOOT, float(found[2]) * FOOT)], False
    return None


def labels(lines: list[tuple[str, float, float]]) -> list[Label]:
    """OCR lines (text, centre x, centre y) that read as room sizes."""
    found = []
    for text, x, y in lines:
        parsed = parse(text)
        if parsed:
            found.append(Label(text, x, y, *parsed))
    return found


@dataclass
class Fit:
    """A label matched to a room: printed size along the room's x and y axes and metres per pixel."""
    label: Label
    width_m: float
    length_m: float
    mpp: float
    skew: float  # ratio between the two axes' metres per pixel, >= 1


def fit(label: Label, width_px: float, height_px: float) -> Fit | None:
    """Best reading and orientation of a label for a room drawn width_px x height_px, if they agree."""
    best = None
    for a, b in label.readings:
        for w, h in ((a, b), (b, a)):
            sx, sy = w / width_px, h / height_px
            skew = max(sx, sy) / min(sx, sy)
            if best is None or skew < best.skew:
                best = Fit(label, round(w, 2), round(h, 2), math.sqrt(sx * sy), skew)
    return best if best and best.skew <= AXIS_TOLERANCE else None


def consensus(fits: list[Fit]) -> list[Fit]:
    """Drop labels whose scale disagrees with the median of all labels by more than LABEL_TOLERANCE."""
    if len(fits) < 3:
        return fits
    median = sorted(f.mpp for f in fits)[len(fits) // 2]
    return [f for f in fits if max(f.mpp, median) / min(f.mpp, median) <= LABEL_TOLERANCE]
