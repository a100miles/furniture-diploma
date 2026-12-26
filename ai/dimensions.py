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


def _roomy(size) -> bool:
    return all(ROOM_M[0] * .5 <= v <= ROOM_M[1] for v in size)


def parse(text: str) -> tuple[list[tuple[float, float]], bool] | None:
    """Readings (a, b) in metres in printed order, and whether the label was metric."""
    compact = text.replace("\u00a0", " ")
    found = _METRIC.search(compact)
    if found:
        a, unit_a, b, unit_b = found.groups()
        unit_a, unit_b = unit_a or unit_b, unit_b or unit_a
        readings = [(x, y) for x in _metres(a, unit_a, b) for y in _metres(b, unit_b, a)]
        readings = [r for r in readings if _roomy(r)]
        if readings:
            return readings, True
    found = _FEET.search(compact)
    if found:
        fa, ia, fb, ib = (int(v) if v else 0 for v in found.groups())
        size = fa * FOOT + ia * INCH, fb * FOOT + ib * INCH
        if ia < 12 and ib < 12 and _roomy(size):
            return [size], False
    found = _DECIMAL_FEET.search(compact)
    if found and _roomy(size := (float(found[1]) * FOOT, float(found[2]) * FOOT)):
        return [size], False
    return None


def labels(lines: list[tuple[str, float, float]]) -> list[Label]:
    """OCR lines (text, centre x, centre y) that read as room sizes."""
    found = []
    for text, x, y in lines:
        parsed = parse(text)
        if parsed:
            found.append(Label(text, x, y, *parsed))
    # Plans often repeat a size in feet under the metric one. The repeat is not another room, and
    # its small quote marks are easily lost: 17'2" x 11'2" reads as 172 x 112. Of two sizes this
    # close, the metric one counts, then the one with a unit, then the upper one.
    found.sort(key=lambda v: (not v.metric, not re.search("[mм]", v.text, re.IGNORECASE), v.y))
    kept: list[Label] = []
    for label in found:
        if not any(abs(k.x - label.x) <= 60 and abs(k.y - label.y) <= 40 for k in kept):
            kept.append(label)
    return kept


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


_AREA = re.compile(r"(?<![\d.,])(\d{1,3}(?:[.,]\d{1,2})?)\s*(?:m²|m2|м²|м2|m\^2|sqm|sq\.?\s?m|кв\.?\s?м)", re.IGNORECASE)
_AREA_FEET = re.compile(r"(?<![\d.,])(\d{2,4}(?:\.\d)?)\s*(?:sq\.?\s?ft|sqft|ft²|ft2|sf\b)", re.IGNORECASE)
_BARE_AREA = re.compile(r"^\D{0,3}?(\d{1,2}[.,]\d{1,2})$")
_LENGTH = re.compile(r"^(\d{1,2}[ ,.]?\d{3}|\d{3})(?:\s*(?:mm|мм))?$", re.IGNORECASE)
AREA_M2 = (1., 150.)


def areas(lines: list[tuple[str, float, float]]) -> list[tuple[float, bool, float, float]]:
    """Printed floor areas as (square metres, has a unit, x, y). Bare "12,5" is common on plans of
    Kazakh and Russian flats, but it can also be anything else."""
    found = []
    for text, x, y in lines:
        if parse(text):
            continue
        if m := _AREA.search(text):
            value, sure = float(m[1].replace(",", ".")), True
        elif m := _AREA_FEET.search(text):
            value, sure = float(m[1]) * FOOT ** 2, True
        elif m := _BARE_AREA.match(text.strip()):
            value, sure = float(m[1].replace(",", ".")), False
        else:
            continue
        if AREA_M2[0] <= value <= AREA_M2[1]:
            found.append((value, sure, x, y))
    return found


def area_scale(found, floors: list, guess: float | None) -> tuple[float, int] | None:
    """Metres per pixel on which the printed areas of most rooms agree, and how many do.

    found and floors, one mask per room, are in the same pixels. A room with two
    areas in it (its own and the flat's total) offers both, and the agreement picks one."""
    votes = []
    for number, mask in enumerate(floors):
        area = int(mask.sum())
        for value, sure, x, y in found:
            r, c = min(mask.shape[0] - 1, int(y)), min(mask.shape[1] - 1, int(x))
            if mask[max(0, r - 3):r + 4, max(0, c - 3):c + 4].any():
                votes.append((math.sqrt(value / area), number, sure))
    best = None
    for centre, _, _ in votes:
        # Areas are often printed for the room without its niches, so allow 12% of area.
        agree = [v for v in votes if max(v[0], centre) / min(v[0], centre) <= 1.06]
        count, sure = len({v[1] for v in agree}), any(v[2] for v in agree)
        value = sorted(v[0] for v in agree)[len(agree) // 2]
        near = bool(guess) and max(value, guess) / min(value, guess) <= 1.35
        if guess and max(value, guess) / min(value, guess) > 2:
            continue
        # Fewer agreeing rooms need more support from the drawing.
        if (count >= 3 or count == 2 and (sure or near) or count == 1 and sure and near) and (best is None or count > best[1]):
            best = value, count
    return best


def total_scale(found, storeys: list, guess: float) -> tuple[float, int] | None:
    """Metres per pixel from the floor area printed under a plan ("Ground floor 39.3 sq. m"), and how
    many different totals agree. storeys holds one mask per drawn storey, without its outer walls."""
    totals: list[float] = []
    for value, sure, x, y in found:
        r, c = int(y), int(x)
        within = any(r < s.shape[0] and c < s.shape[1] and s[r, c] for s in storeys)
        # The same total is often printed in feet as well.
        if sure and value >= 15 and not within and not any(max(t, value) / min(t, value) < 1.01 for t in totals):
            totals.append(value)
    sizes = [int(s.sum()) for s in storeys]
    sizes += [sum(sizes)] if len(sizes) > 1 else []
    votes = [(math.sqrt(v / a), v) for v in totals for a in sizes if a]
    votes = [v for v in votes if max(v[0], guess) / min(v[0], guess) <= 1.3]
    best = None
    for centre, _ in votes:
        agree = [v for v in votes if max(v[0], centre) / min(v[0], centre) <= 1.03]
        value = sorted(v[0] for v in agree)[len(agree) // 2]
        rank = len({v[1] for v in agree}), -abs(math.log(value / guess))
        if best is None or rank > best[0]:
            best = rank, value
    return (best[1], best[0][0]) if best else None


def lengths(lines: list[tuple[str, float, float]]) -> list[tuple[float, float, float]]:
    """Numbers that can be dimension lines in millimetres ("3 450", "12,300"), in metres."""
    found = []
    for text, x, y in lines:
        m = _LENGTH.match(text.strip())
        value = int(re.sub(r"\D", "", m[1])) / 1000 if m else 0
        if .5 <= value <= 30:
            found.append((value, x, y))
    return found


def length_scale(found, boxes, guess: float) -> tuple[float, int] | None:
    """Metres per pixel from dimension lines. The number stands at the middle of what it measures,
    so it votes with every pair of wall faces around its centre, along x and along y. Only the true
    scale makes many different numbers agree."""
    votes = []
    for vertical in (True, False):  # vertical walls bound horizontal dimensions
        faces = set()
        for b in boxes:
            w, h = b.x1 - b.x0, b.y1 - b.y0
            if (h > w) == vertical:
                faces.update((b.x0, b.x1, (b.x0 + b.x1) / 2) if vertical else (b.y0, b.y1, (b.y0 + b.y1) / 2))
        faces = sorted(faces)
        for n, (value, x, y) in enumerate(found):
            centre, expected = (x if vertical else y), value / guess
            for i, a in enumerate(faces):
                for b in faces[i + 1:]:
                    if expected / 1.6 <= b - a <= expected * 1.6 and abs((a + b) / 2 - centre) <= max(3, .04 * (b - a)):
                        votes.append((value / (b - a), n, round(value, 2)))
    best = None
    for centre, _, _ in votes:
        agree = [v for v in votes if max(v[0], centre) / min(v[0], centre) <= 1.025]
        support = len({v[2] for v in agree}), len({v[1] for v in agree})  # different numbers, then labels
        if best is None or support > best[0]:
            best = support, agree
    if not best or best[0][0] < 3:
        return None
    return sorted(v[0] for v in best[1])[len(best[1]) // 2], best[0][1]
