"""Floor plan recognition with a DeepFloorplan CNN, then deterministic geometry.

The CNN labels every pixel: wall, opening (door or window, one class) and room type. Everything
after that is plain code: rooms are enclosed free space, openings are attached to the nearest
room edge, and metric scale is estimated from interior door widths. The scale is a suggestion the
user confirms; the CNN itself knows nothing about metres.

Model: zcemycl/TF2DeepFloorplan (GPL-3.0), converted by ai/convert_floorplan.py.
"""
import base64
import binascii
import io
import math
from dataclasses import dataclass
from pathlib import Path

import numpy as np

from . import dimensions
from .index import Unavailable
from .schemas import FloorPlanAnalysis, PlanOpening, PlanRoom, PlanScale

SIZE = 512
# Room channels of the model (6-8 unused in training).
ROOM_TYPES = {1: "closet", 2: "bathroom", 3: "living", 4: "bedroom", 5: "hall", 6: "balcony"}
WALL, OPENING = 2, 1
# Nominal clear width of an interior door, frame included, used only to suggest a scale.
DOOR_M = 0.85
# Width limits of the planner's doors and windows, in metres (frontend openings.ts LIMITS).
OPENING_M = {"door": (.6, 1.6), "window": (.4, 4.)}
# Rough floor areas of a typical flat's rooms, used only to sanity-check the door scale.
TYPICAL_M2 = {"bedroom": 12., "living": 18., "bathroom": 4., "closet": 2.}
MAX_PIXELS = 40_000_000
MAX_BYTES = 15 * 1024 ** 2


class Segmenter:
    """ONNX Runtime session for the converted model. Input in 0..1, NHWC."""
    name = "DeepFloorplan VGG16 (TF2DeepFloorplan, R3D)"

    def __init__(self, path: Path):
        import onnxruntime as ort

        if not path.exists():
            raise Unavailable("The floor plan model is not installed. Run ai/convert_floorplan.py.")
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
        return rooms[0].argmax(-1), boundary[0].argmax(-1)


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


def prepare(image) -> np.ndarray:
    """Stretch to the model's square input, as in training."""
    from PIL import Image

    return np.asarray(image.resize((SIZE, SIZE), Image.BILINEAR), np.float32) / 255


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
    long_run, min_gap, max_gap = 3 * thickness, max(8, int(2.5 * thickness)), int(SIZE * .14)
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


def segment_rooms(room_map: np.ndarray, boundary: np.ndarray, thickness: int):
    """Enclosed free regions the model labels as a room, largest first, and the doorways closed."""
    from scipy import ndimage

    # Smooth ragged wall edges so their small notches are not taken for doorways.
    barrier = ndimage.binary_opening(boundary > 0, structure=np.ones((2, 2)))
    barrier = ndimage.binary_closing(barrier, structure=np.ones((5, 5)))
    barrier, doorways = bridge(barrier, thickness)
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
    return sorted(found, key=lambda r: -r["area"]), labels, doorways


def windows(boundary: np.ndarray) -> list[Gap]:
    """Components of the model's opening class. On these plans they are mostly windows."""
    from scipy import ndimage

    comps, _ = ndimage.label(boundary == OPENING, structure=np.ones((3, 3)))
    found = []
    for ys, xs in filter(None, ndimage.find_objects(comps)):
        w, h = xs.stop - xs.start, ys.stop - ys.start
        if max(w, h) >= 6:
            found.append(Gap(xs.start, ys.start, xs.stop, ys.stop, w >= h, False))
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
    sx, sy = width / SIZE, height / SIZE
    room_map, boundary = segmenter(prepare(image))
    thickness = wall_thickness(boundary == WALL)
    rooms, labels, doorways = segment_rooms(room_map, boundary, thickness)
    gaps = doorways + windows(boundary)
    for gap in gaps:
        gap.interior = sides(gap, room_map, thickness + 6)
    scale = estimate_scale(gaps, rooms, sx, sy)
    printed, notes = {}, []
    if reader:
        try:
            printed = printed_sizes(reader(image), rooms, labels, sx, sy)
        except Unavailable as exc:
            notes.append(f"{exc} Sizes come from doorways and room areas.")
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
                kind = "door" if gap.bridged or gap.interior else "window"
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
                                 basis="The doorway-based scale gave implausible room sizes. Enter the room width.")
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
        result.warnings.append("Sizes are estimated from doorway widths or room areas. Check them with a tape measure.")
    if any(r.openings for r in result.rooms):
        result.warnings.append("Doors and windows are guessed from the drawing. Check each one.")
    return result
