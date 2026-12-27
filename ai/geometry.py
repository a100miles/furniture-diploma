"""Client of the layout module in the Go core (core/internal/arrange).

Go owns every rule about space: it proposes positions, ranks them with the
placement network trained on designers' rooms, and has the last word on what is
legal. Here are only the calls and the conversion between the two vocabularies.

Metres from the back left corner of the floor, quarter turns. At 0° the front
faces +z and positive turns are clockwise seen from above, so 90° faces -x.
"""
from dataclasses import dataclass, field
from functools import lru_cache

import httpx

from .datasets import ROOMS
from .index import Unavailable
from .preferences import Preferences
from .schemas import Document, Piece, Placed, Placement, Product, Room

# The pieces that define a room come first. Go places them in this order too.
ORDER = ["bed", "sofa", "wardrobe", "desk", "tv_stand", "bookshelf", "nightstand", "coffee_table", "armchair", "office_chair"]
SIZE = {"category", "width", "depth", "height"}
DOWN = "The layout service is not running. Start the Go core in core/cmd/server."


@lru_cache(maxsize=1)
def connection() -> httpx.Client:
    """One connection for all requests: a search can place dozens of pieces one by one."""
    from .config import Settings
    return httpx.Client(base_url=Settings.load().core_url, timeout=30, trust_env=False)


def call(path: str, body: dict) -> dict:
    try:
        response = connection().post(path, json=body)
        if response.status_code == 422:
            raise ValueError(response.json()["detail"])
        response.raise_for_status()
        return response.json()
    except httpx.HTTPStatusError as exc:
        raise Unavailable("Layout failed. Nothing was placed.") from exc
    except httpx.HTTPError as exc:
        raise Unavailable(DOWN) from exc


def there(item: Placed) -> dict:
    return dict(id=item.item_id, x=item.x, z=item.z, rotation=item.rotation, **item.model_dump(include=SIZE))


def example(doc: Document) -> dict | None:
    """A retrieved layout pattern that a placement can cite."""
    attrs = doc.metadata
    if "pair" not in attrs or not all(attrs["pair"]):
        return None
    pair = [v.lower().replace(" ", "_") for v in attrs["pair"]]
    return dict(source=doc.source, source_id=doc.source_id, room_type=ROOMS.get(attrs.get("room_type"), attrs.get("room_type") or ""), pair=pair,
                rooms=attrs.get("rooms") or 0, total=attrs.get("total") or 0)


@dataclass
class Layout:
    spots: dict[str, list[Placement]] = field(default_factory=dict)  # by product id, equal products share one
    order: list[str] = field(default_factory=list)  # ids as they were placed
    unplaced: list[str] = field(default_factory=list)
    missed: list[str] = field(default_factory=list)  # wall wishes that could not be met


def arrange(room: Room, existing: list[Placed], items: list[Product | Piece], examples: list[Document] = (),
            preferences: Preferences | None = None) -> Layout:
    """Place all items together around the existing ones. The result is already verified."""
    out = Layout()
    if not items:
        return out
    wishes = preferences or Preferences(wishes=[], open_center=False)
    found = call("/v1/arrangements", dict(
        room=room.model_dump(mode="json", by_alias=True), existing=[there(i) for i in existing],
        pieces=[dict(id=i.id, **i.model_dump(include=SIZE)) for i in items],
        examples=[e for e in map(example, examples) if e],
        preferences=dict(open_center=wishes.open_center,
                         wishes=[dict(w.model_dump(), target=w.target or "") for w in wishes.wishes])))
    for spot in found["placements"]:
        spot.pop("category")
        key = spot.pop("id")
        out.spots.setdefault(key, []).append(Placement(item_id=key, **spot))
        out.order.append(key)
    out.unplaced, out.missed = found["unplaced"], found["missed"]
    return out


def place(room: Room, item: Product | Piece, existing: list[Placed], examples: list[Document] = (),
          preferences: Preferences | None = None) -> Placement | None:
    found = arrange(room, existing, [item], examples, preferences).spots
    return found[item.id][0] if found else None


def problems(room: Room, existing: list[Placed], new: list[Placed]) -> list[str]:
    """Every hard rule that new pieces break: bounds, height, openings, overlaps."""
    if not new:
        return []
    return call("/v1/checks", dict(room=room.model_dump(mode="json", by_alias=True), existing=[there(i) for i in existing],
                                   pieces=[there(i) for i in new]))["problems"]


def fits_room(item: Product | Piece, room: Room) -> bool:
    """Cheap necessary condition for search filters: some orientation fits the empty room."""
    return item.height <= room.height and any(
        w <= room.width and d <= room.length for w, d in ((item.width, item.depth), (item.depth, item.width)))


def order(category: str) -> int:
    return ORDER.index(category) if category in ORDER else len(ORDER)


def as_placed(product: Product, spot: Placement) -> Placed:
    return Placed(item_id=product.id, x=spot.x, z=spot.z, rotation=spot.rotation, width=product.width,
                  depth=product.depth, height=product.height, price_kzt=product.price_kzt, category=product.category)
