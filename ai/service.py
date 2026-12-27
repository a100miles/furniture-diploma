"""Recommendation workflow: Qwen proposes, deterministic code decides.

1. Qwen extracts intent; code fixes the language and drops unwritten numbers.
2. Planner settings and explicit request values are checked; conflicts ask a question.
3. Design, spatial and dialogue knowledge is retrieved (RAG context, with provenance).
4. Each need is ranked over the real indexed catalogue after hard filters.
5. The Go core places and verifies the pieces, as a set or individually.
6. Qwen selects which verified facts explain each offer; code writes the text.
"""
import math
import re
from itertools import zip_longest

from .config import Settings
from .designer import STORE, Designer, as_said, furnish, purpose
from .geometry import arrange, as_placed, order, place, problems
from .index import Index, Unavailable
from .lexicon import RUSSIAN
from .preferences import INTERPRET, Preferences
from .provider import EXPLAIN, Explanation, Provider, extract
from .ranking import GROUPS, Candidate, rank
from .schemas import Category, Document, Intent, Need, Product, Reference, Request, Response, Result, Room, Store
from .wording import price, read

TRIES = 40  # catalogue options tried per piece before giving up on placement
LIMIT = 12  # pieces per response
UNCHECKED = "Check extra constraints manually. Only placed furniture occupies space."
MISSING = "Some furniture in your request is not in the catalogue yet, so it is left out."
UNLISTED = "Availability is not listed. Confirm with the seller before buying."

QUESTIONS = {
    "category": {"en": "Which furniture do you need? For example: a sofa and a coffee table.",
                 "ru": "Какая мебель вам нужна? Например: диван и журнальный столик.",
                 "kk": "Сізге қандай жиһаз керек? Мысалы: диван және журнал үстелі."},
    "table": {"en": "Which table do you need: a coffee table or a desk?",
              "ru": "Какой стол вам нужен: журнальный или письменный?",
              "kk": "Сізге қандай үстел керек: журнал үстелі ме, әлде жазу үстелі ме?"},
    "other": {"en": "This furniture is not in the catalogue yet. You can ask for sofas, armchairs, coffee tables, desks, office chairs, "
                    "beds, nightstands, wardrobes, shelves and TV stands.",
              "ru": "Такой мебели в каталоге пока нет. Можно искать диваны, кресла, журнальные и письменные столы, офисные кресла, "
                    "кровати, прикроватные тумбы, шкафы, стеллажи и тумбы под телевизор.",
              "kk": "Мұндай жиһаз каталогта әзірге жоқ. Диван, кресло, журнал және жазу үстелдерін, кеңсе креслосын, кереует, "
                    "төсек жанындағы тумба, шкаф, сөре және ТВ тумба іздеуге болады."},
    "room": {"en": "Your request mentions a {asked} m room, but the planner room is {room} m. "
                   "Update the room dimensions, or search again without them.",
             "ru": "В запросе указана комната {asked} м, а в планировщике — {room} м. "
                   "Измените размеры комнаты или повторите запрос без них.",
             "kk": "Сұраныста бөлме {asked} м, ал жоспарлағышта {room} м. "
                   "Бөлме өлшемдерін өзгертіңіз немесе оларсыз қайта іздеңіз."},
    "height": {"en": "Your request mentions a {asked} m ceiling, but the planner height is {room} m. "
                     "Update the room height first.",
               "ru": "В запросе высота потолка {asked} м, а в планировщике — {room} м. Сначала измените высоту.",
               "kk": "Сұраныста төбе биіктігі {asked} м, ал жоспарлағышта {room} м. Алдымен биіктікті өзгертіңіз."},
    "many": {"en": "Ask for up to 12 pieces at a time.",
             "ru": "Запросите не больше 12 предметов за раз.",
             "kk": "Бір сұраныста 12 заттан артық емес."},
    "filter": {"en": "The furniture you asked for is outside the {filter} filter. Choose All furniture or change the request.",
               "ru": "Запрошенная мебель не входит в фильтр «{filter}». Выберите «All furniture» или измените запрос.",
               "kk": "Сұралған жиһаз «{filter}» сүзгісіне кірмейді. «All furniture» таңдаңыз немесе сұранысты өзгертіңіз."},
    "style": {"en": "Your request asks for {asked} style, but the planner style is {room}. Choose All styles or change the request.",
              "ru": "В запросе стиль {asked}, а в планировщике — {room}. Выберите «All styles» или измените запрос.",
              "kk": "Сұраныста {asked} стилі, ал жоспарлағышта {room}. «All styles» таңдаңыз немесе сұранысты өзгертіңіз."},
}

REASONS = {
    "en": {"individual": "Fits this room alongside the pieces already placed.",
           "set": "Placed together with the other suggested pieces, with no overlaps.",
           "budget": "Within the remaining budget.", "category": "Matches the requested furniture type.",
           "color": "Color", "material": "Material", "style": "Style", "named": "from the listing title",
           "unconfirmed": "Not confirmed by the listing", "labels": {},
           "hint": "Its colour or material suits the {style} style. The listing does not name a style."},
    "ru": {"individual": "Помещается в комнате вместе с уже расставленной мебелью.",
           "set": "Размещается вместе с остальными предложенными предметами без пересечений.",
           "budget": "В пределах оставшегося бюджета.", "category": "Соответствует запрошенному типу мебели.",
           "color": "Цвет", "material": "Материал", "style": "Стиль", "named": "из названия товара",
           "unconfirmed": "Не подтверждено продавцом",
           "hint": "Цвет или материал подходит к стилю: {style}. Продавец стиль не указал.",
           "labels": {"color": "цвет", "material": "материал", "style": "стиль"}},
    "kk": {"individual": "Бөлмеге қазіргі жиһазбен бірге сыяды.",
           "set": "Ұсынылған басқа заттармен қиылыспай орналасады.",
           "budget": "Қалған бюджет шегінде.", "category": "Сұралған жиһаз түріне сәйкес.",
           "color": "Түс", "material": "Материал", "style": "Стиль", "named": "тауар атауынан",
           "unconfirmed": "Сатушы растамаған",
           "hint": "Түсі не материалы мына стильге келеді: {style}. Сатушы стильді көрсетпеген.",
           "labels": {"color": "түс", "material": "материал", "style": "стиль"}},
}

HALL = Room(width=50, length=50, height=50)  # the catalogue search knows no room, so every size fits
EITHER = {"chair": ("armchair", "office_chair"), "table": ("coffee_table", "desk")}


def reference(doc: Document, snippet=False) -> Reference:
    kind = doc.metadata.get("kind") if doc.collection != "catalog" else None
    return Reference(source=doc.source, collection=doc.collection, source_id=doc.source_id,
                     kind=kind if isinstance(kind, str) else None, snippet=doc.text[:200] if snippet else None)


def budget_limit(request: Request, intent: Intent, left: int) -> tuple[int, int, str | None]:
    """An amount in the request caps this purchase; the planner budget caps the whole room.

    Returns (cap, remaining, note): the spending cap for this request, what new pieces may
    cost in total (never more than the planner budget minus furniture already placed), and
    a note when the request asks for more than the planner allows.
    """
    asked = price(request.query) or intent.budget_kzt
    if not asked:
        return request.budget, left, None
    note = None
    if asked > left:
        note = (f"Your request mentions {asked:,} ₸, but {left:,} ₸ of the planner budget is left. "
                f"Using {left:,} ₸.").replace(",", " ")
    return asked, min(asked, left), note


def close(a: float, b: float) -> bool:
    return math.isclose(a, b, abs_tol=.01)


def size(values) -> str:
    return " × ".join(f"{v:g}" for v in values)


def names_missing(request: Request) -> bool:
    """The request names furniture the catalogue does not have, such as a rug."""
    return any(spot.missing for spot in read(request.query).spots)


def clarification(request: Request, intent: Intent) -> str | None:
    lang, room = intent.language, request.room
    asked = [d for d in (intent.width_m, intent.length_m) if d]
    planner = sorted([room.width, room.length])
    if (len(asked) == 2 and not all(map(close, sorted(asked), planner))) or (
            len(asked) == 1 and not any(close(asked[0], p) for p in planner)):
        return QUESTIONS["room"][lang].format(asked=size(asked), room=size([room.width, room.length]))
    if intent.height_m and not close(intent.height_m, room.height):
        return QUESTIONS["height"][lang].format(asked=f"{intent.height_m:g}", room=f"{room.height:g}")
    if not intent.needs:
        spots = [s for s in read(request.query).spots if s.wanted or s.missing]
        named = {s.kind for s in spots}
        return QUESTIONS["table" if "table" in named else "other" if named == {None} else "category"][lang]
    if sum(n.quantity for n in intent.needs) > LIMIT:
        return QUESTIONS["many"][lang]
    if request.category and any(n.category not in GROUPS[request.category] for n in intent.needs):
        return QUESTIONS["filter"][lang].format(filter=request.category)
    conflict = next((n.style for n in intent.needs if n.style and request.style and n.style != request.style), None)
    if conflict:
        return QUESTIONS["style"][lang].format(asked=conflict, room=request.style)
    return None


def retrieve(index: Index, request: Request, intent: Intent, k: int, response: Response) -> list[Document]:
    query = " ".join([request.query, *(n.category.replace("_", " ") for n in intent.needs)])
    knowledge = []
    for collection in ("design", "spatial", "dialogue"):
        hits = index.search(query, collection, k)
        knowledge.extend(doc for doc, _ in hits)
        if not hits:
            response.warnings.append(f"No {collection} knowledge is indexed. Results use catalogue data only.")
    response.references = [reference(doc, snippet=True) for doc in knowledge]
    return knowledge


def bundle(request: Request, pieces, knowledge, remaining: int, preferences=None):
    """Try alternate arrangements before substituting less relevant products."""
    if any(not options for _, options in pieces):
        return []
    cheapest = [min(c.product.price_kzt for c in options) for _, options in pieces]
    reserve = sum(cheapest)
    available = remaining
    preferred = []
    for (need, options), low in zip(pieces, cheapest):
        reserve -= low
        candidate = next((c for c in options[:TRIES] if c.product.price_kzt + reserve <= available), None)
        if candidate is None:
            return []
        preferred.append((need, candidate))
        available -= candidate.product.price_kzt
    layout = arrange(request.room, request.existing, [c.product for _, c in preferred], knowledge, preferences)
    if not layout.unplaced:
        # Preserve request order and distinct spots for repeated products.
        return [(need, c, layout.spots[c.product.id].pop(0)) for need, c in preferred]

    # A smaller alternative can still fit when the preferred set does not.
    reserve = sum(cheapest)
    selected, new = [], []
    for (need, options), low in zip(pieces, cheapest):
        reserve -= low
        for candidate in options[:TRIES]:
            if candidate.product.price_kzt + reserve > remaining:
                continue
            spot = place(request.room, candidate.product, request.existing + new, knowledge, preferences)
            if spot:
                selected.append((need, candidate, spot))
                new.append(as_placed(candidate.product, spot))
                remaining -= candidate.product.price_kzt
                break
        else:
            return []
    return selected


def individually(request: Request, ranked, knowledge, k: int, response: Response, preferences=None):
    selected, seen = [], set()
    for need, options in ranked:
        if need.category in seen:
            continue
        seen.add(need.category)
        added = 0
        for candidate in options[:TRIES]:
            spot = place(request.room, candidate.product, request.existing, knowledge, preferences)
            if spot:
                selected.append((need, candidate, spot))
                added += 1
            if added >= k or len(selected) >= LIMIT:
                break
        if not added:
            response.warnings.append(f"No {need.category.replace('_', ' ')} in the catalogue fits the room "
                                     "and the remaining budget.")
        if len(selected) >= LIMIT:
            break
    return selected


def verbalize(candidate: Candidate, codes: list[str], lang: str, as_set: bool) -> list[str]:
    """Fixed templates filled with verified values. No generated prose enters a fact."""
    words = REASONS[lang]
    out = []
    chosen = set(codes) | {"space", "budget"}
    for code in ("color", "material", "style", "category", "space", "budget"):
        if code not in chosen or code not in candidate.facts:
            continue
        if code == "space":
            out.append(words["set" if as_set else "individual"])
        elif code in ("budget", "category"):
            out.append(words[code])
        elif code in candidate.from_name:
            value = candidate.facts[code] if lang == "en" else RUSSIAN.get(candidate.facts[code], candidate.facts[code])
            out.append(f"{words[code]} · {value} ({words['named']})")
        else:
            out.append(f"{words[code]} · {candidate.facts[code]}")
    return out


def safe_advice(text: str | None) -> str | None:
    """Keep the RAG tip only if it cannot carry an unverified number, price or link."""
    text = " ".join((text or "").split())
    if not text or len(text) > 240 or any(c.isdigit() for c in text) or re.search(
            r"https?:|www\.|₸|\btenge\b|тенге|теңге|kzt", text, re.I):
        return None
    return text


def explain(provider: Provider, request: Request, intent: Intent, knowledge, selected, response: Response):
    context = [dict(ref=f"{d.source}:{d.source_id}", kind=d.metadata.get("kind"), text=d.text[:320]) for d in knowledge]
    offers = [dict(category=c.product.category, facts=sorted(c.facts)) for _, c, _ in selected]
    # Fallback: every verified fact. Qwen only narrows this list; it cannot add to it.
    choices = [list(c.facts) for _, c, _ in selected]
    try:
        generated = provider.generate(EXPLAIN, dict(query=request.query, language=intent.language,
                                                    knowledge=context, offers=offers), Explanation)
        if len(generated.choices) != len(offers):
            raise Unavailable("Qwen returned explanations for the wrong number of offers.")
        narrowed = [[code for code in codes if code in c.facts] for codes, (_, c, _) in zip(generated.choices, selected)]
        choices = [kept or default for kept, default in zip(narrowed, choices)]
        response.advice = safe_advice(generated.advice)
    except Unavailable:
        response.warnings.append("Explanation unavailable. Showing the deterministic fit and budget checks.")
    words = REASONS[intent.language]
    as_set = response.status == "validated_set"
    for codes, (need, candidate, spot) in zip(choices, selected, strict=True):
        reasons = verbalize(candidate, codes, intent.language, as_set)
        if candidate.hint:
            style = candidate.hint if intent.language == "en" else RUSSIAN[candidate.hint]
            reasons.append(words["hint"].format(style=style))
        asked = {"color": need.colors, "material": need.materials, "style": None if candidate.hint else need.style or request.style}
        missing = [words["labels"].get(attr, attr) for attr, value in asked.items()
                   if value and attr not in candidate.facts]
        if missing:
            reasons.append(f"{words['unconfirmed']}: " + ", ".join(missing))
        response.results.append(Result(product=candidate.product, placement=spot, reasons=reasons,
                                       reference=reference(candidate.doc)))


def whole_room(request: Request, intent: Intent, source: str, designer: Designer | None) -> str | None:
    """The room to furnish when the request names a room and no piece, filter or position.

    Designs are made for one open floor, so a room divided by walls is not furnished as a whole.
    """
    if designer is None or source != STORE or intent.needs or request.category or intent.spatial or request.room.walls:
        return None
    return purpose(request, intent)


def browse(index: Index, source: Store, text: str, category: Category | None, max_price: int | None, limit: int) -> list[Product]:
    """The catalogue search, without the language model.

    The words decide the kind of furniture, the price, the look and what to leave out. The encoder decides
    the order, and everything when the words say nothing. Two pieces in one sentence take turns in the list.
    """
    said = read(text)
    cap = min(filter(None, (max_price, price(text), 10**12)))
    ask = Request.model_construct(query=text, room=HALL, style=None)
    spots = [s for s in said.spots if s.wanted and not s.beside]
    if not (spots or category) and any(s.missing for s in said.spots):
        return []  # a dining table: the nearest in meaning would be a sofa
    if category:
        # The filter wins. The look comes from the piece it filters for, else from everything said.
        named = [s for s in spots if category in EITHER.get(s.kind, (s.kind,))] or spots
        wishes = [((category,), [s.look for s in named] or [said.loose])]
    else:
        wishes = [(EITHER.get(s.kind, (s.kind,)), [s.look]) for s in spots] or [((None,), [said.loose])]
    lists = []
    for kinds, looks in wishes:
        look = {name: [v for part in looks for v in part[name]] for name in looks[0]}
        # Without a wish for the look the nearest ones are enough. Otherwise the right one can be far down.
        depth = limit if not any(look.values()) and not said.avoid else 400 if kinds == (None,) else 10_000
        needs = [Need.model_construct(category=kind, colors=look["colors"], materials=look["materials"], style=next(iter(look["style"]), None)) for kind in kinds]
        found = [c for need in needs for c in rank(index, source, ask, need, cap, depth, said.avoid, keep=limit)]
        lists.append([c.product for c in sorted(found, key=lambda c: -c.score)])
    turns = [p for row in zip_longest(*lists) for p in row if p]
    return list({p.id: p for p in turns}.values())[:limit]


def recommend(request: Request, index: Index, provider: Provider, cfg: Settings,
              designer: Designer | None = None) -> Response:
    count = index.counts().get(cfg.source, 0)
    if not count:
        raise Unavailable(f"No {cfg.source} catalogue is indexed. Import an authorized snapshot first.")
    intent = extract(provider, request)
    if designer is not None and cfg.source == STORE and not request.category:
        intent = as_said(request, intent)
    left = max(0, request.budget - sum(i.price_kzt for i in request.existing))
    budget, remaining, note = budget_limit(request, intent, left)
    response = Response(source=cfg.source, intent=intent, budget_kzt=budget, remaining_kzt=remaining,
                        status="clarify")
    if note:
        response.warnings.append(note)
    response.question = clarification(request, intent)
    room = whole_room(request, intent, cfg.source, designer)
    if room and response.question in [QUESTIONS[k][intent.language] for k in ("category", "table", "other")] and remaining:
        try:
            selected = furnish(request, room, index, designer, remaining, count, intent.avoid)
        except Unavailable as exc:
            response.warnings.append(str(exc))
            return response
        response.question = None
        if not selected:
            response.status = "empty"
            response.warnings.append("No complete set fits this room and budget. "
                                     "Raise the budget or name the pieces you need.")
            return response
        response.status = "validated_set"
        if intent.constraints or intent.existing_furniture:
            response.warnings.append(UNCHECKED)
        if names_missing(request):
            response.warnings.append(MISSING)
        explain(provider, request, intent, retrieve(index, request, intent, cfg.top_k, response), selected, response)
        if any(c.product.available is None for _, c, _ in selected):
            response.warnings.append(UNLISTED)
        return response
    if response.question:
        return response
    if problems(request.room, [], request.existing):
        response.warnings.append("Some pieces in the room overlap or block an opening. "
                                 "Suggestions avoid them, but fix the room before buying.")
    preferences = None
    if intent.spatial:
        categories = sorted({n.category for n in intent.needs} | {p.category for p in request.existing})
        try:
            found = provider.generate(INTERPRET, dict(request=request.query, categories=categories), Preferences)
            preferences = found.applicable({n.category for n in intent.needs}, set(categories), request.room)
            response.warnings.append("Placement preferences are approximate. Check the proposed positions.")
        except Unavailable:
            response.warnings.append("Could not interpret the placement preferences. Using standard placement.")
    if intent.constraints or intent.existing_furniture:
        response.warnings.append(UNCHECKED)
    if names_missing(request):
        response.warnings.append(MISSING)
    knowledge = retrieve(index, request, intent, cfg.top_k, response)
    if not remaining:
        response.status = "empty"
        response.warnings.append("No budget remains. Raise the budget or remove a piece.")
        return response
    ranked = [(need, rank(index, cfg.source, request, need, remaining, count, intent.avoid))
              for need in sorted(intent.needs, key=lambda n: order(n.category))]
    pieces = [(need, options) for need, options in ranked for _ in range(need.quantity)]
    selected = bundle(request, pieces, knowledge, remaining, preferences) if len(pieces) > 1 else []
    if selected:
        response.status = "validated_set"
    else:
        if len(pieces) > 1:
            response.warnings.append("No complete set fits together within the budget. "
                                     "These are alternatives that each fit on their own.")
        selected = individually(request, ranked, knowledge, cfg.top_k, response, preferences)
        response.status = "individual" if selected else "empty"
    if selected:
        explain(provider, request, intent, knowledge, selected, response)
        if any(c.product.available is None for _, c, _ in selected):
            response.warnings.append(UNLISTED)
    return response
