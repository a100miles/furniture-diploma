"""Hard filters first, then content-based similarity and verified attribute matches."""
from dataclasses import dataclass

from .geometry import fits_room
from .index import Index
from .lexicon import COLORS, MATERIALS, STYLES, canonical, find, russian
from .schemas import Document, Need, Product, Request, Store

GROUPS = {
    "Sofas": {"sofa"}, "Chairs": {"armchair", "office_chair"}, "Tables": {"coffee_table", "desk"},
    "Storage": {"bookshelf", "tv_stand", "nightstand", "wardrobe"}, "Beds": {"bed"},
}
TABLES = {"color": COLORS, "material": MATERIALS, "style": STYLES}
BONUS = .2  # per verified preference match, added to cosine similarity


@dataclass
class Candidate:
    product: Product
    score: float
    facts: dict[str, str]  # reason code -> verified catalogue value
    doc: Document
    from_name: frozenset[str] = frozenset()  # attributes proven only by the listing title


def wanted(request: Request, need: Need) -> dict[str, set[str]]:
    styles = {s for s in (need.style, request.style) if s}
    raw = {"color": need.colors, "material": need.materials, "style": styles}
    return {attr: {canonical(TABLES[attr], v) for v in values} - {None} for attr, values in raw.items()}


def evidence(item: Product, attr: str, keys: set[str]) -> tuple[str, bool] | None:
    """Catalogue text proving a preference: its own field, else a word in the listing title."""
    field = getattr(item, attr)
    if field:
        found = set(find(TABLES[attr], field)) | {canonical(TABLES[attr], field)}
        return (field, False) if keys & found else None
    named = [k for k in find(TABLES[attr], item.name) if k in keys]
    return (named[0], True) if named else None


def terms(request: Request, need: Need, prefs: dict[str, set[str]]) -> str:
    keys = [need.category, *sorted(k for values in prefs.values() for k in values)]
    return " ".join([*keys, *russian(keys), request.query])


def rank(index: Index, source: Store, request: Request, need: Need, remaining: int, limit: int) -> list[Candidate]:
    prefs = wanted(request, need)
    hits = index.search(terms(request, need, prefs), "catalog", limit, source=source, category=need.category,
                        max_price=remaining)
    candidates = []
    for doc, similarity in hits:
        item = Product.model_validate(doc.metadata)
        # Hard constraints: known unavailability, remaining budget, empty-room fit.
        if item.available is False or item.price_kzt > remaining or not fits_room(item, request.room):
            continue
        facts = {"space": "fits", "budget": str(item.price_kzt), "category": item.category}
        named = set()
        for attr, keys in prefs.items():
            found = evidence(item, attr, keys) if keys else None
            if found:
                facts[attr] = found[0]
                if found[1]:
                    named.add(attr)
        candidates.append(Candidate(item, similarity + BONUS * (len(facts) - 3), facts, doc, frozenset(named)))
    return sorted(candidates, key=lambda c: (-c.score, c.product.price_kzt, c.product.id))
