"""Hard filters first, then content-based similarity and verified attribute matches."""
import re
from dataclasses import dataclass
from functools import lru_cache

from .geometry import fits_room
from .index import Index
from .lexicon import COLORS, MATERIALS, STYLES, canonical, clean, find, hinted_styles, russian
from .schemas import Document, Need, Product, Request, Store

GROUPS = {
    "Sofas": {"sofa"}, "Chairs": {"armchair", "office_chair"}, "Tables": {"coffee_table", "desk"},
    "Storage": {"bookshelf", "tv_stand", "nightstand", "wardrobe"}, "Beds": {"bed"},
}
TABLES = {"color": COLORS, "material": MATERIALS, "style": STYLES}
BONUS = .2  # per verified preference match, added to cosine similarity
HINT = .1  # for a style the listing does not state but its colour or material suggests
# The store files these under a kind their own title contradicts, such as a drawer unit under desks.
# They come after everything else, unless the shopper names them.
STRAY = {kind: re.compile(words) for kind, words in {
    "desk": r"консол|console|(офисная )?тумба", "wardrobe": r"витрин|шкаф навесной", "armchair": r"пуф", "bed": r"основание"}.items()}


@dataclass
class Candidate:
    product: Product
    score: float
    facts: dict[str, str]  # reason code -> verified catalogue value
    doc: Document
    from_name: frozenset[str] = frozenset()  # attributes proven only by the listing title
    hint: str | None = None  # a requested style, judged by colour and material only


def wanted(request: Request, need: Need) -> dict[str, set[str]]:
    styles = {s for s in (need.style, request.style) if s}
    raw = {"color": need.colors, "material": need.materials, "style": styles}
    return {attr: {canonical(TABLES[attr], v) for v in values} - {None} for attr, values in raw.items()}


@lru_cache(maxsize=50_000)
def named(attr: str, text: str) -> tuple[str, ...]:
    """Listings do not change while the service runs, and reading a thousand titles takes a while."""
    return tuple(find(TABLES[attr], text))


def evidence(item: Product, attr: str, keys: set[str]) -> tuple[str, bool] | None:
    """Catalogue text proving a preference: its own field, else a word in the listing title."""
    field = getattr(item, attr)
    if field:
        return (field, False) if keys & {*named(attr, field), clean(field)} else None
    title = [k for k in named(attr, item.name) if k in keys]
    return (title[0], True) if title else None


def ruled_out(item: Product, avoid: list[str]) -> bool:
    """True when the listing itself shows something the shopper does not want."""
    return any(evidence(item, attr, unwanted) for attr, table in TABLES.items() if (unwanted := set(avoid) & set(table)))


def stray(item: Product, kind: str | None, query: str) -> bool:
    return kind in STRAY and bool(STRAY[kind].match(clean(item.name))) and not STRAY[kind].search(clean(query))


def terms(request: Request, need: Need, prefs: dict[str, set[str]]) -> str:
    keys = [*filter(None, [need.category]), *sorted(k for values in prefs.values() for k in values)]
    return " ".join([*keys, *russian(keys), request.query])


def rank(index: Index, source: Store, request: Request, need: Need, remaining: int, limit: int,
         avoid: list[str] = [], keep: int | None = None) -> list[Candidate]:
    """The nearest `limit` listings in order of score. keep: return only so many, which saves checking every record."""
    prefs = wanted(request, need)
    hits = index.search(terms(request, need, prefs), "catalog", limit, source=source, category=need.category,
                        max_price=remaining)
    candidates = []
    for doc, similarity in hits:
        item = Product.model_construct(**doc.metadata) if keep else Product.model_validate(doc.metadata)
        # Hard constraints: known unavailability, remaining budget, empty-room fit.
        if item.available is False or item.price_kzt > remaining or not fits_room(item, request.room) or ruled_out(item, avoid):
            continue
        facts = {"space": "fits", "budget": str(item.price_kzt), "category": item.category}
        from_name = set()
        for attr, keys in prefs.items():
            found = evidence(item, attr, keys) if keys else None
            if found:
                facts[attr] = found[0]
                if found[1]:
                    from_name.add(attr)
        hint = None if item.style or "style" in facts else next(iter(sorted(prefs["style"] & hinted_styles(item.name))), None)
        score = similarity + BONUS * (len(facts) - 3) + (HINT if hint else 0)
        if stray(item, need.category, request.query):
            score -= 1
            del facts["category"]
        candidates.append(Candidate(item, score, facts, doc, frozenset(from_name), hint))
    best = sorted(candidates, key=lambda c: (-c.score, c.product.price_kzt, c.product.id))[:keep]
    for c in best if keep else []:
        c.product = Product.model_validate(c.doc.metadata)
    return best
