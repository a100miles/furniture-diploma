"""Deterministic placement for real catalogue products.

Metres, floor-centred x/z, quarter turns. API rotations follow the MVP planner:
at 0° the front faces +z and positive turns are clockwise seen from above, so
90° faces -x (frontend Scene uses rotation.y = -rotation; the floor plan marks
the front edge the same way). backend/app/layout.py counts the other way
(90° faces +x), so rotations are converted with solver() at this boundary.
Footprints are identical for 90° and 270°, so validity never depends on it.

Candidate positions and their design scores come from
the prototype solver in backend/app/layout.py, so a catalogue sofa is placed by
the same rules as a demo sofa. Retrieved layout patterns only annotate a
relationship; validity is decided by the rectangle checks in this module.

Spacing measured on ProcTHOR-10K houses (ai/layout_stats.json, built by
ai.layout_stats) can replace four hand-set constants of the prototype score:
the sofa to coffee table gap (0.45 m), armchair to table distance (1.2 m), tv
to sofa distance (2.8 m) and bed to nightstand gap (0.05 m). A measure with
fewer than 30 pairs keeps the constant. prior() adds back the prototype's term
and subtracts the same term with the observed target, at the prototype's own
weight, so walkway, facing and door terms keep their balance. With no
statistics file the prototype score is used unchanged.
"""
from dataclasses import dataclass
from functools import cache
import math

from backend.app.geometry import Rect, door_zone, footprint, footprint_size
from backend.app.layout import ORDER, Placed as Anchor, front_dir, is_valid, score, wall_candidates
from backend.app.models import FurnitureItem, Placement as Spot
from . import layout_stats
from .datasets import ROOMS
from .preferences import Preferences, preference_score
from .schemas import Arranged, Document, Piece, Placed, Placement, Product, Room

# Matches against_wall in backend/data/catalog.json and the frontend models.
AGAINST_WALL = {"sofa", "bed", "wardrobe", "bookshelf", "tv_stand", "desk", "nightstand"}
# The piece each category relates to in backend/app/layout.py score().
ANCHORS = {"coffee_table": ("sofa",), "armchair": ("coffee_table", "sofa"), "tv_stand": ("sofa",),
           "nightstand": ("bed",), "office_chair": ("desk",)}


# category -> (measure in ai/layout_stats.json, anchor category, weight, constant):
# the weight and constant of the same term in backend/app/layout.py score().
PRIORS = {"coffee_table": ("coffee_table_gap", "sofa", 3.0, 0.45),
          "armchair": ("armchair_table_distance", "coffee_table", 2.0, 1.2),
          "tv_stand": ("tv_sofa_distance", "sofa", 1.0, 2.8),
          "nightstand": ("nightstand_bed_gap", "bed", 3.0, 0.05)}
LABELS = {"coffee_table_gap": "edge gap", "armchair_table_distance": "distance",
          "tv_sofa_distance": "distance", "nightstand_bed_gap": "side gap"}


@cache
def spacing() -> dict:
    return layout_stats.load()


def solver(rotation: int) -> int:
    """MVP rotation <-> backend/app/layout.py rotation (the mapping is its own inverse)."""
    return (360 - rotation) % 360


def furniture(item: Product | Piece | Placed | Arranged) -> FurnitureItem:
    """The prototype's item. Pieces without a price count as 0: placement never uses the price."""
    key = item.item_id if isinstance(item, (Placed, Arranged)) else item.id
    return FurnitureItem(id=key, name=getattr(item, "name", key), category=item.category, styles=[],
                         width=item.width, depth=item.depth, height=item.height,
                         price=getattr(item, "price_kzt", 0),
                         against_wall=item.category in AGAINST_WALL)


def door_zones(room: Room) -> list[Rect]:
    return [door_zone(room, door) for door in room.doors]


def exclusions(room: Room, height: float = float("inf")) -> list[Rect]:
    """Door swing squares, and the clearance strips of windows whose sill is below `height`."""
    blocks = door_zones(room)
    for window in room.windows:
        if height <= window.sill:
            continue
        a, b, c = window.offset - window.width / 2, window.offset + window.width / 2, window.clearance
        blocks.append({
            "left": Rect(0, a, c, b), "right": Rect(room.width - c, a, room.width, b),
            "back": Rect(a, 0, b, c), "front": Rect(a, room.length - c, b, room.length),
        }[window.wall])
    return blocks


def anchor(item: Placed | Arranged) -> Anchor:
    spot = Spot(item_id=item.item_id, x=item.x, z=item.z, rotation=solver(item.rotation))
    return Anchor(item=furniture(item), placement=spot, rect=footprint(item, item))


def fits_room(item: Product | Piece, room: Room) -> bool:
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
        if "pair" not in attrs:
            continue
        pairs = [attrs["pair"]]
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


def half(rect: Rect, d: tuple[float, float]) -> float:
    """Half-length of an axis-aligned footprint along a unit axis direction."""
    return abs(d[0]) * (rect.x1 - rect.x0) / 2 + abs(d[1]) * (rect.z1 - rect.z0) / 2


def spacing_value(measure: str, spot: Spot, rect: Rect, target: Anchor) -> float | None:
    """The layout_stats measure for a candidate, in the same terms as ai.layout_stats.measure."""
    fx, fz = front_dir(target.placement.rotation)
    dx, dz = spot.x - target.placement.x, spot.z - target.placement.z
    if measure == "coffee_table_gap":
        along = dx * fx + dz * fz
        return along - half(target.rect, (fx, fz)) - half(rect, (fx, fz)) if along > 0 else None
    if measure == "nightstand_bed_gap":
        right = (-fz, fx)
        return abs(dx * right[0] + dz * right[1]) - half(target.rect, right) - half(rect, right)
    return math.hypot(dx, dz)


def deviation(measure: str, item: FurnitureItem, spot: Spot, target: Anchor, value: float) -> float:
    """The prototype's distance from its ideal spot when its constant is `value` (layout.py score())."""
    t = target.placement
    fx, fz = front_dir(t.rotation)
    if measure == "coffee_table_gap":
        reach = target.item.depth / 2 + value + item.depth / 2
        return math.hypot(spot.x - (t.x + fx * reach), spot.z - (t.z + fz * reach))
    if measure == "nightstand_bed_gap":
        ax, az = -fz, fx
        side = target.item.width / 2 + item.width / 2 + value
        back = -(target.item.depth / 2 - item.depth / 2)
        return min(math.hypot(spot.x - (t.x + ax * side * k + fx * back), spot.z - (t.z + az * side * k + fz * back))
                   for k in (-1, 1))
    return abs(math.hypot(spot.x - t.x, spot.z - t.z) - value)


def prior(item: FurnitureItem, spot: Spot, rect: Rect, placed: list[Anchor], stats: dict) -> float:
    """Swap the prototype constant for the observed target. Zero without statistics or anchor."""
    measure, category, weight, constant = PRIORS.get(item.category, (None, None, 0.0, 0.0))
    # layout.py looks for the first placed piece of that category, as here.
    target = next((p for p in placed if p.item.category == category), None)
    if measure not in stats or not target:
        return 0.0
    return weight * (deviation(measure, item, spot, target, constant)
                     - deviation(measure, item, spot, target, stats[measure]["target"]))


def spacing_note(item: FurnitureItem, spot: Spot, target: Anchor, stats: dict) -> str:
    measure, category, *_ = PRIORS.get(item.category, (None, None))
    if measure not in stats or target.item.category != category:
        return ""
    value = spacing_value(measure, spot, footprint(item, spot), target)
    if value is None:
        return ""
    m = stats[measure]
    typical = (f"median {m['median']:.2f} m" if m["median"] >= 0 else
               "typically touching")
    return (f"; {LABELS[measure]} {value:.2f} m (ProcTHOR: {typical}, "
            f"middle half {m['p25']:.2f} to {m['p75']:.2f} m, {m['n']} pairs)")


def example_note(doc: Document) -> str:
    attrs = doc.metadata
    if attrs.get("kind") == "aggregated-procedural":
        return (f"; pair found in {attrs['rooms']} of {attrs['total']} ProcTHOR "
                f"{ROOMS.get(attrs['room_type'], attrs['room_type'])}s ({doc.source}:{doc.source_id})")
    return f"; pair seen in retrieved example {doc.source}:{doc.source_id}"


def relationships(item: FurnitureItem, spot: Spot, placed: list[Anchor], examples: list[Document],
                  stats: dict | None = None) -> list[str]:
    stats = spacing() if stats is None else stats
    for category in ANCHORS.get(item.category, ()):
        target = next((p for p in placed if p.item.category == category), None)
        if target:
            text = f"{relation(spot, target)} {target.item.category.replace('_', ' ')} ({target.item.id})"
            text += spacing_note(item, spot, target, stats)
            doc = has_example(item.category, category, examples)
            if doc:
                text += example_note(doc)
            return [text]
    return []


def place(room: Room, product: Product | Piece, placed: list[Anchor], examples: list[Document],
          stats: dict | None = None, preferences: Preferences | None = None) -> Placement | None:
    """Best-scoring valid position, or None. Never returns an unchecked placement."""
    if not fits_room(product, room):
        return None
    stats = spacing() if stats is None else stats
    item = furniture(product)
    doors, blocks = door_zones(room), exclusions(room, product.height)
    # A requested location may require leaving the usual wall (e.g. a desk by a low sill).
    requested = preferences and any(w.category == item.category for w in preferences.wishes)
    pools = [wall_candidates, free_candidates] if item.against_wall else [free_candidates]
    best = None
    for pool in pools:
        for spot in pool(item, room):
            rect = footprint(item, spot)
            if not is_valid(room, rect, placed, blocks):
                continue
            value = score(item, spot, rect, room, placed, doors) + prior(item, spot, rect, placed, stats)
            if preferences:
                value += preference_score(preferences, product.category, room, spot, rect, placed)
            if best is None or value > best[0] + 1e-9:
                best = (value, spot)
        if best and (not requested or pool is free_candidates):
            spot = best[1]
            return Placement(item_id=product.id, width=product.width, depth=product.depth, height=product.height,
                             x=spot.x, z=spot.z, rotation=solver(spot.rotation),
                             relationships=relationships(item, spot, placed, examples, stats))
    return None


def order(category: str) -> int:
    return ORDER.index(category) if category in ORDER else len(ORDER)


@dataclass
class Check:
    ok: bool
    problems: list[str]


def verify(room: Room, existing: list[Placed], new: list[Placed | Arranged]) -> Check:
    """Independent final check of new pieces: bounds, height, openings, overlaps."""
    problems = []
    taken = [footprint(i, i) for i in existing]
    for item in new:
        rect = footprint(item, item)
        blocks = exclusions(room, item.height)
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


def as_placed(product: Product | Piece, spot: Placement) -> Placed | Arranged:
    if isinstance(product, Piece):
        return Arranged(id=product.id, category=product.category, width=product.width, depth=product.depth,
                        height=product.height, x=spot.x, z=spot.z, rotation=spot.rotation)
    return Placed(item_id=product.id, x=spot.x, z=spot.z, rotation=spot.rotation, width=product.width,
                  depth=product.depth, height=product.height, price_kzt=product.price_kzt, category=product.category)
