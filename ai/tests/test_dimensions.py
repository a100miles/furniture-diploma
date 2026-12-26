import numpy as np
import pytest

from ai import dimensions
from ai.floorplan import Box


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


def test_a_misread_zero_is_not_a_size():
    assert dimensions.parse("0' x 9'4\"") is None and dimensions.parse("0 ft x 12 ft") is None


@pytest.mark.parametrize("text,value,sure", [
    ("12,5 м²", 12.5, True), ("S=14.20 m2", 14.2, True), ("8,1 кв.м", 8.1, True), ("9.4 sq.m", 9.4, True),
    ("120 sq ft", 120 * .3048 ** 2, True), ("17,18", 17.18, False)])
def test_reads_printed_areas(text, value, sure):
    [(found, unit, x, y)] = dimensions.areas([(text, 3., 4.)])
    assert found == pytest.approx(value) and unit is sure and (x, y) == (3., 4.)


@pytest.mark.parametrize("text", ["3.2 x 4.1 m", "Kitchen", "2 этаж", "450 м²", "12", "0,4 м²"])
def test_other_text_is_not_an_area(text):
    assert dimensions.areas([(text, 0, 0)]) == []


def floors():
    masks = np.zeros((3, 200, 200), bool)
    masks[0, 10:90, 10:90] = masks[1, 10:90, 100:180] = masks[2, 100:140, 10:110] = True
    return list(masks)


def test_areas_of_several_rooms_agree_on_the_scale():
    # At 5 cm per pixel: 16, 16 and 10 m². One label is the total of the flat.
    found = [(16., False, 50, 50), (42., False, 50, 60), (16., False, 140, 50), (10., False, 60, 120)]
    mpp, count = dimensions.area_scale(found, floors(), None)
    assert mpp == pytest.approx(.05) and count == 3
    # Two bare numbers are not enough without a unit or the network's estimate.
    assert dimensions.area_scale(found[2:], floors(), None) is None
    assert dimensions.area_scale(found[2:], floors(), .055)[1] == 2
    assert dimensions.area_scale([(16., True, 50, 50)], floors(), .055)[1] == 1
    assert dimensions.area_scale([(16., True, 50, 50)], floors(), .2) is None


def test_dimension_lines_set_the_scale():
    assert dimensions.lengths([("3 450", 1, 2), ("12,300", 3, 4), ("800 мм", 5, 6), ("2024г", 0, 0), ("45", 0, 0)]) == [
        (3.45, 1, 2), (12.3, 3, 4), (.8, 5, 6)]
    # Vertical walls at 3, 8 and 14 m, drawn at 4 cm per pixel, with the dimensions above them.
    walls = [Box(x, 50, x + 4, 400) for x in (10, 85, 210, 360)]
    found = [(3., 49.5, 20), (5., 149.5, 20), (6., 287, 20), (14., 187, 5)]
    mpp, count = dimensions.length_scale(found, walls, .046)
    assert mpp == pytest.approx(.04, rel=.02) and count == 4
    assert dimensions.length_scale(found[:2], walls, .046) is None


def test_a_size_repeated_in_feet_is_not_a_second_room():
    # 17'2" x 11'2" with its quote marks lost, right under the metric size.
    found = dimensions.labels([("172× 112", 188, 118), ("5.23x3.39m", 188, 106), ("2.60x2.29m", 470, 104), ("8'6\" x 7'6\"", 470, 116)])
    assert [label.text for label in found] == ["2.60x2.29m", "5.23x3.39m"]


def test_the_total_area_under_a_plan_sets_the_scale():
    ground, first = np.zeros((300, 400), bool), np.zeros((300, 400), bool)
    ground[20:220, 10:160] = first[20:200, 200:350] = True  # at 4 cm per pixel 48 and 43.2 m²
    found = [(48., True, 85, 250), (43.2, True, 275, 250), (91.2, True, 180, 280), (12., True, 85, 100)]
    mpp, count = dimensions.total_scale(found, [ground, first], .046)
    assert mpp == pytest.approx(.04, rel=.01) and count == 3
    assert dimensions.total_scale(found[3:], [ground, first], .046) is None  # a room's own area
    assert dimensions.total_scale(found, [ground, first], .1) is None
