import pytest

from ai.config import Settings
from ai.geometry import problems
from ai.index import Unavailable
from ai.provider import explanation
from ai.schemas import Placed
from ai.service import recommend, safe_advice

from .conftest import MockProvider, extracted, need, request

FIXTURE_IDS = {f"market_kz:{k}" for k in ("T-SOFA-1", "T-SOFA-2", "T-SOFA-3", "T-SOFA-4", "T-TABLE-1", "T-TABLE-2",
                                          "T-CHAIR-1", "T-BED-1", "T-WARD-1")}


def run(index, settings, provider, query="Find a beige sofa", **changes):
    return recommend(request(query, **changes), index, provider, settings)


def placed(results):
    return [Placed(item_id=r.product.id, x=r.placement.x, z=r.placement.z, rotation=r.placement.rotation,
                   width=r.product.width, depth=r.product.depth, height=r.product.height,
                   price_kzt=r.product.price_kzt, category=r.product.category) for r in results]


def test_english_set_is_grounded_validated_and_within_budget(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa", colors=["beige"]), need("coffee_table")],
                                      budget_kzt=300000, room_type="living room"))
    res = run(index, settings, provider, "Find a beige sofa and a coffee table. My budget is 300,000 tenge.")
    assert res.status == "validated_set" and res.intent.language == "en"
    assert res.budget_kzt == 300000 and sum(r.product.price_kzt for r in res.results) <= 300000
    assert {r.product.id for r in res.results} <= FIXTURE_IDS
    assert [r.product.category for r in res.results] == ["sofa", "coffee_table"]
    assert not problems(request().room, [], placed(res.results))
    sofa, table = res.results
    assert "Color · Бежевый" in sofa.reasons
    assert table.placement.relationships[0].startswith("in front of sofa")
    assert res.advice == "Keep a clear path in front of the sofa."
    assert {ref.collection for ref in res.references} == {"design", "spatial", "dialogue"}
    assert all(ref.kind for ref in res.references)


def test_russian_request_is_answered_in_russian(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa", colors=["бежевый"])], budget_kzt=550000))
    res = run(index, settings, provider, "Найди бежевый диван для гостиной до 550 000 тенге")
    assert res.intent.language == "ru" and res.status == "individual"
    assert res.results[0].product.id == "market_kz:T-SOFA-1"
    assert "Цвет · Бежевый" in res.results[0].reasons


def test_material_named_only_in_the_title_is_labelled(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa", materials=["velour"])]))
    res = run(index, settings, provider, "velour sofa")
    first = res.results[0]
    assert first.product.id == "market_kz:T-SOFA-1"
    assert "Material · velour (from the listing title)" in first.reasons


def test_unknown_catalogue_style_is_unconfirmed_not_excluded(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa")]))
    res = run(index, settings, provider, "sofa", style="classic")
    assert res.results and all("Not confirmed by the listing: style" in r.reasons for r in res.results)


def test_a_style_suggested_by_colour_or_material_comes_first_and_is_called_an_estimate(index, settings):
    # No listing names a style. Matting suggests a Scandinavian one, velour a modern one.
    provider = MockProvider(extracted(needs=[need("sofa", style="scandinavian")]))
    first, *others = run(index, settings, provider, "a sofa in a Scandinavian style").results
    assert first.product.id == "market_kz:T-SOFA-2"
    assert "Its colour or material suits the scandinavian style. The listing does not name a style." in first.reasons
    assert not any("Not confirmed" in r or r.startswith("Style ·") for r in first.reasons)
    assert others and all("Not confirmed by the listing: style" in r.reasons for r in others)
    provider = MockProvider(extracted(needs=[need("sofa", style="modern")]))
    first = run(index, settings, provider, "диван в современном стиле").results[0]
    assert first.product.id == "market_kz:T-SOFA-1"
    assert "Цвет или материал подходит к стилю: современный. Продавец стиль не указал." in first.reasons


def test_what_the_shopper_does_not_want_is_left_out(index, settings):
    # The model hears "beige" as a wish.
    provider = MockProvider(extracted(needs=[need("sofa", colors=["beige"])]))
    res = run(index, settings, provider, "a sofa, but not beige")
    assert [r.product.id for r in res.results] == ["market_kz:T-SOFA-2"] and res.intent.avoid == ["beige"]
    res = run(index, settings, provider, "a beige sofa")
    assert res.results[0].product.id == "market_kz:T-SOFA-1" and res.intent.avoid == []


def test_furniture_outside_the_catalogue_is_mentioned(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa")]))
    left_out = "Some furniture in your request is not in the catalogue yet, so it is left out."
    assert left_out in run(index, settings, provider, "a sofa and a rug").warnings
    for query in ("a sofa", "a sofa to match my rug", "I already have a rug, I need a sofa"):
        assert left_out not in run(index, settings, provider, query).warnings


def test_hard_filters_exclude_unavailable_oversized_tall_and_expensive(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa"), need("wardrobe")]))
    res = run(index, settings, provider, "sofa and wardrobe", budget=240000)
    ids = {r.product.id for r in res.results}
    assert "market_kz:T-SOFA-4" not in ids  # listed as unavailable
    assert "market_kz:T-SOFA-3" not in ids  # 4.8 m corner sofa
    assert "market_kz:T-WARD-1" not in ids  # taller than the 2.7 m room
    assert "market_kz:T-SOFA-1" not in ids  # 250 000 over the 240 000 budget
    assert any("No wardrobe" in w for w in res.warnings)


def test_existing_furniture_spend_and_space_are_respected(index, settings):
    sample = Placed(item_id="oslo", x=1.05, z=.45, rotation=0, width=2.1, depth=.9, height=.82,
                    price_kzt=289000, category="sofa")
    provider = MockProvider(extracted(needs=[need("coffee_table")]))
    res = run(index, settings, provider, "coffee table", existing=[sample.model_dump()])
    assert res.remaining_kzt == 600000 - 289000 and res.status == "individual"
    # Individual results are alternatives: each one is checked alone against the room.
    assert not any(problems(request().room, [sample], [p]) for p in placed(res.results))
    assert res.results[0].placement.relationships[0].startswith("in front of sofa (oslo)")


def test_no_remaining_budget_is_empty(index, settings):
    sample = Placed(item_id="x", x=1, z=1, rotation=0, width=1, depth=1, height=1, price_kzt=600000, category="desk")
    provider = MockProvider(extracted(needs=[need("sofa")]))
    res = run(index, settings, provider, "sofa", existing=[sample.model_dump()])
    assert res.status == "empty" and res.results == [] and "No budget remains" in res.warnings[-1]


def test_alternatives_when_no_set_fits_the_budget(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa"), need("bed")]))
    res = run(index, settings, provider, "sofa and bed", budget=250000)
    assert res.status == "individual"
    assert any("No complete set" in w for w in res.warnings)
    assert all(r.product.price_kzt <= 250000 for r in res.results)
    assert all("Fits this room alongside the pieces already placed." in r.reasons for r in res.results)


def test_quantities_are_placed_without_overlap(index, settings):
    provider = MockProvider(extracted(needs=[need("armchair", quantity=2)]))
    res = run(index, settings, provider, "two armchairs")
    assert res.status == "validated_set" and len(res.results) == 2
    assert not problems(request().room, [], placed(res.results))


@pytest.mark.parametrize("query,intent,changes,text", [
    ("что-нибудь красивое", extracted(missing=["category"]), {}, "Какая мебель вам нужна?"),
    ("something nice", extracted(), {}, "Which furniture do you need?"),
    ("I need a table", extracted(), {}, "a coffee table or a desk?"),
    ("нужен стол до 100 000 тенге", extracted(), {}, "журнальный или письменный?"),
    ("Do you sell dining tables?", extracted(needs=[need("desk")]), {}, "not in the catalogue yet"),
    ("ковёр в гостиную", extracted(), {}, "Такой мебели в каталоге пока нет"),
    ("I already have a rug, what would you add?", extracted(), {}, "Which furniture do you need?"),
    ("sofa for a 6 by 7 room", extracted(needs=[need("sofa")], width_m=6, length_m=7), {}, "6 × 7 m room"),
    ("sofa, ceiling 3 m", extracted(needs=[need("sofa")], height_m=3), {}, "3 m ceiling"),
    ("a sofa", extracted(needs=[need("sofa")]), {"category": "Beds"}, "outside the Beds filter"),
    ("loft sofa", extracted(needs=[need("sofa", style="loft")]), {"style": "classic"}, "asks for loft style"),
    ("13 chairs", extracted(needs=[need("armchair", quantity=6), need("office_chair", quantity=6),
                                   need("sofa")]), {}, "up to 12 pieces"),
])
def test_conflicts_and_gaps_ask_before_searching(index, settings, query, intent, changes, text):
    provider = MockProvider(intent)
    res = run(index, settings, provider, query, **changes)
    assert res.status == "clarify" and text in res.question and res.results == []
    assert [name for name, _ in provider.calls] == ["Extracted"]


def test_swapped_room_dimensions_match_the_planner(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa")], width_m=3.5, length_m=4))
    assert run(index, settings, provider, "sofa for a 3.5 by 4 room").status != "clarify"


def test_optional_missing_fields_do_not_block_search(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa")], missing=["budget", "room"]))
    assert run(index, settings, provider, "sofa").status == "individual"


def test_explicit_budget_above_the_planner_is_capped_with_a_warning(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa")], budget_kzt=900000))
    res = run(index, settings, provider, "sofa up to 900 000 тенге")
    assert res.remaining_kzt == 600000 and "600 000 ₸ of the planner budget is left" in res.warnings[0]


def test_an_amount_in_the_request_caps_this_purchase_not_the_room(index, settings):
    # 289 000 is already spent; "up to 100 000" is for the new table, within the 311 000 left.
    sample = Placed(item_id="oslo", x=2, z=.45, rotation=0, width=2.1, depth=.9, height=.82,
                    price_kzt=289000, category="sofa")
    provider = MockProvider(extracted(needs=[need("coffee_table")], budget_kzt=100000))
    res = run(index, settings, provider, "журнальный столик до 100 000 тенге", existing=[sample.model_dump()])
    assert (res.budget_kzt, res.remaining_kzt) == (100000, 100000) and res.results
    capped = run(index, settings, provider, "журнальный столик до 100 000 тенге", existing=[sample.model_dump()],
                 budget=320000)
    assert capped.remaining_kzt == 31000 and "31 000 ₸ of the planner budget is left" in capped.warnings[0]


@pytest.mark.parametrize("query,budget", [("диван до 200 тыс тенге", 200000), ("sofa 250k tenge", 250000),
                                          ("диван 190\u00a0000 ₸", 190000)])
def test_budget_literals_take_precedence_over_model_numbers(index, settings, query, budget):
    provider = MockProvider(extracted(needs=[need("sofa")], budget_kzt=1))
    assert run(index, settings, provider, query).budget_kzt == budget


def test_failed_explanation_falls_back_to_verified_facts(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa", colors=["beige"])]), fail={"Explanation"})
    res = run(index, settings, provider, "beige sofa")
    assert "Explanation unavailable" in " ".join(res.warnings)
    assert "Color · Бежевый" in res.results[0].reasons and res.advice is None


def test_codes_outside_an_offers_facts_are_dropped(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa", colors=["beige"]), need("coffee_table")]),
                            explanation=lambda data: {"choices": [["color"], ["color", "material"]], "advice": None})
    sofa, table = run(index, settings, provider, "beige sofa and a coffee table").results
    assert "Color · Бежевый" in sofa.reasons
    assert not any(r.startswith("Color") or r.startswith("Material") for r in table.reasons)


def test_the_model_must_explain_every_offer():
    shape = explanation(3).model_json_schema()["properties"]["choices"]
    assert (shape["minItems"], shape["maxItems"]) == (3, 3)


def test_wrong_number_of_explanations_is_rejected(index, settings):
    provider = MockProvider(extracted(needs=[need("sofa")]),
                            explanation={"choices": [["budget"]] * 5, "advice": "Fine"})
    res = run(index, settings, provider, "sofa")
    assert res.advice is None and "Explanation unavailable" in " ".join(res.warnings)


@pytest.mark.parametrize("text,kept", [
    ("Leave a walkway in front of the sofa.", True), ("Spend 50000 on it.", False),
    ("See https://example.com", False), ("Стоит тенге", False), ("", False), ("x" * 300, False),
])
def test_advice_cannot_carry_numbers_prices_or_links(text, kept):
    assert (safe_advice(text) is not None) is kept


def test_configured_market_source_is_never_silently_substituted(index, tmp_path):
    with pytest.raises(Unavailable, match="No mebel_kz catalogue"):
        run(index, Settings(data=tmp_path, source="mebel_kz"), MockProvider(extracted(needs=[need("sofa")])))


def test_model_outage_is_reported(index, settings):
    with pytest.raises(Unavailable, match="timed out"):
        run(index, settings, MockProvider(fail={"Extracted"}))
