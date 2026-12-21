"""Whole-apartment reconstruction from a floor plan image: walls, openings and rooms in metres.

The DeepFloorplan CNN (ai/floorplan.py) labels walls and openings; OCR reads printed room sizes and
names. Everything else is deterministic:

1. Walls: wall pixels are split into horizontal and vertical pieces by their run lengths, and
   each connected piece becomes an axis-aligned box.
2. Scale: every enclosed area holding exactly one printed size votes metres per pixel for each of
   its axes. The value most votes agree with (within 6%) wins, so a label that covers more than
   its enclosed area (a bedroom including its wardrobe) cannot skew it. Without votes, doorway
   widths and typical room areas from ai/floorplan.py are used.
3. Rooms: each printed size becomes a rectangle of exactly that size inside its floor area,
   containing the label and pressed against as many walls as possible. This also splits
   open-plan areas, where only dashed lines separate the rooms. Unlabelled enclosed areas use
   their largest inner rectangle.
4. Openings: breaks of 0.5 m to 4 m between two collinear wall pieces. Inside the flat they are
   doors (wider breaks are open-plan passages). In the outer wall they are windows when longer
   than 1.2 m or drawn as glass, otherwise doors; a room named as an entrance or hall turns its
   outer-wall openings into doors.

Coordinates: metres from the top-left corner of the walls' bounding box, x to the right and
z down the image, which matches the planner (back wall at z = 0).
"""
import re

import numpy as np

from . import dimensions
from .floorplan import (OPENING, ROOM_TYPES, SIZE, WALL, Box, bridge, estimate_scale, largest_rectangle, prepare,
                        runs, wall_thickness)
from .index import Unavailable
from .schemas import Apartment, ApartmentOpening, ApartmentRoom, PlanScale, RoomSpan, Rect

AXIS_AGREEMENT = 1.06
ENTRANCE = re.compile(r"entr|hall|lobby|foyer|corridor|прихож|холл|коридор|дәліз", re.IGNORECASE)
NOT_A_NAME = re.compile(r"\d|sq|m²|кв", re.IGNORECASE)
DOOR, WINDOW = (.6, 1.6), (.4, 4.)


def refine(boundary: np.ndarray, pixels: np.ndarray) -> np.ndarray:
    """On plans with dark walls, the CNN also paints light door thresholds and window glass as wall.
    Wall pixels that are light in the image become openings, if most of the walls are dark."""
    from scipy import ndimage

    walls = boundary == WALL
    dark = ndimage.binary_dilation(pixels.mean(-1) < .35, iterations=1)
    if not walls.any() or (walls & dark).sum() < walls.sum() * .75:
        return boundary
    out = boundary.copy()
    light = walls & ~dark
    # Only whole light stretches across the wall, not anti-aliased edges.
    light = ndimage.binary_opening(light, np.ones((2, 2)))
    out[light] = OPENING
    return out


def enclosed_by(walls: np.ndarray) -> np.ndarray:
    """Pixels with wall somewhere above, below, left and right, allowing one direction to be open."""
    seen = [np.maximum.accumulate(walls, axis=0), np.maximum.accumulate(walls[::-1], axis=0)[::-1],
            np.maximum.accumulate(walls, axis=1), np.maximum.accumulate(walls[:, ::-1], axis=1)[:, ::-1]]
    return sum(s.astype(np.int8) for s in seen) >= 3


def run_lengths(mask: np.ndarray) -> np.ndarray:
    """For every True pixel, the length of the horizontal run it belongs to."""
    out = np.zeros(mask.shape, int)
    for r, row in enumerate(mask):
        starts, ends = runs(row)
        for a, b in zip(starts, ends):
            out[r, a:b] = b - a
    return out


def wall_boxes(walls: np.ndarray, thickness: int) -> list[Box]:
    """Axis-aligned boxes covering the wall mask: horizontal pieces and vertical pieces."""
    from scipy import ndimage

    across, down = run_lengths(walls), run_lengths(walls.T).T
    boxes = []
    for part in (walls & (across >= down), walls & (across < down)):
        labels, _ = ndimage.label(part)
        for ys, xs in filter(None, ndimage.find_objects(labels)):
            if (xs.stop - xs.start) * (ys.stop - ys.start) >= max(4, thickness * thickness // 2):
                boxes.append(Box(xs.start, ys.start, xs.stop, ys.stop))
    return boxes


def name_for(label: dimensions.Label, lines) -> str | None:
    """The text line just above a printed size, as room names are written."""
    best = None
    for text, x, y in lines:
        dy = label.y - y
        if 0 < dy <= 60 and abs(x - label.x) <= 80 and not NOT_A_NAME.search(text) and len(text) >= 3:
            if best is None or dy < best[0]:
                best = (dy, text)
    return best[1] if best else None


def names_inside(region: np.ndarray, lines, sx: float, sy: float) -> list[str]:
    found = []
    for text, x, y in lines:
        r, c = min(SIZE - 1, int(y / sy)), min(SIZE - 1, int(x / sx))
        if region[r, c] and not NOT_A_NAME.search(text) and len(text) >= 3:
            found.append(text)
    return found


def area_at(labels: np.ndarray, x: float, y: float, sx: float, sy: float, valid: set[int]) -> int | None:
    """The free-space region under an image point, looking a few pixels around text strokes."""
    r, c = min(SIZE - 1, int(y / sy)), min(SIZE - 1, int(x / sx))
    window = labels[max(0, r - 4):r + 5, max(0, c - 4):c + 5]
    hits = [int(v) for v in np.unique(window) if int(v) in valid]
    return hits[0] if len(hits) == 1 else None


def vote_scale(labels_by_area: dict[int, list], rooms: dict[int, dict], sx: float, sy: float):
    """Metres per image pixel agreed by most axis votes.

    Areas holding exactly one printed size vote first: the size spans the area. Only if they agree
    on nothing, open-plan areas with several sizes vote too: rooms sharing an undrawn boundary still
    span the area in one direction, so two of their labels agree on that axis."""
    for single in (True, False):
        votes = []
        for index, found in labels_by_area.items():
            if (len(found) == 1) != single or index not in rooms:
                continue
            rect = rooms[index]["bbox"]
            w_px, h_px = (rect.x1 - rect.x0) * sx, (rect.y1 - rect.y0) * sy
            for n, label in enumerate(found):
                voter = index if single else (index, n)
                for a, b in label.readings:
                    for w, h in ((a, b), (b, a)):
                        votes.append((w / w_px, voter, (w_px, h_px, label.readings)))
                        votes.append((h / h_px, voter, (w_px, h_px, label.readings)))
        best = []
        for value, _, _ in votes:
            # In an open-plan area a room must also fit inside it at this scale.
            agree = [(v, i) for v, i, room in votes if max(v, value) / min(v, value) <= AXIS_AGREEMENT
                     and (single or fits(value, *room))]
            # Count each voter once, and prefer support from more voters.
            support = (len({i for _, i in agree}), len(agree))
            if not best or support > best[0]:
                best = [support, agree]
        # One area must agree on both axes; open-plan labels must come from two different rooms.
        if best and best[0][1] >= 2 and (single or best[0][0] >= 2):
            return float(np.median([v for v, _ in best[1]])), best[0][0]
    return None, 0


def fits(mpp: float, w_px: float, h_px: float, readings) -> bool:
    limit = AXIS_AGREEMENT
    return any(w / mpp <= w_px * limit and h / mpp <= h_px * limit
               for a, b in readings for w, h in ((a, b), (b, a)))


def place(region: np.ndarray, barrier: np.ndarray, w: int, h: int, at: tuple[int, int], fill: float = .94):
    """Best position for a w x h rectangle inside region containing point at: most sides against a
    wall, then nearest the point. Returns (score, Box in model pixels) or None."""
    if w < 2 or h < 2 or w >= SIZE or h >= SIZE:
        return None
    inside = np.pad(region.astype(np.int32), ((1, 0), (1, 0))).cumsum(0).cumsum(1)
    solid = np.pad(barrier.astype(np.int32), ((1, 0), (1, 0))).cumsum(0).cumsum(1)

    def total(table, y0, x0, y1, x1):
        y0, x0 = np.clip(y0, 0, SIZE), np.clip(x0, 0, SIZE)
        y1, x1 = np.clip(y1, 0, SIZE), np.clip(x1, 0, SIZE)
        return table[y1, x1] - table[y0, x1] - table[y1, x0] + table[y0, x0]

    ly, lx = at
    ys, xs = np.mgrid[max(0, ly - h):min(SIZE - h, ly) + 1, max(0, lx - w):min(SIZE - w, lx) + 1]
    if ys.size == 0:
        return None
    filled = total(inside, ys, xs, ys + h, xs + w) / (w * h)
    reach = 4
    sides = [total(solid, ys, xs - reach, ys + h, xs) / (h * reach),           # left
             total(solid, ys, xs + w, ys + h, xs + w + reach) / (h * reach),   # right
             total(solid, ys - reach, xs, ys, xs + w) / (w * reach),           # top
             total(solid, ys + h, xs, ys + h + reach, xs + w) / (w * reach)]   # bottom
    touching = sum((s > .5).astype(float) for s in sides)
    distance = np.hypot(ys + h / 2 - ly, xs + w / 2 - lx) / max(w, h)
    score = np.where(filled >= fill, touching * 2 + filled * 4 - distance, -np.inf)
    k = np.unravel_index(np.argmax(score), score.shape)
    if not np.isfinite(score[k]):
        return None
    y, x = int(ys[k]), int(xs[k])
    return float(score[k]), Box(x, y, x + w, y + h)


def reconstruct(image, segmenter, reader=None, height: float = 2.7) -> Apartment:
    from scipy import ndimage

    width_px, height_px = image.size
    sx, sy = width_px / SIZE, height_px / SIZE
    pixels = prepare(image)
    room_map, boundary = segmenter(pixels)
    boundary = refine(boundary, pixels)
    walls = ndimage.binary_closing(ndimage.binary_opening(boundary == WALL, np.ones((2, 2))), np.ones((3, 3)))
    if walls.sum() < SIZE:
        return Apartment(model=segmenter.name, scale=PlanScale(doors_used=0, confidence="none",
                         basis="No walls were recognised."), warnings=["No walls were recognised in this image."])
    thickness = wall_thickness(walls)
    barrier = ndimage.binary_closing(ndimage.binary_opening(boundary > 0, np.ones((2, 2))), np.ones((5, 5)))
    closed, doorways = bridge(barrier, thickness)
    # Inside the flat: walls in at least three of the four directions. A gap in the outer wall
    # (a window or the entrance) opens one direction only, so the rooms behind it stay inside.
    inside = enclosed_by(walls)
    outside = ~inside
    areas, _ = ndimage.label(~closed & inside)
    enclosed = {}
    for index, region in enumerate(ndimage.find_objects(areas), start=1):
        if region is None:
            continue
        mask = areas[region] == index
        if mask.sum() < SIZE * SIZE * .0015:
            continue
        ys, xs = region
        kinds = np.bincount(room_map[region][mask], minlength=9)
        kind = ROOM_TYPES.get(int(kinds[1:].argmax()) + 1, "room") if kinds[1:].any() else "room"
        enclosed[index] = dict(index=index, bbox=Box(xs.start, ys.start, xs.stop, ys.stop),
                               fill=mask.sum() / mask.size, area=int(mask.sum()), kind=kind)

    lines, notes = [], []
    if reader:
        try:
            lines = reader(image)
        except Unavailable as exc:
            notes.append(f"{exc} Sizes come from doorways and room areas.")
    printed = dimensions.labels(lines)
    by_area: dict[int, list] = {}
    for label in printed:
        index = area_at(areas, label.x, label.y, sx, sy, set(enclosed))
        if index:
            by_area.setdefault(index, []).append(label)

    mpp, voters = vote_scale(by_area, enclosed, sx, sy)
    if mpp:
        scale = PlanScale(metres_per_pixel=mpp, source="printed", labels_used=voters, doors_used=0,
                          confidence="high" if voters >= 2 else "medium",
                          basis=f"Read from printed room sizes; {voters} enclosed room{'s' if voters != 1 else ''} agree.")
    else:
        from .floorplan import sides, windows as opening_parts
        gaps = doorways + opening_parts(boundary)
        for gap in gaps:
            gap.interior = sides(gap, room_map, thickness + 6)
        scale = estimate_scale(gaps, [a for a in enclosed.values() if a["fill"] >= .92], sx, sy)
        mpp = scale.metres_per_pixel
    result = Apartment(model=segmenter.name, scale=scale, height=height, warnings=notes)
    if not mpp:
        result.warnings.append("The scale could not be found. Measure one wall and enter it.")
        return result

    ys, xs = np.nonzero(walls)
    origin_x, origin_y = xs.min(), ys.min()
    mx, my = mpp * sx, mpp * sy  # metres per model pixel along x and y

    def metres(box: Box) -> Rect:
        return Rect(x0=round((box.x0 - origin_x) * mx, 3), z0=round((box.y0 - origin_y) * my, 3),
                    x1=round((box.x1 - origin_x) * mx, 3), z1=round((box.y1 - origin_y) * my, 3))

    result.width = round((xs.max() + 1 - origin_x) * mx, 2)
    result.length = round((ys.max() + 1 - origin_y) * my, 2)
    result.image = dict(x=float(origin_x * sx), y=float(origin_y * sy), metres_per_pixel=mpp)
    boxes = wall_boxes(walls, thickness)
    result.walls = [metres(b) for b in boxes]

    # Rooms: printed sizes first, then unlabelled enclosed areas.
    taken = np.zeros((SIZE, SIZE), bool)
    placed: list[tuple[Box, ApartmentRoom]] = []
    # Smaller printed rooms first, so open-plan areas are carved from the most constrained up.
    queue = sorted(((index, label) for index, found in by_area.items() for label in found),
                   key=lambda e: min(a * b for a, b in e[1].readings))
    for index, label in queue:
        region = (areas == index) & ~taken
        best = None
        point = (min(SIZE - 1, int(label.y / sy)), min(SIZE - 1, int(label.x / sx)))
        for a, b in label.readings:
            for w_m, h_m in ((a, b), (b, a)):
                found = place(region, closed | taken, round(w_m / mx), round(h_m / my), point,
                              .94 if len(by_area[index]) == 1 else .75)
                if found and (best is None or found[0] > best[0]):
                    best = (found[0], found[1], w_m, h_m)
        name = name_for(label, lines) or enclosed[index]["kind"].title()
        region = areas == index
        if best:
            _, box, w_m, h_m = best
            room = ApartmentRoom(id="", name=name, x=round((box.x0 - origin_x) * mx, 3),
                                 z=round((box.y0 - origin_y) * my, 3), width=round(w_m, 2),
                                 length=round(h_m, 2), printed=True)
        elif len(by_area[index]) > 1:
            # Open plan: without a fit there is no wall to measure this room by.
            result.warnings.append(f"{name}: the printed size {label.text} did not fit the drawing, "
                                   "so this room was left out.")
            continue
        else:
            # The printed size does not fit the enclosed area (it includes a wardrobe or alcove).
            inner = largest_rectangle(region)
            box = inner
            room = ApartmentRoom(id="", name=name, x=round((box.x0 - origin_x) * mx, 3),
                                 z=round((box.y0 - origin_y) * my, 3),
                                 width=round((box.x1 - box.x0) * mx, 2), length=round((box.y1 - box.y0) * my, 2),
                                 printed=False, note=f"Printed {label.text}, which does not fit the drawn walls.")
        taken[box.y0:box.y1, box.x0:box.x1] = True
        placed.append((box, room))
    for index, area in enclosed.items():
        if index in by_area:
            continue
        region = areas == index
        if (region & ~taken).sum() < region.sum() * .5:
            continue
        box = largest_rectangle(region)
        w_m, h_m = (box.x1 - box.x0) * mx, (box.y1 - box.y0) * my
        if min(w_m, h_m) < .6:
            continue
        names = names_inside(region, lines, sx, sy)
        room = ApartmentRoom(id="", name=names[0] if names else area["kind"].title(),
                             x=round((box.x0 - origin_x) * mx, 3), z=round((box.y0 - origin_y) * my, 3),
                             width=round(w_m, 2), length=round(h_m, 2), printed=False)
        placed.append((box, room))

    # Openings: breaks in a wall line.
    glass = boundary == OPENING
    openings = []
    for box, horizontal in line_gaps(boxes, walls, mx, my):
        pad = thickness + 4
        exterior = outside[max(0, box.y0 - pad):box.y1 + pad, max(0, box.x0 - pad):box.x1 + pad].any()
        length = (box.x1 - box.x0) * mx if horizontal else (box.y1 - box.y0) * my
        if not exterior and length > DOOR[1]:
            continue  # a wide interior break is an open-plan passage, not a door
        drawn = glass[box.y0:box.y1, box.x0:box.x1].mean() > .1
        # Inside, a break is a door. In the outer wall, long or glazed breaks are windows.
        kind = "window" if exterior and (length >= 1.2 or drawn) else "door"
        openings.append((box, horizontal, kind))
    for box, room in placed:
        if ENTRANCE.search(room.name):
            for k, (o, horizontal, kind) in enumerate(openings):
                if kind == "window" and touches(box, o, horizontal, thickness + 6):
                    openings[k] = (o, horizontal, "door")
    result.openings = [ApartmentOpening(kind=kind, **metres(o).model_dump()) for o, _, kind in openings]

    blocked = walls | outside
    for o, _, _ in openings:
        blocked[o.y0:o.y1, o.x0:o.x1] = True
    placed.sort(key=lambda p: -(p[1].width * p[1].length))
    for number, (box, room) in enumerate(placed, start=1):
        room.id = f"room{number}"
        for o, horizontal, kind in openings:
            hit = touches(box, o, horizontal, thickness + 6)
            if not hit:
                continue
            wall, a, b = hit
            span_m = (b - a) * (mx if wall in ("back", "front") else my)
            centre_m = (a + b) / 2 * (mx if wall in ("back", "front") else my)
            low, high = DOOR if kind == "door" else WINDOW
            if low <= span_m <= high:
                (room.doors if kind == "door" else room.windows).append(
                    RoomSpan(wall=wall, offset=round(centre_m, 3), width=round(span_m, 3)))
        room.doors = dedupe(room.doors)[:4]
        room.windows = dedupe(room.windows)[:6]
        room.open = open_spans(box, blocked, thickness + 4, mx, my)
        result.rooms.append(room)
    if not result.rooms:
        result.warnings.append("No rooms were found. Draw the room in the analyzer instead.")
    if scale.source == "printed":
        result.warnings.append("The scale was read from printed room sizes. Check one wall with a tape measure.")
    else:
        result.warnings.append("No printed room sizes matched the walls, so the scale is estimated. Check one wall.")
    result.warnings.append("Doors and windows are guessed from the drawing. Check each room before furnishing.")
    return result


def touches(room: Box, o: Box, horizontal: bool, tolerance: int):
    """Wall of the room an opening lies on, with its start and end along that wall in model pixels."""
    if horizontal:
        a, b = max(room.x0, o.x0) - room.x0, min(room.x1, o.x1) - room.x0
        middle = (o.y0 + o.y1) / 2
        wall = "back" if abs(middle - room.y0) <= tolerance else "front" if abs(middle - room.y1) <= tolerance else None
    else:
        a, b = max(room.y0, o.y0) - room.y0, min(room.y1, o.y1) - room.y0
        middle = (o.x0 + o.x1) / 2
        wall = "left" if abs(middle - room.x0) <= tolerance else "right" if abs(middle - room.x1) <= tolerance else None
    span = (o.x1 - o.x0) if horizontal else (o.y1 - o.y0)
    return (wall, a, b) if wall and b - a >= span * .5 else None


def line_gaps(boxes: list[Box], walls: np.ndarray, mx: float, my: float):
    """Openings as breaks between collinear wall pieces: 0.5 m to 4 m of clear space between two
    pieces of one wall line. Fragments the CNN leaves inside a doorway were already dropped as
    too small to be wall pieces."""
    found = []
    for horizontal in (True, False):
        line = [b for b in boxes if ((b.x1 - b.x0) >= (b.y1 - b.y0)) == horizontal]
        key = (lambda b: b.x0) if horizontal else (lambda b: b.y0)
        line.sort(key=key)
        for i, a in enumerate(line):
            for b in line[i + 1:]:
                if horizontal:
                    lo, hi = max(a.y0, b.y0), min(a.y1, b.y1)
                    if hi - lo < .5 * min(a.y1 - a.y0, b.y1 - b.y0):
                        continue
                    if b.x0 <= a.x1:
                        continue
                    gap = Box(a.x1, lo, b.x0, hi)
                    length = (b.x0 - a.x1) * mx
                else:
                    lo, hi = max(a.x0, b.x0), min(a.x1, b.x1)
                    if hi - lo < .5 * min(a.x1 - a.x0, b.x1 - b.x0):
                        continue
                    if b.y0 <= a.y1:
                        continue
                    gap = Box(lo, a.y1, hi, b.y0)
                    length = (b.y0 - a.y1) * my
                if .5 <= length <= 4 and walls[gap.y0:gap.y1, gap.x0:gap.x1].mean() < .3:
                    found.append((gap, horizontal))
                break  # only the next collinear piece
    return found


def dedupe(spans: list[RoomSpan]) -> list[RoomSpan]:
    kept: list[RoomSpan] = []
    for s in sorted(spans, key=lambda s: -s.width):
        if not any(k.wall == s.wall and abs(k.offset - s.offset) < (k.width + s.width) / 2 for k in kept):
            kept.append(s)
    return kept


def open_spans(room: Box, blocked: np.ndarray, reach: int, mx: float, my: float) -> list[RoomSpan]:
    """Stretches of a room's edge with floor behind them: no wall, door, window or outside within
    `reach` pixels. These are open-plan boundaries, drawn dashed or not at all."""
    # The band straddles the edge: a placed room can end inside its wall as well as at its face.
    bands = {"back": blocked[max(0, room.y0 - reach):room.y0 + reach, room.x0:room.x1].any(0),
             "front": blocked[max(0, room.y1 - reach):room.y1 + reach, room.x0:room.x1].any(0),
             "left": blocked[room.y0:room.y1, max(0, room.x0 - reach):room.x0 + reach].any(1),
             "right": blocked[room.y0:room.y1, max(0, room.x1 - reach):room.x1 + reach].any(1)}
    spans = []
    for wall, solid in bands.items():
        unit = mx if wall in ("back", "front") else my
        starts, ends = runs(~solid)
        for a, b in zip(starts, ends):
            if (b - a) * unit >= .3:
                spans.append(RoomSpan(wall=wall, offset=round((a + b) / 2 * unit, 3), width=round((b - a) * unit, 3)))
    return spans
