"""Furnished rooms from SpatialLM-Dataset in the planner's frame, one JSON object per line.

    python -m ai.training.rooms --out .aula/train/rooms

Metres, origin in the back left corner, x to the right, z towards the viewer. Rotations are those of
the Go solver: 0 faces +z and 90 faces +x. The planner's rooms are rectangles, so a room of another
shape becomes its bounding box with the missing corners as "notch" blocks, which act as walls.
"""
import argparse
import json
import math
from collections import Counter
from pathlib import Path

from shapely.geometry import box

from .plans import outline, polygons, spatiallm_rooms

CATEGORIES = {"sofa": "sofa", "combination_sofa": "sofa", "coffee_table": "coffee_table", "desk": "desk",
              "bookcase": "bookshelf", "bookshelf": "bookshelf", "bed": "bed", "tv_cabinet": "tv_stand",
              "wardrobe": "wardrobe", "nightstand": "nightstand"}
# Other things that stand on the floor: they block positions but the planner has no category for them.
BLOCKS = {"dining_table", "dining_table_combination", "cupboard", "shoe_cabinet", "refrigerator", "wine_cabinet", "sideboard",
          "dressing_table", "entrance_cabinet", "decorative_cabinet", "bar", "tub", "shower_room", "toilet", "washing_machine",
          "bathroom_cabinet", "washing_cabinet", "side_table", "multifunctional_combination_bed", "fitness_equipment",
          "musical_instruments", "partition_cabinet", "leisure_table_and_chair_combination", "pillar"}
ARMCHAIR = 1.15  # a narrower "sofa" is an armchair
LIMITS = {"sofa": (1.15, 5), "armchair": (.45, 1.15), "bed": (.8, 2.6), "wardrobe": (.4, 5), "desk": (.6, 3), "tv_stand": (.6, 5),
          "coffee_table": (.3, 2), "bookshelf": (.3, 5), "nightstand": (.25, .9), "office_chair": (.35, .9)}


def notches(shape) -> list[dict] | None:
    """The parts of the bounding box outside the room, cut into rectangles along the room's own corners."""
    x0, y0, x1, y1 = shape.bounds
    rest = [p for p in polygons(box(x0, y0, x1, y1).difference(shape)) if p.area > .03]
    out = []
    for part in rest:
        ys = sorted({round(y, 3) for _, y in part.exterior.coords})
        for a, b in zip(ys, ys[1:]):
            if b - a < .02:
                continue
            for piece in polygons(part.intersection(box(x0, a, x1, b))):
                u0, v0, u1, v1 = piece.bounds
                if piece.area < .9 * (u1 - u0) * (v1 - v0) and piece.area > .05:
                    return None  # slanted walls
                out.append(dict(category="notch", x=round((u0 + u1) / 2 - x0, 3), z=round(y1 - (v0 + v1) / 2, 3), rotation=0,
                                width=round(u1 - u0, 3), depth=round(v1 - v0, 3), height=2.8))
    return out if len(out) <= 12 else None


def convert(kind: str, room: dict) -> dict | None:
    shape = outline(room)
    if shape is None:
        return None
    x0, y0, x1, y1 = shape.bounds
    width, length = x1 - x0, y1 - y0
    if shape.area < .5 * width * length or not (1.8 <= width <= 12 and 1.8 <= length <= 12):
        return None
    pieces, chairs = notches(shape), []
    if pieces is None:
        return None
    for name, x, y, z, angle, w, d, h in room["boxes"]:
        turn = math.degrees(angle) % 360
        quarter = round(turn / 90) * 90
        if z - h / 2 > .45:
            continue  # hangs on the wall
        chair = name in ("chair", "dining_chair")
        if name not in CATEGORIES and name not in BLOCKS and not chair:
            continue
        category = "chair" if chair else CATEGORIES.get(name, "block")
        if category == "sofa" and w < ARMCHAIR:
            category = "armchair"
        if abs(turn - quarter) > 5:
            if category in ("chair", "armchair"):
                w = d = max(w, d)  # turned freely: keep the direction, use a square footprint
            else:
                return None
        piece = dict(category=category, x=round(x - x0, 3), z=round(y1 - y, 3), rotation=quarter % 360,
                     width=round(w, 3), depth=round(d, 3), height=round(h, 3))
        (chairs if chair else pieces).append(piece)
    desks = [p for p in pieces if p["category"] == "desk"]
    for c in chairs:
        near = min((math.dist((c["x"], c["z"]), (d["x"], d["z"])) for d in desks), default=9)
        c["category"] = "office_chair" if near < 1.1 else "block"
        pieces.append(c)
    for p in pieces:
        low, high = LIMITS.get(p["category"], (0, 99))
        if not low <= p["width"] <= high:
            p["category"] = "block"
    spans = {"doors": [], "windows": []}
    for key, found in (("doors", room["doors"]), ("windows", room["windows"])):
        for wall, x, y, z, w, h in found:
            u, v = x - x0, y1 - y
            gaps = {"left": u, "right": width - u, "back": v, "front": length - v}
            side = min(gaps, key=gaps.get)
            along = width if side in ("back", "front") else length
            centre = u if side in ("back", "front") else v
            a, b = max(0., centre - w / 2), min(along, centre + w / 2)
            if gaps[side] > .35 or b - a < .4:
                continue
            span = dict(wall=side, offset=round((a + b) / 2, 3), width=round(b - a, 3))
            if key == "windows":
                span.update(sill=round(max(0., z - h / 2), 2), clearance=.3)
            # Balcony doors behave like low windows: nothing swings into the room.
            spans["windows" if key == "doors" and w > 1.7 else key].append(
                span if key == "windows" or w <= 1.7 else dict(span, sill=0., clearance=.3))
    if not any(p["category"] not in ("block", "notch") for p in pieces):
        return None
    return dict(kind=kind, room=dict(width=round(width, 3), length=round(length, 3), height=2.8, **spans), pieces=pieces)


def signature(row: dict) -> tuple:
    """Equal for rooms with the same shell and furniture to within a few centimetres, also mirrored.
    Designers reuse flats, so the official split has near copies of training rooms in val and test."""
    w, l = row["room"]["width"], row["room"]["length"]
    pieces = [p for p in row["pieces"] if p["category"] not in ("block", "notch")]
    sides = [tuple(sorted((p["category"], round(u(p["x"]), 1), round(v(p["z"]), 1)) for p in pieces))
             for u in (lambda x: x, lambda x: w - x) for v in (lambda z: z, lambda z: l - z)]
    return round(w, 1), round(l, 1), min(sides)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--data", type=Path, default=Path(".aula/spatiallm"))
    parser.add_argument("--out", type=Path, default=Path(".aula/train/rooms"))
    args = parser.parse_args()
    args.out.mkdir(parents=True, exist_ok=True)
    files = {s: (args.out / f"{s}.jsonl").open("w", encoding="utf8") for s in ("train", "val", "test")}
    counts, pieces, copies, seen, known = Counter(), Counter(), Counter(), 0, set()
    for split in files:  # training rooms first: later copies are dropped
        for scene, kind, room in spatiallm_rooms(args.data, (split,)):
            seen += 1
            row = convert(kind, room)
            if row and (mark := signature(row)) in known:
                copies[split] += 1
            elif row:
                known.add(mark)
                files[split].write(json.dumps(dict(scene=scene, **row)) + "\n")
                counts[split] += 1
                pieces.update(p["category"] for p in row["pieces"])
    for f in files.values():
        f.close()
    print("rooms read", seen, "kept", dict(counts), "copies dropped", dict(copies))
    print("pieces", dict(pieces.most_common()))


if __name__ == "__main__":
    main()
