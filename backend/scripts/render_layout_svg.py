"""Draw a layout_run.csv as a top-down SVG floor plan.

Run from backend/:
  CATALOG=demo python -m scripts.render_layout_svg data/layout_run.csv ../docs/assets/layout_run.svg 4.5 3.8
The optional door is given as WALL:OFFSET (e.g. front:0.6).
"""

import csv
import sys
from xml.sax.saxutils import escape

from app import catalog
from app.geometry import door_zone, footprint
from app.models import Door, Placement, Room

SCALE = 120  # px per metre
PAD = 30
ARROW = {0: (0, 1), 90: (1, 0), 180: (0, -1), 270: (-1, 0)}  # front direction, as in layout.py


def render(rows: list[dict], room: Room) -> str:
    items = catalog.load_catalog()
    w, h = room.width * SCALE, room.length * SCALE
    out = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{w + 2 * PAD}" height="{h + 2 * PAD}" font-family="sans-serif" font-size="11">',
        f'<rect x="{PAD}" y="{PAD}" width="{w}" height="{h}" fill="#fafafa" stroke="#333" stroke-width="3"/>',
    ]
    for d in room.doors:
        z = door_zone(room, d)
        out.append(
            f'<rect x="{PAD + z.x0 * SCALE}" y="{PAD + z.z0 * SCALE}" width="{(z.x1 - z.x0) * SCALE}" '
            f'height="{(z.z1 - z.z0) * SCALE}" fill="#fde8c8" stroke="#d98a1c" stroke-dasharray="4"/>'
        )
    for row in rows:
        if row["status"] != "placed":
            continue
        p = Placement(item_id=row["item_id"], x=float(row["x"]), z=float(row["z"]), rotation=int(row["rotation"]))
        r = footprint(items[p.item_id], p)
        x, y = PAD + r.x0 * SCALE, PAD + r.z0 * SCALE
        cx, cy = PAD + p.x * SCALE, PAD + p.z * SCALE
        fx, fz = ARROW[p.rotation % 360]
        out.append(
            f'<rect x="{x}" y="{y}" width="{(r.x1 - r.x0) * SCALE}" height="{(r.z1 - r.z0) * SCALE}" '
            f'fill="#cfe3f7" stroke="#2b6cb0" stroke-width="1.5"/>'
            f'<line x1="{cx}" y1="{cy}" x2="{cx + fx * 18}" y2="{cy + fz * 18}" stroke="#2b6cb0" stroke-width="2"/>'
            f'<text x="{cx}" y="{cy - 4}" text-anchor="middle">{escape(items[p.item_id].name)}</text>'
        )
    out.append("</svg>")
    return "\n".join(out)


if __name__ == "__main__":
    src, dst, width, length, *door = sys.argv[1:]
    doors = [Door(wall=wall, offset=float(offset)) for wall, offset in (a.split(":") for a in door)]
    with open(src, newline="", encoding="utf-8") as f:
        rows = list(csv.DictReader(f))
    room = Room(width=float(width), length=float(length), doors=doors)
    with open(dst, "w", encoding="utf-8") as f:
        f.write(render(rows, room))
