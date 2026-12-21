"""Deterministic placement for real catalogue products.

Metres, floor-centred x/z, quarter turns. API rotations follow the MVP planner:
at 0° the front faces +z and positive turns are clockwise seen from above, so
90° faces -x (frontend Scene uses rotation.y = -rotation; the floor plan marks
the front edge the same way). backend/app/layout.py counts the other way
(90° faces +x), so rotations are converted with solver() at this boundary.
Footprints are identical for 90° and 270°, so validity never depends on it.

Candidate positions and their design scores come from
the prototype solver in backend/app/layout.py, so a catalogue sofa is placed by
the same rules as a demo sofa. Retrieved scene examples only annotate a
relationship; validity is decided by the rectangle checks in this module.
"""
from dataclasses import dataclass

from backend.app.geometry import Rect, door_zone, footprint, footprint_size
from backend.app.layout import ORDER, Placed as Anchor, front_dir, is_valid, score, wall_candidates
from backend.app.models import FurnitureItem, Placement as Spot
from .schemas import Document, Placed, Placement, Product, Room

# Matches against_wall in backend/data/catalog.json and the frontend models.
AGAINST_WALL = {"sofa", "bed", "wardrobe", "bookshelf", "tv_stand", "desk", "nightstand"}
# The piece each category relates to in backend/app/layout.py score().
ANCHORS = {"coffee_table": ("sofa",), "armchair": ("coffee_table", "sofa"), "tv_stand": ("sofa",),
           "nightstand": ("bed",), "office_chair": ("desk",)}


def solver(rotation: int) -> int:
    """MVP rotation <-> backend/app/layout.py rotation (the mapping is its own inverse)."""
    return (360 - rotation) % 360


def furniture(item: Product | Placed) -> FurnitureItem:
    key = item.id if isinstance(item, Product) else item.item_id
    return FurnitureItem(id=key, name=getattr(item, "name", key), category=item.category, styles=[],
                         width=item.width, depth=item.depth, height=item.height, price=item.price_kzt,
                         against_wall=item.category in AGAINST_WALL)


def door_zones(room: Room) -> list[Rect]:
    return [door_zone(room, door) for door in room.doors]


def exclusions(room: Room) -> list[Rect]:
    """Door swing squares and window clearance strips must stay empty."""
    blocks = door_zones(room)
    for window in room.windows:
        a, b, c = window.offset - window.width / 2, window.offset + window.width / 2, window.clearance
        blocks.append({
            "left": Rect(0, a, c, b), "right": Rect(room.width - c, a, room.width, b),
            "back": Rect(a, 0, b, c), "front": Rect(a, room.length - c, b, room.length),
        }[window.wall])
    return blocks


def anchor(item: Placed) -> Anchor:
    spot = Spot(item_id=item.item_id, x=item.x, z=item.z, rotation=solver(item.rotation))
    return Anchor(item=furniture(item), placement=spot, rect=footprint(item, item))


def fits_room(item: Product, room: Room) -> bool:
    """Cheap necessary condition: some orientation fits the empty room."""
    return item.height <= room.height and any(
        w <= room.width and d <= room.length for w, d in (footprint_size(item, 0), footprint_size(item, 90)))


def free_candidates(item: FurnitureItem, room: Room) -> list[Spot]:
    # The prototype uses a 10 cm grid. Coarsen it in large rooms to bound the search.
    step = max(.1, round(max(room.width, room.length) / 60, 2))
    out = []
    for rotation in (0, 90, 180, 270):
        w, d = footprint_size(item, rotation)
        nx, nz = int((room.width - w) / step), int((room.length - d) / step)
        for i in range(nx + 1):
            for j in range(nz + 1):
                out.append(Spot(item_id=item.id, x=round(w / 2 + i * step, 3), z=round(d / 2 + j * step, 3),
                                rotation=rotation))
    return out


def has_example(category: str, other: str, examples: list[Document]) -> Document | None:
    """A retrieved scene that contains this pair of categories, if any."""
    for doc in examples:
        attrs = doc.metadata
        if "pair" in attrs:
            pairs = [attrs["pair"]]
        elif doc.source == "front":
            objects = attrs["objects"]
            pairs = [(objects[a]["category"], objects[b]["category"]) for a, _, b in attrs["relations"]]
        else:
            continue
        for left, right in pairs:
            if not left or not right:
                continue
            names = [v.lower().replace(" ", "_") for v in (left, right)]
            if any(category in names[i] and other in names[1 - i] for i in (0, 1)):
                return doc
    return None


def relation(spot: Spot, target: Anchor) -> str:
    """Where spot lies as seen from target's front, computed from coordinates (solver rotations)."""
    fx, fz = front_dir(target.placement.rotation)
    rx, rz = -fz, fx  # the right-hand side of a piece facing (fx, fz)
    dx, dz = spot.x - target.placement.x, spot.z - target.placement.z
    along, side = dx * fx + dz * fz, dx * rx + dz * rz
    if abs(along) >= abs(side):
        return "in front of" if along > 0 else "behind"
    return "right of" if side > 0 else "left of"


def relationships(item: FurnitureItem, spot: Spot, placed: list[Anchor], examples: list[Document]) -> list[str]:
    for category in ANCHORS.get(item.category, ()):
        target = next((p for p in placed if p.item.category == category), None)
        if target:
            text = f"{relation(spot, target)} {target.item.category.replace('_', ' ')} ({target.item.id})"
            doc = has_example(item.category, category, examples)
            if doc:
                text += f"; pair seen in retrieved example {doc.source}:{doc.source_id}"
            return [text]
    return []


def place(room: Room, product: Product, placed: list[Anchor], examples: list[Document]) -> Placement | None:
    """Best-scoring valid position, or None. Never returns an unchecked placement."""
    if not fits_room(product, room):
        return None
    item = furniture(product)
    doors, blocks = door_zones(room), exclusions(room)
    pools = [wall_candidates(item, room), free_candidates(item, room)] if item.against_wall else [
        free_candidates(item, room)]
    for pool in pools:
        best = None
        for spot in pool:
            rect = footprint(item, spot)
            if not is_valid(room, rect, placed, blocks):
                continue
            value = score(item, spot, rect, room, placed, doors)
            if best is None or value > best[0] + 1e-9:
                best = (value, spot)
        if best:
            spot = best[1]
            return Placement(item_id=product.id, width=product.width, depth=product.depth, height=product.height,
                             x=spot.x, z=spot.z, rotation=solver(spot.rotation),
                             relationships=relationships(item, spot, placed, examples))
    return None


def order(category: str) -> int:
    return ORDER.index(category) if category in ORDER else len(ORDER)


@dataclass
class Check:
    ok: bool
    problems: list[str]


def verify(room: Room, existing: list[Placed], new: list[Placed]) -> Check:
    """Independent final check of new pieces: bounds, height, openings, overlaps."""
    problems = []
    blocks = exclusions(room)
    taken = [footprint(i, i) for i in existing]
    for item in new:
        rect = footprint(item, item)
        if item.height > room.height + 1e-6:
            problems.append(f"{item.item_id}: taller than the room")
        if not rect.inside(room):
            problems.append(f"{item.item_id}: outside the room")
        if any(rect.intersects(b) for b in blocks):
            problems.append(f"{item.item_id}: blocks a door or window")
        if any(rect.intersects(t) for t in taken):
            problems.append(f"{item.item_id}: overlaps another piece")
        taken.append(rect)
    return Check(not problems, problems)


def existing_problems(room: Room, items: list[Placed]) -> list[str]:
    return verify(room, [], items).problems


def as_placed(product: Product, spot: Placement) -> Placed:
    return Placed(item_id=product.id, x=spot.x, z=spot.z, rotation=spot.rotation, width=product.width,
                  depth=product.depth, height=product.height, price_kzt=product.price_kzt, category=product.category)
