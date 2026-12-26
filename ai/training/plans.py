"""Vector floor plans in metres, from two open datasets.

ResPlan (CC BY 4.0, 17,000 flats): the released geometry is normalised to 256 units, not metres.
https://github.com/m-agour/ResPlan: put ResPlan.zip and split.json in .aula/resplan. The Kaggle copy names
CC BY-NC-SA 4.0 instead. The listed floor area restores the scale; plans whose doors then have an impossible width are dropped.

SpatialLM-Dataset (CC BY-NC 4.0, 12,328 designer scenes): rooms of one flat share a frame in metres.
Walls are the space between and around the room outlines.
"""
import csv
import io
import math
import pickle
import re
import zipfile
from collections import defaultdict
from dataclasses import dataclass, field
from pathlib import Path

import numpy as np
from shapely import affinity
from shapely.geometry import MultiPolygon, Polygon, box
from shapely.ops import unary_union

# Room channels shared with ai/floorplan.py ROOM_TYPES.
CLOSET, BATHROOM, LIVING, BEDROOM, HALL, BALCONY, KITCHEN, OTHER = range(1, 9)


@dataclass
class Opening:
    """A door or window: its rectangle in the wall, in metres."""
    shape: Polygon
    kind: str  # door, window
    width: float


@dataclass
class Item:
    kind: str
    x: float
    y: float
    angle: float
    width: float
    depth: float


@dataclass
class Plan:
    key: str
    rooms: list[tuple[int, Polygon]]
    walls: MultiPolygon
    openings: list[Opening]
    items: list[Item] = field(default_factory=list)


def polygons(shape) -> list[Polygon]:
    if shape is None or not hasattr(shape, "geom_type") or shape.is_empty:
        return []
    # A few source polygons are slivers without area; their bounding rectangle is a line.
    return [p for p in getattr(shape, "geoms", [shape]) if p.geom_type == "Polygon" and p.area > 1e-6
            and p.minimum_rotated_rectangle.geom_type == "Polygon"]


def extent(shape: Polygon) -> tuple[float, float]:
    """Long and short side of the minimum rotated rectangle."""
    ring = list(shape.minimum_rotated_rectangle.exterior.coords)
    a, b = math.dist(ring[0], ring[1]), math.dist(ring[1], ring[2])
    return max(a, b), min(a, b)


class GeometryUnpickler(pickle.Unpickler):
    """A pickle can run code when it is opened. Allow only the shapes and numbers ResPlan holds."""
    ALLOWED = {("shapely.io", "from_wkb"), ("numpy", "dtype"), ("numpy._core.multiarray", "scalar"),
               ("numpy.core.multiarray", "scalar")}

    def find_class(self, module, name):
        if (module, name) not in self.ALLOWED:
            raise pickle.UnpicklingError(f"{module}.{name} is not allowed in ResPlan data")
        return super().find_class(module, name)


RESPLAN_ROOMS = {"bathroom": BATHROOM, "bedroom": BEDROOM, "living": LIVING, "kitchen": KITCHEN,
                 "balcony": BALCONY, "storage": CLOSET, "stair": OTHER, "veranda": BALCONY}
DOOR_M = (.75, 1.3)  # plausible median door of a flat, frame included


def resplan(root: Path, split: str) -> list[Plan]:
    import json

    wanted = set(json.loads((root / "split.json").read_text())[split])
    raw = zipfile.ZipFile(root / "ResPlan.zip").read("ResPlan.pkl")
    data = GeometryUnpickler(io.BytesIO(raw)).load()
    out = []
    for index, row in enumerate(data):
        if index not in wanted:
            continue
        plan = resplan_plan(index, row)
        if plan:
            out.append(plan)
    return out


def resplan_plan(index: int, row: dict) -> Plan | None:
    inner, area = row.get("inner"), row.get("area")
    if inner is None or inner.is_empty or not area or not 15 <= area <= 400:
        return None
    m = math.sqrt(area / inner.area)
    grow = lambda s: affinity.scale(s, m, m, origin=(0, 0))  # noqa: E731
    doors = [grow(p) for p in polygons(row.get("door")) + polygons(row.get("front_door"))]
    widths = [extent(d)[0] for d in doors]
    if not widths or not DOOR_M[0] <= float(np.median(widths)) <= DOOR_M[1]:
        return None
    openings = [Opening(d, "door", w) for d, w in zip(doors, widths)]
    openings += [Opening(w, "window", extent(w)[0]) for w in map(grow, polygons(row.get("window")))]
    rooms = [(kind, grow(p)) for name, kind in RESPLAN_ROOMS.items() for p in polygons(row.get(name)) if p.area * m * m > .5]
    walls = grow(row["wall"])
    return Plan(f"resplan:{index}", rooms, walls, openings) if rooms and not walls.is_empty else None


NUMBERS = re.compile(r"^\w+=(Wall|Door|Window|Bbox)\(([^)]*)\)", re.M)


def parse_room(text: str) -> dict:
    """One SpatialLM room file: wall segments, doors, windows and furniture boxes."""
    room = dict(walls=[], doors=[], windows=[], boxes=[])
    for kind, body in NUMBERS.findall(text):
        parts = body.split(",")
        if kind == "Wall":
            v = [float(p) for p in parts]
            room["walls"].append((v[0], v[1], v[3], v[4]))
        elif kind == "Bbox":
            v = [float(p) for p in parts[1:]]
            room["boxes"].append((parts[0], *v))  # kind, x, y, z, angle, width, depth, height
        else:
            v = [float(p) for p in parts[1:]]
            wall = int(parts[0].removeprefix("wall_"))
            room["doors" if kind == "Door" else "windows"].append((wall, v[0], v[1], v[2], v[3], v[4]))
    return room


def outline(room: dict) -> Polygon | None:
    """The room polygon when its walls form one closed ring."""
    walls = room["walls"]
    if len(walls) < 4 or any(math.dist(a[2:], b[:2]) > .02 for a, b in zip(walls, walls[1:] + walls[:1])):
        return None
    shape = Polygon([w[:2] for w in walls])
    return shape if shape.is_valid and shape.area > .5 else None


def spatiallm_rooms(root: Path, splits: tuple[str, ...]):
    """(scene, room type, parsed room), once per room: samples of one room share a layout."""
    meta = {}
    with (root / "split.csv").open(encoding="utf8") as f:
        for row in csv.DictReader(f):
            meta[row["id"]] = (row["room_type"], row["split"])
    # Split by scene. Samples outside the official val and test lists are marked "reserved".
    held = {k.rsplit("_", 2)[0]: s for k, (_, s) in meta.items() if s in ("val", "test")}
    seen = set()
    for archive in sorted((root / "layout").glob("*.zip")):
        with zipfile.ZipFile(archive) as z:
            for name in z.namelist():
                key = name.removesuffix(".txt")
                room = key.rsplit("_", 1)[0]
                scene = room.rsplit("_", 1)[0]
                if room in seen or key not in meta:
                    continue
                split = held.get(scene, "train")
                if split not in splits:
                    continue
                seen.add(room)
                yield scene, meta[key][0], parse_room(z.read(name).decode("utf8"))


def room_kind(name: str) -> int:
    for word, kind in (("bath", BATHROOM), ("laundry", CLOSET), ("kitchen", KITCHEN), ("bedroom", BEDROOM),
                       ("child", BEDROOM), ("guest", BEDROOM), ("study", BEDROOM), ("office", BEDROOM),
                       ("balcony", BALCONY), ("foyer", HALL), ("hall", HALL), ("living", LIVING), ("dining", LIVING),
                       ("media", LIVING), ("game", LIVING)):
        if word in name:
            return kind
    return OTHER


def spatiallm(root: Path, splits: tuple[str, ...], rng: np.random.Generator) -> list[Plan]:
    scenes = defaultdict(list)
    for scene, kind, room in spatiallm_rooms(root, splits):
        shape = outline(room)
        if shape:
            scenes[scene].append((room_kind(kind), shape, room))
    out = []
    for scene, rooms in scenes.items():
        if len(rooms) < 3 or sum(s.area for _, s, _ in rooms) < 25:
            continue
        plan = spatiallm_plan(scene, rooms, rng)
        if plan:
            out.append(plan)
    return out


def spatiallm_plan(scene: str, rooms, rng) -> Plan | None:
    shapes = [s for _, s, _ in rooms]
    floor = unary_union(shapes)
    if floor.area < sum(s.area for s in shapes) * .98:
        return None  # overlapping rooms: storeys drawn on top of each other
    outer = float(rng.uniform(.14, .38))
    # Close the gaps between rooms, then wrap the flat in an outer wall.
    body = floor.buffer(.25, join_style="mitre").buffer(-.25, join_style="mitre")
    body = unary_union([body, floor]).buffer(outer, join_style="mitre")
    parts = polygons(body)
    if len(parts) != 1:
        return None  # rooms far apart: some of the flat is missing
    walls = body.difference(floor)
    openings = []
    for _, shape, room in rooms:
        for kind, found in (("door", room["doors"]), ("window", room["windows"])):
            for wall, x, y, _, width, _ in found:
                if wall >= len(room["walls"]) or not .4 <= width <= 6:
                    continue
                x0, y0, x1, y1 = room["walls"][wall]
                angle = math.degrees(math.atan2(y1 - y0, x1 - x0))
                hole = affinity.rotate(box(x - width / 2, y - .6, x + width / 2, y + .6), angle, origin=(x, y))
                cut = [p for p in polygons(hole.intersection(walls)) if p.distance(shape) < .01 and p.area > .02]
                if not cut:
                    continue
                piece = max(cut, key=lambda p: p.area)
                if extent(piece)[1] > .5:
                    continue
                outside = piece.buffer(.03).difference(body).area > 1e-4
                # Wide glazed doors in the outer wall are drawn like windows.
                openings.append(Opening(piece, "window" if outside and width > 1.7 else kind, width))
    merged: list[Opening] = []  # both rooms of a doorway list it
    for o in sorted(openings, key=lambda o: -o.shape.area):
        if not any(o.shape.intersection(k.shape).area > .3 * o.shape.area for k in merged):
            merged.append(o)
    items = [Item(b[0], b[1], b[2], b[4], b[5], b[6]) for _, _, room in rooms for b in room["boxes"]]
    return Plan(f"spatiallm:{scene}", [(k, s) for k, s, _ in rooms], walls, merged, items) if merged else None
