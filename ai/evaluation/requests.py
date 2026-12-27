"""Test requests with a known right answer.

simmc    What shoppers wrote in SIMMC 1.0 and what its annotators marked: the kind of furniture,
         colour, material and style (Moon et al., 2020, human wizard-of-oz dialogues).
simmc2   The same from SIMMC 2.0 (Kottur et al., 2021, simulated dialogues reworded by people).
composed English, Russian and Kazakh requests put together from an answer drawn at random, so
         the answer is right by construction.
indirect Sentences that describe a need without naming the furniture ("nowhere to put my books"),
         with the answer they were written for. Word rules cannot know these.

An AI assistant wrote the patterns of "composed" and the sentences of "indirect". They are neither
messages of real users nor human labels. Only the two SIMMC sets were labelled by people.

Every set has a dev and a test half. Prompts and rules may be changed after looking at dev only.
SIMMC is split by dialogue. The composed test half uses sentences that dev never shows.
"""
import ast
import json
import random
import re
import zlib
from dataclasses import dataclass, field
from pathlib import Path

from ..lexicon import COLORS, MATERIALS, STYLES, find


@dataclass(frozen=True)
class Want:
    """One piece somebody asked for. kinds: every category that would be a right reading."""
    kinds: tuple[str, ...]
    quantity: int = 1
    colors: tuple[str, ...] = ()
    materials: tuple[str, ...] = ()
    style: str | None = None


@dataclass(frozen=True)
class Case:
    id: str
    text: str
    wants: tuple[Want, ...]
    budget: int | None = None
    size: tuple[float, float] | None = None
    traits: tuple[str, ...] = field(default=())
    # What the source does not say, so that it is not counted: "quantity", "limits".
    unknown: tuple[str, ...] = field(default=())


def half(key: str) -> str:
    """A stable third for dev, the rest for test."""
    return "dev" if zlib.crc32(key.encode()) % 3 == 0 else "test"


# ---------- SIMMC ----------

LABELS = {"colors": (("O.color",), COLORS), "materials": (("O.material", "O.upholstery"), MATERIALS), "style": (("O.decorStyle",), STYLES)}
SEATS, TABLES = ("armchair", "office_chair"), ("coffee_table", "desk", "nightstand")
CLASSES = {"SOFA": ("sofa",), "BOOKCASE": ("bookshelf",), "CHAIR": SEATS, "TABLE": TABLES,
           "OTTOMAN": (), "RUG": (), "LAMP": (), "ISLAND": ()}
NAMED = {"SOFA": r"sofas?|couch(es)?|loveseats?|sectionals?", "BOOKCASE": r"book ?(case|shel)\w*|shel(f|ves|ving)",
         "CHAIR": r"\w*chairs?|recliners?", "TABLE": r"tables?|desks?|nightstands?", "OTTOMAN": r"ottomans?", "RUG": r"rugs?",
         "LAMP": r"lamps?", "ISLAND": r"islands?"}
# Tables and chairs that aula does not sell: the right answer is no piece.
OTHER_KIND = re.compile(r"\b(din+ing|kitchen|bar|patio)( room)? (tables?|chairs?)|stools?\b|\bbench", re.I)
# Something between two of our kinds. Either reading could be right, so these requests are left out.
UNCLEAR = re.compile(r"\b(end|side|console|sofa|entry\w*|hall\w*|accent|occasional) tables?|\bfutons?\b", re.I)
TYPES = {"Sofa": ("sofa",), "Bed": ("bed",), "CoffeeTable": ("coffee_table",), "Shelves": ("bookshelf",), "CouchChair": ("armchair",),
         "Chair": SEATS, "Table": TABLES, "AreaRug": (), "Lamp": ()}


def simmc(path: Path) -> list[Case]:
    out = []
    for dialogue in json.loads(path.read_text(encoding="utf8"))["dialogue_data"]:
        for turn in dialogue["dialogue"]:
            acts = ast.literal_eval(turn["transcript_annotated"])
            asked = {a["intent"].split(":")[3].split(".")[0] for a in acts if a["intent"].startswith("DA:REQUEST:GET:")}
            text = " ".join(turn["transcript"].split())
            # One kind per request, named in this very message. "Show me more" needs the dialogue before it.
            if len(asked) != 1 or not (kind := asked.pop()) in CLASSES or not re.search(rf"\b({NAMED[kind]})\b", text, re.I):
                continue
            slots = [(s["id"], s["text"]) for a in acts for s in a["slots"]]
            if any(not find(table, said) for key, said in slots for keys, table in LABELS.values() if key in keys):
                continue  # a look no field can hold, such as "farmhouse"; about 3% of the labels
            if any(key == "NEG" for key, _ in slots) or UNCLEAR.search(text):
                continue
            kinds = () if kind in ("CHAIR", "TABLE") and OTHER_KIND.search(text) else CLASSES[kind]
            wanted = {name: tuple(k for key, said in slots if key in keys for k in find(table, said))
                      for name, (keys, table) in LABELS.items()}
            want = (Want(kinds, 1, wanted["colors"], wanted["materials"], next(iter(wanted["style"]), None)),) if kinds else ()
            key = f"simmc:{dialogue['dialogue_idx']}"
            out.append(Case(f"{key}:{turn['turn_idx']}", text, want, traits=("simmc", "en"), unknown=("quantity", "limits")))
    return out


def simmc2(path: Path) -> list[Case]:
    out = []
    for dialogue in json.loads(path.read_text(encoding="utf8"))["dialogue_data"]:
        if dialogue["domain"] != "furniture":
            continue
        for turn in dialogue["dialogue"]:
            said = turn["transcript_annotated"]
            slots = said["act_attributes"]["slot_values"]
            if said["act"] != "REQUEST:GET" or slots.get("type") not in TYPES:
                continue
            text = " ".join(turn["transcript"].split())
            if UNCLEAR.search(text):
                continue
            kinds = () if OTHER_KIND.search(text) else TYPES[slots["type"]]
            # The label knows the piece in the picture. The words may only say "chairs" or "tables".
            if kinds == ("armchair",) and not re.search(r"couch|sofa|arm|accent|easy|lounge", text, re.I):
                kinds = SEATS
            if kinds == ("coffee_table",) and not re.search(r"coffee", text, re.I):
                kinds = TABLES
            # "wooden" is marked as a colour or as a material, depending on the turn.
            marks = " ".join(str(slots.get(k, "")) for k in ("color", "materials"))
            want = (Want(kinds, 1, tuple(find(COLORS, marks)), tuple(find(MATERIALS, marks))),) if kinds else ()
            out.append(Case(f"simmc2:{dialogue['dialogue_idx']}:{turn['turn_idx']}", text, want, traits=("simmc2", "en"),
                            unknown=("quantity", "limits")))
    return out


def seen_by_index(path: Path) -> set[str]:
    """SIMMC turns kept in the search index as examples; they never count as test requests."""
    import sqlite3
    with sqlite3.connect(path) as db:
        return {text for (text,) in db.execute("SELECT json_extract(metadata,'$.user') FROM docs WHERE collection='dialogue'")}


# ---------- composed ----------
# In every list below, the words before the bar are used in dev and test, those after it in test only.

def words(text: str) -> tuple[list[str], list[str]]:
    dev, _, more = text.partition("|")
    first, extra = ([w.strip() for w in part.split(";") if w.strip()] for part in (dev, more))
    return first, first + extra


# Russian nouns: accusative, gender, genitive is not needed. Kazakh nouns do not change here.
NOUNS = {
    "en": {"sofa": "sofa; couch | three-seat sofa", "armchair": "armchair | easy chair", "coffee_table": "coffee table | cocktail table",
           "desk": "desk; writing desk | computer desk", "bookshelf": "bookshelf; bookcase | shelving unit", "bed": "bed; double bed | king-size bed",
           "tv_stand": "TV stand | TV unit; media console", "wardrobe": "wardrobe | clothes closet", "office_chair": "office chair | computer chair; desk chair",
           "nightstand": "nightstand | bedside table"},
    "ru": {"sofa": "диван:m; угловой диван:m | диван-кровать:m; софу:f", "armchair": "кресло:n | мягкое кресло:n",
           "coffee_table": "журнальный столик:m | кофейный столик:m", "desk": "письменный стол:m; компьютерный стол:m | рабочий стол:m",
           "bookshelf": "стеллаж:m; книжный шкаф:m | книжную полку:f", "bed": "кровать:f; двуспальную кровать:f | односпальную кровать:f",
           "tv_stand": "тумбу под телевизор:f | ТВ-тумбу:f; тумбу под ТВ:f", "wardrobe": "шкаф:m; шкаф-купе:m | гардероб:m; платяной шкаф:m",
           "office_chair": "офисное кресло:n; компьютерное кресло:n | кресло для работы за компьютером:n",
           "nightstand": "прикроватную тумбу:f | прикроватную тумбочку:f; тумбочку у кровати:f"},
    "kk": {"sofa": "диван | бұрыштық диван", "armchair": "кресло | жұмсақ кресло", "coffee_table": "журнал үстелі | кофе үстелі",
           "desk": "жазу үстелі | компьютер үстелі", "bookshelf": "кітап сөресі | кітап шкафы", "bed": "кереует; төсек | екі адамдық кереует",
           "tv_stand": "теледидар тумбасы | ТВ тумба", "wardrobe": "киім шкафы | шкаф-купе", "office_chair": "кеңсе креслосы | компьютер креслосы",
           "nightstand": "кереует жанындағы тумба | төсек жанындағы тумбочка"},
}
COLOR_WORDS = {
    "en": "grey=grey; white=white; beige=beige; black=black; green=green | gray=grey; blue=blue; brown=brown; dark green=green; terracotta=terracotta; pink=pink; cream=cream",
    # masculine, neuter, feminine accusative
    "ru": "серый/серое/серую=grey; белый/белое/белую=white; бежевый/бежевое/бежевую=beige; черный/черное/черную=black; зеленый/зеленое/зеленую=green"
          " | синий/синее/синюю=blue; коричневый/коричневое/коричневую=brown; тёмно-серый/тёмно-серое/тёмно-серую=grey; молочный/молочное/молочную=milky;"
          " терракотовый/терракотовое/терракотовую=terracotta; розовый/розовое/розовую=pink; оливковый/оливковое/оливковую=olive",
    "kk": "сұр=grey; ақ=white; қара=black; жасыл=green | көк=blue; қоңыр=brown; қызғылт=pink; ақшыл сұр=grey",
}
MATERIAL_WORDS = {  # said after the noun in English and Russian, before it in Kazakh
    "en": "in oak=oak; in velvet=velvet; made of wood=wood; in leather=leather | made of metal=metal; in faux leather=eco-leather; with rattan=rattan; in boucle=boucle",
    "ru": "из дуба=oak; из велюра=velour; из дерева=wood; из экокожи=eco-leather | из металла=metal; из натуральной кожи=leather; из ротанга=rattan; с обивкой из букле=boucle; из массива=wood",
    "kk": "ағаш=wood; былғары=leather | емен=oak; металл=metal; велюр=velour",
}
STYLE_WORDS = {
    "en": "in a Scandinavian style=scandinavian; in a modern style=modern; in loft style=loft | in a classic style=classic; in a minimalist style=minimalist; with a scandi look=scandinavian",
    "ru": "в скандинавском стиле=scandinavian; в современном стиле=modern; в стиле лофт=loft | в классическом стиле=classic; в стиле минимализм=minimalist; в духе сканди=scandinavian",
    "kk": "заманауи стильде=modern; лофт стилінде=loft | скандинавиялық стильде=scandinavian; классикалық стильде=classic; минимализм стилінде=minimalist",
}
LIMITS = {  # {n} 450 000, {k} 450, {m} 1.2
    "en": "under {n} tenge; my budget is {n} tenge; up to {n} KZT | no more than {k} thousand tenge; {n} ₸ at most; for {k}k tenge or less",
    "ru": "до {n} тенге; бюджет {n} ₸; не дороже {k} тысяч тенге | максимум {k} тыс. тенге; в пределах {n} тг; уложиться нужно в {k} тысяч тенге",
    "kk": "{n} теңгеге дейін; бюджет {n} теңге | {k} мың теңгеге дейін; {n} теңгеден аспасын",
}
MILLIONS = {"en": "up to {m} million tenge", "ru": "до {m} млн тенге", "kk": "{m} млн теңгеге дейін"}
SIZES = {
    "en": "the room is {w} by {l} metres | for a {w} x {l} m room", "ru": "комната {w} на {l} метра | в комнату {w}×{l} м", "kk": "бөлме {w} × {l} метр | бөлменің өлшемі {w} × {l} м",
}
FRAMES = {  # {it} the pieces, then the limits
    "en": "I'm looking for {it}; Can you find {it}?; I need {it} | We just moved and still need {it}; Could you suggest {it}?; {It}, please; Help me pick {it}; I'd love {it}",
    "ru": "Нужно купить {it}; Подбери {it}; Ищу {it} | Хочу {it}; Посоветуйте {it}; Помогите выбрать {it}; Мы переехали, осталось найти {it}; Присматриваю {it}",
    "kk": "Маған {it} керек; {It} іздеп жүрмін | {It} алғым келеді; {It} таңдауға көмектесіңізші; Бізге {it} қажет",
}
HAVE = {"en": "I already have {a} | {A} is already there", "ru": "{A} уже есть | {A} покупать не надо, уже стоит", "kk": "{A} бар | {A} бұрыннан бар"}
# Nominative, for pieces that are already in the room.
OWNED = {"en": {"sofa": "a sofa", "bed": "a bed", "desk": "a desk", "wardrobe": "a wardrobe", "coffee_table": "a coffee table"},
         "ru": {"sofa": "диван", "bed": "кровать", "desk": "письменный стол", "wardrobe": "шкаф", "coffee_table": "журнальный столик"},
         "kk": {"sofa": "диван", "bed": "кереует", "desk": "жазу үстелі", "wardrobe": "киім шкафы", "coffee_table": "журнал үстелі"}}
NOT = {"en": "but not {c} | anything but {c}", "ru": "только не {c} цвета | любого цвета, кроме {c}", "kk": "бірақ {c} емес | тек {c} болмасын"}
NOT_COLORS = {"en": "black; white | red; brown", "ru": "чёрного; белого | красного; коричневого", "kk": "қара; ақ | қызыл; қоңыр"}
OUTSIDE = {  # not in the catalogue: nothing to look for
    "en": "a rug; a dining table; a chandelier | a fridge; a floor lamp; kitchen cabinets; curtains",
    "ru": "ковёр; обеденный стол; люстру | холодильник; торшер; кухонный гарнитур; шторы",
    "kk": "кілем; ас үстелі | тоңазытқыш; перде; люстра",
}
AND = {"en": " and ", "ru": " и ", "kk": " және "}
KINDS = list(NOUNS["en"])
COUNT = {"en": ("two", "three"), "ru": ("два", "две"), "kk": ("екі", "үш")}
PLURAL_EN = {"armchair": "armchairs", "nightstand": "nightstands", "office_chair": "office chairs", "bookshelf": "bookshelves"}
PAIR_RU = {"armchair": "два кресла", "nightstand": "две прикроватные тумбы", "office_chair": "два офисных кресла", "bookshelf": "два стеллажа"}


class Composer:
    def __init__(self, lang: str, split: str, seed: int):
        self.lang, self.test, self.rng = lang, split == "test", random.Random(f"{lang}-{split}-{seed}")

    def pick(self, text: str) -> str:
        """One wording. Test prefers the wordings that dev never shows."""
        first, every = words(text)
        fresh = every[len(first):]
        return self.rng.choice(fresh if self.test and fresh and self.rng.random() < .7 else every if self.test else first)

    def pair(self, text: str) -> tuple[str, str]:
        said, _, key = self.pick(text).partition("=")
        return said, key

    def piece(self, kind: str, *, color=False, material=False, style=False) -> tuple[str, Want]:
        lang, noun = self.lang, self.pick(NOUNS[self.lang][kind])
        noun, _, gender = noun.partition(":")
        colors, materials, look, before, after = (), (), None, "", ""
        if color:
            said, key = self.pair(COLOR_WORDS[lang])
            before, colors = (said.split("/")["mnf".index(gender)] if lang == "ru" else said) + " ", (key,)
        if material:
            said, key = self.pair(MATERIAL_WORDS[lang])
            materials = (key,)
            before, after = (said + " " + before, after) if lang == "kk" else (before, " " + said)
        if style:
            said, look = self.pair(STYLE_WORDS[lang])
            before, after = (said + " " + before, after) if lang == "kk" else (before, after + " " + said)
        text = before + noun + after
        if lang == "en":
            text = ("an " if text[0] in "aeiou" else "a ") + text
        return text, Want((kind,), 1, colors, materials, look)

    def money(self) -> tuple[str, int]:
        if self.rng.random() < .12:
            tenths = self.rng.randint(11, 24)
            shown = f"{tenths / 10:g}"
            return MILLIONS[self.lang].format(m=shown if self.lang == "en" else shown.replace(".", ",")), tenths * 100_000
        thousands = self.rng.choice(range(60, 900, 10))
        return self.pick(LIMITS[self.lang]).format(n=f"{thousands * 1000:,}".replace(",", "," if self.lang == "en" else " "), k=thousands), thousands * 1000

    def case(self, number: int) -> Case:
        rng, lang = self.rng, self.lang
        shape = ("plain", "color", "style", "material", "two", "many", "have", "not", "outside", "size")[number % 10]
        parts, wants, tail, lead, size = [], [], [], "", None
        kind = rng.choice(KINDS)
        if shape == "outside":
            parts.append(self.pick(OUTSIDE[lang]))
        elif shape == "many":
            kind = rng.choice(list(PLURAL_EN))
            parts.append({"en": f"two {PLURAL_EN[kind]}", "ru": PAIR_RU[kind], "kk": f"екі {words(NOUNS['kk'][kind])[0][0]}"}[lang])
            wants.append(Want((kind,), 2))
        elif shape == "two":
            other = rng.choice([k for k in KINDS if k != kind])
            for k, look in ((kind, dict(color=True)), (other, dict(material=rng.random() < .4))):
                text, want = self.piece(k, **look)
                parts.append(text)
                wants.append(want)
        else:
            text, want = self.piece(kind, color=shape == "color" or shape == "style" and rng.random() < .4,
                                    material=shape == "material", style=shape == "style")
            parts.append(text)
            wants.append(want)
        if shape == "have":
            owned = rng.choice([k for k in OWNED[lang] if k != kind])
            name = OWNED[lang][owned]
            lead = self.pick(HAVE[lang]).format(a=name, A=name[0].upper() + name[1:]) + ". "
        if shape == "not":
            tail.append(self.pick(NOT[lang]).format(c=self.pick(NOT_COLORS[lang])))
        budget = None
        if shape != "outside" and rng.random() < .75:
            said, budget = self.money()
            tail.append(said)
        if shape == "size":
            size = rng.randint(6, 12) / 2, rng.randint(6, 12) / 2
            show = [f"{v:g}" if lang == "en" else f"{v:g}".replace(".", ",") for v in size]
            tail.append(self.pick(SIZES[lang]).format(w=show[0], l=show[1]))
        it = AND[lang].join(parts)
        frame = self.pick(FRAMES[lang])
        text = frame.format(it=it, It=it[0].upper() + it[1:])
        mark = "?" if text.endswith("?") else "."
        text = lead + ", ".join([text.rstrip("?"), *tail]) + mark
        return Case(f"{lang}:{'test' if self.test else 'dev'}:{number}", text, tuple(wants), budget, size, traits=("composed", lang, shape))


def composed(split: str, each: int, seed: int = 7) -> list[Case]:
    return [case for lang in ("en", "ru", "kk") for case in map(Composer(lang, split, seed).case, range(each))]


# ---------- indirect ----------

INDIRECT = {
    "en": {
        "bed": "I need somewhere to sleep; We have been sleeping on the floor since we moved; My guests have nowhere to sleep",
        "bookshelf": "Something to keep my novels on; I have nowhere to put my books",
        "wardrobe": "Where can I hang my coats and dresses?; I need a place to store clothes",
        "desk": "I work from home and need a place for my laptop; My son has nowhere to do his homework",
        "tv_stand": "What can I put the television on?",
        "office_chair": "My back hurts after long hours at the computer, I need something better to sit on",
        "armchair": "A cosy seat for one person to read in",
        "nightstand": "Somewhere to leave a glass of water and my phone at night",
        "sofa": "Seating for three people in the living room; Something soft for the whole family to watch films on",
        "coffee_table": "A low surface for tea cups in the living room"},
    "ru": {
        "bed": "Мне не на чем спать; Нужно удобное спальное место для двоих",
        "bookshelf": "Куда сложить книги?; Книги лежат на полу, нужно их куда-то расставить",
        "wardrobe": "Негде хранить одежду; Нужно куда-то повесить пальто и рубашки",
        "desk": "Нужно место, где работать за ноутбуком; Ребёнку негде делать уроки",
        "tv_stand": "На что поставить телевизор?",
        "office_chair": "Болит спина от работы за компьютером, нужно сидеть удобнее",
        "armchair": "Уютное место, чтобы читать в одиночку",
        "nightstand": "Куда ночью класть телефон и очки?",
        "sofa": "Где усадить троих гостей в гостиной?; Хочу валяться всей семьёй перед телевизором",
        "coffee_table": "Некуда поставить чашки, когда пьём чай в гостиной"},
    "kk": {
        "bed": "Ұйықтайтын орын керек", "bookshelf": "Кітаптарымды қоятын жер жоқ", "wardrobe": "Киім сақтайтын жер керек",
        "desk": "Ноутбукпен жұмыс істейтін орын керек", "tv_stand": "Теледидарды неменің үстіне қоямын?",
        "sofa": "Қонақ бөлмеде үш адам отыратын жұмсақ орын керек"},
}
# Where a sentence leaves two of our kinds open, both are right.
OPEN = {"desk": ("desk", "office_chair"), "sofa": ("sofa", "armchair"), "armchair": ("armchair", "sofa"), "bed": ("bed", "sofa")}


def indirect(split: str) -> list[Case]:
    out = []
    for lang, kinds in INDIRECT.items():
        rows = [(kind, text.strip()) for kind, texts in kinds.items() for text in texts.split(";")]
        for n, (kind, text) in enumerate(rows):
            if (n % 3 == 0) == (split == "dev"):
                want = Want(OPEN.get(kind, (kind,)))
                out.append(Case(f"indirect:{lang}:{n}", text, (want,), traits=("indirect", lang), unknown=("quantity", "limits")))
    return out


def load(data: Path, split: str, each: int = 60) -> list[Case]:
    """each: how many per source and per language."""
    out = composed(split, each) + indirect(split)
    known = seen_by_index(data / "aula.sqlite")
    for reader, name in ((simmc, "simmc.json"), (simmc2, "simmc2-devtest.json")):
        if not (data / name).is_file():
            print(f"{name} is missing: skipped. See docs/ai-service.md for the source.")
            continue
        found = {c.text: c for c in reader(data / name)
                 if c.text not in known and half(c.id.rsplit(":", 1)[0]) == split}  # the same sentence once
        rows = sorted(found.values(), key=lambda c: c.id)
        random.Random(5).shuffle(rows)
        out += rows[:each]
    return out


if __name__ == "__main__":
    import sys
    for c in load(Path(".aula"), sys.argv[1], int(sys.argv[2])):
        print(c.id, "|", c.text, "|", *c.wants, c.budget or "", c.size or "")
