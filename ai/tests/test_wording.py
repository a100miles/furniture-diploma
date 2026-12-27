"""What the words of a request say, and how they settle with the model's reading."""
import re
from pathlib import Path

import pytest

from ai.lexicon import COLORS, STYLE_HINTS, STYLES, hinted_styles, places
from ai.provider import extract
from ai.schemas import Need
from ai.wording import read, settle

from .conftest import MockProvider, extracted, need, request


def settled(query, *needs, previous=None):
    found, avoid = settle([Need(**n) for n in needs], query, previous)
    return [n.model_dump() for n in found], avoid


@pytest.mark.parametrize("query,first,second", [
    ("a grey sofa and a wooden coffee table", need("sofa", ["grey"]), need("coffee_table", (), ["wood"])),
    ("серый диван и журнальный столик из дуба", need("sofa", ["grey"]), need("coffee_table", (), ["oak"])),
    ("сұр диван және ағаш журнал үстелі", need("sofa", ["grey"]), need("coffee_table", (), ["wood"])),
])
def test_each_piece_gets_the_look_the_words_give_it(query, first, second):
    # The model spreads the first colour over both pieces and forgets the wood.
    assert settled(query, need("sofa", ["grey"]), need("coffee_table", ["grey"])) == ([first, second], [])


def test_a_forgotten_detail_is_restored_and_an_invented_one_dropped():
    assert settled("диван из велюра в скандинавском стиле", need("sofa", ["beige"]))[0] == \
        [need("sofa", (), ["velour"], "scandinavian")]


def test_a_word_no_list_knows_is_kept_when_the_shopper_wrote_it():
    assert settled("диван цвета хамелеон", need("sofa", ["хамелеон", "red"]))[0] == [need("sofa", ["хамелеон"])]


@pytest.mark.parametrize("query,avoid", [
    ("a couch, but not white", ["white"]), ("a sofa, not white or black", ["white", "black"]), ("anything but red", ["red"]),
    ("I don't want a leather sofa", ["leather"]), ("a living room, nothing black", ["black"]),
    ("диван, только не белого цвета", ["white"]), ("диван любого цвета, кроме белого и чёрного", ["white", "black"]),
    ("не хочу серый диван", ["grey"]), ("диван, бірақ ақ емес", ["white"]), ("ақ немесе қара болмасын", ["white", "black"]),
])
def test_what_to_avoid_is_not_a_wish(query, avoid):
    reading = read(query)
    assert reading.avoid == avoid
    assert not any(reading.loose.values()) and not any(v for s in reading.spots for v in s.look.values())
    assert settled(query, need("sofa", avoid[:1])) == ([need("sofa")], avoid)


@pytest.mark.parametrize("query", ["the same but in green", "a sofa like this but green", "not white, green please", "not only white, green too"])
def test_but_and_not_do_not_swallow_a_wish(query):
    assert "green" not in read(query).avoid and settled(query, need("sofa", ["green"]))[0][0]["colors"][-1] == "green"


@pytest.mark.parametrize("query,owned,wanted", [
    ("I already have a bed and need a white nightstand", ["bed"], ["nightstand"]),
    ("I need a coffee table for the sofa I already have", ["sofa"], ["coffee_table"]),
    ("I don't need a sofa, I want a black desk", ["sofa"], ["desk"]),
    ("У меня есть диван и нужно серое кресло", ["sofa"], ["armchair"]),
    ("диван не нужен, нужно кресло", ["sofa"], ["armchair"]),
    ("Менде диван бар, кресло керек", ["sofa"], ["armchair"]),
    ("I have 300k for a grey sofa", [], ["sofa"]),  # money, not furniture
    ("У меня есть 300 тысяч на серый диван", [], ["sofa"]),
])
def test_pieces_that_are_there_already(query, owned, wanted):
    spots = read(query).spots
    assert [s.kind for s in spots if not s.wanted] == owned and [s.kind for s in spots if s.wanted] == wanted


def test_the_model_decides_which_pieces_are_wanted():
    # The words say the desk is there, the model says it is wanted: it stays, with its own look.
    assert settled("we have a black desk", need("desk"))[0] == [need("desk", ["black"])]


@pytest.mark.parametrize("query,wrong", [
    ("a dining table", "desk"), ("обеденный стол", "desk"), ("ас үстелі", "coffee_table"), ("a desk lamp", "desk"), ("два стула", "armchair"),
    ("белый комод", "wardrobe"), ("a rug", "bed"),
])
def test_furniture_aula_does_not_have_turns_into_nothing_else(query, wrong):
    assert settled(query, need(wrong))[0] == [] and settled(query)[0] == []


def test_a_missing_thing_does_not_push_out_a_piece_the_model_understood():
    # Nothing here names a nightstand; the lamp only says what it is for. A glass of water is no material.
    query = "somewhere to put a lamp and a glass of water at night"
    assert settled(query, need("nightstand"))[0] == [need("nightstand")]


def test_the_look_of_a_rug_stays_with_the_rug():
    assert settled("a white sofa with a red rug", need("sofa"))[0] == [need("sofa", ["white"])]


@pytest.mark.parametrize("query,kind", [
    ("Do you have good beds?", "bed"), ("Есть ли у вас диваны?", "sofa"), ("кеңсе креслосы", "office_chair"), ("офисные стулья", "office_chair"),
    ("a stand for the TV", "tv_stand"), ("a sofa bed", "sofa"), ("диван-кровать", "sofa"), ("шкаф с зеркалом", "wardrobe"),
])
def test_a_named_piece_is_found_when_the_model_returns_nothing(query, kind):
    assert [n["category"] for n in settled(query)[0]] == [kind]


def test_the_name_wins_over_what_the_model_took_it_for():
    assert settled("ақ кеңсе креслосы", need("armchair"))[0] == [need("office_chair", ["white"])]
    assert settled("кереует жанындағы тумба керек", need("bed"))[0] == [need("nightstand")]


@pytest.mark.parametrize("query,piece", [
    ("something soft to sit on, not a sofa", "armchair"), ("куда сложить книги, только не шкаф", "bookshelf"),
    ("somewhere to put books near the sofa", "bookshelf"), ("I want a bed and something for my clothes", "wardrobe"),
])
def test_a_piece_the_model_understood_without_its_name_stays(query, piece):
    needs = [need("bed")] * ("a bed" in query) + [need(piece)]
    assert [n["category"] for n in settled(query, *needs)[0]] == [n["category"] for n in needs]


def test_a_plain_table_stays_open_so_the_planner_can_ask():
    assert settled("I need a table")[0] == []


def test_a_long_list_stays_within_what_a_request_may_hold():
    found, _ = settled("a sofa, a bed, a desk, a wardrobe, an armchair, a nightstand, a bookshelf and a TV stand")
    assert len(found) == 6


def test_a_follow_up_changes_only_what_it_says():
    before = "a grey sofa in a modern style, not leather"
    assert settled("make it green", need("sofa", ["grey", "green"], (), "modern"), previous=before) == \
        ([need("sofa", ["green"], (), "modern")], ["leather"])
    assert settled("leather is fine after all", need("sofa", ["grey"], ["leather"]), previous=before) == ([need("sofa", ["grey"], ["leather"])], [])


def test_the_request_carries_what_to_avoid():
    provider = MockProvider(extracted(needs=[need("sofa", ["white"])], constraints=["not white", "quick delivery"]))
    intent = extract(provider, request("a couch, but not white, quick delivery"))
    assert intent.avoid == ["white"] and intent.needs[0].colors == []
    assert intent.constraints == ["quick delivery"]  # the search takes care of "not white" itself


def test_places_say_where_a_word_stands():
    text = "светлое дерево, серо-бежевый"
    assert [(key, text[a:b]) for key, a, b in places(COLORS, text)] == [("light wood", "светлое дерево"), ("beige", "бежевый"), ("grey", "серо")]


def test_style_estimates_are_those_of_the_planners_filter():
    """The search and the filter must not disagree about what a listing suggests."""
    source = (Path(__file__).parents[2] / "core/internal/shop/shop.go").read_text(encoding="utf8")
    table = re.search(r"var styleWords = map\[string\]\[\]string\{(.*?)\n\}", source, re.S)[1]
    go = {word: tuple(re.findall(r'"([^"]+)"', styles)) for word, styles in re.findall(r'"([^"]+)": \{([^}]*)\}', table)}
    assert go == STYLE_HINTS and {s for styles in go.values() for s in styles} <= set(STYLES)
    assert hinted_styles("Диван Темное Дерево") >= {"loft", "classic"} and hinted_styles("Диван Альфа") == set()
