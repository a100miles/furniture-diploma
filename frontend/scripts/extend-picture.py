"""Carry the sky and the grass of public/house.jpeg out over the whole main page.

    ..\\.venv\\Scripts\\python.exe scripts\\extend-picture.py     # needs numpy, scipy, opencv, pillow; run in frontend/

The clouds, the bushes and the lawn are lifted off the picture as pigment (what the paint takes away
from the paper), then laid down again around it, larger and turned, with a few painted washes and
grass strokes between them. Nothing is laid over the house. Writes

    app/assets/scenery.webp   paint on white, to be multiplied onto the page. The picture's own place in it
                          is given by LEFT, RIGHT, ABOVE and BELOW, repeated in app/pages/landing.css
    app/assets/sky.webp   the same sky over a whole sheet of the page's paper. It surrounds the example room,
                          see app/pages/possibilities.css
"""
from pathlib import Path

import cv2
import numpy as np
from PIL import Image
from scipy import ndimage as nd

HERE = Path(__file__).resolve().parents[1]
ASSETS = HERE / "app" / "assets"
w, h = 1344, 756                                      # the picture on this sheet
LEFT, RIGHT, ABOVE, BELOW = .8, .8, 2.4, 1.           # paper around it, in picture widths and heights
ox, oy = round(LEFT * w), round(ABOVE * h)
W, H = ox + w + round(RIGHT * w), oy + h + round(BELOW * h)
SAVED = 5 / 6                                         # washes need fewer pixels than the picture
rng = np.random.default_rng(12)
Y, X = np.mgrid[0:H, 0:W].astype(np.float32)
X, Y = X - ox, Y - oy                                 # everything below is in the picture's own pixels


def noise(size, octaves=1, stretch=1.):
    """Smooth noise, mean 0 and deviation 1. size is the width of its blots, stretch widens them."""
    total = 0
    for k in range(octaves):
        sy = max(1.5, size / 2 ** k)
        sx = sy * stretch
        shape = int(H / sy * 3) + 9, int(W / sx * 3) + 9
        small = nd.gaussian_filter(rng.standard_normal(shape), 1.4).astype(np.float32)
        total = total + cv2.resize(small / small.std(), (W, H), interpolation=cv2.INTER_CUBIC) * .55 ** k
    return total / total.std()


def smooth(a, b, v):
    t = np.clip((v - a) / (b - a), 0, 1)
    return t * t * (3 - 2 * t)


# --- lift the paint off the picture ---------------------------------------------------------
picture = cv2.imread(str(HERE / "public" / "house.jpeg")).astype(np.float32)[..., ::-1]
ph, pw = picture.shape[:2]
k = pw / w
gy, gx = np.mgrid[0:ph, 0:pw].astype(np.float32)
u, v = gx / pw * 2 - 1, gy / ph * 2 - 1
terms = np.stack([np.ones_like(u), u, v, u * v, u * u, v * v], -1)
bare = (gy < 45 * k) | (gy > 712 * k) | (gx < 60 * k) | (gx > 1290 * k)
paper = np.stack([terms @ np.linalg.lstsq(terms[bare][::37], picture[..., c][bare][::37], rcond=None)[0] for c in range(3)], -1)
pigment = -np.log(np.clip(picture / paper, .05, 1.2))
painted = smooth(.010, .035, cv2.GaussianBlur(pigment.mean(-1), (0, 0), 5))      # drops the paper's own grain
pigment = np.clip(pigment, -.02, None) * painted[..., None]

sheet = np.zeros((H, W, 3), np.float32)


def lay(paint, at=(slice(None), slice(None))):
    """Join new paint with what is there: denser than either where they meet, but not their sum."""
    sheet[at] = np.sqrt(sheet[at] ** 2 + np.clip(paint, 0, None) ** 2)


def transplant(outline, to, scale=1., turn=0., flip=False, density=1., soft=14, tall=1.):
    """Lay the part of the picture inside outline (its pixels) with its middle at to."""
    pts = np.array(outline, np.float32)
    x0, y0 = np.maximum(pts.min(0) - 3 * soft, 0)
    x1, y1 = np.minimum(pts.max(0) + 3 * soft, (w, h))
    box = tuple(slice(int(a * k), int(b * k)) for a, b in ((y0, y1), (x0, x1)))
    mask = np.zeros((ph, pw), np.float32)
    cv2.fillPoly(mask, [(pts * k).astype(np.int32)], 1.)
    mask = cv2.GaussianBlur(mask[box], (0, 0), soft * k * .6)
    part = pigment[box] * mask[..., None]
    a = np.deg2rad(turn)
    m = np.array([[np.cos(a), -np.sin(a)], [np.sin(a), np.cos(a)]]) @ np.diag([(-1 if flip else 1) * scale / k, scale * tall / k])
    middle = np.array([part.shape[1], part.shape[0]]) / 2
    reach = np.abs(m) @ middle + 2
    x0, y0 = np.maximum(np.array(to) + (ox, oy) - reach, 0).astype(int)
    x1, y1 = np.minimum(np.array(to) + (ox, oy) + reach, (W, H)).astype(int)
    if x1 <= x0 or y1 <= y0:
        return
    move = np.array([to[0] + ox - x0, to[1] + oy - y0]) - m @ middle
    out = cv2.warpAffine(part, np.hstack([m, move[:, None]]).astype(np.float32), (int(x1 - x0), int(y1 - y0)), flags=cv2.INTER_LINEAR)
    lay(out * density, (slice(y0, y1), slice(x0, x1)))


# --- washes of our own ----------------------------------------------------------------------
GRAIN = .6 * noise(3) + .4 * noise(7)
BLOT, SPOTS = noise(190, 3), noise(52, 3)


def wash(mask, colour, density, pool=.5, uneven=.3, at=(slice(None), slice(None))):
    amount = 1 + uneven * (.7 * BLOT[at] + .4 * SPOTS[at]) + .07 * GRAIN[at]
    if pool:
        # Pigment drifts to the drying edge: a thin line and a soft shoulder behind it.
        inside = cv2.distanceTransform((mask > .5).astype(np.uint8), cv2.DIST_L2, 5)
        amount += pool * (np.exp(-inside / 1.6) + .35 * np.exp(-inside / 12)) * np.clip(1 + SPOTS[at], 0, 2)
    lay((np.clip(amount, .05, 3) * mask * density)[..., None] * -np.log(np.array(colour, np.float32) / 255), at)


def blot(cx, cy, rx, ry, edge=16., bite=.26):
    return np.clip((1 - np.hypot((X - cx) / rx, (Y - cy) / ry) + bite * (.75 * BLOT + .45 * SPOTS) - .08) * edge, 0, 1)


HAZE = (196, 216, 230)
OLIVE, STRAW, SAGE, SAND = (192, 194, 142), (210, 207, 164), (160, 172, 130), (222, 205, 188)

# Pieces of the sky that no roof or tree reaches into.
WEST = [(215, 60), (560, 60), (560, 225), (470, 205), (400, 212), (330, 235), (290, 205), (215, 190)]
NORTH = [(545, 55), (870, 55), (870, 180), (800, 235), (740, 250), (640, 235), (545, 205)]
EAST = [(765, 80), (1230, 80), (1230, 375), (1100, 335), (960, 300), (850, 265), (765, 245)]

# Sky. Densest near the picture, thinner above, where the bar and the margins are.
wash(blot(-520, -40, 620, 190, 1.4), HAZE, .42, pool=0, uneven=.12)
wash(blot(620, -150, 950, 190, 1.4), HAZE, .42, pool=0, uneven=.12)
transplant(EAST, (-190, 60), 1.75, -3, True, .8)
transplant(NORTH, (-770, 90), 2.0, 4, False, .72)
transplant(WEST, (-560, -150), 2.1, -4, True, .66)
transplant(NORTH, (330, -75), 1.9, 3, True, .74)
transplant(EAST, (900, -110), 1.8, -4, False, .7)
transplant(WEST, (1440, 10), 1.9, 5, True, .8)
transplant(EAST, (1580, 240), 1.35, 3, True, .7)
transplant(WEST, (40, -330), 2.3, 3, False, .5)
transplant(EAST, (-700, -470), 2.2, 4, False, .38)
transplant(NORTH, (900, -400), 2.6, -5, True, .42)
transplant(EAST, (260, -640), 2.2, -4, True, .26)
transplant(WEST, (1500, -560), 2.4, 4, False, .28)
transplant(NORTH, (2060, -60), 2.1, 3, True, .72)
transplant(EAST, (2150, -380), 2.2, -3, False, .45)
transplant(NORTH, (-420, -800), 2.6, -4, True, .3)
transplant(EAST, (980, -860), 2.6, 4, True, .3)
transplant(WEST, (330, -1120), 2.8, -3, False, .27)
transplant(EAST, (-600, -1230), 2.5, 3, False, .24)
transplant(WEST, (1900, -960), 2.6, -4, True, .26)
transplant(NORTH, (1250, -1330), 2.8, 3, False, .22)

# The land. Patches of grass lie flat, so they are drawn on a plan and seen in perspective: small and
# close together at the far edge, broad in front.
FAR = 612 + 9 * BLOT + 3 * SPOTS
depth = np.clip(Y - 585, 4, None)
plan_x, plan_y = (W / 2 + (X - 400) * (150 / (depth + 95))), 60 + 900 * np.log1p(depth / 120)


def patches(size, cover, stretch=1.7, sharp=3.):
    """Loose, crisp-edged patches that cover this share of the lawn."""
    field = cv2.remap(noise(size, 4, stretch), plan_x.astype(np.float32), plan_y.astype(np.float32), cv2.INTER_LINEAR, borderMode=cv2.BORDER_REFLECT)
    field = field + .16 * SPOTS + .05 * GRAIN
    return np.clip((field - np.quantile(field[::9, ::9], 1 - cover)) * sharp, 0, 1)


land = np.clip((Y - FAR) / 3, 0, 1) * (1 - .6 * smooth(800, 1330, Y))
path = np.exp(-((X - (690 - .5 * (Y - 690))) / (90 + .5 * np.clip(Y - 690, 0, None))) ** 2) * smooth(650, 730, Y)
wash(land, STRAW, .4, pool=.3, uneven=.35)
wash(land * patches(150, .55) * (1 - .85 * path), OLIVE, .3, pool=.4, uneven=.4)
wash(land * patches(100, .32) * (1 - path), OLIVE, .42, pool=.4, uneven=.45)
wash(land * patches(64, .14, 2.2) * (1 - path), SAGE, .4, pool=.3, uneven=.45)
wash(land * path * patches(110, .7), SAND, .55, pool=.3, uneven=.3)

BUSH_L = [(96, 545), (118, 512), (150, 503), (186, 512), (198, 545), (196, 580), (100, 584)]
BUSH_R = [(1166, 452), (1200, 436), (1262, 450), (1262, 575), (1200, 572), (1178, 520)]
LAWN_L = [(190, 600), (430, 612), (600, 640), (720, 660), (700, 702), (200, 702)]
LAWN_R = [(850, 640), (1010, 612), (1130, 590), (1235, 575), (1235, 690), (850, 702)]
for x, y, s, d, f, right in (
        (30, 580, 1.5, .8, False, False), (-60, 566, 1.5, .5, False, True), (-150, 584, 1.7, .75, True, False), (-290, 576, 1.9, .6, False, False),
        (-370, 560, 1.7, .42, True, True), (-450, 580, 1.8, .6, True, False), (-610, 576, 2.1, .52, False, False), (-700, 562, 1.6, .38, False, True),
        (-770, 580, 1.9, .55, True, False), (-930, 574, 2.1, .5, False, False), (-1040, 566, 1.7, .4, True, True), (1330, 584, 1.7, .7, False, False),
        (1430, 566, 1.6, .45, True, True), (1510, 580, 2., .6, True, False), (1660, 576, 2., .55, False, False), (1760, 562, 1.7, .42, False, True),
        (1840, 580, 1.8, .5, True, False), (1990, 576, 2.1, .5, False, False), (2110, 562, 1.6, .4, True, True), (2230, 580, 2., .5, True, False),
        (2380, 574, 1.9, .5, False, False)):
    transplant(BUSH_R if right else BUSH_L, (x, y + 16), s, 0, f, d, 9, .85)
for x, y, s, d, f in ((-130, 690, 1.7, 1., False), (-640, 700, 1.9, .95, True), (-960, 740, 1.8, .9, False), (1420, 690, 1.6, 1., True),
                      (1720, 730, 1.7, .9, False), (120, 800, 2.0, .9, True), (1130, 800, 2.1, .9, False), (-430, 850, 2.4, .8, False),
                      (1600, 900, 2.4, .7, True), (-880, 930, 2.3, .65, True), (560, 960, 2.6, .55, False), (-120, 1060, 2.6, .45, True),
                      (1080, 1060, 2.6, .42, False), (2060, 720, 1.9, .9, True), (2300, 830, 2.2, .8, False), (2020, 960, 2.4, .6, False),
                      (300, 1200, 2.7, .4, False), (-620, 1200, 2.7, .4, True), (1500, 1220, 2.7, .4, True)):
    transplant(LAWN_L if f == (x < 600) else LAWN_R, (x, y), s, 0, f, d, 9, .85)


def tuft(cx, cy, size, count, colour, density):
    """A clump of grass: tapering strokes that lean away from its middle."""
    r = int(size * 1.7)
    px, py = int(cx + ox), int(cy + oy)
    if px - r < 0 or px + r > W or py - r < 0 or py + 40 > H:
        return
    layer = np.zeros(((r + 40) * 3, 2 * r * 3), np.float32)
    for _ in range(count):
        lean, long = rng.normal(0, .42), size * rng.uniform(.45, 1.05)
        t = np.linspace(0, 1, 26)
        xs = r + rng.normal(0, size * .2) + lean * long * t ** 1.7
        ys = r + rng.normal(0, 4) - long * t * (1 - .22 * abs(lean) * t)
        broad, tone = rng.uniform(1.4, 3.0) * size / 90, rng.uniform(.35, 1)
        stroke = np.zeros_like(layer)
        for i in range(25):
            thick = max(1, round(broad * 3 * (1 - t[i]) ** .7 + .4))
            cv2.line(stroke, (int(xs[i] * 3), int(ys[i] * 3)), (int(xs[i + 1] * 3), int(ys[i + 1] * 3)), 1., thick, cv2.LINE_AA)
        layer = np.maximum(layer, stroke * tone) + .25 * np.minimum(layer, stroke * tone)
    layer = cv2.resize(layer, (2 * r, r + 40), interpolation=cv2.INTER_AREA)
    layer *= 1 - .5 * smooth(r - 12, r + 14, np.arange(r + 40))[:, None]
    wash(layer, colour, density, pool=0, uneven=.25, at=(slice(py - r, py + 40), slice(px - r, px + r)))


for x, y, s, n, c, d in ((-905, 760, 120, 34, SAGE, .95), (-850, 775, 85, 24, OLIVE, 1.1), (-420, 716, 62, 20, SAGE, .7), (-250, 742, 78, 24, SAGE, .8),
                         (-205, 752, 56, 18, OLIVE, 1.), (60, 806, 84, 26, SAGE, .85), (110, 818, 60, 18, OLIVE, 1.), (1290, 770, 92, 28, SAGE, .9),
                         (1345, 784, 66, 20, OLIVE, 1.1), (1000, 836, 74, 22, SAGE, .8), (-560, 880, 110, 30, SAGE, .7), (300, 930, 96, 26, SAGE, .6),
                         (-690, 700, 48, 16, SAGE, .6), (1660, 800, 110, 30, SAGE, .7)):
    tuft(x, y, s, n, c, d)

# Leave the house alone, and let the paint run out before the sheet does.
house = np.zeros((H, W), np.float32)
cv2.fillPoly(house, [(np.array([(262, 372), (262, 350), (440, 212), (780, 262), (1060, 345), (1182, 384), (1182, 420), (1150, 440), (1150, 560),
                                (1130, 590), (850, 640), (720, 652), (560, 640), (420, 612), (280, 590)]) + (ox, oy)).astype(np.int32)], 1.)
near = cv2.GaussianBlur(house, (0, 0), 7)
edge = np.minimum.reduce([smooth(0, 150, X + ox), smooth(0, 150, W - ox - X), smooth(0, 600, Y + oy), smooth(0, 260, H - oy - Y)])
ragged = np.clip(edge + 1.2 * edge * (1 - edge) * BLOT * .5, 0, 1)
sheet *= ((1 - smooth(.15, .85, near)) * ragged)[..., None]


def save(name, paper):
    out = np.clip(paper * np.exp(-sheet) + rng.uniform(-.5, .5, (H, W, 1)), 0, 255)
    out = cv2.resize(out, (round(W * SAVED), round(H * SAVED)), interpolation=cv2.INTER_AREA)
    Image.fromarray(out.round().astype(np.uint8)).save(ASSETS / name, quality=82, method=6)
    print(name, out.shape, (ASSETS / name).stat().st_size // 1024, "KB")


save("scenery.webp", 255)

# --- the same sky around the example room ---------------------------------------------------
# No bare paper shows here, so a wash of the same blue comes first. Of the pieces only what is blue is used:
# no leaves of the birch and no edge of the roof. A wide screen shows the clouds of the second row above the
# room, a phone those of the third.
W, H, ox, oy = 2160, 1800, 0, 0
sheet = np.zeros((H, W, 3), np.float32)
pigment *= smooth(0, .03, cv2.GaussianBlur(pigment[..., 0] - pigment[..., 2], (0, 0), 2.5 * k))[..., None]
uneven = 1 + .105 * BLOT[:H, :W] + .05 * SPOTS[:H, :W] + .03 * GRAIN[:H, :W]
lay(.16 * uneven[..., None] * np.float32([1, .6, .22]))
for piece, x, y, s, a, f, d in (
        (NORTH, 120, 210, 1.6, 3, False, 1.), (WEST, 960, 190, 1.6, -3, True, .9), (EAST, 1700, 200, 1.7, 3, False, 1.),
        (WEST, 330, 520, 1.7, -3, True, 1.1), (EAST, 1000, 560, 1.75, 2, False, 1.1), (WEST, 1560, 540, 1.6, 3, False, 1.),
        (EAST, 2060, 600, 1.7, -3, True, 1.1),
        (EAST, 830, 890, 2., -2, True, 1.1), (WEST, 1290, 730, 2., -3, False, 1.05), (NORTH, 60, 960, 2., 3, False, 1.),
        (WEST, 1980, 980, 2., 2, True, 1.),
        (WEST, 820, 1240, 2.1, -2, False, .95), (EAST, 200, 1330, 1.9, 3, False, 1.05), (NORTH, 1440, 1300, 2.2, -3, False, 1.),
        (EAST, 2080, 1400, 1.8, -3, True, 1.05), (EAST, 860, 1620, 2., 2, True, 1.05), (WEST, 340, 1700, 1.9, -2, True, 1.),
        (WEST, 1500, 1660, 2.1, 3, True, 1.), (NORTH, 2060, 1740, 1.9, -2, True, 1.)):
    transplant(piece, (x, y), s, a, f, d)
save("sky.webp", np.float32([246, 243, 232]))
