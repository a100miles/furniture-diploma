"""Paint the edge between the first and the second part of the main page, where the meadow runs out in the sky.

    ..\\.venv\\Scripts\\python.exe scripts\\paint-edge.py        # needs numpy, scipy, pillow; run in frontend/

Writes masks for the styles of the main page, black with alpha:

    app/assets/shore.webp       how much of the sky covers the meadow. Repeats from left to right
    app/assets/shore-rim.webp   the pigment that gathered along the edge
    app/assets/grain.webp       the tooth of the paper, on which a pencil line breaks up. Repeats both ways
    app/assets/feather.webp     a soft border all around, for the picture of the house and the paint behind the words.
                                Gradients in CSS would do the same, but the first ones keep Chrome busy for a moment

and prints the outline of a sheet of handmade paper, --deckle in app/pages/possibilities.css.
"""
from pathlib import Path

import numpy as np
from PIL import Image
from scipy.ndimage import gaussian_filter

ASSETS = Path(__file__).resolve().parents[1] / "app" / "assets"
rng = np.random.default_rng(6)


def smooth(a, b, v):
    t = np.clip((v - a) / (b - a), 0, 1)
    return t * t * (3 - 2 * t)


def noise(h, w, size, octaves=1, stretch=1., ends="nearest"):
    """Smooth noise, mean 0 and deviation 1, that repeats from left to right. stretch: blots wider than high."""
    total = 0
    for k in range(octaves):
        s = size / 2 ** k
        blots = gaussian_filter(rng.standard_normal((h, w)).astype(np.float32), (s, s * stretch), mode=(ends, "wrap"))
        total = total + blots / blots.std() * .62 ** k
    return total / total.std()


# Two thin glazes, one reaching further down than the other. The edge is mostly crisp, here and there wet in wet.
H, W = 560, 1800
down = (np.arange(H, dtype=np.float32)[:, None] + .5) / H
broad, field, fine = noise(H, W, 64, 2, 2.4), noise(H, W, 24, 4, 3.6), noise(H, W, 5, 2, 1.6)
soft = .05 + .5 * smooth(.2, 1.8, noise(H, W, 34, 1, 2.6))
levels = [(down - at) / .2 + .5 * field + .55 * broad + .22 * noise(H, W, 14, 3, 3) + .07 * fine for at in (.36, .56)]
upper, lower = (smooth(-soft, soft, level) for level in levels)
shore = 1 - (1 - (.52 * upper + .48 * lower) * smooth(0, .12, down)) * smooth(1, .86, down)
gathered = smooth(-.6, 1.2, noise(H, W, 40, 2) - .4 * field) * (1 - soft) * smooth(0, .15, down) * smooth(1, .85, down)
rim = sum(much * np.exp(np.minimum(level, 0) * 10) * (level < 0) for much, level in zip((.55, .8), levels)) * gathered

tooth = .65 * noise(256, 256, .8, ends="wrap") + .45 * noise(256, 256, 1.9, ends="wrap")
across = (np.arange(200) + .5) / 200
border = np.clip(np.minimum(across, 1 - across) / .06, 0, 1)
for name, alpha, how in (("shore", shore, {"quality": 20, "alpha_quality": 45}), ("shore-rim", rim, {"quality": 20, "alpha_quality": 30}),
                         ("grain", np.clip(.86 + .2 * tooth / tooth.std(), .3, 1), {"quality": 20, "alpha_quality": 20}),
                         ("feather", np.outer(border, border), {"lossless": True})):
    alpha = (np.clip(alpha, 0, 1) * 255).round().astype(np.uint8)
    file = ASSETS / f"{name}.webp"
    Image.fromarray(np.dstack([np.zeros((*alpha.shape, 3), np.uint8), alpha])).save(file, method=6, **how)
    print(name, f"{file.stat().st_size / 1024:.1f}", "KB")


def side(points):
    """How far the edge of the paper strays, in pixels, at evenly spread points along one side."""
    n = noise(1, 256, 2.6)[0] + .8 * noise(1, 256, .7)[0]
    return np.clip(1.5 + .8 * n[:points], 0, 3).round(1)


px = lambda v: f"{v:g}px" if v else "0"
far = lambda v: f"calc(100% - {v:g}px)" if v else "100%"
steps = lambda n: [f"{round(i / n * 100)}%" for i in range(1, n)]
long, short = 34, 11
outline = (["1.2px 1.8px"] + [f"{p} {px(v)}" for p, v in zip(steps(long), side(long))]
           + [f"{far(1.6)} 1.1px"] + [f"{far(v)} {p}" for p, v in zip(steps(short), side(short))]
           + [f"{far(.9)} {far(1.7)}"] + [f"{p} {far(v)}" for p, v in zip(steps(long)[::-1], side(long))]
           + [f"1.7px {far(1.2)}"] + [f"{px(v)} {p}" for p, v in zip(steps(short)[::-1], side(short))])
print(f"--deckle: polygon({', '.join(outline)});")
