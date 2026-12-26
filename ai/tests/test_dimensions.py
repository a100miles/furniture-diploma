import pytest

from ai import dimensions


@pytest.mark.parametrize("text, expected, metric", [
    ("2.8mX4.4m", [(2.8, 4.4)], True),
    ("3,2 м × 4,5 м", [(3.2, 4.5)], True),
    ("5.23x3.39m", [(5.23, 3.39)], True),
    ("3450 x 2800", [(3.45, 2.8)], True),
    ("345 x 280 cm", [(3.45, 2.8)], True),
    ("Kitchen 2.6 m X 2.6 m", [(2.6, 2.6)], True),
    ("40mX44m", [(4.0, 4.4)], True),  # OCR dropped both decimal points
    ("13'4\"x9'1\"", [(13 * .3048 + 4 * .0254, 9 * .3048 + .0254)], False),
    ("9.8 ft X 11.1 ft", [(9.8 * .3048, 11.1 * .3048)], False),
])
def test_parses_printed_room_sizes(text, expected, metric):
    readings, is_metric = dimensions.parse(text)
    assert is_metric is metric
    assert any(r == pytest.approx(e, abs=.01) for r in readings for e in expected)


@pytest.mark.parametrize("text", ["BEDROOM 2", "714 SQ.FT (66.4 SQ.M)", "THIRD FLOOR", "1x1", "120 x 90 m"])
def test_ignores_text_that_is_not_a_room_size(text):
    assert dimensions.parse(text) is None


def test_fit_picks_reading_and_orientation_that_match_the_drawn_room():
    label = dimensions.labels([("40mX44m", 0, 0)])[0]
    match = dimensions.fit(label, width_px=220, height_px=200)  # drawn wider than long
    assert (match.width_m, match.length_m) == (4.4, 4.0)
    assert match.mpp == pytest.approx(.02)
    assert dimensions.fit(label, width_px=100, height_px=300) is None  # proportions disagree


def test_consensus_drops_a_label_far_from_the_others():
    fits = [dimensions.Fit(None, 1, 1, mpp, 1) for mpp in (.020, .021, .019, .040)]
    assert [f.mpp for f in dimensions.consensus(fits)] == [.020, .021, .019]
