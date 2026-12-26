"""Draw a vector plan the way flats are drawn in listings, with exact labels and scale.

Every drawing choice is random: wall fill, door and window symbols, floor colours, furniture, room
names in English or Russian, printed sizes or areas, dimension chains, line weight, noise and
compression. The labels do not depend on the style: walls, doors and windows, room types, and the
true metres per pixel.
"""
import math
from functools import lru_cache
from pathlib import Path

import cv2
import numpy as np
from PIL import Image, ImageDraw, ImageFont

from .plans import (BALCONY, BATHROOM, BEDROOM, CLOSET, HALL, KITCHEN, LIVING, OTHER, Plan, extent, polygons)

SIZE = 512
DRAW = 1024  # drawn at twice the size, then reduced
BACKGROUND, DOOR, WINDOW, WALL = range(4)

NAMES = {
    BATHROOM: ["Bathroom", "Bath", "WC", "Toilet", "BATHROOM", "Санузел", "Ванная", "С/у", "Туалет"],
    BEDROOM: ["Bedroom", "Master Bedroom", "BEDROOM", "Bedroom 1", "Bedroom 2", "Спальня", "Детская", "Кабинет", "Жилая комната"],
    LIVING: ["Living Room", "Living", "LIVING", "Lounge", "Гостиная", "Зал", "Жилая комната", "Общая комната"],
    KITCHEN: ["Kitchen", "KITCHEN", "Kitchen / Dining", "Кухня", "Кухня-столовая"],
    HALL: ["Hall", "Entrance", "Corridor", "Прихожая", "Коридор", "Холл"],
    CLOSET: ["Closet", "Storage", "Laundry", "Гардероб", "Кладовая", "Гардеробная"],
    BALCONY: ["Balcony", "Terrace", "Балкон", "Лоджия"], OTHER: ["Room", "Комната"],
}
FONTS = ["arial", "arialbd", "calibri", "calibrib", "segoeui", "tahoma", "times", "verdana", "georgia", "consola",
         "bahnschrift", "trebuc", "DejaVuSans", "LiberationSans-Regular"]
TINTS = {BATHROOM: (205, 228, 240), BEDROOM: (236, 214, 190), LIVING: (243, 230, 200), KITCHEN: (250, 220, 180),
         HALL: (228, 228, 222), CLOSET: (222, 216, 206), BALCONY: (212, 232, 208), OTHER: (232, 232, 232)}


@lru_cache(maxsize=1)
def font_files() -> list[str]:
    found = []
    for name in FONTS:
        try:
            ImageFont.truetype(name + ".ttf", 12)
            found.append(name + ".ttf")
        except OSError:
            continue
    if not found:
        raise RuntimeError("No TrueType fonts were found for plan labels.")
    return found


@lru_cache(maxsize=512)
def font(name: str, size: int):
    return ImageFont.truetype(name, size)


class Canvas:
    """Maps metres to pixels and draws anti-aliased shapes."""

    def __init__(self, image, scale, ox, oy):
        self.image, self.scale, self.ox, self.oy = image, scale, ox, oy

    def points(self, coords) -> np.ndarray:
        a = np.asarray(coords, float)[:, :2]
        return np.round((a * self.scale + [self.ox, self.oy]) * 16).astype(np.int32)

    def fill(self, shape, colour, aa=True):
        rings = []
        for p in polygons(shape):
            rings.append(self.points(p.exterior.coords))
            rings += [self.points(r.coords) for r in p.interiors]
        if rings:
            cv2.fillPoly(self.image, rings, colour, cv2.LINE_AA if aa else cv2.LINE_8, 4)

    def outline(self, shape, colour, width):
        for p in polygons(shape):
            for ring in [p.exterior, *p.interiors]:
                cv2.polylines(self.image, [self.points(ring.coords)], True, colour, width, cv2.LINE_AA, 4)

    def line(self, a, b, colour, width):
        p, q = self.points([a, b])
        cv2.line(self.image, tuple(map(int, p)), tuple(map(int, q)), colour, width, cv2.LINE_AA, 4)

    def path(self, coords, colour, width, dashed=False):
        pts = self.points(coords)
        if not dashed:
            cv2.polylines(self.image, [pts], False, colour, width, cv2.LINE_AA, 4)
            return
        for i in range(0, len(pts) - 1, 2):
            cv2.line(self.image, tuple(map(int, pts[i])), tuple(map(int, pts[i + 1])), colour, width, cv2.LINE_AA, 4)


def frame(shape) -> tuple[np.ndarray, np.ndarray, np.ndarray, float, float]:
    """Centre, direction along the opening, direction across the wall, length and thickness."""
    ring = np.asarray(shape.minimum_rotated_rectangle.exterior.coords)[:4]
    a, b = ring[1] - ring[0], ring[2] - ring[1]
    if np.hypot(*a) < np.hypot(*b):
        a, b = b, a
    length, depth = float(np.hypot(*a)), float(np.hypot(*b))
    return ring.mean(0), a / max(length, 1e-6), b / max(depth, 1e-6), length, depth


def draw_door(c: Canvas, shape, style, ink, thin, paper, rng):
    c.fill(shape.buffer(.01), paper)
    centre, along, across, length, depth = frame(shape)
    if style == "gap" or length > 2.2:
        if rng.random() < .5:
            c.outline(shape, ink, thin)
        return
    if style == "sliding":
        for k in (-1, 1):
            mid = centre + along * length / 4 * k + across * depth * .2 * k
            c.line(mid - along * length * .27, mid + along * length * .27, ink, thin * 2)
        return
    side = across * rng.choice([-1, 1])
    leaves = [(1, length)] if length < 1.25 else [(1, length / 2), (-1, length / 2)]
    if length < 1.25 and rng.random() < .5:
        leaves = [(-1, length)]
    weight = thin * int(rng.integers(1, 4))
    dashed = rng.random() < .35
    for hand, leaf in leaves:
        hinge = centre + along * hand * length / 2 + side * depth / 2
        opened = 90 if style == "swing" else 60 if style == "half" else 35
        turn = [math.radians(t) for t in np.linspace(0, opened, 17)]
        arc = [hinge + (-along * hand * math.cos(t) + side * math.sin(t)) * leaf for t in turn]
        c.line(hinge, arc[-1], ink, weight)
        if style == "swing" or rng.random() < .5:
            c.path(arc, ink, thin, dashed)


def draw_window(c: Canvas, shape, style, ink, thin, paper, blue):
    c.fill(shape, paper)
    centre, along, across, length, depth = frame(shape)
    colour = blue if style in ("blue", "glass") else ink
    if style == "glass":
        c.fill(shape, (235, 206, 170))
    offsets = {"single": [0], "double": [-.18, .18], "triple": [-.3, 0, .3], "blue": [0], "glass": [0],
               "box": [-.5, .5], "edge": [-.5, 0, .5]}[style]
    for o in offsets:
        mid = centre + across * depth * o
        c.line(mid - along * length / 2, mid + along * length / 2, colour, thin * (2 if style == "blue" else 1))
    if style in ("box", "edge", "double", "triple"):
        c.outline(shape, ink, thin)


SKIP = {"curtain", "painting", "chandelier", "ceiling_light", "ornaments", "lighting", "illumination", "wall_lamp", "pillow",
        "wall_decoration", "air_outlet", "air_conditioner", "tv", "cushion", "bedding", "flowers", "toy", "desk_lamp", "computer",
        "range_hood", "water_heater", "mirror", "wall_cabinet", "cinema_curtain", "towel_and_blanket", "stairs"}


def draw_item(c: Canvas, kind, x, y, angle, w, d, ink, fill, thin):
    ca, sa = math.cos(angle), math.sin(angle)

    def at(u, v):
        return x + u * ca - v * sa, y + u * sa + v * ca

    def rect(u0, v0, u1, v1, colour=fill):
        pts = c.points([at(u0, v0), at(u1, v0), at(u1, v1), at(u0, v1)])
        if colour is not None:
            cv2.fillPoly(c.image, [pts], colour, cv2.LINE_AA, 4)
        cv2.polylines(c.image, [pts], True, ink, thin, cv2.LINE_AA, 4)

    def ring(u, v, r):
        cx, cy = c.points([at(u, v)])[0]
        cv2.circle(c.image, (int(cx), int(cy)), max(8, int(r * c.scale * 16)), ink, thin, cv2.LINE_AA, 4)

    rect(-w / 2, -d / 2, w / 2, d / 2)
    if "bed" in kind and "cabinet" not in kind:
        for k in (-1, 1) if w > 1.3 else (0,):
            pw = min(w * .4, .6)
            rect(k * w / 4 - pw / 2, d / 2 - .45, k * w / 4 + pw / 2, d / 2 - .1)
        c.line(at(-w / 2, d / 2 - .6), at(w / 2, d / 2 - .6), ink, thin)
    elif "sofa" in kind:
        rect(-w / 2 + .12, -d / 2, w / 2 - .12, d / 2 - .2)
    elif kind in ("toilet",):
        ring(0, -d * .1, min(w, d) * .4)
    elif kind in ("stove", "gas_stove", "integrated_stove"):
        for u in (-.25, .25):
            for v in (-.2, .2):
                ring(u * w, v * d, min(w, d) * .14)
    elif "sink" in kind or kind in ("washing_machine", "bathroom_cabinet", "washing_cabinet"):
        ring(0, 0, min(w, d) * .3)
    elif kind in ("tub",):
        rect(-w / 2 + .07, -d / 2 + .07, w / 2 - .07, d / 2 - .07)
    elif kind == "wardrobe":
        c.line(at(-w / 2, 0), at(w / 2, 0), ink, thin)


STOCK = {BATHROOM: [("toilet", .4, .65), ("sink", .6, .45), ("tub", 1.7, .75), ("washing_machine", .6, .6)],
         BEDROOM: [("bed", 1.7, 2.05), ("wardrobe", 1.8, .6), ("nightstand", .5, .4), ("desk", 1.2, .6)],
         LIVING: [("sofa", 2.1, .95), ("tv_cabinet", 1.8, .4), ("coffee_table", 1., .6), ("dining_table", 1.5, .85)],
         KITCHEN: [("stove", .6, .6), ("sink", .8, .5), ("refrigerator", .65, .65), ("dining_table", 1.2, .8)]}


def stock_items(plan: Plan, rng):
    """Plausible pieces against walls for plans that come without furniture."""
    out = []
    for kind, shape in plan.rooms:
        x0, y0, x1, y1 = shape.bounds
        for name, w, d in STOCK.get(kind, []):
            if rng.random() < .35:
                continue
            wall = int(rng.integers(4))
            along = (x1 - x0) if wall % 2 == 0 else (y1 - y0)
            across = (y1 - y0) if wall % 2 == 0 else (x1 - x0)
            if along < w + .1 or across < d + .4:
                continue
            t = float(rng.uniform(w / 2, along - w / 2))
            spot = [(x0 + t, y0 + d / 2, math.pi), (x1 - d / 2, y0 + t, math.pi * 1.5),
                    (x0 + t, y1 - d / 2, 0.), (x0 + d / 2, y0 + t, math.pi / 2)][wall]
            out.append((name, *spot, w, d))
    return out


def text(draw, at, value, face, size, colour, bold=0):
    draw.text(at, value, font=font(face, max(6, size)), fill=colour, anchor="mm", stroke_width=bold, stroke_fill=colour)


def size_text(shape, style, rng):
    x0, y0, x1, y1 = shape.bounds
    w, h, area = x1 - x0, y1 - y0, shape.area
    if style == "area":
        value = f"{area:.{int(rng.integers(1, 3))}f}"
        value = value.replace(".", ",") if rng.random() < .5 else value
        return value + str(rng.choice(["", " м²", " m²", " кв.м", " m2", " sq.m"]))
    if style == "feet":
        ft = lambda v: f"{int(v / .3048)}'{int(v / .3048 % 1 * 12)}\""  # noqa: E731
        return f"{ft(w)} x {ft(h)}"
    if style == "mm":
        return f"{w * 1000:.0f} x {h * 1000:.0f}"
    return f"{w:.2f} x {h:.2f}" + str(rng.choice(["", " m", "m", " м"]))


def chain(c: Canvas, draw, plan: Plan, bounds, face, size, ink, thin, rng):
    """Dimension lines outside the flat, in millimetres as on construction drawings."""
    x0, y0, x1, y1 = bounds
    gap = float(rng.uniform(.35, .7))
    for horizontal in (True, False):
        if rng.random() < .35:
            continue
        cuts = {round(v, 1) for _, s in plan.rooms for v in (s.bounds[0::2] if horizontal else s.bounds[1::2])}
        lo, hi = (x0, x1) if horizontal else (y0, y1)
        cuts = sorted({lo, hi} | {v for v in cuts if lo + .8 < v < hi - .8}) if rng.random() < .6 else [lo, hi]
        kept = [cuts[0]]
        for v in cuts[1:]:
            if v - kept[-1] > .7:
                kept.append(v)
        far = (y0 - gap) if horizontal else (x0 - gap)
        for a, b in zip(kept, kept[1:]):
            p, q = ((a, far), (b, far)) if horizontal else ((far, a), (far, b))
            c.line(p, q, ink, thin)
            for end in (p, q):
                c.line((end[0] - .08, end[1] + .08), (end[0] + .08, end[1] - .08), ink, thin)
            mid = (np.array(p) + q) / 2 * c.scale + [c.ox, c.oy]
            offset = (0, -size * .8) if horizontal else (-size * 1.4, 0)
            text(draw, (mid[0] + offset[0], mid[1] + offset[1]), f"{(b - a) * 1000:.0f}", face, size, ink)


def orient(plan: Plan, rng):
    """Quarter turns and mirroring as an affinity matrix, applied to every shape."""
    k, flip = int(rng.integers(4)), bool(rng.random() < .5)
    ca, sa = [(1, 0), (0, 1), (-1, 0), (0, -1)][k]
    f = -1 if flip else 1
    return np.array([[ca * f, -sa], [sa * f, ca]], float)


def transform(plan: Plan, m: np.ndarray) -> Plan:
    from shapely import affinity

    from .plans import Item, Opening

    t = [m[0, 0], m[0, 1], m[1, 0], m[1, 1], 0, 0]
    go = lambda s: affinity.affine_transform(s, t)  # noqa: E731
    items = []
    for i in plan.items:
        x, y = m @ [i.x, i.y]
        u = m @ [math.cos(i.angle), math.sin(i.angle)]
        v = m @ [-math.sin(i.angle), math.cos(i.angle)]
        angle = math.atan2(u[1], u[0])
        if u[0] * v[1] - u[1] * v[0] < 0:  # a mirrored box keeps its front, not its left side
            angle = math.atan2(-v[0], v[1])
        items.append(Item(i.kind, x, y, angle, i.width, i.depth))
    return Plan(plan.key, [(k, go(s)) for k, s in plan.rooms], go(plan.walls),
                [Opening(go(o.shape), o.kind, o.width) for o in plan.openings], items)


def render(plan: Plan, rng: np.random.Generator):
    """Returns (RGB image, boundary labels, room labels, metres per pixel), all SIZE x SIZE."""
    plan = transform(plan, orient(plan, rng))
    x0, y0, x1, y1 = plan.walls.bounds
    dims = rng.random() < .3
    margin = 1.3 if dims else .15
    span = max(x1 - x0, y1 - y0) + 2 * margin
    scale = DRAW * float(rng.uniform(.55, 1.) if rng.random() < .5 else rng.uniform(.85, 1.)) / span
    # Flush left or top as well as centred: non-square images are padded on the right and bottom.
    free = np.array([DRAW - (x1 - x0 + 2 * margin) * scale, DRAW - (y1 - y0 + 2 * margin) * scale])
    shift = free * (rng.uniform(0, .15, 2) if rng.random() < .5 else rng.uniform(0, 1, 2))
    ox, oy = (margin - x0) * scale + shift[0], (margin - y0) * scale + shift[1]

    page = int(rng.integers(244, 256)) if rng.random() < .75 else int(rng.integers(215, 245))
    paper = (page,) * 3
    image = np.full((DRAW, DRAW, 3), page, np.uint8)
    c = Canvas(image, scale, ox, oy)
    thin = int(rng.integers(1, 4))
    dark = int(rng.integers(0, 70)) if rng.random() < .8 else int(rng.integers(70, 130))
    ink = (dark,) * 3

    # Floors
    floor = rng.choice(["plain", "tint", "one", "wood"], p=[.45, .25, .15, .15])
    one = tuple(int(v) for v in rng.integers(205, 250, 3))
    for kind, shape in plan.rooms:
        colour = paper
        if floor == "tint":
            colour = tuple(int(np.clip(v + rng.integers(-14, 15), 0, 255)) for v in TINTS[kind][::-1])
        elif floor == "one":
            colour = one
        elif floor == "wood" and kind != BATHROOM:
            colour = tuple(int(np.clip(v + rng.integers(-10, 11), 0, 255)) for v in (168, 190, 214))
        c.fill(shape, colour)
        if floor != "plain" and rng.random() < .35 or (floor == "plain" and rng.random() < .08):
            grid(c, shape, colour, float(rng.uniform(.2, .6)), bool(kind == BATHROOM or rng.random() < .3))

    # Walls
    look = rng.choice(["solid", "hollow", "grey", "hatch", "colour"], p=[.6, .13, .13, .07, .07])
    solid = plan.walls
    if look == "solid":
        c.fill(solid, ink)
    elif look == "hollow":
        c.fill(solid, paper)
        c.outline(solid, ink, thin + 1)
    elif look == "hatch":
        hatch(c, solid, ink, thin, paper)
    else:
        tone = tuple(int(v) for v in rng.integers(60, 170, 3)) if look == "colour" else (int(rng.integers(90, 180)),) * 3
        c.fill(solid, tone)
        if rng.random() < .6:
            c.outline(solid, ink, thin)

    door = rng.choice(["swing", "half", "narrow", "sliding", "gap"], p=[.55, .12, .06, .07, .2])
    window = rng.choice(["single", "double", "triple", "blue", "glass", "box", "edge"])
    for o in plan.openings:
        if o.kind == "window":
            draw_window(c, o.shape, window, ink, thin, paper, (int(rng.integers(190, 256)), 150, 60))
    items = [(i.kind, i.x, i.y, i.angle, i.width, i.depth) for i in plan.items if i.kind not in SKIP and i.kind != "carpet"]
    if not items:
        items = stock_items(plan, rng)
    if rng.random() < .55:
        fill = paper if rng.random() < .6 else tuple(int(v) for v in rng.integers(190, 250, 3))
        soft = ink if rng.random() < .6 else (150,) * 3
        for i in items:
            draw_item(c, *i, soft, fill, max(1, thin - 1))
    for o in plan.openings:
        if o.kind == "door":
            draw_door(c, o.shape, door if rng.random() < .9 else "swing", ink, thin, paper, rng)

    # Text
    pil = Image.fromarray(image)
    draw = ImageDraw.Draw(pil)
    face = str(rng.choice(font_files()))
    size = int(np.clip(rng.normal(20, 5), 11, 36))
    named, sized = rng.random() < .7, rng.random() < .7
    style = rng.choice(["area", "metres", "mm", "feet"], p=[.5, .25, .15, .1])
    russian = rng.random() < .5
    for kind, shape in plan.rooms:
        spot = shape.representative_point()
        px, py = spot.x * scale + ox, spot.y * scale + oy
        options = [n for n in NAMES[kind] if any("а" <= ch.lower() <= "я" for ch in n) == russian] or NAMES[kind]
        if named and rng.random() < .93:
            text(draw, (px, py - size * .6), str(rng.choice(options)), face, size, ink)
        if sized and rng.random() < .93:
            text(draw, (px, py + size * .6), size_text(shape, style, rng), face, max(9, size - 3), ink)
    c.image = image = np.array(pil)
    if dims:
        pil = Image.fromarray(image)
        draw = ImageDraw.Draw(pil)
        c.image = np.asarray(pil)
        lines = np.array(pil)
        c.image = lines
        chain(c, draw, plan, (x0, y0, x1, y1), face, max(10, size - 4), ink, 1, rng)
        image = np.minimum(np.array(pil), lines)

    out = cv2.resize(image, (SIZE, SIZE), interpolation=cv2.INTER_AREA)
    return degrade(out, rng), *labels(plan, scale / 2, ox / 2, oy / 2), 2 / scale


def grid(c, shape, colour, step, tiles):
    """Tile joints or floorboards, clipped to the room."""
    layer, mask = np.zeros(c.image.shape[:2], np.uint8), np.zeros(c.image.shape[:2], np.uint8)
    x0, y0, x1, y1 = shape.bounds
    g = Canvas(layer, c.scale, c.ox, c.oy)
    for v in np.arange(y0, y1, step):
        g.line((x0, v), (x1, v), 255, 1)
    if tiles:
        for v in np.arange(x0, x1, step):
            g.line((v, y0), (v, y1), 255, 1)
    Canvas(mask, c.scale, c.ox, c.oy).fill(shape, 255)
    c.image[(layer > 0) & (mask > 0)] = [max(0, v - 22) for v in colour]


def hatch(c, shape, ink, thin, paper):
    c.fill(shape, paper)
    mask = np.zeros(c.image.shape[:2], np.uint8)
    Canvas(mask, c.scale, c.ox, c.oy).fill(shape, 255)
    yy, xx = np.mgrid[:mask.shape[0], :mask.shape[1]]
    c.image[(mask > 0) & ((xx + yy) % 9 < 2)] = ink
    c.outline(shape, ink, thin + 1)


def labels(plan: Plan, scale, ox, oy):
    boundary, rooms = np.zeros((SIZE, SIZE), np.uint8), np.zeros((SIZE, SIZE), np.uint8)
    b, r = Canvas(boundary, scale, ox, oy), Canvas(rooms, scale, ox, oy)
    for kind, shape in plan.rooms:
        r.fill(shape, kind, False)
    b.fill(plan.walls, WALL, False)
    for o in plan.openings:
        b.fill(o.shape, WINDOW if o.kind == "window" else DOOR, False)
    rooms[boundary > 0] = 0
    return boundary, rooms


def degrade(image, rng):
    """Scanning, screenshots and messengers: blur, noise, colour shifts and JPEG blocks."""
    if rng.random() < .3:
        small = int(SIZE * rng.uniform(.5, .95))
        image = cv2.resize(cv2.resize(image, (small, small), interpolation=cv2.INTER_AREA), (SIZE, SIZE))
    if rng.random() < .25:
        image = cv2.GaussianBlur(image, (3, 3), float(rng.uniform(.3, 1.1)))
    if rng.random() < .3:
        noise = rng.normal(0, rng.uniform(2, 11), image.shape)
        image = np.clip(image + noise, 0, 255).astype(np.uint8)
    if rng.random() < .3:
        gain, bias = rng.uniform(.75, 1.1), rng.uniform(-15, 20)
        image = np.clip(image * gain + bias, 0, 255).astype(np.uint8)
    if rng.random() < .5:
        _, data = cv2.imencode(".jpg", image, [cv2.IMWRITE_JPEG_QUALITY, int(rng.integers(35, 95))])
        image = cv2.imdecode(data, cv2.IMREAD_COLOR)
    return cv2.cvtColor(image, cv2.COLOR_BGR2RGB)
