"""Floor plan recognition with a CNN, then deterministic geometry.

Our network (ai/training/net.py) labels every pixel as wall, door, window and room type, and
estimates how many metres one pixel covers. Everything after that is plain code: rooms are enclosed
free space and openings are attached to the nearest room edge. The scale comes from what is printed
on the plan when that agrees with the drawing (room sizes, areas, dimension lines), else from the
network. It is a suggestion the user confirms.

Without our weights the older DeepFloorplan model is used: zcemycl/TF2DeepFloorplan (GPL-3.0),
converted by ai/convert_floorplan.py. It knows nothing about metres, so its fallback scale assumes
common door widths and room areas.
"""
import base64
import binascii
import io
import math
from dataclasses import dataclass
from pathlib import Path
from typing import NamedTuple

import numpy as np

from . import dimensions
from .index import Unavailable
from .schemas import FloorPlanAnalysis, PlanOpening, PlanRoom, PlanScale

SIZE = 512
# Room channels. DeepFloorplan never uses the last two.
ROOM_TYPES = {1: "closet", 2: "bathroom", 3: "living", 4: "bedroom", 5: "hall", 6: "balcony", 7: "kitchen", 8: "room"}
WALL, OPENING = 2, 1
# Nominal clear width of an interior door, frame included, used only to suggest a scale.
DOOR_M = 0.85
# Width limits of the planner's doors and windows, in metres (frontend openings.ts LIMITS).
OPENING_M = {"door": (.6, 1.6), "window": (.4, 4.)}
# Rough floor areas of a typical flat's rooms, used only to sanity-check the door scale.
TYPICAL_M2 = {"bedroom": 12., "living": 18., "bathroom": 4., "closet": 2.}
MAX_PIXELS = 40_000_000
MAX_BYTES = 15 * 1024 ** 2


class Reading(NamedTuple):
    """What a model sees in one SIZE x SIZE view of a plan."""
    rooms: np.ndarray  # keys of ROOM_TYPES, 0 outside
    boundary: np.ndarray  # WALL, OPENING or 0
    doors: np.ndarray | None = None  # which openings are doors, if the model can tell
    scale: float | None = None  # metres per pixel of this view
    spread: float = 0.  # typical error of log(scale), as the model judges it


class Segmenter:
    """ONNX Runtime session for DeepFloorplan. Input in 0..1, NHWC, stretched to a square."""
    name = "DeepFloorplan VGG16 (TF2DeepFloorplan, R3D)"
    padded = False
    missing = "The floor plan model is not installed. See docs/ai-service.md."

    def __init__(self, path: Path):
        import onnxruntime as ort

        if not path.exists():
            raise Unavailable(self.missing)
        try:
            opts = ort.SessionOptions()
            opts.log_severity_level = 3
            opts.intra_op_num_threads = 4
            self.session = ort.InferenceSession(str(path), opts, providers=["CPUExecutionProvider"])
        except Exception as exc:
            raise Unavailable("Cannot load the floor plan model.") from exc

    def __call__(self, pixels: np.ndarray) -> tuple[np.ndarray, np.ndarray]:
        """pixels: SIZE x SIZE x 3 float32 in 0..1. Returns (room class, boundary class) maps."""
        try:
            rooms, boundary = self.session.run(["rooms", "boundary"], {"image": pixels[None]})
        except Exception as exc:
            raise Unavailable("Floor plan inference failed.") from exc
        return Reading(rooms[0].argmax(-1), boundary[0].argmax(-1))


class PlanNet(Segmenter):
    """Our network, exported by ai/training/export_plans.py. The view keeps the plan's proportions."""
    name = "aula PlanNet (ResNet-34 U-Net; ResPlan, SpatialLM, CubiCasa5K)"
    padded = True

    def __call__(self, pixels: np.ndarray) -> Reading:
        try:
            boundary, rooms, scale = self.session.run(["boundary", "rooms", "scale"],
                                                      {"image": pixels.transpose(2, 0, 1)[None]})
        except Exception as exc:
            raise Unavailable("Floor plan inference failed.") from exc
        parts = boundary[0].argmax(0)  # background, door, window, wall
        return Reading(rooms[0].argmax(0), np.array([0, OPENING, OPENING, WALL])[parts], parts == 1,
                       math.exp(scale[0, 0]), math.exp(scale[0, 1]))


def load_segmenter(data: Path) -> Segmenter:
    own = data / "plan" / "plan_net.onnx"
    return PlanNet(own) if own.exists() else Segmenter(data / "dfp" / "floorplan.onnx")


class Reader:
    """RapidOCR (PaddleOCR PP-OCR models in ONNX, Apache-2.0) for printed room sizes."""
    name = "RapidOCR 1.4 (PP-OCR, ONNX)"

    def __init__(self):
        try:
            from rapidocr_onnxruntime import RapidOCR

            # More threads oversubscribe this laptop's CPU and are several times slower.
            self.engine = RapidOCR(intra_op_num_threads=4, inter_op_num_threads=1)
        except Exception as exc:
            raise Unavailable("OCR is not installed. Install rapidocr_onnxruntime.") from exc

    def __call__(self, image) -> list[tuple[str, float, float]]:
        """Text lines with the centre of their box, in image pixels."""
        try:
            found, _ = self.engine(np.asarray(image), use_cls=False)
        except Exception as exc:
            raise Unavailable("OCR failed.") from exc
        return [(text, sum(p[0] for p in box) / 4, sum(p[1] for p in box) / 4)
                for box, text, confidence in found or [] if confidence >= .5]


def decode(data: str):
    """A base64 PNG, JPEG or WebP (data URL or bare) as an RGB image on white."""
    from PIL import Image, UnidentifiedImageError

    if data.startswith("data:"):
        header, _, data = data.partition(",")
        if not header.endswith(";base64") or header[5:].split(";")[0] not in ("image/png", "image/jpeg", "image/webp"):
            raise ValueError("Send a PNG, JPEG or WebP image.")
    try:
        raw = base64.b64decode(data, validate=True)
    except (binascii.Error, ValueError):
        raise ValueError("The image is not valid base64.") from None
    if len(raw) > MAX_BYTES:
        raise ValueError("The image is larger than 15 MB.")
    try:
        image = Image.open(io.BytesIO(raw))
        if image.format not in ("PNG", "JPEG", "WEBP"):
            raise ValueError("Send a PNG, JPEG or WebP image.")
        if image.width * image.height > MAX_PIXELS:
            raise ValueError("The image has too many pixels.")
        if min(image.size) < 48:
            raise ValueError("Use a larger floor plan image.")
        image = image.convert("RGBA")
    except (UnidentifiedImageError, OSError, Image.DecompressionBombError):
        raise ValueError("Couldn’t decode the image.") from None
    white = Image.new("RGBA", image.size, "white")
    return Image.alpha_composite(white, image).convert("RGB")


def prepare(image, padded=False) -> tuple[np.ndarray, float, float]:
    """The model's square view, and how many image pixels one of its pixels covers along x and y.

    padded: keep the proportions and fill the right or bottom with the page colour. Else stretch."""
    from PIL import Image

    if not padded:
        view = np.asarray(image.resize((SIZE, SIZE), Image.BILINEAR), np.float32) / 255
        return view, image.width / SIZE, image.height / SIZE
    step = max(image.size) / SIZE
    w, h = max(1, round(image.width / step)), max(1, round(image.height / step))
    small = np.asarray(image.resize((w, h), Image.BOX if step > 1 else Image.BILINEAR), np.float32) / 255
    edge = np.concatenate([small[0], small[-1], small[:, 0], small[:, -1]])
    view = np.empty((SIZE, SIZE, 3), np.float32)
    view[:] = np.median(edge, axis=0)
    view[:h, :w] = small
    return view, step, step


@dataclass
class Box:
    x0: int
    y0: int
    x1: int  # exclusive
    y1: int


def largest_rectangle(mask: np.ndarray) -> Box:
    """Largest axis-aligned rectangle of True cells (histogram method)."""
    rows, cols = mask.shape
    heights = np.zeros(cols, int)
    best, box = 0, Box(0, 0, 0, 0)
    for r in range(rows):
        heights = np.where(mask[r], heights + 1, 0)
        stack: list[int] = []
        for c in range(cols + 1):
            h = heights[c] if c < cols else 0
            while stack and heights[stack[-1]] >= h:
                top = stack.pop()
                left = stack[-1] + 1 if stack else 0
                area = heights[top] * (c - left)
                if area > best:
                    best, box = area, Box(left, r - heights[top] + 1, c, r + 1)
            stack.append(c)
    return box


@dataclass
class Gap:
    """A door or window candidate in model pixels. x1 and y1 are exclusive."""
    x0: int
    y0: int
    x1: int
    y1: int
    horizontal: bool
    bridged: bool  # a break between collinear wall runs, the way doorways are drawn
    interior: bool = False  # rooms on both sides
    door: bool | None = None  # what the model calls it, if it can tell doors from windows

    @property
    def span(self):
        return (self.x1 - self.x0) if self.horizontal else (self.y1 - self.y0)


def runs(row: np.ndarray) -> tuple[np.ndarray, np.ndarray]:
    """Starts and exclusive ends of True runs in a 1-D mask."""
    steps = np.diff(np.concatenate([[0], row.astype(np.int8), [0]]))
    return np.flatnonzero(steps == 1), np.flatnonzero(steps == -1)


def wall_thickness(walls: np.ndarray) -> int:
    """Typical wall thickness in model pixels: the median short run of wall across rows and columns."""
    lengths = []
    for grid in (walls, walls.T):
        for row in grid:
            starts, ends = runs(row)
            lengths.extend(int(v) for v in ends - starts if 2 <= v <= 24)
    return int(np.median(lengths)) if lengths else 6


def across(column: np.ndarray, middle: int) -> int:
    """Length of the wall run through the given line of a column, searching a few lines either way."""
    for offset in (0, -1, 1, -2, 2, -3, 3):
        at = middle + offset
        if 0 <= at < len(column) and column[at]:
            starts, ends = runs(column)
            k = np.searchsorted(starts, at, side="right") - 1
            return int(ends[k] - starts[k])
    return 0


def bridge(barrier: np.ndarray, thickness: int) -> tuple[np.ndarray, list[Gap]]:
    """Close doorways. A doorway is a break of at most 14% of the image between two wall runs on
    one line, one of which runs along the wall (longer than a wall crossing). The break must
    repeat on neighbouring lines, across the wall's thickness."""
    closed = barrier.copy()
    long_run, min_gap, max_gap = 3 * thickness, max(8, int(1.5 * thickness)), int(SIZE * .14)
    records = []
    for horizontal, grid in ((True, barrier), (False, barrier.T)):
        for line, row in enumerate(grid):
            starts, ends = runs(row)
            for k in range(len(starts) - 1):
                lo, hi = int(ends[k]), int(starts[k + 1])
                before, after = ends[k] - starts[k], ends[k + 1] - starts[k + 1]
                if min_gap <= hi - lo <= max_gap and max(before, after) >= long_run and min(before, after) >= 2:
                    records.append((horizontal, line, lo, hi))
    clusters: list[list[tuple]] = []
    for record in records:  # already ordered by orientation, then line
        horizontal, line, lo, hi = record
        for cluster in clusters[-40:]:
            h, last, a, b = cluster[-1]
            if h == horizontal and last == line - 1 and abs(a - lo) <= 3 and abs(b - hi) <= 3:
                cluster.append(record)
                break
        else:
            clusters.append([record])
    gaps = []
    for cluster in clusters:
        horizontal = cluster[0][0]
        lo = int(np.median([r[2] for r in cluster]))
        hi = int(np.median([r[3] for r in cluster]))
        first, last = cluster[0][1], cluster[-1][1] + 1
        grid = barrier if horizontal else barrier.T
        # The break must cross the whole wall: as many lines as the thinner wall end is thick.
        ends = [across(grid[:, column], (first + last) // 2) for column in (lo - 1, hi)]
        if not 2 <= last - first <= 2 * thickness + 2 or last - first < min(ends) - 2:
            continue
        view = closed if horizontal else closed.T
        view[first:last, lo:hi] = True
        gaps.append(Gap(lo, first, hi, last, True, True) if horizontal else Gap(first, lo, last, hi, False, True))
    return closed, gaps


BREAK_M = 1.  # the widest unmarked break in a wall that still separates two rooms


def enclose(reading: Reading, boundary: np.ndarray, thickness: int) -> tuple[np.ndarray, list[Gap]]:
    """Walls and openings as one barrier around every room, and the breaks closed for it.

    A model that marks doors leaves few breaks. Wider ones are corridors and open plans, so only
    narrow breaks are closed. On 60 real validation plans that raised the share of enclosed areas
    that are rooms from 50% to 77%, and found as many rooms."""
    from scipy import ndimage

    size = 5 if reading.doors is None else 7
    barrier = ndimage.binary_opening(boundary > 0, structure=np.ones((2, 2)))
    barrier = ndimage.binary_closing(barrier, structure=np.ones((size, size)))
    closed, gaps = bridge(barrier, thickness)
    if reading.doors is None or not reading.scale:
        return closed, gaps
    gaps = [g for g in gaps if g.span * reading.scale <= BREAK_M]
    for g in gaps:
        barrier[g.y0:g.y1, g.x0:g.x1] = True
    return barrier, gaps


def model_openings(reading: Reading, walls: np.ndarray, thickness: int) -> list[Gap]:
    """Doors and windows as the model marks them, cut to the thickness of the wall they are in."""
    from scipy import ndimage

    found = []
    for door in (True, False):
        mask = (reading.boundary == OPENING) & (reading.doors == door)
        comps, _ = ndimage.label(ndimage.binary_closing(mask, np.ones((5, 5))))
        for ys, xs in filter(None, ndimage.find_objects(comps)):
            x0, y0, x1, y1 = xs.start, ys.start, xs.stop, ys.stop
            w, h = x1 - x0, y1 - y0
            if max(w, h) < 5:
                continue
            horizontal = w >= h
            if max(w, h) < 1.5 * min(w, h):  # nearly square: the walls beside it tell the direction
                beside = [walls[y0:y1, max(0, x0 - 3):x0], walls[y0:y1, x1:x1 + 3]]
                above = [walls[max(0, y0 - 3):y0, x0:x1], walls[y1:y1 + 3, x0:x1]]
                a, b = (sum(float(p.mean()) for p in side if p.size) for side in (beside, above))
                horizontal = a > b if a != b else horizontal
            grid = walls if horizontal else walls.T
            (a0, a1), (c0, c1) = ((x0, x1), (y0, y1)) if horizontal else ((y0, y1), (x0, x1))
            ends = []
            for strip in (grid[:, max(0, a0 - 3):a0], grid[:, a1:a1 + 3]):
                starts, stops = runs(strip.any(1)) if strip.size else ([], [])
                for s, e in zip(starts, stops):
                    # A perpendicular wall shows as a long run and says nothing about this one.
                    if s < c1 and e > c0 and e - s <= 2 * thickness + 2:
                        ends.append((int(s), int(e)))
            if ends:
                c0, c1 = (round(float(np.mean(v))) for v in zip(*ends))
            found.append(Gap(a0, c0, a1, c1, True, False, door=door) if horizontal
                         else Gap(c0, a0, c1, a1, False, False, door=door))
    return found


def segment_rooms(reading: Reading, thickness: int):
    """Enclosed free regions the model labels as a room, largest first, and the doorways closed."""
    from scipy import ndimage

    room_map = reading.rooms
    barrier, doorways = enclose(reading, reading.boundary, thickness)
    labels, _ = ndimage.label(~barrier)
    edge = set(np.unique(np.concatenate([labels[0], labels[-1], labels[:, 0], labels[:, -1]]))) - {0}
    found = []
    for index, region in enumerate(ndimage.find_objects(labels), start=1):
        if region is None or index in edge:
            continue
        mask = labels[region] == index
        area = int(mask.sum())
        if area < SIZE * SIZE * .003:
            continue
        kinds = np.bincount(room_map[region][mask], minlength=9)
        if kinds[0] > area * .6:
            continue  # free space the model does not consider a room (outside, stairwell)
        kind = int(kinds[1:].argmax()) + 1
        ys, xs = region
        bbox = Box(xs.start, ys.start, xs.stop, ys.stop)
        fill = area / ((bbox.x1 - bbox.x0) * (bbox.y1 - bbox.y0))
        rect = bbox
        if fill < .92:
            inner = largest_rectangle(mask)
            rect = Box(inner.x0 + bbox.x0, inner.y0 + bbox.y0, inner.x1 + bbox.x0, inner.y1 + bbox.y0)
        found.append(dict(index=index, kind=ROOM_TYPES.get(kind, "room"), rect=rect, fill=fill, area=area))
    return sorted(found, key=lambda r: -r["area"]), labels, doorways, barrier


def marked(boundary: np.ndarray, doors: np.ndarray | None = None) -> list[Gap]:
    """Openings the model marks. DeepFloorplan has one class for them, mostly used for windows."""
    from scipy import ndimage

    opening = boundary == OPENING
    parts = [(None, opening)] if doors is None else [(True, opening & doors), (False, opening & ~doors)]
    found = []
    for door, mask in parts:
        comps, _ = ndimage.label(mask, structure=np.ones((3, 3)))
        for ys, xs in filter(None, ndimage.find_objects(comps)):
            w, h = xs.stop - xs.start, ys.stop - ys.start
            if max(w, h) >= 6:
                found.append(Gap(xs.start, ys.start, xs.stop, ys.stop, w >= h, False, door=door))
    return found


def sides(gap: Gap, room_map: np.ndarray, reach: int) -> bool:
    """True when the model labels floor of some room type on both faces of the gap."""
    if gap.horizontal:
        a, b = gap.x0 + gap.span // 4, gap.x1 - gap.span // 4
        faces = [room_map[max(0, gap.y0 - reach):gap.y0, a:b], room_map[gap.y1:gap.y1 + reach, a:b]]
    else:
        a, b = gap.y0 + gap.span // 4, gap.y1 - gap.span // 4
        faces = [room_map[a:b, max(0, gap.x0 - reach):gap.x0], room_map[a:b, gap.x1:gap.x1 + reach]]
    return all(face.size and (face > 0).mean() > .5 for face in faces)


def from_doors(gaps: list[Gap], sx: float, sy: float) -> tuple[float | None, int, float]:
    """Metres per image pixel from the median interior door, the doors used and their spread."""
    spans = sorted(g.span * (sx if g.horizontal else sy) for g in gaps if g.interior)
    if not spans:
        return None, 0, 0.
    median = float(np.median(spans))
    return DOOR_M / median, len(spans), (spans[-1] - spans[0]) / median


def from_rooms(rooms: list[dict], sx: float, sy: float) -> float | None:
    """Metres per image pixel that would give each recognised room its typical floor area."""
    values = [math.sqrt(TYPICAL_M2[r["kind"]] / (r["area"] * sx * sy)) for r in rooms if r["kind"] in TYPICAL_M2]
    return float(np.median(values)) if values else None


def estimate_scale(gaps: list[Gap], rooms: list[dict], sx: float, sy: float) -> PlanScale:
    """Doors give the scale. Typical room areas only catch a door estimate that is far off,
    or stand in when no door is found. Either way the user confirms the size."""
    doors, count, spread = from_doors(gaps, sx, sy)
    typical = from_rooms(rooms, sx, sy)
    plural = "s" if count != 1 else ""
    if doors and (not typical or 1 / 1.6 <= doors / typical <= 1.6):
        confidence = "medium" if count >= 3 and spread < .6 else "low"
        return PlanScale(metres_per_pixel=doors, source="doors", doors_used=count, confidence=confidence,
                         basis=f"Median of {count} interior door{plural}, assuming {DOOR_M} m each.")
    if typical:
        reason = (f"The {count} door{plural} found disagreed with typical room sizes" if doors
                  else "No interior doors were found")
        return PlanScale(metres_per_pixel=typical, source="typical", doors_used=0, confidence="low",
                         basis=f"{reason}, so typical room areas were used. Measure one wall.")
    return PlanScale(metres_per_pixel=None, doors_used=0, confidence="none",
                     basis="No interior doors were found. Enter the room width.")


def drawn_scale(reading: Reading, sx: float) -> PlanScale | None:
    """The network's own estimate, for views that keep the proportions."""
    if not reading.scale:
        return None
    # The model's Laplace spread is about its median error; calibrated on held-out plans.
    return PlanScale(metres_per_pixel=reading.scale / sx, source="learned", doors_used=0,
                     confidence="medium" if reading.spread < .08 else "low",
                     basis="Estimated from the drawing itself by the network trained on plans of known size. Measure one wall.")


# How far a scale read from the plan may be from the network's estimate, as a ratio. A larger
# difference means the numbers were misread or belong to something else.
DOUBT = 1.4


def plausible(mpp: float, guess: float | None) -> bool:
    return not guess or max(mpp, guess) / min(mpp, guess) <= DOUBT


def whole_floor(mask: np.ndarray, boundary: np.ndarray) -> np.ndarray:
    """A room up to its walls: closing gaps in the walls also covers the floor next to them."""
    from scipy import ndimage

    return ndimage.binary_dilation(mask, iterations=2) & (boundary == 0)


def storeys(barrier: np.ndarray, thickness: int) -> list[np.ndarray]:
    """Every separate outline on the sheet, filled up to the inner face of its outer walls."""
    from scipy import ndimage

    outlines, count = ndimage.label(barrier, structure=np.ones((3, 3)))
    found = []
    for index in range(1, count + 1):
        outline = outlines == index
        floor = ndimage.binary_fill_holes(outline) & ~outline
        if floor.sum() >= SIZE * SIZE * .02:
            # Closing the floors over the walls between rooms leaves the outer walls out.
            size = 2 * thickness + 1
            found.append(ndimage.binary_closing(floor, np.ones((size, size))) | floor)
    return found


def printed_scale(lines, floors: list[np.ndarray], boxes, sx: float, sy: float, guess: float | None,
                  outlines: list[np.ndarray] = ()) -> PlanScale | None:
    """The scale from printed areas or dimension lines. guess is the network's estimate, which tells
    a plausible reading from a chance agreement of numbers. outlines are the drawn storeys."""
    areas = [(value, sure, x / sx, y / sy) for value, sure, x, y in dimensions.areas(lines)]
    found = dimensions.area_scale(areas, floors, guess and guess * sx)
    if found:
        mpp, count = found
        return PlanScale(metres_per_pixel=mpp / math.sqrt(sx * sy), source="printed", labels_used=count, doors_used=0,
                         confidence="high" if count >= 3 else "medium",
                         basis=f"Scale based on the printed areas of {count} room{'s' if count != 1 else ''}.")
    if guess and abs(sx - sy) < 1e-6:
        chains = [(value, x / sx, y / sy) for value, x, y in dimensions.lengths(lines)]
        found = dimensions.length_scale(chains, boxes, guess * sx)
        if found:
            mpp, count = found
            return PlanScale(metres_per_pixel=mpp / sx, source="printed", labels_used=count, doors_used=0,
                             confidence="high" if count >= 4 else "medium", basis=f"Scale based on {count} printed dimensions.")
        found = dimensions.total_scale(areas, outlines, guess * sx)
        if found:
            mpp, count = found
            return PlanScale(metres_per_pixel=mpp / sx, source="printed", labels_used=count, doors_used=0,
                             confidence="high" if count >= 2 else "medium",
                             basis="Scale based on the total floor area printed on the plan.")
    return None


def attach(rect: Box, gap: Gap, tolerance: int):
    """The wall of rect this opening sits in, with its centre and width as fractions of that wall."""
    if gap.horizontal:
        a, b, length = max(rect.x0, gap.x0) - rect.x0, min(rect.x1, gap.x1) - rect.x0, rect.x1 - rect.x0
        middle = (gap.y0 + gap.y1) / 2
        wall = "back" if abs(middle - rect.y0) <= tolerance else "front" if abs(middle - rect.y1) <= tolerance else None
    else:
        a, b, length = max(rect.y0, gap.y0) - rect.y0, min(rect.y1, gap.y1) - rect.y0, rect.y1 - rect.y0
        middle = (gap.x0 + gap.x1) / 2
        wall = "left" if abs(middle - rect.x0) <= tolerance else "right" if abs(middle - rect.x1) <= tolerance else None
    if not wall or b - a < gap.span * .5:
        return None
    return wall, (a + b) / 2 / length, (b - a) / length


def tidy(openings: list[PlanOpening], walls_m: dict[str, float]) -> list[PlanOpening]:
    """Merge overlapping openings on one wall (the wider wins) and, with a scale, drop any outside the
    planner's limits. Doors first, at most 4 doors and 6 windows."""
    limits = {"door": OPENING_M["door"], "window": OPENING_M["window"]}
    kept: list[PlanOpening] = []
    for o in sorted(openings, key=lambda o: (o.kind != "door", -o.span)):
        if walls_m[o.wall]:
            low, high = limits[o.kind]
            if not low <= o.span * walls_m[o.wall] <= high:
                continue
        a, b = o.centre - o.span / 2, o.centre + o.span / 2
        if any(k.wall == o.wall and a < k.centre + k.span / 2 and k.centre - k.span / 2 < b for k in kept):
            continue
        kept.append(o)
    doors = [o for o in kept if o.kind == "door"][:4]
    return doors + [o for o in kept if o.kind == "window"][:6]


def printed_sizes(lines, rooms: list[dict], labels: np.ndarray, sx: float, sy: float) -> dict[int, dimensions.Fit]:
    """Room index -> the printed size that lies inside that room and matches its drawn proportions.
    Metric labels win over imperial ones in the same room, then the closer fit."""
    by_index = {r["index"]: r for r in rooms}
    found: dict[int, dimensions.Fit] = {}
    for label in dimensions.labels(lines):
        row, col = min(SIZE - 1, int(label.y / sy)), min(SIZE - 1, int(label.x / sx))
        window = labels[max(0, row - 3):row + 4, max(0, col - 3):col + 4]
        hits = [int(v) for v in np.unique(window) if int(v) in by_index]
        if len(hits) != 1:
            continue  # on a wall between rooms, or outside every room
        room = by_index[hits[0]]
        rect = room["rect"]
        if room["fill"] < .92:
            continue  # printed sizes of L-shaped rooms describe the outline, not the inner rectangle
        match = dimensions.fit(label, (rect.x1 - rect.x0) * sx, (rect.y1 - rect.y0) * sy)
        current = found.get(room["index"])
        if match and (not current or (match.label.metric, -match.skew) > (current.label.metric, -current.skew)):
            found[room["index"]] = match
    kept = dimensions.consensus(list(found.values()))
    return {index: f for index, f in found.items() if f in kept}


def analyze(image, segmenter, reader=None) -> FloorPlanAnalysis:
    """Coordinates in the response are pixels of the image as sent. reader is optional OCR."""
    width, height = image.size
    pixels, sx, sy = prepare(image, getattr(segmenter, "padded", False))
    reading = Reading(*segmenter(pixels))
    room_map, boundary = reading.rooms, reading.boundary
    thickness = wall_thickness(boundary == WALL)
    rooms, labels, doorways, closed = segment_rooms(reading, thickness)
    gaps = doorways + marked(boundary, reading.doors)
    for gap in gaps:
        gap.interior = sides(gap, room_map, thickness + 6)
    learned = drawn_scale(reading, sx)
    scale = learned or estimate_scale(gaps, rooms, sx, sy)
    printed, notes = {}, []
    if reader:
        try:
            lines = reader(image)
            printed = {k: f for k, f in printed_sizes(lines, rooms, labels, sx, sy).items()
                       if plausible(f.mpp, learned and learned.metres_per_pixel)}
            if not printed:
                from .apartment import wall_boxes
                scale = printed_scale(lines, [whole_floor(labels == r["index"], boundary) for r in rooms], wall_boxes(boundary == WALL, thickness), sx, sy,
                                      learned and learned.metres_per_pixel, storeys(closed, thickness)) or scale
        except Unavailable as exc:
            notes.append(f"{exc} Sizes are estimated from the drawing.")
    if printed:
        fits = list(printed.values())
        metric = [f for f in fits if f.label.metric] or fits
        count = len(metric)
        sample = metric[0].label.text
        scale = PlanScale(metres_per_pixel=float(np.median([f.mpp for f in metric])), source="printed",
                          labels_used=count, doors_used=0, confidence="high" if count >= 2 else "medium",
                          basis=f"Read from {count} printed room size{'s' if count != 1 else ''} "
                                f"(for example “{sample}”).")
    mpp = scale.metres_per_pixel
    result = FloorPlanAnalysis(model=segmenter.name, image_width=width, image_height=height, scale=scale)
    for number, room in enumerate(rooms[:30], start=1):
        rect = room["rect"]
        px_w, px_h = (rect.x1 - rect.x0) * sx, (rect.y1 - rect.y0) * sy
        sides_m = {"back": px_w * (mpp or 0), "front": px_w * (mpp or 0),
                   "left": px_h * (mpp or 0), "right": px_h * (mpp or 0)}
        openings = []
        for gap in gaps:
            hit = attach(rect, gap, thickness + 6)
            if hit:
                wall, centre, span = hit
                # Doorways are breaks in the wall line; opening-class pixels on an outer wall are windows.
                kind = "door" if gap.door or gap.door is None and (gap.bridged or gap.interior) else "window"
                openings.append(PlanOpening(kind=kind, wall=wall, centre=round(centre, 4), span=round(span, 4)))
        openings = tidy(openings, sides_m)
        metres = (lambda v: round(v * mpp, 2)) if mpp else (lambda v: None)
        own = printed.get(room["index"])
        result.rooms.append(PlanRoom(
            id=f"r{number}", type=room["kind"], x=round(rect.x0 * sx, 1), y=round(rect.y0 * sy, 1),
            width=round(px_w, 1), height=round(px_h, 1), rectangular=room["fill"] >= .92,
            width_m=own.width_m if own else metres(px_w), length_m=own.length_m if own else metres(px_h),
            printed=bool(own), openings=openings))
    if mpp and scale.source != "printed" and not all(
            1 <= r.width_m <= 50 and 1 <= r.length_m <= 50 for r in result.rooms[:3]):
        result.scale = PlanScale(metres_per_pixel=None, doors_used=scale.doors_used, confidence="none",
                                 basis="The estimated scale gave implausible room sizes. Enter the room width.")
        for r in result.rooms:
            r.width_m = r.length_m = None
    if not result.rooms:
        result.warnings.append("No enclosed rooms were recognised. Draw the room by hand.")
    if any(not r.rectangular for r in result.rooms):
        result.warnings.append("Some rooms are not rectangular. The largest rectangle inside them is used.")
    result.warnings.extend(notes)
    if result.scale.source == "printed":
        result.warnings.append("Sizes were read from text on the plan. Check them against the drawing.")
    elif result.scale.metres_per_pixel:
        result.warnings.append("Sizes are estimated from the drawing. Check them with a tape measure.")
    if any(r.openings for r in result.rooms):
        result.warnings.append("Doors and windows are guessed from the drawing. Check each one.")
    return result
