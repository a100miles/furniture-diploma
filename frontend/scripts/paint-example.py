"""Paint the example room of the main page, and every piece of furniture in it.

    ..\\.venv\\Scripts\\python.exe scripts\\paint-example.py     # needs numpy, opencv, pillow; run in frontend/

The pictures in scripts/example-room/ look like photographs, but were cut out of two generated pictures of one room.
They are painted the way the house on the first screen is: fine ink lines first, then glaze over glaze of thin colour
that gathers at its edges and never quite meets the line. Shadows are glazes of their own, and white is bare paper.
Writes, for app/ui/roomScene.ts,

    app/assets/room/<name>.webp    two sheets of the same size in one picture: the paint above, the ink below
    app/assets/room/<name>-small.webp
    app/assets/room/flow.webp      when the paint reaches a point of the empty room, black first
"""
import re
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import cv2
import numpy as np
from PIL import Image

HERE = Path(__file__).resolve().parent
PHOTOS, ROOM, SCENE = HERE / "example-room", HERE.parent / "app" / "assets" / "room", HERE.parent / "app" / "ui" / "roomScene.ts"
WIDE, HIGH, K = 3104, 1728, .8                        # the room is described in WIDE x HIGH, and painted K times that size
W, H = round(WIDE * K), round(HIGH * K)
PAD = 24                                              # room around a piece for a line that strays
INK = np.array([50, 38, 30], np.float32) / 255
rng = np.random.default_rng(41)
Y, X = np.mgrid[0:H, 0:W].astype(np.float32)


def blur(image, size):
    """A wide blur works on a smaller copy: it looks the same and takes a fraction of the time."""
    n = max(1, int(size // 5))
    if n == 1:
        return cv2.GaussianBlur(image, (0, 0), size)
    small = cv2.resize(image, (max(1, image.shape[1] // n), max(1, image.shape[0] // n)), interpolation=cv2.INTER_AREA)
    small = cv2.GaussianBlur(small, (0, 0), size / n, borderType=cv2.BORDER_REPLICATE)
    return cv2.resize(small, (image.shape[1], image.shape[0]), interpolation=cv2.INTER_CUBIC)


def smooth(a, b, v):
    t = np.clip((v - a) / (b - a), 0, 1)
    return t * t * (3 - 2 * t)


def noise(size, octaves=1):
    """Smooth noise, mean 0 and deviation 1. size is the width of its blots."""
    total = 0
    for k in range(octaves):
        s = max(.8, size / 2 ** k)
        step = max(1., s / 3)
        small = cv2.GaussianBlur(rng.standard_normal((int(H / step) + 9, int(W / step) + 9), np.float32), (0, 0), s / step / 2)
        total = total + cv2.resize(small / small.std(), (W, H), interpolation=cv2.INTER_CUBIC) * .55 ** k
    return total / total.std()


def inside(mask):
    return cv2.distanceTransform((mask > .5).astype(np.uint8), cv2.DIST_L2, 5)


def move(image, dx, dy):
    y, x = np.mgrid[0:image.shape[0], 0:image.shape[1]].astype(np.float32)
    return cv2.remap(image, x + dx, y + dy, cv2.INTER_LINEAR, borderMode=cv2.BORDER_REPLICATE)


GRAIN = .75 * noise(2.2) + .35 * noise(4.5)           # hollows of cold-pressed paper
BLOT, CLOUD, WARM, FRAY = noise(420, 3), noise(150, 3), noise(260, 2), noise(14, 2)
BRUSH, PEN = (noise(70, 3), noise(70, 3)), (noise(70, 3), noise(70, 3))      # how far an unsteady hand strays


def under(x0, y0, h, w):
    """The same paper lies under everything: looks up the fields above for a part of the sheet."""
    at = np.ix_(np.clip(np.arange(y0, y0 + h), 0, H - 1), np.clip(np.arange(x0, x0 + w), 0, W - 1))
    return lambda *fields: [field[at] for field in fields]


# --- brush and pen ----------------------------------------------------------------------------
def spread(rgb, solid):
    """Colours run on outside a shape, so that its edge is no edge to the brush."""
    full, known = rgb * solid[..., None], solid.copy()
    for size in (2, 5, 12, 30, 80):
        near = blur(solid, size)
        take = (known < .5) & (near > .02)
        full[take] = (blur(rgb * solid[..., None], size) / np.maximum(near, 1e-3)[..., None])[take]
        known[take] = 1
    full[known < .5] = full[known > .5].mean(0)
    return np.clip(full, 0, 1)


def quiet(rgb, keep, fine):
    """Without the weave of a cloth or the grain of wood: shapes stay, their texture goes."""
    lab = cv2.cvtColor(rgb, cv2.COLOR_RGB2LAB)
    for _ in range(4):
        lab = cv2.bilateralFilter(lab, -1, keep, fine)
    return np.clip(cv2.cvtColor(lab, cv2.COLOR_LAB2RGB), .03, 1)


def wash(rgb, body, x0, y0, white=.05, gain=.7, bend=.8, rich=1., tint=None, steps=4, crisp=.03, shaky=.06, pool=.35,
         flat=.35, uneven=.12, stray=1.6, slip=.7, hue=.05, much=1., top=None):
    """Lay thin colour over a body, a glaze for every step of its shading. Returns the pigment on the paper.
    white: what stays paper. rich: colourfulness. shaky, stray, slip: how far the glazes miss the shapes.
    crisp: how soft their edges are, pool: how much pigment gathers there. flat: how much shading stays unbroken."""
    grain, blot, cloud, warm, fray, dx, dy = under(x0, y0, *body.shape)(GRAIN, BLOT, CLOUD, WARM, FRAY, *BRUSH)
    pigment = -np.log(np.clip(rgb, .03, 1))
    tone = pigment.mean(-1)
    own = np.clip(1 + (pigment / np.maximum(tone, 1e-3)[..., None] - 1) * np.asarray(rich, np.float32)[..., None], .02, None)
    if tint is not None:
        own = own * .1 + tint * .9
    own = np.clip(own * (1 + hue * warm[..., None] * np.array([-.6, .1, .9], np.float32)), .02, None)
    own /= own.mean(-1, keepdims=True)
    tone = np.clip(tone - white, 0, None) ** bend * gain
    tone, own, m = (move(v.astype(np.float32), dx * stray + slip, dy * stray + slip * .8) for v in (tone, own, body))
    top = top or np.quantile(tone[m > .5], .985)
    wide = tone + (blot * .6 + cloud * .4) * shaky * top
    paint = np.zeros_like(tone)
    for k in range(steps):
        soft = crisp * (1 + 3 * smooth(.3, 1.6, cloud))                      # here and there wet in wet
        glaze = smooth(-1, 1, ((wide - (k + .3) / steps * top) / top + .008 * fray) / soft)
        d = inside(glaze)
        paint += glaze * (1 + pool * (np.exp(-d / 1.7) + .3 * np.exp(-d / 12)) * np.clip(.8 + cloud * .7, 0, 2)) * top / steps
    paint = (paint * (1 - flat) + tone * flat) * much * (1 + uneven * (.65 * blot + .5 * cloud))
    d = inside(m)
    paint += (np.exp(-d / 1.8) + .3 * np.exp(-d / 13)) * pool * .13 * (top * .5 + .04) * np.clip(.9 + cloud * .8, 0, 2)
    return (np.clip(paint * (1 + .05 * grain), 0, None) * m)[..., None] * own


def shade(depth, x0, y0):
    """A shadow in up to three glazes, which have an edge where a blur has none."""
    fray, cloud, blot = under(x0, y0, *depth.shape)(FRAY, CLOUD, BLOT)
    wide, total = depth * (1 + .22 * cloud + .1 * blot) + .012 * fray, 0
    for at, much, soft in ((.12, .11, .03), (.32, .14, .06), (.6, .18, .1)):
        glaze = smooth(at - soft, at + soft, wide)
        d = inside(glaze)
        total = total + much * glaze * (1 + .4 * np.exp(-d / 1.8) + .2 * np.exp(-d / 12)) * smooth(-2.4, -.2, cloud * .4 + (depth - at) * 6)
    return total


def lines(rgb, low=-.018, high=.004, long=5):
    """Ink where a dark shape meets a light one, joined along the shape into strokes."""
    lab = cv2.cvtColor(rgb, cv2.COLOR_RGB2LAB) / 100
    grey = lab[..., 0] + .5 * lab[..., 1] + .5 * lab[..., 2]
    gx, gy = (cv2.Sobel(blur(grey, 1.2), cv2.CV_32F, *d) for d in ((1, 0), (0, 1)))
    a, b, c = blur(gx * gx, 3), blur(gx * gy, 3), blur(gy * gy, 3)
    turn = .5 * np.arctan2(2 * b, a - c) + np.pi / 2
    way = np.cos(turn), np.sin(turn)
    found = blur(grey, 1.15) - .985 * blur(grey, 1.84)
    stroke, weight = found.copy(), 1.
    for back in (1, -1):
        px, py = np.zeros_like(grey), np.zeros_like(grey)
        dx, dy = way[0] * back, way[1] * back
        for i in range(1, 2 * long):
            px, py = px + dx, py + dy
            nx, ny = (move(v, px, py) for v in way)
            turned = np.where(nx * dx + ny * dy < 0, np.float32(-1), np.float32(1))
            dx, dy, w = nx * turned, ny * turned, float(np.exp(-(i / long) ** 2 / 2))
            stroke += w * move(found, px, py)
            weight += w
    return smooth(high, low, stroke / weight)


def nib(ink, x0, y0, stray=.8):
    """The unsteady hand and the uneven pressure of a pen."""
    grain, cloud, dx, dy = under(x0, y0, *ink.shape)(GRAIN, CLOUD, *PEN)
    ink = move(ink.astype(np.float32), dx * stray, dy * stray) if stray else ink
    return np.clip(ink * np.clip(.84 + .26 * cloud, .4, 1) * np.clip(.93 + .16 * grain, .3, 1), 0, 1)


# --- the furniture ----------------------------------------------------------------------------
def ribs(x0, y0, h, w):
    """The paper lamp is held by rings of thin wire."""
    sheet, r = np.zeros((h, w), np.uint8), 102 * K
    for v in np.linspace(-.86, .86, 11):
        half = r * np.sqrt(1 - v * v)
        at = round((1949 * K - x0) * 16), round((536 * K - y0 + r * v) * 16)
        cv2.ellipse(sheet, at, (round(half * 16), round(half * 1.6)), 0, 8, 172, 150, 1, cv2.LINE_AA, 4)
    return nib(sheet.astype(np.float32) / 255 * .6, x0, y0, .5)


def homely(x0, y0, h, w):
    """What makes a room a home lies on one sheet. The plant wants a quieter green, the lamp and the rug paler paint."""
    y, x = np.mgrid[0:h, 0:w].astype(np.float32)
    x, y = (x + x0) / K, (y + y0) / K
    plant, lamp = (x > 2300) & (y < 1110), (y < 700) & (x < 2200)
    return dict(rich=1.05 - .45 * plant, much=1 - .22 * plant - .35 * lamp - .22 * (y > 1200))


# Where each piece lies in the room, as in BOXES of roomScene.ts, and how it is painted.
PIECES = {
    "shelf": ((1365, 571), dict(keep=6, fine=1.8, gain=.52, rich=.95)),
    "side": ((1770, 884), dict(keep=10, fine=2.6, gain=.5, rich=.9)),
    "home": ((1174, 162), dict(keep=7, fine=1.8, gain=.62, top=1.1)),
    "chair": ((2207, 1054), dict(keep=8, fine=2.8, gain=.62)),
    "sofa": ((509, 934), dict(keep=8, fine=3.2, gain=.6, white=.09, rich=1.1)),
    "table": ((1488, 1177), dict(keep=7, fine=2.4, gain=.6)),
}


def piece(name):
    (left, top), how = PIECES[name]
    photo = np.asarray(Image.open(PHOTOS / f"{name}.webp"), np.float32) / 255
    photo = cv2.copyMakeBorder(photo, PAD, PAD, PAD, PAD, cv2.BORDER_CONSTANT, value=(0, 0, 0, 0))
    x0, y0, rgb, alpha = round(left * K) - PAD, round(top * K) - PAD, photo[..., :3], photo[..., 3]
    # What covers the room is the piece itself, what lets it through is its shadow.
    solid = (alpha > .93).astype(np.uint8)
    count, part, stats, _ = cv2.connectedComponentsWithStats(solid)
    solid = (solid & np.isin(part, [i for i in range(1, count) if stats[i, 4] >= 60])).astype(np.float32)
    body = np.clip(blur(solid, .8), 0, 1)
    how = dict(how)
    seen = quiet(spread(rgb, solid), how.pop("keep"), how.pop("fine"))
    ink = lines(seen) * smooth(.2, .8, blur(solid, 1.2))
    ink = nib(np.maximum(ink, smooth(.36, .06, np.abs(blur(solid, 1.) - .5))), x0, y0)
    if name == "home":
        ink = np.maximum(ink, ribs(x0, y0, *ink.shape))
        how |= homely(x0, y0, *ink.shape)
    paint = np.exp(-wash(seen, body, x0, y0, **how))
    shadow = 1 - np.exp(-shade(blur(np.clip(alpha - body, 0, 1) * (1 - solid), 3), x0, y0) * (1 - body))
    cover = body + (1 - body) * shadow
    paint = (paint * body[..., None] + INK * .6 * ((1 - body) * shadow)[..., None]) / np.maximum(cover, 1e-4)[..., None]
    inner = slice(PAD, -PAD), slice(PAD, -PAD)
    save(name, paint[inner], cover[inner], ink[inner])


# --- the empty room, corner by corner ---------------------------------------------------------
CEILING = (739, -14), (1129, 206), (1529, 428), (2692, 350), (2935, -14)
LEFT = (-40, -40), (739, -14), (1129, 206), (1529, 428), (1529, 1182), (134, 1750), (-40, 1770)
BACK = (1529, 428), (2692, 350), (2692, 1230), (1529, 1182)
RIGHT = (2692, 350), (2935, -14), (3150, -40), (3150, 1710), (2692, 1230)
FLOOR = (1529, 1206), (2692, 1257), (3113, 1735), (3150, 1770), (250, 1770), (305, 1731)
SKIRTING = [((1529, 1182), (1529, 1206), (305, 1731), (250, 1770), (134, 1750)), ((1529, 1182), (2692, 1230), (2692, 1257), (1529, 1206)),
            ((2692, 1230), (3150, 1710), (3150, 1770), (3113, 1735), (2692, 1257))]
WINDOW = (2379, 478), (2690, 462), (3045, 68), (3058, 68), (3058, 1330), (2690, 1094), (2382, 1085), (2377, 1063), (2379, 1063)
SILL = (2690, 1072), (2745, 1070), (3034, 1232), (3034, 1288), (2692, 1077)
PANES = [((2408, 519), (2666, 508), (2666, 1048), (2408, 1043)), ((2757, 488), (2931, 335), (2931, 1146), (2757, 1060)),
         ((2974, 325), (3034, 280), (3034, 1170), (2974, 1145))]
VANISH, BOARD, FRONT = (2320, 850), 134, 1735         # where the boards of the floor would meet, and how wide they are in front
PLASTER = np.array([.62, .95, 1.43], np.float32)      # the colour of the walls, as on the house


def polygon(points):
    m = np.zeros((H * 2, W * 2), np.uint8)
    cv2.fillPoly(m, [np.round(np.array(points, np.float32) * K * 2 * 8).astype(np.int32)], 255, cv2.LINE_AA, 3)
    return cv2.resize(m, (W, H), interpolation=cv2.INTER_AREA).astype(np.float32) / 255


def plane(points, hole=None, soft=0., keep=9., fine=3., gap=1.2, boards=0., **how):
    """One plane of the room. gap: how far its paint stays away from the next. soft: paint only its light, no detail."""
    p = np.array(points) * K
    (x0, y0), (x1, y1) = np.maximum(np.floor(p.min(0)).astype(int) - 12, 0), np.minimum(np.ceil(p.max(0)).astype(int) + 12, (W, H))
    at = slice(y0, y1), slice(x0, x1)
    raw = polygon(points)[at] * (1 if hole is None else 1 - hole[at])
    rgb = spread(photo[at], (raw > .5).astype(np.float32))
    rgb = np.clip(blur(rgb, soft), .03, 1) if soft else quiet(rgb, keep, fine)
    bare = gap * np.clip(.5 + 1.2 * CLOUD[at], 0, 2.4)
    body = smooth(bare - .8, bare + .8, inside(raw)) * np.clip(inside(raw), 0, 1)
    if boards:
        how["much"] = 1 + boards * np.clip(board[at], -1.6, 1.8) * smooth(1190, 1330, Y[at] / K)
    return at, wash(rgb, body, x0, y0, **how)


def pencilled(wide=3., thin=1.9):
    """The long lines of the room, as the page draws them: see `pencilled` in roomScene.ts and in possibilities.css."""
    source = SCENE.read_text(encoding="utf8").split("export const pencilled")[1].split(".match")[0]
    paths = re.findall(r"M[^M]+", "".join(re.findall(r'"([^"]*)"', source)))
    sheet, t = np.zeros((H * 2, W * 2), np.float32), np.linspace(0, 1, 60)[:, None]
    for i, path in enumerate(paths):
        a, b, c = np.array(re.findall(r"-?\d+", path), float).reshape(3, 2)
        curve, late, one = (1 - t) ** 2 * a + 2 * t * (1 - t) * b + t * t * c, i / len(paths), np.zeros((H * 2, W * 2), np.uint8)
        cv2.polylines(one, [np.round(curve * K * 32).astype(np.int32)], False, 255, round((wide + (thin - wide) * late) * K * 2), cv2.LINE_AA, 4)
        sheet = np.maximum(sheet, one * np.float32((.92 - .42 * late) / 255))
    return cv2.resize(sheet, (W, H), interpolation=cv2.INTER_AREA)


# Which board a point of the floor lies on, and how far along it.
near = np.maximum(Y / K, 1190) - VANISH[1]
across, along = (X / K - VANISH[0]) / near * (FRONT - VANISH[1]) / BOARD, 1250 / near
row = np.clip(np.floor(across).astype(int) + 100, 0, 199)
along = along + rng.uniform(0, 7, 200).astype(np.float32)[row]
board = rng.normal(0, 1, (200, 60)).astype(np.float32)[row, np.clip(np.floor(along).astype(int), 0, 59)]
photo = np.asarray(Image.open(PHOTOS / "room.webp").convert("RGB").resize((W, H), Image.LANCZOS), np.float32) / 255
window, sill, glass = polygon(WINDOW), polygon(SILL), np.clip(sum(polygon(p) for p in PANES), 0, 1)

wall = dict(tint=PLASTER, soft=26, white=.05, bend=.95, steps=3, shaky=.13, pool=.3, uneven=.07, stray=1.2, flat=.45)
pane = dict(keep=11, fine=2.2, gain=.72, rich=.85, steps=5, shaky=.05, pool=.45, flat=.2, uneven=.2, gap=1.)
PLANES = [
    dict(wall, points=CEILING, gain=.36), dict(wall, points=LEFT, gain=.4, soft=40),
    dict(wall, points=BACK, hole=window, gain=.44), dict(wall, points=RIGHT, hole=window, gain=.42, soft=20),
    *[dict(points=p, gain=.42, rich=.7, steps=2, pool=.25) for p in SKIRTING],
    dict(points=FLOOR, fine=4, gain=.62, rich=1.05, white=.08, shaky=.07, boards=.16),
    dict(points=WINDOW, hole=np.clip(glass + sill, 0, 1), fine=2.4, gain=.66, rich=1.05, gap=.8),
    dict(points=SILL, fine=2.4, gain=.6, gap=.8), *[dict(pane, points=p) for p in PANES],
]


def drawing():
    """All ink of the empty room: its long lines, the windows with the garden behind them, and the boards."""
    x = round(2360 * K)
    view = np.zeros((H, W), np.float32)
    view[:, x:] = lines(quiet(photo[:, x:], 9, 2.2), low=-.02, high=0.)
    view *= np.clip(1 - blur(1 - np.clip(window + sill, 0, 1), 2) * 2.2, 0, 1) * (1 - .45 * glass)
    seam = np.abs(across - np.round(across)) * BOARD * K * near / (FRONT - VANISH[1])
    end = np.abs(along - np.round(along)) * K * near ** 2 / 1250
    floor = np.maximum(.5 * smooth(1.35, .35, seam), .42 * smooth(1.3, .35, end)) * smooth(-1.4, .2, CLOUD) * smooth(1215, 1330, Y / K)
    floor *= np.clip(1 - blur(1 - polygon(FLOOR), 2) * 2.4, 0, 1)
    return np.maximum(nib(np.maximum(view * .8, floor), 0, 0, .4), nib(pencilled(), 0, 0, 0))


def order():
    """When the paint reaches a point: first the garden behind the windows, last the wall on the left."""
    part = lambda v, a, b: a + (b - a) * np.clip(v, 0, 1)
    flow, u, v = np.ones((H, W), np.float32), X / K, Y / K
    for points, when in (
            (LEFT, part((1529 - u) / 1529 * .72 + (v - 200) / 1500 * .28, .5, 1)),
            (CEILING, part((2700 - u) / 1900 * .7 + (430 - v) / 430 * .3, .42, .86)),
            (BACK, part((2400 - u) / 880 * .75 + (v - 400) / 800 * .25, .3, .68)),
            (RIGHT, part((v - 100) / 1500, .3, .62)),
            (FLOOR, part(np.hypot((u - 2450) / 1.7, v - 1257) / 1150, .16, .8)),
            *[(p, part((2692 - u) / 2200 + .1, .5, .9)) for p in SKIRTING],
            (WINDOW, part((v - 80) / 1200 * .8 + (2700 - u) / 340 * .2, .1, .34)), (SILL, part((u - 2690) / 340, .2, .36)),
            *[(p, part((v - 400) / 700 * .6 + np.abs(u - 2600) / 440 * .4, 0, .2)) for p in PANES]):
        m = polygon(points) > .5
        flow[m] = when[m]
    flow = cv2.resize(flow, (W // 7, H // 7), interpolation=cv2.INTER_AREA)
    Image.fromarray((flow * 255).round().astype(np.uint8)).save(ROOM / "flow.webp", lossless=True, method=6)


def save(name, paint, cover, ink):
    """Both sheets in one picture, large and small. Few levels of cover and ink look the same and halve the files."""
    levels = lambda v, n, least: np.where(v < least, 0, np.round(v * n) / n)
    for end, size in ("", 1), ("-small", .625):
        w, h = round(ink.shape[1] * size), round(ink.shape[0] * size)
        fit = lambda v: cv2.resize(v.astype(np.float32), (w, h), interpolation=cv2.INTER_AREA)
        over = fit(cover)
        colour = fit(paint * cover[..., None]) / np.maximum(over, 1e-4)[..., None]
        above, below = np.dstack([colour, levels(over, 40, .02)]), np.dstack([np.broadcast_to(INK, colour.shape), levels(fit(ink) * .86, 10, .05)])
        picture = (np.clip(np.concatenate([above, below]), 0, 1) * 255).round().astype(np.uint8)
        Image.fromarray(picture).save(ROOM / f"{name}{end}.webp", quality=78, method=6)


def empty():
    sheet = np.zeros((H, W, 3), np.float32)
    ink = hands.submit(drawing)
    for at, paint in hands.map(lambda how: plane(**how), PLANES):
        sheet[at] += paint
    save("room", np.exp(-sheet), np.ones((H, W), np.float32), ink.result())


with ThreadPoolExecutor(10) as hands:
    for job in [hands.submit(empty), hands.submit(order), *[hands.submit(piece, name) for name in PIECES]]:
        job.result()
for file in sorted(ROOM.glob("*.webp")):
    print(f"{file.name:18}{file.stat().st_size / 1024:6.0f} KB  {Image.open(file).size}")
