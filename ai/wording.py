"""What the words of a request say by themselves, in English, Russian and Kazakh.

A small language model understands sentences but loses details: it forgets "из дуба", gives a colour
to the wrong piece and turns "not white" into a wish for white. Furniture names, colours, materials
and styles are therefore also read here, by their place in the sentence, and settle() puts the two
readings together. The model decides which pieces are wanted. The words decide what they look like.
"""
import re
from dataclasses import dataclass, field

from .lexicon import COLORS, MATERIALS, STYLES, clean, find, places
from .schemas import Need

# Specific names come first and are cut out, so that a "coffee table" is not also a table.
# None: furniture aula does not have. It must not turn into something similar.
NAMES: list[tuple[str | None, str]] = [
    ("office_chair", r"(office|computer|desk|gaming|work) chairs?|(офисн|компьютерн|рабоч|игров|геймерск)\w+ (кресл|кресел|стул)\w*"
                     r"|(кресл|стул)\w* для (работы|офиса|компьютера)|(кеңсе|компьютер|жұмыс) (кресло|орынды)\w*"),
    (None, r"(din+ing|kitchen|bar|patio|garden)( room)? (tables?|chairs?|stools?|sets?|cabinets?|islands?)|bar ?stools?|stools?|ottomans?|bench(es)?"
           r"|(area )?rugs?|carpets?|((desk|table|floor|bedside|night|reading|ceiling) )?lamps?|chandeliers?|curtains?|(?<!with )(?<!with a )mirrors?"
           r"|dressers?|chests? of drawers|sideboards?|(обеденн|кухонн|барн|садов)\w+ (стол|стул|гарнитур|остров)\w*"
           r"|стул|стуль\w*|стула|табурет\w*|пуф\w*|ков[её]р|ковр\w+|люстр\w+|торшер\w*|светильник\w*|((настольн|напольн)\w+ )?ламп\w*|штор\w*"
           r"|(?<!с )зеркал\w+|комод\w*|скамь\w+|скамейк\w+|банкетк\w+|(ас|асхана) (үстел|орынды)\w*|кілем\w*|перде\w*|шам\w*|люстра\w*"),
    ("coffee_table", r"(coffee|cocktail|tea) tables?|(журнальн|кофейн|чайн)\w+ стол\w*|(журнал|кофе|шай) үстел\w*"),
    ("nightstand", r"night ?stands?|bedside (tables?|cabinets?)|(прикроватн|ночн)\w+ (тумб|стол)\w*|тумб\w* у кровати|тумбочк\w+"
                   r"|(кереует|төсек) жанындағы \w+|түнгі тумба\w*"),
    ("tv_stand", r"(tv|television|media) (stands?|units?|consoles?|cabinets?|tables?)|stands? for (?:(?:the|my|a|our) )?(?:tv|television)"
                 r"|(тв|tv).?(тумб|стенд)\w*|тумб\w+ (под|для) (тв|телевизор)\w*"
                 r"|(теледидар|тв) (тумба|тұғыр|үстел)\w*"),
    ("bookshelf", r"book ?(shel\w+|cases?)|shel(f|ves|ving)( units?)?|стеллаж\w*|книжн\w+ (шкаф|полк)\w*|полк[аиу]|(кітап) (сөре|шкаф)\w*"),
    ("desk", r"((writing|computer|work|study) )?desks?|(письменн|компьютерн|рабоч)\w+ стол\w*|(жазу|компьютер|жұмыс) үстел\w*"),
    ("wardrobe", r"wardrobes?|closets?|шкаф\w*|гардероб\w*"),
    ("armchair", r"armchairs?|(arm|easy|lounge|accent|sofa|couch|wing) ?chairs?|recliners?|кресл\w+"),
    ("sofa", r"(sofa|couch)[ -]beds?|sofas?|couch(es)?|settees?|loveseats?|sectionals?|диван\w*([ -]кроват\w+)?|соф[аыуео]\w?|тахт\w+|кушетк\w+"),
    ("bed", r"beds?|кроват\w+|кереует\w*|төсек\w*"),
    # Which one is meant is for the model to say.
    ("chair", r"chairs?"),
    ("table", r"tables?|стол|стола|столы|үстел\w*"),
]
NAMES = [(kind, re.compile(rf"(?<![\w-])(?:{pattern})(?!\w)")) for kind, pattern in NAMES]
FAMILY = {"chair": "chair", "armchair": "chair", "office_chair": "chair", "table": "table", "coffee_table": "table", "desk": "table",
          "nightstand": "storage", "tv_stand": "storage", "bookshelf": "storage", "wardrobe": "storage"}
# The piece is already in the room, or only says where another one goes or what it should suit.
MONEY = r"(?!\s+(?:(?:a|about|around|only|up to|около|всего|только)\s+)?(?:budget|бюджет|\d))"
OWNED = re.compile(rf"\balready\b|\b(?:i|we) have\b{MONEY}|\b(?:i|we)'ve got\b{MONEY}|уже (есть|стоит|купил\w*|име\w+)|у (меня|нас) (есть|стоит)\b{MONEY}"
                   r"|покупать не надо|не нуж\w+|\bбар\b\s*$|бұрыннан|керек емес|don't need|no need")
# A new thought starts here: "I have a bed but need a desk".
TURN = re.compile(r"[,.;?!]|\b(?:(?<!don't )(?<!no )need|want|looking|find|buy|get|for|but|so|хочу|хотим|хочется|ищу|ищем|купить|(?<!не )нуж\w+|но|а|бірақ)\b")
BESIDE = re.compile(r"\b(match|matches|matching|with|beside|near|by|opposite|facing|against|behind|under|between|than|next to|to|put|place|keep|store|hang|hold"
                    r"|к|рядом с|возле|около|напротив|перед|под|за|между|над|для|поставить|ставить|положить|класть|хранить|повесить)\s+(?:(?:my|our|the|a|an|your|моему|моей|моим|нашему|нашей)\s+)?(?:\w+\s+)?$")
NO = re.compile(r"\b(?:not|no|nothing|without|except|avoid|never|than|(?:any\w*|every\w*|all|colou?rs?) but|(?:don't|dont|do not) (?:want|like|need)"
                r"|не|без|кроме|нет|ни|ничего|никак\w+|не (?:хочу|хотим|люблю|любим|надо|нуж\w+))\s+(?:(?:in|a|an|any|the|в|из)\s+)?$")
NO_AFTER = re.compile(r"^\s*(?:(?:немесе|және)\s+\w+\s+)?(?:түсті\s+|түс\s+)?(емес|болмасын|қажет емес)\b")
OR = re.compile(r"\s*(?:or|nor|and|и|или|ни|немесе|және)\s*")  # "not white or black": both are unwanted
BREAK = re.compile(r"[,;.?!]|\b(and|plus|or|with|и|или|плюс|және|мен)\b")
MANY = {"two": 2, "pair": 2, "couple": 2, "three": 3, "four": 4, "два": 2, "две": 2, "пару": 2, "пара": 2, "три": 3, "четыре": 4, "екі": 2, "үш": 3, "төрт": 4,
        "2": 2, "3": 3, "4": 4}
LOOKS = (("colors", COLORS), ("materials", MATERIALS), ("style", STYLES))
AMOUNT = r"(\d{1,3}(?:[ ,]\d{3})+|\d+(?:[.,]\d{1,2})?)\s*(тыс(?:\.|яч\w*)?|thousand|k|мың|млн\.?|миллион\w*|million)?"
PRICES = (re.compile(rf"(?<![\d.,]){AMOUNT}\s*(?:₸|тенге|теңге|тг\b|tenge\b|kzt\b)"),
          # "до 300 000" without the currency, but not "up to 200 cm" or "budget 3 x 4 m"
          re.compile(rf"\b(?:до|under|below|up to|at most|max\w*|не дороже|не больше|дешевле|в пределах|бюджет\w*|budget)(?: is| of|:)?\s*{AMOUNT}(?![\w.,]|\s*(?:см|cm|мм|mm|м|m|метр\w*|met\w+|%|[x×х*])(?!\w))"))


@dataclass
class Spot:
    """A piece named in the text."""
    kind: str | None  # a Category, "chair" or "table" when only that is said, None for furniture aula does not have
    start: int
    end: int
    owned: bool = False  # there already, or named only to say no to it
    beside: str | None = None  # the word that only places or matches another piece by this one, such as "under"
    quantity: int = 1
    look: dict[str, list[str]] = field(default_factory=lambda: {name: [] for name, _ in LOOKS})

    @property
    def wanted(self) -> bool:
        return self.kind is not None and not self.owned

    @property
    def missing(self) -> bool:
        """Asked for, but aula has no such furniture. "A sofa to match my rug" and "a place to put a lamp" ask for neither."""
        return self.kind is None and not self.owned and self.beside in (None, "with")


@dataclass
class Reading:
    spots: list[Spot]
    loose: dict[str, list[str]]  # said about no piece in particular, as in "make it green"
    avoid: list[str]


def price(text: str | None) -> int | None:
    """The highest price the text names, in tenge."""
    for pattern in PRICES:
        if m := pattern.search(clean(text)):
            grouped = re.fullmatch(r"\d{1,3}(?:[ ,]\d{3})+", m[1])
            number, unit = float(re.sub(r"[ ,]", "", m[1]) if grouped else m[1].replace(",", ".")), (m[2] or " ")[0:2]
            amount = round(number * (1_000_000 if unit in ("мл", "ми", "mi") else 1000 if unit.strip() else 1))
            return amount if amount >= 1000 else None
    return None


def read(text: str | None) -> Reading:
    said = clean(text)
    turns = [(m.start(), m.end()) for m in TURN.finditer(said)]
    rest, spots = said, []
    for kind, pattern in NAMES:
        for m in pattern.finditer(rest):
            left = max((end for _, end in turns if end <= m.start()), default=0)
            right = min((start for start, _ in turns if start >= m.end()), default=len(said))
            before = said[left:m.start()]
            count = next((MANY[w] for w in reversed(before.split()[-3:]) if w in MANY), 1)
            beside = BESIDE.search(before)
            owned = OWNED.search(said[left:right]) or NO.search(before) or NO_AFTER.search(said[m.end():])
            spots.append(Spot(kind, m.start(), m.end(), bool(owned), beside and beside[1], count))
        rest = pattern.sub(lambda m: "·" * len(m[0]), rest)
    rest = re.sub(r"\bglass of\b", "·" * 8, rest)  # water, not a material
    spots.sort(key=lambda s: s.start)
    loose, avoid, last = {name: [] for name, _ in LOOKS}, [], None
    for start, end, name, key in sorted((start, end, name, key) for name, table in LOOKS for key, start, end in places(table, rest)):
        if NO.search(said[:start]) or NO_AFTER.search(said[end:]) or last and OR.fullmatch(said[last:start]):
            avoid.append(key)
            last = end
            continue
        after = next((s for s in spots if s.start >= end), None)
        ahead = next((s for s in reversed(spots) if s.end <= start), None)
        if after and BREAK.search(said[end:after.start]):
            after = None  # said about something before it
        near = after or ahead
        values = near.look[name] if near else loose[name]
        if key not in values:
            values.append(key)
    return Reading(spots, loose, list(dict.fromkeys(avoid)))


def settle(needs: list[Need], query: str, previous: str | None) -> tuple[list[Need], list[str]]:
    """The model's pieces with the look the words give them, and the colours, materials and styles to avoid."""
    now, then = read(query), read(previous)
    text = f" {clean(query)} {clean(previous)} "
    free = [s for s in now.spots if s.wanted] + [s for s in then.spots if s.wanted]
    others = any(s.missing for s in now.spots)
    out = []
    for need in needs:
        kin = [s for s in free if s.kind == need.category or FAMILY.get(s.kind) and FAMILY[s.kind] == FAMILY.get(need.category)
               and not any(n.category == s.kind for n in needs)]
        spot = next((s for s in kin if s.kind == need.category), next(iter(kin), None))
        if spot is None and all(s.kind != need.category for s in now.spots + then.spots):
            # Nobody named this piece, but another one was left out: "кереует жанындағы тумба" is a nightstand, not a bed.
            spot = next((s for s in free if not s.beside and s.kind not in ("chair", "table") and all(n.category != s.kind for n in needs)), None)
        if spot:
            free.remove(spot)
        else:  # the words say it is there already, the model says it is wanted: the model decides
            spot = next((s for s in now.spots if s.kind == need.category and s.owned), None)
        if spot:
            if spot.kind not in ("chair", "table"):  # the model took "кеңсе креслосы" for an armchair
                need = need.model_copy(update={"category": spot.kind})
        elif others:
            continue  # the model took a dining table for a desk
        out.append((need, spot))
    if not needs:
        # "Do you have good beds?" is a request too. For a plain "table" the planner asks which one.
        for s in now.spots:
            kind = "armchair" if s.kind == "chair" else s.kind
            if s.wanted and not s.beside and kind != "table" and all(n.category != kind for n, _ in out):
                out.append((Need(category=kind, quantity=s.quantity, colors=[], materials=[], style=None), s))
        out = out[:6]  # as many as a request may hold
    wished = {v for look in (now.loose, *(s.look for s in now.spots)) for values in look.values() for v in values}
    avoid = list(dict.fromkeys(now.avoid + [v for v in then.avoid if v not in wished]))  # "white is fine after all"
    return [dress(need, spot, len(out) == 1, now, then, avoid, text) for need, spot in out], avoid


def dress(need: Need, spot: Spot | None, alone: bool, now: Reading, then: Reading, avoid: list[str], text: str) -> Need:
    """One piece with its colours, materials and style."""
    look = {}
    for name, table in LOOKS:
        told = getattr(need, name)
        told = [told] if isinstance(told, str) else list(told or [])
        if alone:  # everything said is about this piece
            latest = [v for s in now.spots if s.wanted or s is spot for v in s.look[name]] + now.loose[name]
            earlier = [v for s in then.spots if s.wanted for v in s.look[name]] + then.loose[name]
        else:
            latest = (spot.look[name] if spot in now.spots else []) + now.loose[name]
            earlier = spot.look[name] if spot in then.spots else []
        known = {k for v in told for k in find(table, v)}
        # Words no list knows are the model's to judge, if the shopper wrote them. "leather" is not a colour.
        unknown = [v for v in told if not find(table, v) and f" {clean(v)} " in text and not any(find(t, v) for _, t in LOOKS)]
        chosen = latest or [v for v in earlier if v in known]
        if spot is None and not alone:
            chosen = [v for v in dict.fromkeys(k for t in told for k in find(table, t)) if any(v in find(table, x) for x in text.split())]
        look[name] = [v for v in dict.fromkeys(chosen + unknown) if v not in avoid][:5]
    return need.model_copy(update={"colors": look["colors"], "materials": look["materials"], "style": next(iter(look["style"]), None)})
