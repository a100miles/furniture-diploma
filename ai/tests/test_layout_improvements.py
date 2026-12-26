import numpy as np
import pytest

from ai.apartment import fit_floors, join_walls
from ai.floorplan import OPENING
from ai.geometry import anchor, as_placed, missed_walls, place, solve_set, verify
from ai.pair_ranker import affinity
from ai.preferences import Preferences, preferred_order
from ai.schemas import Apartment, Piece, Room
from backend.app.models import Placement


def test_close_cracks_and_t_joints_but_preserve_openings():
    mask = np.zeros((40, 40), dtype=bool)
    mask[5:10, 1:39] = True
    mask[5:10, 6:8] = mask[5:10, 29:32] = False
    mask[12:34, 15:19] = True
    boundary = np.zeros(mask.shape, dtype=int)
    boundary[5:10, 29:32] = OPENING
    fixed = join_walls(mask, boundary, 4)
    assert fixed[5:10, 6:8].all() and fixed[10:12, 15:19].all()
    assert not fixed[5:10, 29:32].any()
    assert np.all(fixed[mask])


def test_floor_fit_keeps_absolute_openings_and_separates_rooms():
    plan = Apartment(model="test", width=8, length=4,
                     scale=dict(confidence="low", basis="test", doors_used=0),
                     walls=[dict(x0=0, z0=0, x1=.2, z1=4)],
                     rooms=[dict(id="a", name="Bedroom", x=.1, z=0, width=4, length=4, printed=True,
                                 doors=[dict(wall="back", width=.9, offset=1.4)]),
                            dict(id="b", name="Hall", x=4, z=0, width=4, length=4)])
    fit_floors(plan)
    a, b = plan.rooms
    assert not a.printed and a.note
    assert a.x == .2 and a.x + a.width == pytest.approx(b.x)
    assert a.x + a.doors[0].offset == pytest.approx(1.5)


def piece(kind, w, d, h=1):
    return Piece(id=kind, category=kind, width=w, depth=d, height=h)


def test_alternative_anchor_recovers_tight_bedroom():
    room = Room(width=3.2, length=2.8, height=2.7)
    bed, wardrobe = piece("bed", 1.8, 2), piece("wardrobe", 2.2, .85, 2.2)
    first = place(room, bed, [], [])
    assert place(room, wardrobe, [anchor(as_placed(bed, first))], []) is None
    layout = solve_set(room, [], [bed, wardrobe], [], None)
    assert all(spot for _, spot in layout)
    assert verify(room, [], [as_placed(p, s) for p, s in layout]).ok


def test_learned_pair_score_prefers_a_tv_facing_the_sofa():
    room = Room(width=5, length=4, height=2.7)
    sofa = piece("sofa", 2, .9)
    spot = place(room, sofa, [], []).model_copy(update=dict(x=2.5, z=.45, rotation=0))
    anchors = [anchor(as_placed(sofa, spot))]
    tv = Placement(item_id="tv", x=2.5, z=3.5, rotation=180)
    assert affinity("tv_stand", tv, anchors) > affinity("tv_stand", tv.model_copy(update={"rotation": 0}), anchors)
    assert affinity("tv_stand", tv, []) == 0


def test_opposite_relation_does_not_override_a_wall_preference():
    room = Room(width=5, length=4, height=2.7, doors=[dict(wall="back", offset=4.3, width=.9)])
    pieces = [piece("sofa", 2.2, .9), piece("tv_stand", 1.5, .4), piece("coffee_table", 1, .6)]
    kinds = {p.category for p in pieces}
    # Actual Qwen output for "Поставь диван у левой стены, напротив него телевизор".
    prefs = Preferences(open_center=False, wishes=[
        dict(category="sofa", location="left_wall", relation="opposite", target="tv_stand"),
        dict(category="coffee_table", location="any", relation="in_front_of", target="sofa"),
    ]).applicable(kinds, kinds, room)
    result = solve_set(room, [], list(preferred_order(pieces, prefs)), [], prefs)
    spots = {p.category: s for p, s in result}
    assert spots["sofa"].rotation == 270 and spots["sofa"].x == pytest.approx(.45)
    assert spots["tv_stand"].rotation == 90 and spots["tv_stand"].z == pytest.approx(spots["sofa"].z, abs=.1)
    assert spots["sofa"].x < spots["coffee_table"].x < spots["tv_stand"].x
    assert verify(room, [], [as_placed(p, s) for p, s in result]).ok


def test_blocked_wall_reports_a_compromise_without_overriding_window_clearance():
    room = Room(width=5, length=4, height=2.7,
                windows=[dict(wall="left", offset=2, width=4, sill=.6, clearance=.5)])
    prefs = Preferences(open_center=False, wishes=[
        dict(category="sofa", location="left_wall", relation="none", target=None)])
    sofa = piece("sofa", 2.1, .9)
    placed = [as_placed(sofa, place(room, sofa, [], [], preferences=prefs))]
    assert verify(room, [], placed).ok
    assert "left wall" in missed_walls(room, placed, prefs)[0]
