"""Whole-apartment reconstruction from a floor plan image: walls, openings and rooms in metres.

The CNN (ai/floorplan.py) labels walls and openings; OCR reads printed room sizes and
names. Everything else is deterministic:

1. Walls: wall pixels are split into horizontal and vertical pieces by their run lengths, and
   each connected piece becomes an axis-aligned box.
2. Scale: every enclosed area holding exactly one printed size votes metres per pixel for each of
   its axes. The value most votes agree with (within 6%) wins, so a label that covers more than
   its enclosed area (a bedroom including its wardrobe) cannot skew it. Without votes, printed
   areas and dimension lines are used, then the network's own estimate (ai/floorplan.py).
3. Partitions the CNN misses (a wardrobe's sliding doors) are read from the image as solid thin
   lines from wall to wall, after the scale, since a printed size often includes the wardrobe.
4. Rooms: each printed size becomes a rectangle of exactly that size inside its floor area,
   containing the label, crossing no wall and pressed against as many walls as possible. This
   also splits open-plan areas, where only dashed lines separate the rooms. A size that does not
   fit is cut down to what the drawn walls leave. Unlabelled enclosed areas use their largest
   inner rectangle.
5. Openings: our network marks doors and windows, and they are used as marked. DeepFloorplan does
   not tell them apart, so there they are breaks of 0.5 m to 4 m in a wall line, up to the next collinear piece, or inside
   the flat up to a perpendicular wall or between two level wall ends. Inside they are doors
   (wider breaks are open-plan passages). In the outer wall they are windows when longer than
   1.2 m or drawn as glass, otherwise doors; a room named as an entrance or hall turns nearby
   outer-wall openings into doors.

Coordinates: metres from the top-left corner of the walls' bounding box, x to the right and
z down the image, which matches the planner (back wall at z = 0).
"""
import math
import re

import numpy as np

from . import dimensions
from .floorplan import (OPENING, ROOM_TYPES, SIZE, WALL, Box, Reading, drawn_scale, enclose, estimate_scale,
                        largest_rectangle, marked, model_openings, plausible, prepare, printed_scale, runs, sides, storeys, wall_thickness, whole_floor)
from .index import Unavailable
from .schemas import Apartment, ApartmentOpening, ApartmentRoom, PlanScale, RoomSpan, Rect

AXIS_AGREEMENT = 1.06
ENTRANCE = re.compile(r"entr|hall|lobby|foyer|corridor|прихож|холл|коридор|дәліз", re.IGNORECASE)
NOT_A_NAME = re.compile(r"\d|sq|m²|кв", re.IGNORECASE)
DOOR, WINDOW = (.6, 1.6), (.4, 4.)
DOORWAY = .4, 2.6  # what the network may mark as one door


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
    for horizontal, part in ((True, walls & (across >= down)), (False, walls & (across < down))):
        labels, _ = ndimage.label(part)
        for index, region in enumerate(ndimage.find_objects(labels), start=1):
            mask = labels[region] == index
            y, x = region[0].start, region[1].start
            for b in [Box(0, 0, mask.shape[1], mask.shape[0])] if mask.mean() >= .85 else slabs(mask, horizontal, thickness):
                if (b.x1 - b.x0) * (b.y1 - b.y0) >= max(4, thickness * thickness // 2):
                    boxes.append(Box(b.x0 + x, b.y0 + y, b.x1 + x, b.y1 + y))
    return boxes


def slabs(mask: np.ndarray, horizontal: bool, thickness: int) -> list[Box]:
    """A wall piece of uneven depth, such as an outer wall with a pillar, as boxes of even depth.
    One box around it all would cover the floor beside the pillar."""
    grid, tolerance = (mask if horizontal else mask.T), max(3, thickness // 2)
    done, growing = [], []
    for line in range(len(grid) + 1):
        found = list(zip(*runs(grid[line]))) if line < len(grid) else []
        still = []
        for a, b in found:
            for g in growing:
                if abs(g[0] - a) <= tolerance and abs(g[1] - b) <= tolerance:
                    growing.remove(g)
                    still.append((min(g[0], a), max(g[1], b), g[2]))
                    break
            else:
                still.append((a, b, line))
        done += [(int(a), int(b), first, line) for a, b, first in growing if line - first >= 2]
        growing = still
    return [Box(a, first, b, last) if horizontal else Box(first, a, last, b) for a, b, first, last in done]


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


def vote_scale(labels_by_area: dict[int, list], rooms: dict[int, dict], sx: float, sy: float, guess: float | None = None):
    """Metres per image pixel agreed by most axis votes.

    Areas holding exactly one printed size vote first: the size spans the area. Only if they agree
    on nothing, open-plan areas with several sizes vote too: rooms sharing an undrawn boundary still
    span the area in one direction, so two of their labels agree on that axis.

    guess is the network's own estimate: votes far from it come from misread numbers."""
    for single in (True, False):
        votes = []  # metres per pixel, voter, its room, and which reading and direction it assumes
        for index, found in labels_by_area.items():
            if (len(found) == 1) != single or index not in rooms:
                continue
            rect = rooms[index]["bbox"]
            w_px, h_px = (rect.x1 - rect.x0) * sx, (rect.y1 - rect.y0) * sy
            for n, label in enumerate(found):
                voter = index if single else (index, n)
                for a, b in label.readings:
                    for w, h in dict.fromkeys(((a, b), (b, a))):
                        votes.append((w / w_px, voter, (w_px, h_px, label.readings), (w, h)))
                        votes.append((h / h_px, voter, (w_px, h_px, label.readings), (w, h)))
        votes = [v for v in votes if plausible(v[0], guess)]
        best = []
        for value, *_ in votes:
            if not single and not covers(value, labels_by_area, rooms, sx, sy):
                continue
            # In an open-plan area a room must also fit inside it at this scale.
            agree = [(v, i, way) for v, i, room, way in votes if max(v, value) / min(v, value) <= AXIS_AGREEMENT
                     and (single or fits(value, *room))]
            # Count each voter once, and prefer support from more voters. A room that agrees along
            # both its sides is far stronger evidence than one side that happens to match, but an
            # L-shaped room's printed size need not span its bounding box.
            ways = [(i, way) for _, i, way in agree]
            whole = {i for i, way in ways if ways.count((i, way)) >= 2 and rooms[i]["fill"] >= .9} if single else set()
            support = (len(whole) + .25 * len({i for i, _ in ways} - whole) if single else len({i for i, _ in ways}), len(agree))
            if not best or support > best[0]:
                best = [support, [a for a in agree if a[1] in whole] or agree]
        # One area must agree on both axes; open-plan labels must come from two different rooms.
        if best and best[0][1] >= 2 and (single or best[0][0] >= 2):
            return float(np.median([v for v, *_ in best[1]])), len({i for _, i, _ in best[1]})
    return None, 0


def covers(mpp: float, labels_by_area: dict[int, list], rooms: dict[int, dict], sx: float, sy: float) -> bool:
    """Open-plan areas holding several printed rooms: at this scale the rooms should cover most
    of each area's floor (50-115%), not a fraction of it nor several times it."""
    for index, found in labels_by_area.items():
        if len(found) < 2 or index not in rooms:
            continue
        floor = rooms[index]["area"] * (mpp * sx) * (mpp * sy)
        printed = sum(min(a * b for a, b in label.readings) for label in found)
        if not .5 <= printed / floor <= 1.15:
            return False
    return True


def fits(mpp: float, w_px: float, h_px: float, readings) -> bool:
    limit = AXIS_AGREEMENT
    return any(w / mpp <= w_px * limit and h / mpp <= h_px * limit
               for a, b in readings for w, h in ((a, b), (b, a)))


def integrals(region: np.ndarray, barrier: np.ndarray):
    """Summed-area tables of the floor and the barrier, shared by every place() call for a room."""
    return (np.pad(region.astype(np.int32), ((1, 0), (1, 0))).cumsum(0).cumsum(1),
            np.pad(barrier.astype(np.int32), ((1, 0), (1, 0))).cumsum(0).cumsum(1))


def inner_rectangle(mask: np.ndarray) -> Box:
    """largest_rectangle on the mask's bounding box only, which is much faster for one room."""
    ys, xs = np.nonzero(mask)
    if not len(ys):
        return Box(0, 0, 0, 0)
    y0, x0 = ys.min(), xs.min()
    b = largest_rectangle(mask[y0:ys.max() + 1, x0:xs.max() + 1])
    return Box(b.x0 + x0, b.y0 + y0, b.x1 + x0, b.y1 + y0)


def place(region: np.ndarray, barrier: np.ndarray, w: int, h: int, at: tuple[int, int], fill: float = .94,
          tables=None):
    """Best position for a w x h rectangle inside region containing point at: most sides against a
    wall, then nearest the point. It must not cross a wall: at most half a line of barrier pixels
    inside it, away from its edges. Returns (score, Box in model pixels) or None."""
    if w < 2 or h < 2 or w >= SIZE or h >= SIZE:
        return None
    inside, solid = tables or integrals(region, barrier)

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
    crossing = total(solid, ys + 3, xs + 3, ys + h - 3, xs + w - 3)
    ok = (filled >= fill) & (crossing <= max(w, h) * .5)
    score = np.where(ok, touching * 2 + filled * 4 - distance, -np.inf)
    k = np.unravel_index(np.argmax(score), score.shape)
    if not np.isfinite(score[k]):
        return None
    y, x = int(ys[k]), int(xs[k])
    return float(score[k]), Box(x, y, x + w, y + h)


WORKING_SIZE = 1100  # px on the long side: what the planner sends, and what the steps are tuned for


def reconstruct(image, segmenter, reader=None, height: float = 2.7) -> Apartment:
    """The apartment in metres. Larger images are first reduced to 1100 px on the long side, so a
    plan gives the same result at any resolution; `scale` and `image` are in the input's pixels."""
    factor = min(1., WORKING_SIZE / max(image.size))
    if factor < 1:
        image = image.resize((round(image.width * factor), round(image.height * factor)))
    result = _reconstruct(image, segmenter, reader, height)
    if factor < 1:
        if result.scale.metres_per_pixel:
            result.scale.metres_per_pixel *= factor
        if result.image:
            result.image = dict(x=result.image["x"] / factor, y=result.image["y"] / factor,
                                metres_per_pixel=result.image["metres_per_pixel"] * factor)
    return result


def join_walls(walls, boundary, thickness):
    """Repair small breaks and T joints along either axis, without swallowing glazing."""
    from scipy import ndimage

    span = min(8, max(3, thickness))
    closed = walls.copy()
    for shape in ((1, span + 1), (span + 1, 1)):
        closed |= ndimage.binary_closing(walls, np.ones(shape))
    return closed & ((boundary != OPENING) | walls)


TRIM = .12    # metres a wall may give way so that a printed room keeps its size
THINNEST = .04


def make_room(plan: Apartment) -> None:
    """Move wall faces that reach a little into a room of printed size. The network draws walls a
    pixel or two too thick, and the printed size is the measured one."""
    for r in (r for r in plan.rooms if r.printed):
        x0, z0, x1, z1 = r.x, r.z, r.x + r.width, r.z + r.length
        for b in [*plan.walls, *plan.openings]:
            if b.x1 <= x0 or b.z1 <= z0 or b.x0 >= x1 or b.z0 >= z1:
                continue
            depth, side, face, thick = min((b.x1 - x0, "x1", x0, b.x1 - b.x0), (x1 - b.x0, "x0", x1, b.x1 - b.x0),
                                           (b.z1 - z0, "z1", z0, b.z1 - b.z0), (z1 - b.z0, "z0", z1, b.z1 - b.z0))
            if depth <= TRIM and thick - depth >= THINNEST:
                setattr(b, side, round(face, 3))


def fit_floors(plan: Apartment) -> None:
    """Remove overlap left by CNN edge tolerance, OCR rounding and open-plan fits.

    Use the largest remaining side of each cut. Keep all four coordinates in
    millimetres so shared edges agree exactly. Spans are relative to the new
    origin. The drawing and printed measurements can disagree.
    """
    make_room(plan)
    occupied = [*plan.walls, *plan.openings]
    safe = []
    for r in plan.rooms:
        x0, z0 = max(0., r.x), max(0., r.z)
        x1, z1 = min(plan.width, round(r.x + r.width, 3)), min(plan.length, round(r.z + r.length, 3))
        for b in occupied:
            if b.x1 <= x0 or b.z1 <= z0 or b.x0 >= x1 or b.z0 >= z1:
                continue
            choices = [(x0, z0, b.x0, z1), (b.x1, z0, x1, z1),
                       (x0, z0, x1, b.z0), (x0, b.z1, x1, z1)]
            x0, z0, x1, z1 = max(choices, key=lambda p: (p[2] - p[0]) * (p[3] - p[1]))
            if min(x1 - x0, z1 - z0) < .3:
                break
        if min(x1 - x0, z1 - z0) < .3:
            plan.warnings.append(f"{r.name} could not be separated from the surrounding walls.")
            continue
        width, length = round(x1 - x0, 3), round(z1 - z0, 3)
        if r.printed and (width < r.width or length < r.length):
            r.note = f"Printed {r.width:g} × {r.length:g} m. Usable floor trimmed to the drawn walls."
            r.printed = False
        for spans in (r.doors, r.windows, r.open):
            for o in spans:
                horizontal = o.wall in ("back", "front")
                delta, side = (x0 - r.x, width) if horizontal else (z0 - r.z, length)
                a, b = max(0., o.offset - o.width / 2 - delta), min(side, o.offset + o.width / 2 - delta)
                o.offset = round((a + b) / 2, 4)
                o.width = round(b - a, 3)
            spans[:] = [o for o in spans if o.width >= .3]
        r.x, r.z, r.width, r.length = x0, z0, width, length
        occupied.append(Rect(x0=x0, z0=z0, x1=x1, z1=z1))
        safe.append(r)
    plan.rooms = safe


def _reconstruct(image, segmenter, reader=None, height: float = 2.7) -> Apartment:
    from scipy import ndimage

    width_px, height_px = image.size
    pixels, sx, sy = prepare(image, getattr(segmenter, "padded", False))
    reading = Reading(*segmenter(pixels))
    room_map, boundary = reading.rooms, reading.boundary
    learned_openings = reading.doors is not None
    if not learned_openings:
        boundary = refine(boundary, pixels)
    walls = ndimage.binary_closing(ndimage.binary_opening(boundary == WALL, np.ones((2, 2))), np.ones((3, 3)))
    if walls.sum() < SIZE:
        return Apartment(model=segmenter.name, scale=PlanScale(doors_used=0, confidence="none",
                         basis="No walls were recognised."), warnings=["No walls were recognised in this image."])
    thickness = wall_thickness(walls)
    walls = join_walls(walls, boundary, thickness)
    closed, doorways = enclose(reading, np.where(walls, WALL, boundary), thickness)
    # Inside the flat: walls in at least three of the four directions. A gap in the outer wall
    # (a window or the entrance) opens one direction only, so the rooms behind it stay inside.
    # A model that tells doors from windows marks them reliably, so they enclose rooms as well.
    inside = enclosed_by(walls | (boundary == OPENING) if learned_openings else walls)
    outside = ~inside
    areas, enclosed = floor_areas(closed, inside, room_map, learned_openings)
    marks = model_openings(reading, walls, thickness) if learned_openings else []
    for gap in marks:
        walls[gap.y0:gap.y1, gap.x0:gap.x1] = False

    lines, notes = [], []
    if reader:
        try:
            lines = reader(image)
        except Unavailable as exc:
            notes.append(f"{exc} Sizes are estimated from the drawing.")
    printed = dimensions.labels(lines)
    by_area = assign(printed, areas, enclosed, sx, sy)

    learned = drawn_scale(reading, sx)
    mpp, voters = vote_scale(by_area, enclosed, sx, sy, learned and learned.metres_per_pixel)
    if mpp:
        scale = PlanScale(metres_per_pixel=mpp, source="printed", labels_used=voters, doors_used=0,
                          confidence="high" if voters >= 2 else "medium",
                          basis=f"Scale based on printed sizes in {voters} enclosed room{'s' if voters != 1 else ''}.")
    else:
        scale = printed_scale(lines, [whole_floor(areas == index, boundary) for index in enclosed], wall_boxes(walls, thickness), sx, sy,
                              learned and learned.metres_per_pixel, storeys(closed, thickness)) or learned
        if not scale:
            gaps = doorways + marked(boundary)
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
    # Thin partitions the CNN misses (a wardrobe's sliding doors, a glass screen) are found in the
    # image itself. They are added after the scale vote: a printed size often includes a wardrobe.
    pieces = np.zeros_like(walls)
    for b in boxes:
        pieces[b.y0:b.y1, b.x0:b.x1] = True
    thin = partitions(image, walls, outside, mpp, pieces, (sx, sy))
    if thin:
        walls = walls.copy()
        for b in thin:
            walls[b.y0:b.y1, b.x0:b.x1] = True
            closed[b.y0:b.y1, b.x0:b.x1] = True
        boxes += thin
        areas, enclosed = floor_areas(closed, inside, room_map, learned_openings)
        by_area = assign(printed, areas, enclosed, sx, sy)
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
        tables = integrals(region, closed | taken)
        for a, b in label.readings:
            for w_m, h_m in ((a, b), (b, a)):
                found = place(region, closed | taken, round(w_m / mx), round(h_m / my), point,
                              .94 if len(by_area[index]) == 1 else .75, tables)
                if found and (best is None or found[0] > best[0]):
                    best = (found[0], found[1], w_m, h_m)
        name = name_for(label, lines) or enclosed[index]["kind"].title()
        shrunk = None
        if not best:
            # Printed sizes often include a wardrobe or alcove behind a partition: the largest
            # rectangle of the printed proportions' sides, cut down to the drawn walls.
            for a, b in label.readings:
                for w_m, h_m in ((a, b), (b, a)):
                    for shape in ((1, 0), (0, 1), (1, 1)):
                        # The first fit going down is the largest of this shape.
                        for f in np.arange(.98, .39, -.02):
                            fw, fh = (f if shape[0] else 1), (f if shape[1] else 1)
                            found = place(region, closed | taken, round(w_m * fw / mx), round(h_m * fh / my),
                                          point, .94, tables)
                            if found:
                                area = w_m * fw * h_m * fh
                                if shrunk is None or (area, found[0]) > (shrunk[0], shrunk[1]):
                                    shrunk = (area, found[0], found[1])
                                break
        region = areas == index
        if best:
            _, box, w_m, h_m = best
            room = ApartmentRoom(id="", name=name, x=round((box.x0 - origin_x) * mx, 3),
                                 z=round((box.y0 - origin_y) * my, 3), width=round(w_m, 2),
                                 length=round(h_m, 2), printed=True)
        elif shrunk:
            box = shrunk[2]
            room = ApartmentRoom(id="", name=name, x=round((box.x0 - origin_x) * mx, 3),
                                 z=round((box.y0 - origin_y) * my, 3),
                                 width=round((box.x1 - box.x0) * mx, 2), length=round((box.y1 - box.y0) * my, 2),
                                 printed=False, note=f"Printed {label.text}. The drawn walls leave this much: "
                                 "the rest is probably a wardrobe or alcove.")
        elif len(by_area[index]) > 1:
            # Open plan: without a fit there is no wall to measure this room by.
            result.warnings.append(f"{name}: the printed size {label.text} did not fit the drawing, "
                                   "so this room was left out.")
            continue
        else:
            # The printed size does not fit the enclosed area (it includes a wardrobe or alcove).
            inner = inner_rectangle(region)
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
        box = inner_rectangle(region)
        w_m, h_m = (box.x1 - box.x0) * mx, (box.y1 - box.y0) * my
        if min(w_m, h_m) < .6:
            continue
        names = names_inside(region, lines, sx, sy)
        kind = area["kind"]
        if kind in ("bedroom", "living", "kitchen") and min(w_m, h_m) < 1.6:
            kind = "hall" if max(w_m, h_m) > 2 * min(w_m, h_m) else "closet"  # too narrow to live in
        room = ApartmentRoom(id="", name=names[0] if names else kind.title(),
                             x=round((box.x0 - origin_x) * mx, 3), z=round((box.y0 - origin_y) * my, 3),
                             width=round(w_m, 2), length=round(h_m, 2), printed=False)
        placed.append((box, room))

    # Openings: as marked, or else breaks in a wall line.
    glass = boundary == OPENING
    openings = []
    for gap in marks:
        if DOORWAY[0] <= gap.span * (mx if gap.horizontal else my) <= WINDOW[1]:
            openings.append((Box(gap.x0, gap.y0, gap.x1, gap.y1), gap.horizontal, "door" if gap.door else "window"))
    for box, horizontal, corner in [] if learned_openings else line_gaps(boxes, walls, mx, my):
        pad = thickness + 4
        exterior = outside[max(0, box.y0 - pad):box.y1 + pad, max(0, box.x0 - pad):box.x1 + pad].any()
        length = (box.x1 - box.x0) * mx if horizontal else (box.y1 - box.y0) * my
        if not exterior and length > DOOR[1]:
            continue  # a wide interior break is an open-plan passage, not a door
        if corner and (exterior or length < DOOR[0]):
            continue  # a wall end facing a perpendicular wall is a door only inside the flat
        drawn = glass[box.y0:box.y1, box.x0:box.x1].mean() > .1
        # Inside, a break is a door. In the outer wall, long or glazed breaks are windows.
        kind = "window" if exterior and (length >= 1.2 or drawn) else "door"
        openings.append((box, horizontal, kind))
    for box, room in placed:
        if ENTRANCE.search(room.name) and not learned_openings:
            for k, (o, horizontal, kind) in enumerate(openings):
                # Within 0.8 m: the room may be cut down to less than its floor by a cupboard.
                dx = max(0, o.x0 - box.x1, box.x0 - o.x1) * mx
                dz = max(0, o.y0 - box.y1, box.y0 - o.y1) * my
                if kind == "window" and np.hypot(dx, dz) <= .8 + thickness * max(mx, my):
                    openings[k] = (o, horizontal, "door")
    result.openings = [ApartmentOpening(kind=kind, **metres(o).model_dump()) for o, _, kind in openings]

    # A thin line following the glass is sometimes detected twice (as a
    # partition and as a window). An opening must stay clear through its depth.
    result.walls = [b for b in result.walls if not any(
        o.x0 <= b.x0 and b.x1 <= o.x1 and o.z0 <= b.z0 and b.z1 <= o.z1
        for o in result.openings)]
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
            if learned_openings and high < span_m <= DOORWAY[1]:
                span_m = high  # double doors: the planner's widest door, at the same centre
            if low <= span_m <= high:
                (room.doors if kind == "door" else room.windows).append(
                    RoomSpan(wall=wall, offset=round(centre_m, 3), width=round(span_m, 3)))
        room.doors = dedupe(room.doors)[:4]
        room.windows = dedupe(room.windows)[:6]
        room.open = open_spans(box, blocked, thickness + 4, mx, my)
        result.rooms.append(room)
    fit_floors(result)
    if not result.rooms:
        result.warnings.append("No rooms were found. Draw the room in the analyzer instead.")
    if scale.source == "printed":
        result.warnings.append("The scale was read from sizes printed on the plan. Check one wall with a tape measure.")
    else:
        result.warnings.append("No printed sizes matched the walls, so the scale is estimated. Check one wall.")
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
    """Openings as breaks in a wall line: 0.5 m to 4 m of clear space between the end of a wall
    piece and the next wall along its line. That wall is usually the next piece of the same line;
    it can also be a perpendicular wall, as where a doorway ends at a side wall (a `corner` gap).
    Fragments the CNN leaves inside a doorway were already dropped as too small to be wall pieces."""
    found: dict[tuple, tuple] = {}
    for horizontal in (True, False):
        # (along start, along end, across start, across end) in this line's direction.
        span = (lambda b: (b.x0, b.x1, b.y0, b.y1)) if horizontal else (lambda b: (b.y0, b.y1, b.x0, b.x1))
        unit = mx if horizontal else my

        def solid(a0, a1, c0, c1):
            a0, c0 = max(0, a0), max(0, c0)
            return bool(walls[c0:c1, a0:a1].any() if horizontal else walls[a0:a1, c0:c1].any())
        for b in boxes:
            b0, b1, c0, c1 = span(b)
            if b1 - b0 < c1 - c0:
                continue  # not a piece of a line in this direction
            for after in (False, True):
                best = None
                for a in boxes:
                    if a is b:
                        continue
                    a0, a1, d0, d1 = span(a)
                    lo, hi = max(c0, d0), min(c1, d1)
                    if hi - lo < .5 * (c1 - c0):
                        continue
                    distance = a0 - b1 if after else b0 - a1
                    if distance >= 0 and (best is None or distance < best[0]):
                        best = (distance, a, lo, hi)
                if not best or not .5 <= best[0] * unit <= 4:
                    continue
                distance, a, lo, hi = best
                start = b1 if after else b0 - distance
                gap = Box(start, lo, start + distance, hi) if horizontal else Box(lo, start, hi, start + distance)
                if walls[gap.y0:gap.y1, gap.x0:gap.x1].mean() >= .3:
                    continue
                a0, a1, d0, d1 = span(a)
                corner = a1 - a0 < d1 - d0
                if corner:
                    # A doorway has a free wall end as a jamb: the gap ends at the perpendicular
                    # wall's end, or starts at an end of this piece with no wall branching off it.
                    at_end = abs(d1 - hi) <= 3 or abs(d0 - lo) <= 3
                    e0, e1 = (b1 - 3, b1) if after else (b0, b0 + 3)
                    t = c1 - c0
                    free = not solid(e0, e1, c0 - t, c0 - 1) and not solid(e0, e1, c1 + 1, c1 + t)
                    if not (at_end or free):
                        continue
                key = (gap.x0, gap.y0, gap.x1, gap.y1)
                found[key] = (gap, horizontal, corner and found.get(key, (0, 0, True))[2])
    # Doorways between the ends of two parallel walls that stop level with each other, such as a
    # cupboard opening between its two side walls. Door widths only, and only inside the flat.
    for horizontal in (True, False):
        span = (lambda b: (b.x0, b.x1, b.y0, b.y1)) if horizontal else (lambda b: (b.y0, b.y1, b.x0, b.x1))
        unit = mx if horizontal else my
        sides = [b for b in boxes if (lambda a0, a1, c0, c1: c1 - c0 > a1 - a0)(*span(b))]
        for a in sides:
            a0, a1, c0, c1 = span(a)
            for b in sides:
                b0, b1, d0, d1 = span(b)
                if not DOOR[0] <= (b0 - a1) * unit <= DOOR[1]:
                    continue
                t = max(a1 - a0, b1 - b0)
                for lo, hi in ((max(c0, d0), max(c0, d0) + t), (min(c1, d1) - t, min(c1, d1))):
                    if abs(c0 - d0) > t if lo == max(c0, d0) else abs(c1 - d1) > t:
                        continue
                    gap = Box(a1, lo, b0, hi) if horizontal else Box(lo, a1, hi, b0)
                    if gap.x1 <= gap.x0 or gap.y1 <= gap.y0 or walls[gap.y0:gap.y1, gap.x0:gap.x1].mean() >= .1:
                        continue
                    found.setdefault((gap.x0, gap.y0, gap.x1, gap.y1), (gap, horizontal, True))
    return list(found.values())


def floor_areas(closed: np.ndarray, inside: np.ndarray, room_map: np.ndarray, strict: bool = False):
    """Enclosed floor areas with their bounding box, fill and majority CNN room type."""
    from scipy import ndimage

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
        if strict and kinds[0] > mask.sum() * .5:
            continue  # our network says this is outside the flat
        kind = ROOM_TYPES.get(int(kinds[1:].argmax()) + 1, "room") if kinds[1:].any() else "room"
        enclosed[index] = dict(index=index, bbox=Box(xs.start, ys.start, xs.stop, ys.stop),
                               fill=mask.sum() / mask.size, area=int(mask.sum()), kind=kind)
    return areas, enclosed


def assign(printed, areas: np.ndarray, enclosed: dict, sx: float, sy: float) -> dict[int, list]:
    by_area: dict[int, list] = {}
    for label in printed:
        index = area_at(areas, label.x, label.y, sx, sy, set(enclosed))
        if index:
            by_area.setdefault(index, []).append(label)
    return by_area


PARTITION_MIN = 1.2   # metres
PARTITION_CONTRAST = .15


def reach(solid: np.ndarray, start: int, step: int, limit: int = 16):
    """First index from start, moving by step, where solid is true, within limit cells."""
    for k in range(limit + 1):
        i = start + k * step
        if not 0 <= i < len(solid):
            return None
        if solid[i]:
            return i
    return None


def partitions(image, walls: np.ndarray, outside: np.ndarray, mpp: float, pieces: np.ndarray | None = None,
               step: tuple[float, float] | None = None) -> list[Box]:
    """Thin solid lines from wall to wall, at least 1.2 m long, read from the image.

    Done at up to 1200 px, where a dashed open-plan boundary still breaks into dashes while a
    partition stays one line. A line must be darker than the floor on both sides, inside the
    flat away from the outer wall (window glazing is drawn like this), and end at walls: at wall
    pieces when given, so a line runs through a small end cap to the wall behind it. step is how many
    image pixels one model pixel covers along x and y; a padded view does not span the image."""
    from scipy import ndimage

    pieces = walls if pieces is None else pieces
    scale = min(1., 1200 / max(image.size))
    small = image.convert("L")
    if scale < 1:
        small = small.resize((round(image.width * scale), round(image.height * scale)))
    gray = np.asarray(small, np.float32) / 255
    h, w = gray.shape
    cx, cy = (1 / (s * scale) for s in step or (image.width / SIZE, image.height / SIZE))  # model pixels per pixel here
    rows = np.minimum((np.arange(h) * cy).astype(int), SIZE - 1)
    cols = np.minimum((np.arange(w) * cx).astype(int), SIZE - 1)
    wall = walls[rows][:, cols]
    away = ndimage.binary_dilation(outside, iterations=4)[rows][:, cols]
    length = PARTITION_MIN / (mpp / scale)
    found = []
    for vertical in (True, False):
        g, blocked = (gray, wall | away) if vertical else (gray.T, (wall | away).T)
        padded = np.pad(g, ((0, 0), (4, 4)), mode="edge")
        side = np.minimum(padded[:, :-8], padded[:, 8:])
        line = (side - g >= PARTITION_CONTRAST) & (side >= .5) & ~blocked
        line = ndimage.binary_closing(line, np.ones((3, 1)))  # one-pixel breaks along the line
        runs_, _ = ndimage.label(line, structure=[[0, 1, 0], [0, 1, 0], [0, 1, 0]])
        long = np.zeros_like(line)
        for k, region in enumerate(ndimage.find_objects(runs_), start=1):
            if region is not None and region[0].stop - region[0].start >= length:
                long[region] |= runs_[region] == k
        parts, _ = ndimage.label(ndimage.binary_dilation(long, np.ones((1, 3))))
        for region in ndimage.find_objects(parts):
            if region is None or region[1].stop - region[1].start > 8:
                continue
            (y0, y1), (x0, x1) = (region[0].start, region[0].stop), (region[1].start, region[1].stop)
            if not vertical:
                (y0, y1), (x0, x1) = (x0, x1), (y0, y1)
            # Model-grid box, at least two cells thick, and both ends at a wall.
            mx0, mx1 = int(x0 * cx), max(int(x0 * cx) + 2, math.ceil(x1 * cx))
            my0, my1 = int(y0 * cy), max(int(y0 * cy) + 2, math.ceil(y1 * cy))
            # Extend each end to the wall it meets: lines often stop at a drawn end cap.
            if vertical:
                top = reach(pieces[:, mx0:mx1].any(1), my0, -1)
                bottom = reach(pieces[:, mx0:mx1].any(1), my1 - 1, 1)
                if top is not None and bottom is not None:
                    found.append(Box(mx0, top + 1, mx1, bottom))
            else:
                left = reach(pieces[my0:my1].any(0), mx0, -1)
                right = reach(pieces[my0:my1].any(0), mx1 - 1, 1)
                if left is not None and right is not None:
                    found.append(Box(left + 1, my0, right, my1))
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
