"""Kitchen and dining furniture that no store product stands behind.

Sizes are typical, the look comes from the concept. Pieces are placed here,
before the solver runs, and reach the solver as obstacles.
"""

import math
import re
from typing import Iterator

ROLES = ["kitchen", "dining_table"]
KITCHEN_LENGTHS = [3000, 2700, 2400, 2100, 1800]
KITCHEN_FRONT = 900  # free floor in front of the kitchen
CHAIR = 350  # what a tucked-in chair adds to the table
TABLES = {2: (800, 800), 4: (1200, 800)}  # seats: width, depth without chairs
STEP = 100

Rect = tuple[int, int, int, int]


def product(product_id: str, color: str = "#d8d2c6") -> dict | None:
    """The description of a generated piece in the shape of a catalogue product."""
    found = re.fullmatch(r"generic:(kitchen|dining_table):(\d+)", str(product_id))
    if not found:
        return None
    role, size = found[1], int(found[2])
    if role == "kitchen" and size in KITCHEN_LENGTHS:
        # The validator treats the kitchen like a wardrobe (front zone, reachable) and
        # the table like a single bed (one free side, reachable from any). Without a product
        # no delivery rule applies.
        dims, kind, name = [size, 600, 2200], "wardrobe.hinged", f"Kitchen, {size / 1000:g} m"
    elif role == "dining_table" and size in TABLES:
        w, d = TABLES[size]
        dims, kind, name = [w, d + 2 * CHAIR, 750], "bed.single", f"Dining table with {size} chairs"
    else:
        return None
    return {"id": product_id, "name": name, "url": None, "role": role, "type": kind, "dims_mm": dims, "price_kzt": 0,
            "bottom_mm": 0, "color": color, "score": None, "reason": "", "generic": True}


def rect(node: dict) -> Rect:
    w, d, _ = product(node["product"])["dims_mm"]
    if node["pose"]["rot_deg"] % 180:
        w, d = d, w
    x, z = node["pose"]["x_mm"], node["pose"]["z_mm"]
    return x - w // 2, z - d // 2, x + w // 2, z + d // 2


def front(node: dict, depth: int) -> Rect:
    x0, z0, x1, z1 = rect(node)
    return {0: (x0, z1, x1, z1 + depth), 90: (x1, z0, x1 + depth, z1),
            180: (x0, z0 - depth, x1, z0), 270: (x0 - depth, z0, x0, z1)}[node["pose"]["rot_deg"] % 360]


def overlap(a: Rect, b: Rect) -> bool:
    return a[0] < b[2] and b[0] < a[2] and a[1] < b[3] and b[1] < a[3]


def strip(room: dict, opening: dict, depth: int) -> Rect:
    """Floor area of the given depth in front of a door or window."""
    width, length = room["polygon_mm"][2]
    a, b = opening["offset_mm"] - opening["width_mm"] // 2, opening["offset_mm"] + opening["width_mm"] // 2
    return [(a, 0, b, depth), (width - depth, a, width, b),
            (width - b, length - depth, width - a, length), (0, length - b, depth, length - a)][opening["wall"]]


def centre_area(room: dict, share: float) -> Rect:
    """The middle part of the floor, share of the width and of the length."""
    width, length = room["polygon_mm"][2]
    low, high = (1 - share) / 2, (1 + share) / 2
    return round(width * low), round(length * low), round(width * high), round(length * high)


def obstacles(nodes: list[dict], room: dict, centre: float) -> list[dict]:
    out = []
    for n in nodes:
        out.append({"id": n["id"], "rect_mm": rect(n), "bottom_mm": 0, "top_mm": 2200})
        if n["role"] == "kitchen":
            out.append({"id": n["id"] + ":front", "rect_mm": front(n, KITCHEN_FRONT), "bottom_mm": 0, "top_mm": 2200, "walkable": True})
    if centre:
        out.append({"id": "centre", "rect_mm": centre_area(room, centre), "bottom_mm": 0, "top_mm": 2700, "walkable": True})
    return out


def _node(role: str, size: int, x: float, z: float, rot: int) -> dict:
    return {"id": role, "slot": role, "role": role, "product": f"generic:{role}:{size}",
            "pose": {"x_mm": round(x), "z_mm": round(z), "rot_deg": rot}}


def _kitchens(room: dict) -> Iterator[dict]:
    width, length = room["polygon_mm"][2]
    for size in KITCHEN_LENGTHS:
        for wall, rot in enumerate((0, 270, 180, 90)):
            along = (width, length)[wall % 2]
            if size > along:
                continue
            for s in {*range(size // 2, along - size // 2 + 1, STEP), along - size // 2}:
                yield _node("kitchen", size, *[(s, 300), (width - 300, s), (width - s, length - 300), (300, length - s)][wall], rot)


def _tables(room: dict, seats: int) -> Iterator[dict]:
    width, length = room["polygon_mm"][2]
    for size in sorted((s for s in TABLES if s <= seats), reverse=True):
        w, d, _ = product(f"generic:dining_table:{size}")["dims_mm"]
        for rot, hx, hz in ((0, w // 2, d // 2), (90, d // 2, w // 2)):
            for x in {*range(hx, width - hx + 1, STEP), width - hx}:
                for z in {*range(hz, length - hz + 1, STEP), length - hz}:
                    yield _node("dining_table", size, x, z, rot)


def arrange(room: dict, roles: list[str], near: dict[str, list[int]], occupants: int, centre: float,
            fixed: list[dict], blocked: list[Rect], count: int) -> list[list[dict]]:
    """Up to count different placements of the generated pieces, best first. centre is the share kept empty."""
    width, length = room["polygon_mm"][2]
    doors = [strip(room, o, o["width_mm"]) for o in room["openings"] if o["kind"] == "door"]
    windows = [strip(room, o, 600) for o in room["openings"] if o["kind"] == "window"]
    keep_free = [centre_area(room, centre)] if centre else []
    placed = {n["role"]: n for n in fixed}

    def distance(node: dict, point: list[int]) -> float:
        return math.dist((node["pose"]["x_mm"], node["pose"]["z_mm"]), point) / 1000

    def cost_kitchen(node: dict) -> float:
        x0, z0, x1, z1 = rect(node)
        rot = node["pose"]["rot_deg"]
        in_corner = (x0 == 0 or x1 == width) if rot % 180 == 0 else (z0 == 0 or z1 == length)
        short = (KITCHEN_LENGTHS[0] - x1 + x0 if rot % 180 == 0 else KITCHEN_LENGTHS[0] - z1 + z0) / 1000
        share = max(x1 - x0, z1 - z0) / (width if rot % 180 == 0 else length)
        return (distance(node, near["kitchen"]) if "kitchen" in near else 0) - 0.5 * in_corner + 0.4 * short + 1.5 * max(0, share - 0.6)

    def free(node: dict, others: list[Rect]) -> bool:
        return not any(overlap(rect(node), r) for r in doors + keep_free + blocked + others)

    kitchens: list[dict | None] = [None]
    if "kitchen" in placed:
        kitchens = [placed["kitchen"]]
    elif "kitchen" in roles:
        options = sorted((k for k in _kitchens(room) if free(k, windows) and not any(overlap(front(k, KITCHEN_FRONT), b) for b in blocked)),
                         key=lambda k: (cost_kitchen(k), k["pose"]["x_mm"], k["pose"]["z_mm"]))
        kitchens = []
        for k in options:  # different walls or clearly different places
            if all(k["pose"]["rot_deg"] != o["pose"]["rot_deg"] or k["product"] != o["product"]
                   or distance(k, [o["pose"]["x_mm"], o["pose"]["z_mm"]]) > 1.2 for o in kitchens):
                kitchens.append(k)
            if len(kitchens) == count:
                break

    out = []
    for kitchen in kitchens:
        nodes = [kitchen] if kitchen else []
        if "dining_table" in placed:
            nodes.append(placed["dining_table"])
        elif "dining_table" in roles:
            others = [r for n in nodes for r in (rect(n), front(n, KITCHEN_FRONT))]
            home = near.get("dining_table") or ([kitchen["pose"]["x_mm"], kitchen["pose"]["z_mm"]] if kitchen else [width // 2, length // 2])
            seats = 2 if occupants <= 2 else 4

            def cost_table(t: dict) -> float:
                x0, z0, x1, z1 = rect(t)
                # Chairs at the ends need room to be pulled out.
                ends = min(z0, length - z1) if t["pose"]["rot_deg"] == 0 else min(x0, width - x1)
                smaller = 0.5 if not t["product"].endswith(str(seats)) else 0
                return distance(t, home) + smaller + (0.8 if ends < 300 else 0)

            tables = [t for t in _tables(room, seats) if free(t, others)]
            if not tables:
                continue
            nodes.append(min(tables, key=lambda t: (cost_table(t), t["pose"]["x_mm"], t["pose"]["z_mm"], t["pose"]["rot_deg"])))
        out.append(nodes)
    return out
