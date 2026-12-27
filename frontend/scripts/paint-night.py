"""Writes app/assets/night.svg: the light that falls on the painted house at night, multiplied onto it by landing.css.

    python scripts/paint-night.py app/assets/night.svg

The sheet is measured in 1600ths of the picture's width. Whatever the light leaves white shows the day's paper: the moon and the stars.
"""
import random
import sys

# Window panes in the crop of the house (1600 x 778 from .18, .22 to .92, .86 of the picture), as units of 1600 x 900.
at = lambda pts: " ".join(f"{288 + x * .74:.0f} {198 + y * .74036:.0f}" for x, y in pts)
pane = lambda *pts: "M" + "L".join(at([p]) for p in pts) + "Z"
bright = [((556,378),(607,373),(607,585),(556,582)), ((621,372),(795,353),(797,604),(621,588)),
          ((831,351),(959,368),(961,596),(831,606)), ((971,372),(1014,378),(1014,587),(971,592))]
door = [((1121,414),(1163,419),(1163,601),(1121,607)), ((1180,415),(1207,419),(1207,596),(1180,601))]
small = [((1380,424),(1396,427),(1396,517),(1380,518)), ((1404,427),(1420,429),(1420,516),(1404,516))]
cold = [((252,275),(294,262),(294,376),(252,383)), ((255,388),(294,382),(294,534),(255,532)), ((366,196),(510,226),(510,263),(366,250))]
x = lambda v: round(288 + v * .74); y = lambda v: round(198 + v * .74036)
rnd = random.Random(12)
stars = []
while len(stars) < 74:
    a, b = rnd.uniform(-1250, 2850), rnd.uniform(-1000, 330) if rnd.random() < .45 else rnd.uniform(-330, 250)
    if -800 < a < 40 and 40 < b: continue                       # not behind the words
    if (a - 1190) ** 2 + (b + 60) ** 2 < 120 ** 2: continue     # not next to the moon
    if a > 250 and a < 1420 and b > 120: continue               # not on the roof
    stars.append((a, b, rnd.choice([1.6, 1.9, 2.3, 3.1]), rnd.uniform(.35, .95)))
glow = lambda name, *stops: f'<radialGradient id="{name}">' + "".join(f'<stop offset="{o}" stop-color="{c}" stop-opacity="{a}"/>' for o, c, a in stops) + "</radialGradient>"
pool = lambda name, cx, cy, rx, ry: f'<ellipse cx="{x(cx)}" cy="{y(cy)}" rx="{rx}" ry="{ry}" fill="url(#{name})"/>'
svg = ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="-1280 -2160 4160 3960" preserveAspectRatio="none">\n<defs>'
  + glow("warm", (0, "#ffb765", .8), (.3, "#f8a257", .45), (.65, "#e08d4d", .14), (1, "#d98645", 0))
  + glow("halo", (0, "#8fb4cf", .62), (.16, "#6b93b1", .4), (.5, "#476d8b", .16), (1, "#38597a", 0)) + "</defs>\n"
  # The sky is lightest low above the trees.
  + '<ellipse cx="700" cy="330" rx="1900" ry="560" fill="url(#halo)" opacity=".5"/>\n'
  + '<circle cx="1190" cy="-60" r="520" fill="url(#halo)"/>\n'
  + "".join(f'<circle cx="{a:.0f}" cy="{b:.0f}" r="{r}" fill="#fff" fill-opacity="{o:.2f}"/>' for a, b, r, o in stars) + "\n"
  + '<circle cx="1190" cy="-60" r="37" fill="#fffaf0"/>\n'
  + pool("warm", 700, 500, 330, 250) + pool("warm", 930, 500, 300, 240) + pool("warm", 770, 730, 520, 150)
  + pool("warm", 1150, 470, 190, 210) + pool("warm", 1170, 660, 260, 90) + pool("warm", 1400, 470, 90, 110) + "\n"
  + f'<path fill="#5f86a6" d="{"".join(pane(*p) for p in cold)}"/>'
  + f'<path fill="#ffcf8c" d="{"".join(pane(*p) for p in door + small)}"/>'
  + f'<path fill="#ffe6b8" d="{"".join(pane(*p) for p in bright)}"/>\n</svg>\n')
open(sys.argv[1], "w", encoding="utf-8", newline="\n").write(svg)
