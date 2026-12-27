"""The measuring tools themselves: right answers, honest halves, and scores that punish mistakes."""
import json

import pytest

from ai.evaluation.offers import compare, difference, gain
from ai.evaluation.parsing import run, score, table
from ai.evaluation.requests import FRAMES, HAVE, LIMITS, NOUNS, Case, Want, composed, half, simmc, words
from ai.lexicon import detect_language
from ai.schemas import Intent, Product
from ai.wording import read

from .conftest import MockProvider, extracted, need


def intent(*needs, text="a sofa", **changes):
    return Intent(**extracted(needs=list(needs), **changes), language=detect_language(text))


def test_the_two_halves_share_no_request():
    dev, test = composed("dev", 60), composed("test", 60)
    assert not {c.text for c in dev} & {c.text for c in test} and len({c.id for c in dev + test}) == len(dev + test)
    # Most test requests use a sentence that dev never shows.
    fresh = [f.partition("{")[0].casefold() for lang in FRAMES for f in words(FRAMES[lang])[1][len(words(FRAMES[lang])[0]):]]
    assert not any(c.text.casefold().startswith(tuple(f for f in fresh if f)) for c in dev)
    assert {half("simmc:1"), half("simmc:1")} == {half("simmc:1")}


def test_composed_answers_are_in_the_text():
    for case in composed("dev", 40) + composed("test", 40):
        assert detect_language(case.text) == case.traits[1]
        if case.budget:
            digits = "".join(ch for ch in case.text if ch.isdigit())
            assert str(case.budget).rstrip("0") in digits.replace("0", "") or str(case.budget // 1000) in digits
        assert bool(case.wants) == (case.traits[2] != "outside")


def test_every_wording_list_has_words_kept_for_the_test():
    for table_ in (FRAMES, HAVE, LIMITS):
        for text in table_.values():
            first, every = words(text)
            assert first and len(every) > len(first)
    assert all(words(text)[0] for nouns in NOUNS.values() for text in nouns.values())


def test_a_wrong_or_invented_detail_counts_as_a_mistake():
    case = Case("x:1", "a grey sofa up to 300,000 tenge", (Want(("sofa",), 1, ("grey",)),), budget=300000)
    assert score(case, intent(need("sofa", ["grey"])), 300000)["all"]
    assert not score(case, intent(need("sofa", ["grey"])), 30000)["budget"]
    assert not score(case, intent(need("sofa")), 300000)["color"]
    assert not score(case, intent(need("sofa", ["grey", "white"])), 300000)["color"]
    assert not score(case, intent(need("sofa", ["grey"], ["velour"])), 300000)["material"]
    assert not score(case, intent(need("sofa", ["grey"]), need("bed")), 300000)["pieces"]
    assert not score(case, intent(need("sofa", ["grey"], quantity=2)), 300000)["quantity"]


def test_a_plain_table_may_be_asked_about_but_not_turned_into_a_sofa():
    case = Case("x:2", "a table", (Want(("coffee_table", "desk", "nightstand")),), unknown=("quantity", "limits"))
    assert score(case, intent(), None)["all"] and score(case, intent(need("desk")), None)["all"]
    assert not score(case, intent(need("sofa")), None)["all"]


def test_answers_can_be_replayed_without_the_model():
    case = Case("x:3", "a grey sofa", (Want(("sofa",), 1, ("grey",)),), traits=("composed", "en", "color"))
    live = run([case], MockProvider(extracted(needs=[need("sofa")])), 1)
    assert live[0]["service"]["all"] and not live[0]["raw"]["all"]  # the words restore the colour
    again = run([case], MockProvider(fail={"Extracted"}), 1, {case.text: live[0]["told"]})
    assert again[0]["service"] == live[0]["service"]
    assert table(live, ["raw", "service"])["composed en"]["service"]["all"] == 100


def test_simmc_labels_are_read_as_marked(tmp_path):
    def turn(n, text, kind, *slots):
        act = [dict(intent=f"DA:REQUEST:GET:{kind}", slots=[dict(id=k, text=v) for k, v in slots])]
        return dict(turn_idx=n, transcript=text, transcript_annotated=repr(act))
    path = tmp_path / "simmc.json"
    path.write_text(json.dumps(dict(dialogue_data=[dict(dialogue_idx=7, dialogue=[
        turn(0, "Show me a grey  sofa", "SOFA", ("O.color", "grey")), turn(1, "Do you have dining tables?", "TABLE"),
        turn(2, "Show me more", "SOFA"), turn(3, "A sofa that is not red", "SOFA", ("NEG", "not red")),
        turn(4, "an end table", "TABLE")])])), encoding="utf8")
    assert [(c.id, c.text, c.wants) for c in simmc(path)] == [
        ("simmc:7:0", "Show me a grey sofa", (Want(("sofa",), 1, ("grey",)),)), ("simmc:7:1", "Do you have dining tables?", ())]


def test_offers_are_compared_on_the_same_terms(index):
    items = [Product.model_validate(d.metadata) for d in index.get("catalog", [
        ("market_kz", key) for key in ("T-SOFA-1", "T-SOFA-2", "T-SOFA-3")]).values()]
    case = Case("en:dev:1", "a beige sofa up to 260,000 tenge", (Want(("sofa",), 1, ("beige",)),), 260000, traits=("composed", "en", "color"))
    told = {case.id: extracted(needs=[need("sofa", ["beige"])], budget_kzt=260000) | dict(language="en")}
    row = compare([case], told, index, items, store="market_kz")[0]
    # The cheapest sofa is grey, the beige one is a little dearer, the third is over the budget.
    assert row["price"]["ndcg"] < 1 and row["search"] == dict(right=.2, ndcg=1, usable=1)
    assert gain([2, 1]) > gain([1, 2]) > gain([1, 1])
    assert difference([row], "search", "price", "ndcg").startswith("+")


def test_requests_about_nothing_we_sell_name_no_piece():
    assert all(not any(s.wanted for s in read(c.text).spots) for c in composed("dev", 60) if c.traits[2] == "outside")


def test_graded_searches_are_scored_like_the_dataset_does():
    from ai.evaluation.graded import bm25, confirmed, ndcg
    import numpy as np
    gains = np.array([0, 1, .1])
    assert ndcg(gains, np.array([1, 2, 0]), 5) == 1 and ndcg(gains, np.array([0, 2, 1]), 5) < ndcg(gains, np.array([2, 1, 0]), 5) < 1
    products = [dict(title="Velvet Sofa Bed", color="Dark Grey"), dict(title="Sofa cover", color=None), dict(title="Grey desk", color="White")]
    assert confirmed("grey velvet sofa", products).tolist() == [2, 0, 0]  # the colour field counts before the title
    assert confirmed("sofa", products) is None
    titles = [["velvet", "sofa"], ["sofa", "cover", "sofa"], ["desk"]]
    scores = bm25("velvet sofa", titles, dict(velvet=2., sofa=1., desk=2.), 2.)
    assert scores[0] > scores[1] > scores[2] == 0
