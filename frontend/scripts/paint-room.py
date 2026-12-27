"""Paint the watercolour room of the loading screen (app/ui/Painting.tsx).

    ..\\.venv\\Scripts\\python.exe scripts\\paint-room.py     # needs numpy, scipy, pillow; run in frontend/

Every shape is a wash of pigment on paper: ragged edges, pigment pooled at the rim, uneven density
and grain that settles in the paper's hollows. Washes multiply, as transparent paint does. Writes

    public/loading/room.webp   the finished paint on white, to be multiplied onto the page
    public/loading/flow.webp   red: when paint reaches a point; green: pencil; blue: when it is drawn
    public/loading/dry.webp    the finished sheet, paint and pencil together
"""
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw
from scipy import ndimage as nd

W, H = 1280, 960
OUT = Path(__file__).resolve().parents[1] / "public" / "loading"
rng = np.random.default_rng(29)
Y, X = np.mgrid[0:H, 0:W].astype(np.float32)


def noise(size, octaves=1):
    """Smooth noise, mean 0 and deviation 1. size is the width of its blots in pixels."""
    total = 0
    for k in range(octaves):
        s = size / 2 ** k
        step = max(1, int(s / 3))
        small = nd.gaussian_filter(rng.standard_normal((H // step + 9, W // step + 9)), s / step / 2, mode="wrap")
        big = nd.zoom(small, step, order=1)[:H, :W] if step > 1 else small[:H, :W]
        total = total + big / big.std() * .55 ** k
    return (total / total.std()).astype(np.float32)


GRAIN = .6 * noise(3) + .4 * noise(7)                 # hollows of cold-pressed paper
WOBBLE = [(noise(70), noise(70)), (noise(16), noise(16)), (noise(5), noise(5))]
BLOT, CLOUD = noise(150, 3), noise(42, 3)


def P(x, y, z):
    """The room in metres (x along the right wall, z along the left wall, y up) on the sheet."""
    return 478 + 142 * x - 106 * z, 452 + 52 * x + 63 * z - 142 * y


def polygon(points):
    x0, y0 = (max(0, int(min(v)) - 2) for v in zip(*points))
    x1, y1 = min(W, int(max(a for a, _ in points)) + 3), min(H, int(max(b for _, b in points)) + 3)
    out = np.zeros((H, W), np.float32)
    if x1 > x0 and y1 > y0:
        image = Image.new("L", ((x1 - x0) * 3, (y1 - y0) * 3))
        ImageDraw.Draw(image).polygon([((a - x0) * 3, (b - y0) * 3) for a, b in points], fill=255)
        out[y0:y1, x0:x1] = np.asarray(image.resize((x1 - x0, y1 - y0), Image.BOX), np.float32) / 255
    return out


def area(mask, margin=24):
    """The part of the sheet a shape needs, so that a leaf does not cost as much as the sky."""
    ys, xs = np.nonzero(mask.any(1))[0], np.nonzero(mask.any(0))[0]
    if not len(ys):
        return slice(0, 1), slice(0, 1)
    return slice(max(0, ys[0] - margin), min(H, ys[-1] + margin)), slice(max(0, xs[0] - margin), min(W, xs[-1] + margin))


def ragged(mask, loose=1., at=(slice(None), slice(None))):
    """Shift a shape's edge the way a hand and wet paper do."""
    reach = 2.2 * loose, .55 * loose ** 2, .38
    dx, dy = (sum(pair[k][at] * r for pair, r in zip(WOBBLE, reach)) for k in (0, 1))
    return nd.map_coordinates(mask, [Y[at] + dy, X[at] + dx], order=1, mode="nearest")


paper = np.ones((H, W, 3), np.float32)
arrival = np.full((H, W), 1., np.float32)


def wash(mask, colour, density=1., when=(0., .3), toward=(1., .4), loose=1., pool=.55, uneven=.3, fade=None, soft=0., dry=0.):
    """Lay one wash. when: start and length of its stroke, 0..1 of the painting; toward: its direction;
    fade: a density map; soft: bleeding into wet paper, in pixels; dry: how much a dry brush skips."""
    at = area(mask, 24 + int(4 * soft))
    m = ragged(mask, loose, at)
    if soft:
        m = nd.gaussian_filter(m, soft)
    blot, spots, grain = BLOT[at], CLOUD[at], GRAIN[at]
    amount = 1 + uneven * (.7 * blot + .42 * spots) + .11 * grain
    if pool:
        # Pigment drifts to the drying edge: a thin dark line and a soft shoulder behind it.
        inside = nd.distance_transform_edt(m > .5)
        amount += pool * (np.exp(-inside / 1.6) + .3 * np.exp(-inside / 10)) * (1 + .7 * np.clip(spots, -1, 1))
    if dry:
        m = m * np.clip(1.25 - dry * np.clip(grain + .6 * spots, 0, 2), 0, 1)
    if fade is not None:
        amount = amount * fade[at]
    amount = np.clip(amount, .08, 3) * m * density
    absorb = -np.log(np.clip(np.array(colour, np.float32) / 255, .02, .995))
    paper[at] *= np.exp(-amount[..., None] * absorb)
    if when:
        on = m > .12
        if on.any():
            along = X[at] * toward[0] + Y[at] * toward[1]
            lo, hi = np.percentile(along[on], (1, 99))
            path = np.clip((along - lo) / (hi - lo + 1), 0, 1) * .74 + .13 * (np.clip(spots, -2, 2) / 2 + 1)
            arrival[at][on] = (when[0] + when[1] * np.clip(path, 0, 1))[on]


def ramp(x0, y0, x1, y1, a, b):
    """Density from a at one point of the sheet to b at another."""
    t = ((X - x0) * (x1 - x0) + (Y - y0) * (y1 - y0)) / ((x1 - x0) ** 2 + (y1 - y0) ** 2)
    return a + (b - a) * np.clip(t, 0, 1)


def cloud(cx, cy, rx, ry, bite=.24):
    """A loose blot: an ellipse eaten away by noise."""
    return np.clip(((1 - np.hypot((X - cx) / rx, (Y - cy) / ry)) + bite * (.75 * BLOT + .4 * CLOUD) - .1) * 22, 0, 1)


def quad(a, b, c, d):
    return polygon([P(*a), P(*b), P(*c), P(*d)])


def block(x0, x1, y0, y1, z0, z1):
    """Top, front (+z) and side (+x) faces of a box."""
    return (quad((x0, y1, z0), (x1, y1, z0), (x1, y1, z1), (x0, y1, z1)),
            quad((x0, y1, z1), (x1, y1, z1), (x1, y0, z1), (x0, y0, z1)),
            quad((x1, y1, z0), (x1, y1, z1), (x1, y0, z1), (x1, y0, z0)))


# --- pencil ---------------------------------------------------------------------------------
pencil = np.zeros((H, W), np.float32)
drawn = np.ones((H, W), np.float32)


def line(points, when, weight=1., over=14, length=.1):
    """A light pencil stroke: slightly bowed, running past its corners, pressed unevenly."""
    points = [np.array(p, float) for p in points]
    for i, (a, b) in enumerate(zip(points, points[1:])):
        size = np.hypot(*(b - a))
        if size < 1:
            continue
        d, n = (b - a) / size, np.array([-(b - a)[1], (b - a)[0]]) / size
        run = over * min(1, size / 90)
        a2, b2 = a - d * run * rng.uniform(.2, 1), b + d * run * rng.uniform(.2, 1)
        count = int(size / 1.1) + 8
        t = np.linspace(0, 1, count)
        bow = np.sin(np.pi * t) * rng.normal(0, min(2.4, size / 110)) + nd.gaussian_filter1d(rng.standard_normal(count), 13) * 1.7
        xy = a2 + np.outer(t, b2 - a2) + np.outer(bow, n)
        press = (.62 + .7 * nd.gaussian_filter1d(rng.standard_normal(count), 16) * 1.6) * np.minimum(1, np.minimum(t, 1 - t) * 9 + .25)
        x0, y0 = max(0, int(xy[:, 0].min()) - 4), max(0, int(xy[:, 1].min()) - 4)
        x1, y1 = min(W, int(xy[:, 0].max()) + 5), min(H, int(xy[:, 1].max()) + 5)
        layer = np.zeros((max(0, y1 - y0), max(0, x1 - x0)), np.float32)
        px, py = xy[:, 0], xy[:, 1]
        for ox in range(-2, 3):
            for oy in range(-2, 3):
                ix, iy = np.round(px).astype(int) + ox, np.round(py).astype(int) + oy
                ok = (ix >= 0) & (ix < W) & (iy >= 0) & (iy < H)
                far = np.hypot(ix - px, iy - py)
                value = np.clip(1.25 * weight - far + .1, 0, 1) * np.clip(press, .16, 1.2)
                np.maximum.at(layer, (iy[ok] - y0, ix[ok] - x0), value[ok].astype(np.float32))
                start = when + length * (i + t) / (len(points) - 1)
                np.minimum.at(drawn, (iy[ok], ix[ok]), start[ok].astype(np.float32))
        there = slice(y0, y1), slice(x0, x1)
        pencil[there] = np.maximum(pencil[there], layer * np.clip(.9 - .24 * GRAIN[there], .25, 1))


def rub_out(*masks):
    """No pencil shows through a piece that stands in front."""
    pencil[np.max(masks, 0) > .5] = 0


def box_lines(x0, x1, y0, y1, z0, z1, when, **kw):
    rub_out(*block(x0, x1, y0, y1, z0, z1))
    line([P(x0, y1, z1), P(x0, y1, z0), P(x1, y1, z0), P(x1, y1, z1), P(x0, y1, z1), P(x0, y0, z1), P(x1, y0, z1), P(x1, y1, z1)], when, over=7, **kw)
    line([P(x1, y0, z1), P(x1, y0, z0), P(x1, y1, z0)], when + .05, over=7, **kw)


# --- the painting ---------------------------------------------------------------------------
SKY, HAZE = (164, 192, 217), (192, 212, 226)
CREAM, SHADE = (240, 224, 196), (190, 178, 178)
WOOD, UMBER = (214, 170, 120), (140, 102, 76)
SAGE, LEAF, OLIVE = (172, 188, 146), (128, 152, 116), (194, 198, 146)
INDIGO, CLAY = (92, 114, 140), (210, 142, 106)
RW, RD, RH = 4.4, 3.3, 2.45                              # the room

# Loose colour around the room, wet into wet.
wash(cloud(700, 215, 520, 185), SKY, .42, (0, .3), (1, .1), loose=2.2, pool=.5, uneven=.55, fade=ramp(700, 60, 700, 420, 1.1, .35))
wash(cloud(330, 260, 260, 170), HAZE, .5, (.02, .26), (-1, .2), loose=2.2, pool=.6, uneven=.5)
wash(cloud(1020, 330, 200, 160), SKY, .33, (.1, .22), (1, .4), loose=2.2, pool=.75, uneven=.6)
wash(cloud(640, 838, 500, 74), OLIVE, .42, (.3, .3), (1, 0), loose=2.4, pool=.55, uneven=.6, fade=ramp(640, 740, 640, 930, 1., .5))
wash(cloud(960, 800, 230, 70), WOOD, .3, (.42, .22), (1, 0), loose=2.4, pool=.6, uneven=.6)

left = quad((0, 0, 0), (0, RH, 0), (0, RH, RD), (0, 0, RD))
right = quad((0, 0, 0), (0, RH, 0), (RW, RH, 0), (RW, 0, 0))
floor = quad((0, 0, 0), (RW, 0, 0), (RW, 0, RD), (0, 0, RD))
room = np.maximum(np.maximum(left, right), floor)
paper = 1 - (1 - paper) * (1 - .9 * nd.gaussian_filter(ragged(room), 1.2))[..., None]   # lifted out for the room

glass = quad((0, .85, .85), (0, 2.05, .85), (0, 2.05, 2.45), (0, .85, 2.45))
frame = quad((0, .75, .72), (0, 2.15, .72), (0, 2.15, 2.58), (0, .75, 2.58))
wash(left * (1 - frame), (176, 196, 206), .62, (.12, .26), (-1, .5), uneven=.34, fade=ramp(*P(0, 1.2, 0), *P(0, 1.2, RD), 1.25, .6))
wash(right, CREAM, .62, (.18, .3), (1, .25), uneven=.4, fade=ramp(*P(0, 1.2, 0), *P(RW, 1.2, 0), 1.15, .5))
wash(right * cloud(560, 330, 170, 230, .3), SHADE, .24, None, pool=0, soft=22, uneven=.2)
wash(floor, WOOD, .72, (.3, .34), (1, .7), uneven=.36, fade=ramp(*P(0, 0, 0), *P(RW, 0, RD), 1.2, .62))
for k in range(1, 11):                                     # boards, with a nearly dry brush
    z = RD * k / 11
    shift = rng.uniform(0, .5)
    wash(quad((shift, 0, z - .012), (RW - rng.uniform(0, .9), 0, z - .012), (RW - .2, 0, z + .012), (shift, 0, z + .012)), UMBER, .4, None, pool=0, dry=.75)
for k in range(5):
    z, x = RD * (rng.integers(0, 11) + .5) / 11, rng.uniform(0, 3)
    wash(quad((x, 0, z - .14), (x + 1.3, 0, z - .14), (x + 1.3, 0, z + .14), (x, 0, z + .14)), WOOD, .3, None, pool=.4)

# The window: sky, a branch, and the light it throws over the floor.
wash(glass, SKY, .5, (.2, .16), (-.4, 1), pool=.35, uneven=.75, fade=ramp(*P(0, 2.05, 1.6), *P(0, .85, 1.6), 1.3, .4))
wash(glass * cloud(*P(0, 1.05, 1.9), 95, 62, .5), SAGE, .6, None, soft=1.5, uneven=.6)
wash(glass * cloud(*P(0, 1.0, 1.2), 60, 45, .5), LEAF, .22, None, soft=1.2, uneven=.5)
bars = np.clip(frame - glass + quad((0, .85, 1.61), (0, 2.05, 1.61), (0, 2.05, 1.69), (0, .85, 1.69))
               + quad((0, 1.62, .85), (0, 1.68, .85), (0, 1.68, 2.45), (0, 1.62, 2.45)), 0, 1)
paper = 1 - (1 - paper) * (1 - .85 * bars)[..., None]
wash(bars, (190, 142, 96), .72, (.3, .14), (-1, 1), loose=.5, pool=.5)
light = np.clip(quad((.7, 0, .75), (2.25, 0, 1.2), (2.25, 0, 1.9), (.7, 0, 1.45)) + quad((.7, 0, 1.6), (2.25, 0, 2.05), (2.25, 0, 2.75), (.7, 0, 2.3)), 0, 1)
light = nd.gaussian_filter(ragged(light, 1.2), 1.4)
paper = 1 - (1 - paper) * (1 - .62 * light)[..., None]
wash(light, (255, 226, 158), .5, None, pool=.1)

# Rug, sofa, table, lamp, picture and plant.
rug = polygon([(P(2.55, 0, 1.72)[0] + 268 * np.cos(a) * .94 + 42 * np.sin(a), P(2.55, 0, 1.72)[1] + 88 * np.sin(a) + 26 * np.cos(a)) for a in np.linspace(0, 2 * np.pi, 80)])
paper = 1 - (1 - paper) * (1 - .72 * ragged(rug))[..., None]
wash(rug, (196, 206, 206), .72, (.46, .16), (1, 0), uneven=.45)
wash(nd.gaussian_filter(rug, 9) * (rug < .5) * floor, UMBER, .16, None, pool=0)
inner = nd.zoom(rug, 1)[:H, :W] * (nd.distance_transform_edt(rug > .5) > 17) * (nd.distance_transform_edt(rug > .5) < 22)
wash(inner.astype(np.float32), INDIGO, .45, None, pool=0, dry=.6)


def lift(*masks, much=.9):
    """Keep a piece of furniture clear of what was painted behind it."""
    mask = np.max(masks, 0)
    at = area(mask)
    paper[at] = 1 - (1 - paper[at]) * (1 - much * ragged(mask, 1., at))[..., None]


def piece(box, colour, when, tones=(.55, .95, 1.35), **kw):
    top, front, side = block(*box)
    lift(top, front, side)
    whole = np.max((top, front, side), 0)
    wash(whole, colour, tones[0], when, (1, .5), **kw)
    wash(front, colour, tones[1] - tones[0], None, pool=.4)
    wash(side, colour, tones[2] - tones[0], None, pool=.4)
    wash(side, SHADE, .35, None, pool=.2)


def shadow(points, k=.42):
    wash(polygon([P(*p) for p in points]) * floor, (120, 104, 122), k, None, pool=.15, soft=4, loose=1.4)


BLUE = (142, 170, 190)
shadow([(1.0, 0, .9), (3.7, 0, .9), (3.95, 0, 1.3), (1.2, 0, 1.3)])
piece((1.15, 3.55, .12, .82, .06, .34), BLUE, (.52, .16))
piece((1.15, 3.55, .12, .44, .34, .98), BLUE, (.54, .16))
piece((1.0, 1.24, .12, .62, .06, .98), BLUE, (.52, .12))
piece((3.46, 3.7, .12, .62, .06, .98), BLUE, (.6, .12))
cushions = []
for x0, colour, k in ((1.34, CLAY, .8), (2.86, (226, 190, 120), .8)):  # cushions
    cushion = quad((x0, .46, .52), (x0 + .5, .46, .46), (x0 + .52, .86, .36), (x0 + .03, .84, .42))
    lift(cushion)
    cushions.append(cushion)
    wash(cushion, colour, k, (.68, .08), (1, 1), pool=.7, uneven=.45)
shadow([(2.0, 0, 2.05), (3.15, 0, 2.05), (3.35, 0, 2.4), (2.2, 0, 2.4)], .5)
for lx, lz in ((2.02, 1.6), (3.0, 1.6), (3.0, 2.12), (2.02, 2.12)):
    leg = quad((lx, 0, lz), (lx + .06, 0, lz), (lx + .06, .36, lz), (lx, .36, lz))
    lift(leg)
    wash(leg, UMBER, .9, (.7, .05), (0, 1), loose=.5)
piece((1.95, 3.12, .35, .42, 1.55, 2.2), (190, 132, 82), (.7, .12))

art = quad((1.7, 1.25, 0), (2.95, 1.25, 0), (2.95, 2.05, 0), (1.7, 2.05, 0))
mat = quad((1.8, 1.35, 0), (2.85, 1.35, 0), (2.85, 1.95, 0), (1.8, 1.95, 0))
lift(art, much=.95)
wash(np.clip(art - mat, 0, 1), WOOD, .85, (.6, .1), (1, 0), loose=.5)
wash(mat, SKY, .5, (.64, .1), (1, 0), pool=.2, uneven=.7, fade=ramp(*P(2.3, 1.95, 0), *P(2.3, 1.35, 0), 1.2, .2))
ax, ay = P(2.3, 1.47, 0)
wash(mat * cloud(ax - 20, ay + 6, 90, 26, .4), SAGE, .95, None, pool=.6)
wash(mat * cloud(ax + 45, ay + 18, 70, 18, .4), LEAF, .8, None, pool=.5)

lx, lz = 4.02, .42                                          # floor lamp
pole = quad((lx - .015, 0, lz), (lx + .02, 0, lz), (lx + .02, 1.5, lz), (lx - .015, 1.5, lz))
lift(pole)
wash(pole, UMBER, 1., (.74, .06), (0, -1), loose=.4)
bx, by = P(lx, 1.5, lz)
shade = polygon([(bx - 44, by - 74), (bx + 40, by - 70), (bx + 62, by + 6), (bx - 64, by + 2)])
wash(cloud(bx, by - 10, 150, 130, .3) * (1 - shade), (250, 214, 140), .42, None, soft=14, pool=0)
lift(shade)
wash(shade, (240, 196, 118), .72, (.76, .08), (0, 1), pool=.8, uneven=.5, fade=ramp(bx, by - 74, bx, by, .7, 1.25))
foot = polygon([(P(lx, 0, lz)[0] + 34 * np.cos(a), P(lx, 0, lz)[1] + 11 * np.sin(a)) for a in np.linspace(0, 6.3, 30)])
wash(foot, UMBER, .8, (.74, .04), loose=.6)

px, py = P(.5, 0, .55)                                      # plant in the corner
pot = polygon([(px - 37, py - 62), (px + 37, py - 62), (px + 26, py + 8), (px - 26, py + 8)])
shadow([(.3, 0, .55), (1.0, 0, .75), (1.15, 0, 1.0), (.4, 0, .95)], .45)
lift(pot)
wash(pot, CLAY, .85, (.7, .08), (0, 1), pool=.7, uneven=.4, fade=ramp(px - 37, py, px + 37, py, .65, 1.4))
stems = []
for k in range(46):
    angle = -1.57 + np.clip(rng.normal(0, .62), -1.2, 1.2)
    reach = rng.uniform(42, 182) * (1 - .22 * abs(angle + 1.57))
    ex, ey = px + reach * np.cos(angle), py - 62 + reach * np.sin(angle) + 24 * abs(np.cos(angle))
    size, tilt = rng.uniform(17, 31), angle + rng.normal(0, .5)
    s = np.linspace(-1, 1, 15)
    half = .4 * size * (1 - s ** 2) ** .8
    c, d = np.cos(tilt), np.sin(tilt)
    outline = [(ex + size * v * c - h * d, ey + size * v * d + h * c) for v, h in zip(s, half)] + \
              [(ex + size * v * c + h * d, ey + size * v * d - h * c) for v, h in zip(s[::-1], half[::-1])]
    leaf = polygon(outline)
    colour = [SAGE, LEAF, OLIVE, (120, 146, 104)][k % 4]
    wash(leaf, colour, rng.uniform(.6, 1.1), (.74 + .1 * k / 46, .06), (np.cos(angle), np.sin(angle)), pool=.75, uneven=.5)
    stems.append([(px + rng.uniform(-9, 9), py - 60), ((px + ex) / 2 + rng.uniform(-6, 6), (py - 62 + ey) / 2 - 5), (ex, ey)])

# Brush flicked over the sheet.
for k in range(46):
    r = rng.gamma(1.6, 1.7) + .8
    x, y = (rng.normal(1130, 70), rng.normal(520, 150)) if k % 2 else (rng.normal(130, 60), rng.normal(640, 130))
    if room[int(np.clip(y, 0, H - 1)), int(np.clip(x, 0, W - 1))] > 0:
        continue
    dot = np.clip(r - np.hypot(X - x, (Y - y) * rng.uniform(.8, 1.2)) + .5, 0, 1)
    wash(dot, [SKY, OLIVE, WOOD, HAZE][k % 4], rng.uniform(.4, .8), (.8, .1), loose=.4, pool=.6)

line([P(0, 0, RD), P(0, RH, RD), P(0, RH, 0), P(0, 0, 0), P(0, 0, RD)], 0, 1.15, 24, .3)
line([P(0, RH, 0), P(RW, RH, 0), P(RW, 0, 0), P(0, 0, 0)], .08, 1.15, 24, .28)
line([P(RW, 0, 0), P(RW, 0, RD), P(0, 0, RD)], .2, 1.15, 24, .26)
for a, b, w in ((.85, 2.45, 0), (.72, 2.58, .1)):
    line([P(0, .85 - w, a), P(0, 2.05 + w, a), P(0, 2.05 + w, b), P(0, .85 - w, b), P(0, .85 - w, a)], .22, .7, 8, .2)
line([P(0, .85, 1.65), P(0, 2.05, 1.65)], .36, .7, 6)
line([P(0, 1.65, .85), P(0, 1.65, 2.45)], .38, .7, 6)
for box, when in (((1.15, 3.55, .12, .82, .06, .34), .34), ((1.15, 3.55, .12, .44, .34, .98), .38), ((1.0, 1.24, .12, .62, .06, .98), .42),
                  ((3.46, 3.7, .12, .62, .06, .98), .46), ((1.95, 3.12, .35, .42, 1.55, 2.2), .5)):
    box_lines(*box, when, weight=.72)
    if box[0] == 1.15 and box[4] == .34:
        line([P(2.35, .44, .34), P(2.35, .44, .98), P(2.35, .14, .98)], .5, .6, 4)  # seat cushions
rub_out(*cushions)
line([P(1.7, 1.25, 0), P(2.95, 1.25, 0), P(2.95, 2.05, 0), P(1.7, 2.05, 0), P(1.7, 1.25, 0)], .46, .7, 7)
line([(bx - 44, by - 74), (bx + 40, by - 70), (bx + 62, by + 6), (bx - 64, by + 2), (bx - 44, by - 74)], .54, .7, 5)
line([(px - 37, py - 62), (px + 37, py - 62), (px + 26, py + 8), (px - 26, py + 8), (px - 37, py - 62)], .54, .7, 5)
for s in stems[::3]:
    line(s, .58, .45, 0)

# Quiet the sheet's border so the picture ends in bare paper.
edge = np.clip(np.minimum(np.minimum(X, W - X), np.minimum(Y, H - Y)) / 46, 0, 1)[..., None]
paper = 1 - (1 - paper) * edge
arrival = nd.gaussian_filter(arrival, 1.1)
drawn = nd.minimum_filter(drawn, 9)  # wide enough to survive the image's coarser colour

if __name__ == "__main__":
    OUT.mkdir(parents=True, exist_ok=True)
    save = lambda a: Image.fromarray((np.clip(a, 0, 1) * 255 + .5).astype(np.uint8))  # noqa: E731
    save(paper).save(OUT / "room.webp", quality=84, method=6)
    # Lossless: compression blocks would show in the edge of the spreading paint. Rounding the pencil
    # and its order costs nothing visible and halves the file.
    pencil = np.where(pencil < .03, 0, np.round(pencil * 24) / 24)
    drawn = np.where(nd.maximum_filter(pencil, 5) > 0, np.round(drawn * 100) / 100, 1)
    save(np.dstack([arrival, pencil, drawn])).save(OUT / "flow.webp", lossless=True, quality=100, method=6)
    lead = (np.clip(pencil - .02, 0, 1) * .82)[..., None]
    dry = np.clip(paper * 1.016, 0, 1)
    save(dry * (1 - lead) + dry * [.24, .225, .235] * lead).save(OUT / "dry.webp", quality=86, method=6)
    for f in ("room.webp", "flow.webp", "dry.webp"):
        print(f, (OUT / f).stat().st_size // 1024, "KB")
