"""Furnish a whole room from a general request such as "a cosy living room".

The Go designer (core/cmd/server) chooses the pieces and places them together
under its hard rules. This module only says which room it is, scores the indexed
catalogue against the request, and checks the answer like any other set.
"""
from typing import Protocol

import httpx
from pydantic import ValidationError

from .geometry import as_placed, problems
from .index import Index, Unavailable
from .lexicon import find
from .ranking import Candidate, rank
from .schemas import Category, Intent, Need, Placement, Request, Store

STORE: Store = "mebel_kz"  # the only catalogue the designer has measured types for
PURPOSES = {
    "living_room": ("living room", "lounge", "гостин*", "зал", "зале", "зала", "қонақ бөлме", "қонақ бөлмесі"),
    "bedroom": ("bedroom", "спальн*", "жатын бөлме", "жатын бөлмесі"),
    "office": ("office", "study", "кабинет*", "жұмыс бөлмесі"),
}
# Rooms the designer has no furniture programme for, also when combined with one it has.
OTHER = {"other": ("kitchen", "kitchens", "кухн*", "ас үй", "kids", "kid", "child*", "children*", "nursery", "детск*", "балалар",
                   "bathroom", "ванн*", "hallway", "прихож*", "studio", "студи*")}
ACTIVITIES = {"tv": ("tv", "television", "тв", "телевизор*", "теледидар"),
              "work": ("work", "working", "desk", "работ*", "жұмыс")}

# Broad on purpose: any of these words means the user may have named a piece, so the model's list stands.
PIECES = {"piece": (
    "sofa*", "couch*", "settee*", "divan*", "armchair*", "chair*", "seat*", "seating", "table*", "desk*", "bookshelf",
    "bookshelves", "bookcase*", "shelf", "shelves", "shelving", "rack*", "bed", "beds", "wardrobe*", "closet*", "cabinet*",
    "dresser*", "nightstand*", "stand", "stands", "storage", "диван*", "кушетк*", "тахт*", "софа", "софу", "софы", "кресл*",
    "кресел", "стул*", "стуль*", "стол*", "стеллаж*", "полк*", "полок", "шкаф*", "гардероб*", "кроват*", "тумб*", "тумбочк*",
    "комод*", "хранен*", "мягкая мебель", "мягкую мебель", "мягкой мебели", "орындық", "орындықтар", "үстел", "үстелі",
    "төсек", "кереует", "сөре", "сөресі", "шкафы")}
POSITIONS = {"position": (
    "near", "by", "beside", "next", "against", "opposite", "facing", "front", "behind", "under", "between", "left", "right",
    "wall*", "window*", "corner*", "center", "centre", "middle", "door*", "у", "возле", "около", "рядом", "напротив", "против",
    "перед", "за", "под", "между", "слева", "справа", "лев*", "прав*", "стен*", "окн*", "окон", "угол", "угл*", "центр*",
    "посередин*", "двер*", "жанында", "қасында", "қарсы", "терезе", "қабырға", "бұрыш", "ортасында")}


class Designer(Protocol):
    def available(self) -> bool: ...
    def designs(self, body: dict) -> dict: ...


class Core:
    def __init__(self, url: str, timeout: float = 30):
        self.url, self.timeout = url.rstrip("/"), timeout

    def available(self) -> bool:
        try:
            return httpx.get(self.url + "/healthz", timeout=2, trust_env=False).is_success
        except httpx.HTTPError:
            return False

    def designs(self, body: dict) -> dict:
        try:
            response = httpx.post(self.url + "/v1/designs", json=body, timeout=self.timeout, trust_env=False)
            response.raise_for_status()
            return response.json()
        except (httpx.HTTPError, ValueError) as exc:
            raise Unavailable("The room designer is not running. Start the Go core in core/cmd/server.") from exc


def words(request: Request) -> str:
    return " ".join(filter(None, [request.query, request.previous_query]))


def as_said(request: Request, intent: Intent) -> Intent:
    """For a named room, drop the pieces and positions that only the model came up with.

    Qwen can answer "a cosy living room up to 800 000 tenge" with a sofa and a coffee table, and read
    "for watching TV" as the position "near TV". Either would keep the whole room from being furnished.
    """
    said = words(request)
    if not purpose(request, intent) or find(PIECES, said):
        return intent
    spatial = intent.spatial
    if not find(POSITIONS, said):
        spatial = [s for s in spatial if not find(ACTIVITIES, s)]
    return intent.model_copy(update={"needs": [], "spatial": spatial})


def purpose(request: Request, intent: Intent) -> str | None:
    """The single supported room the user names, in their words first."""
    said = words(request)
    if find(OTHER, said):
        return None
    for text in (said, intent.room_type):
        rooms = find(PURPOSES, text)
        if rooms:
            return rooms[0] if len(rooms) == 1 else None
    return None


def tastes(request: Request, index: Index, remaining: int, limit: int, avoid: list[str] = []) -> dict[str, Candidate]:
    """Every eligible product with its similarity to the request, by product id."""
    found = {}
    for category in Category.__args__:
        need = Need(category=category, quantity=1, colors=[], materials=[], style=None)
        found.update((c.product.id, c) for c in rank(index, STORE, request, need, remaining, limit, avoid))
    return found


def scale(candidates: dict[str, Candidate]) -> dict[str, float]:
    """Similarities to [0, 1] within a category: their raw range is narrow and differs by category."""
    groups: dict[str, list[Candidate]] = {}
    for c in candidates.values():
        groups.setdefault(c.product.category, []).append(c)
    out = {}
    for group in groups.values():
        low, high = min(c.score for c in group), max(c.score for c in group)
        for c in group:
            out[c.product.id] = round((c.score - low) / (high - low), 4) if high > low else .5
    return out


def furnish(request: Request, room: str, index: Index, designer: Designer, remaining: int, limit: int, avoid: list[str] = []):
    """The best design as (need, candidate, placement) rows; empty when nothing fits.

    A bedroom is planned for two first. One person's room can also be a small one.
    """
    candidates = tastes(request, index, remaining, limit, avoid)
    if not candidates:
        return []
    said = words(request)
    body = dict(
        room=request.room.model_dump(mode="json", exclude={"walls"}), purpose=room, activities=find(ACTIVITIES, said),
        budget_kzt=remaining, taste=scale(candidates),
        existing=[p.model_dump(include={"category", "x", "z", "rotation", "width", "depth", "height"})
                  for p in request.existing])
    for occupants in ((2, 1) if room == "bedroom" else (1,)):
        for design in designer.designs({**body, "occupants": occupants}).get("designs", []):
            rows = accept(request, candidates, design, remaining)
            if rows:
                return rows
    return []


def accept(request: Request, candidates: dict[str, Candidate], design: dict, remaining: int):
    """Rebuild a design from indexed products only, and refuse it whole if any check fails."""
    rows, placed = [], []
    try:
        for item in design["items"]:
            candidate = candidates[item["product_id"]]
            product = candidate.product
            spot = Placement(item_id=product.id, width=product.width, depth=product.depth, height=product.height,
                             x=item["x"], z=item["z"], rotation=item["rotation"], relationships=item["reasons"])
            if any(abs(getattr(product, side) - item[side]) > .0015 for side in ("width", "depth", "height")):
                return []  # the two catalogues disagree on this product's size
            need = Need(category=product.category, quantity=1, colors=[], materials=[], style=None)
            rows.append((need, candidate, spot))
            placed.append(as_placed(product, spot))
    except (KeyError, TypeError, ValidationError):
        return []
    affordable = sum(c.product.price_kzt for _, c, _ in rows) <= remaining
    return rows if affordable and not problems(request.room, request.existing, placed) else []
