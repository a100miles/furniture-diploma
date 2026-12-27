"""Deterministic multilingual normalization (English, Russian, Kazakh).

Qwen proposes requirements; this module decides the language and maps colour,
material, style and category words to canonical English keys, so that "beige",
"бежевый", "бежевого" and "Бежевый" (the catalogue spelling) compare equal.
Unknown words stay unknown: nothing is guessed.

Pattern syntax: "stem*" matches a word made of the stem plus an ordinary
adjective, noun or English ending (so "сер*" matches "серый" but not the model
name "Серена", and "мех*" matches "меховой" but not "механизм"). A pattern
with a space matches that phrase anywhere. Anything else must equal a word.
Kazakh coverage is a small, experimental vocabulary.
"""
import re

# Letters used by Kazakh Cyrillic but not by Russian.
KAZAKH = set("әғқңөұүһі")
WORD = re.compile(r"[^\W\d_]+")
ENDING = re.compile(
    r"(?:ов|ев|ан|ян|анн|янн|енн|ическ|ист|ск|н)?"
    r"(?:ый|ий|ой|ая|яя|ое|ее|ые|ие|ого|его|ому|ему|ую|юю|ых|их|ым|им|ыми|ими"
    r"|а|я|о|и|ы|у|ю|е|ь|ью|ом|ем|ей|ах)?"
    r"|s|es|en|y|ish|ed|ic"
)


def detect_language(text: str) -> str:
    """Script-based detection. Qwen is never asked which language it reads."""
    lower = text.casefold()
    if any(ch in KAZAKH for ch in lower):
        return "kk"
    cyrillic = sum("а" <= ch <= "я" or ch == "ё" for ch in lower)
    latin = sum("a" <= ch <= "z" for ch in lower)
    return "ru" if cyrillic and cyrillic >= latin else "en"


def clean(value: str | None) -> str:
    return " ".join((value or "").casefold().replace("ё", "е").split())


# Order matters: specific phrases come before generic stems.
COLORS: dict[str, tuple[str, ...]] = {
    "light wood": ("light wood", "светлое дерево", "светлого дерева"),
    "dark wood": ("dark wood", "темное дерево", "темного дерева"),
    "light blue": ("light blue", "sky blue", "голуб*", "көгілдір"),
    "silver": ("silver*", "серебр*", "күміс"),
    "graphite": ("graphite", "графит*"),
    "beige": ("beige", "бежев*"),
    "grey": ("grey", "gray", "сер*", "сұр"),
    "green": ("green", "зелен*", "жасыл"),
    "white": ("white", "бел*", "ақ"),
    "brown": ("brown", "коричнев*", "қоңыр"),
    "orange": ("orange", "оранжев*"),
    "black": ("black", "черн*", "қара"),
    "blue": ("blue", "navy", "син*", "көк"),
    "milky": ("milky", "milk", "молочн*"),
    "cream": ("cream*", "кремов*"),
    "olive": ("olive", "оливков*"),
    "red": ("red", "красн*", "қызыл"),
    "terracotta": ("terracotta", "терракот*"),
    "yellow": ("yellow", "желт*", "сары"),
    "pink": ("pink", "розов*", "қызғылт"),
    "burgundy": ("burgundy", "бордов*"),
    "mint": ("mint", "мятн*"),
    "mustard": ("mustard", "горчичн*"),
    "purple": ("purple", "violet", "фиолет*", "күлгін"),
}

MATERIALS: dict[str, tuple[str, ...]] = {
    "eco-leather": ("eco-leather", "eco leather", "faux leather", "экокож*", "кожзам*",
                    "искусственная кожа", "искусственной кожи"),
    "faux fur": ("faux fur", "artificial fur", "искусственный мех", "мех*"),
    "boucle": ("boucle", "bouclé", "букле"),
    "velour": ("velour", "велюр*"),
    "corduroy": ("corduroy", "вельвет*"),
    "velvet": ("velvet", "бархат*", "барқыт"),
    "chenille": ("chenille", "шенил*", "шенилл*"),
    "matting": ("matting", "rogozhka", "рогожк*"),
    "leather": ("leather", "кож*", "былғары"),
    "fabric": ("fabric*", "textile*", "upholstery", "ткан*", "текстил*", "мата"),
    "oak": ("oak*", "дуб*", "емен"),
    "wood": ("wood*", "дерев*", "древес*", "массив*", "ағаш"),
    "metal": ("metal*", "steel", "металл*", "стал*", "темір"),
    "glass": ("glass", "стекл*", "шыны"),
    "chipboard": ("chipboard", "particleboard", "лдсп", "дсп"),
    "mdf": ("mdf", "мдф"),
    "plastic": ("plastic*", "пластик*", "пластмасс*"),
    "rattan": ("rattan", "ротанг*"),
}

STYLES: dict[str, tuple[str, ...]] = {
    "scandinavian": ("scandinavian", "scandi", "скандинав*", "сканди"),
    "minimalist": ("minimalist", "minimal", "minimalism", "минимализм*", "минималист*"),
    "classic": ("classic*", "классическ*", "классик*"),
    "loft": ("loft", "лофт*"),
    "modern": ("modern", "contemporary", "современ*", "модерн*", "заманауи"),
}

# Words in a listing title and the styles they suggest. Mebel.kz names no styles, so this is only an estimate.
# It is the table behind the planner's style filter (styleWords in core/internal/shop/shop.go); a test compares the two.
STYLE_HINTS: dict[str, tuple[str, ...]] = {
    "лофт": ("loft",), "черный": ("loft",), "экокожа": ("loft",), "темное дерево": ("loft", "classic"), "дуб": ("scandinavian",),
    "орех": ("scandinavian", "classic"), "дерево": ("scandinavian",), "древесный": ("scandinavian",),
    "натуральный": ("scandinavian",), "букле": ("scandinavian", "minimalist"), "рогожка": ("scandinavian",),
    "шенилл": ("modern",), "велюр": ("modern",), "вельвет": ("modern",), "белый": ("minimalist",),
    "молочный": ("minimalist", "scandinavian"), "светло-серый": ("minimalist",), "графитовый": ("minimalist", "modern"),
    "бордовый": ("classic",), "коричневый": ("classic",), "золотистый": ("classic",), "кремовый": ("classic",),
    "терракотовый": ("modern",), "оливковый": ("modern",), "латте": ("scandinavian",),
}


def hinted_styles(title: str) -> set[str]:
    """Styles the title suggests by a colour, a material or a finish. Empty when it says nothing."""
    text = title.lower()
    return {style for word, styles in STYLE_HINTS.items() if word in text for style in styles}


# Russian words added to catalogue queries so English requests reach Russian listings.
RUSSIAN = {
    "sofa": "диван", "armchair": "кресло", "coffee_table": "журнальный столик", "desk": "письменный стол",
    "bookshelf": "стеллаж книжный шкаф", "bed": "кровать", "tv_stand": "тумба под ТВ", "wardrobe": "шкаф",
    "office_chair": "офисное кресло", "nightstand": "прикроватная тумба",
    "beige": "бежевый", "grey": "серый", "green": "зеленый", "white": "белый", "brown": "коричневый",
    "orange": "оранжевый", "black": "черный", "blue": "синий", "light blue": "голубой", "milky": "молочный",
    "cream": "кремовый", "olive": "оливковый", "red": "красный", "terracotta": "терракотовый",
    "yellow": "желтый", "pink": "розовый", "graphite": "графитовый", "burgundy": "бордовый",
    "mint": "мятный", "mustard": "горчичный", "purple": "фиолетовый", "silver": "серебристый",
    "light wood": "светлое дерево", "dark wood": "темное дерево",
    "boucle": "букле", "velour": "велюр", "corduroy": "вельвет", "velvet": "бархат", "chenille": "шенилл",
    "matting": "рогожка", "faux fur": "искусственный мех", "eco-leather": "экокожа", "leather": "кожа",
    "fabric": "ткань", "oak": "дуб", "wood": "дерево", "metal": "металл", "glass": "стекло",
    "chipboard": "ЛДСП", "mdf": "МДФ", "plastic": "пластик", "rattan": "ротанг",
    "scandinavian": "скандинавский", "minimalist": "минимализм", "classic": "классический",
    "loft": "лофт", "modern": "современный",
}


def places(table: dict[str, tuple[str, ...]], value: str | None) -> list[tuple[str, int, int]]:
    """Every mention as (canonical key, start, end) in clean(value), in table order."""
    text, found, words = clean(value), [], None
    for key, patterns in table.items():
        for p in patterns:
            if (" " in p or "-" in p) and p in text:
                for m in re.finditer(rf"(?<![\w-]){re.escape(p)}(?![\w-])", text):
                    found.append((key, m.start(), m.end()))
                    # Cut it out, so that "светлое дерево" is not also "wood".
                    text, words = text[:m.start()] + "\0" * len(p) + text[m.end():], None
        if words is None:
            words = [(m[0], m.start(), m.end()) for m in WORD.finditer(text)]  # also splits "серо-бежевый"
        found += [(key, start, end) for word, start, end in words if any(_matches(p, word) for p in patterns)]
    return found


def _matches(pattern: str, word: str) -> bool:
    if pattern[-1] != "*":
        return word == pattern
    return word.startswith(pattern[:-1]) and ENDING.fullmatch(word, len(pattern) - 1) is not None


def find(table: dict[str, tuple[str, ...]], value: str | None) -> list[str]:
    """Every canonical key mentioned in value, in table order."""
    return list(dict.fromkeys(key for key, _, _ in places(table, value)))


def canonical(table: dict[str, tuple[str, ...]], value: str | None) -> str | None:
    """The first canonical key in value, or the cleaned literal when unknown."""
    keys = find(table, value)
    return keys[0] if keys else (clean(value) or None)


def russian(keys: list[str]) -> list[str]:
    return [RUSSIAN[k] for k in keys if k in RUSSIAN]
