import pytest

from ai.geometry import (anchor, as_placed, exclusions, fits_room, free_candidates, furniture, place, relation,
                         solver, verify)
from ai.schemas import Placed, Product, Room
from backend.app.geometry import footprint

ROOM = Room(width=4, length=3.5, height=2.7)


def product(category="sofa", width=2.0, depth=.9, height=.85, key="S"):
    return Product(id=f"market_kz:{key}", source="market_kz", external_id=key, category=category, name=key,
                   price_kzt=1000, width=width, depth=depth, height=height, url=f"https://market.kz/test/{key}",
                   collected_at="2026-12-01T10:00:00Z")


def test_sofa_goes_against_a_wall_facing_the_room():
    spot = place(ROOM, product(), [], [])
    rect = footprint(spot, spot)
    touching = min(rect.x0, rect.z0, ROOM.width - rect.x1, ROOM.length - rect.z1)
    assert spot.validation == "validated" and touching == pytest.approx(0, abs=1e-6)


def test_coffee_table_is_placed_in_front_of_the_sofa():
    sofa = as_placed(product(), place(ROOM, product(), [], []))
    table = place(ROOM, product("coffee_table", 1.0, .6, .45, "T"), [anchor(sofa)], [])
    assert table.relationships[0].startswith("in front of sofa (market_kz:S)")
    assert verify(ROOM, [sofa], [as_placed(product("coffee_table", 1.0, .6, .45, "T"), table)]).ok


def test_door_swing_and_window_clearance_stay_free():
    room = Room(width=3, length=3, height=2.7, doors=[{"wall": "back", "offset": 1.5, "width": .9}],
                windows=[{"wall": "left", "offset": 1.5, "width": 1.2, "clearance": .5}])
    spot = place(room, product(width=1.0, depth=.8), [], [])
    rect = footprint(spot, spot)
    assert not any(rect.intersects(block) for block in exclusions(room))


def test_existing_pieces_are_never_overlapped():
    existing = [Placed(item_id="sample", x=2, z=1.75, rotation=0, width=3.8, depth=2.0, height=1,
                       price_kzt=1, category="bed")]
    spot = place(ROOM, product(width=1.5, depth=.7), [anchor(existing[0])], [])
    assert spot is not None and verify(ROOM, existing, [as_placed(product(width=1.5, depth=.7), spot)]).ok
    assert place(ROOM, product(width=3.9, depth=1.6), [anchor(existing[0])], []) is None


def test_oversized_and_tall_products_do_not_fit():
    assert not fits_room(product(width=4.8, depth=2.0), ROOM)
    assert not fits_room(product("wardrobe", 1.2, .6, 2.9), ROOM)
    assert fits_room(product(width=3.6, depth=.9), Room(width=1.2, length=4, height=2.7))  # rotated
    assert place(ROOM, product(width=4.8, depth=2.0), [], []) is None


def test_verify_reports_every_hard_violation():
    room = Room(width=3, length=3, height=2.4, doors=[{"wall": "front", "offset": 1.5, "width": .9}])
    bad = [Placed(item_id="out", x=.2, z=1, rotation=0, width=1, depth=1, height=1, price_kzt=1, category="sofa"),
           Placed(item_id="tall", x=2, z=1, rotation=90, width=1, depth=.5, height=2.5, price_kzt=1, category="wardrobe"),
           Placed(item_id="door", x=1.5, z=2.8, rotation=0, width=.4, depth=.4, height=.4, price_kzt=1,
                  category="nightstand")]
    problems = verify(room, [], bad).problems
    assert "out: outside the room" in problems and "tall: taller than the room" in problems
    assert "door: blocks a door or window" in problems
    twins = [Placed(item_id=k, x=1.5, z=1.5, rotation=0, width=1, depth=1, height=1, price_kzt=1, category="desk")
             for k in "ab"]
    assert verify(room, [], twins).problems == ["b: overlaps another piece"]


@pytest.mark.parametrize("rotation,x,z,expected", [
    (0, 0, 1, "in front of"), (0, 0, -1, "behind"), (0, -1, 0, "right of"), (0, 1, 0, "left of"),
    # MVP convention: 90° is a clockwise quarter turn seen from above, so the front faces -x.
    (90, -1, 0, "in front of"), (90, 0, -1, "right of"), (270, 1, 0, "in front of"),
])
def test_relationships_follow_the_planner_rotation_convention(rotation, x, z, expected):
    target = Placed(item_id="sofa", x=0, z=0, rotation=rotation, width=2, depth=1, height=1, price_kzt=1,
                    category="sofa")
    spot = type("Spot", (), {"x": x, "z": z})
    assert relation(spot, anchor(target)) == expected


def test_wall_pieces_face_into_the_room_in_planner_rotations():
    # A sofa against the left wall (x = 0) must face +x, which the planner calls 270°.
    room = Room(width=2.0, length=4.0, height=2.7)
    spot = place(room, product(width=2.0, depth=.9), [], [])
    assert spot.x == pytest.approx(.45) and spot.rotation == 270
    assert solver(90) == 270 and solver(0) == 0 and solver(180) == 180


def test_large_rooms_use_a_bounded_grid():
    item = furniture(product("coffee_table", 1, .6, .45))
    assert len(free_candidates(item, Room(width=50, length=50, height=3))) < 40000


def test_low_pieces_may_stand_under_a_window_but_tall_ones_may_not():
    room = Room(width=4, length=3.5, height=2.7,
                windows=[{"wall": "back", "offset": 2, "width": 3.6, "clearance": .5, "sill": .9}])
    sofa = place(room, product("sofa", 2.0, .9, .85, "S"), [], [])
    assert sofa and verify(room, [], [as_placed(product("sofa", 2.0, .9, .85, "S"), sofa)]).ok
    wardrobe = product("wardrobe", 1.2, .6, 2.0, "W")
    spot = place(room, wardrobe, [], [])
    assert spot and not footprint(spot, spot).intersects(exclusions(room)[0])
    under = Placed(item_id=wardrobe.id, x=2, z=.3, rotation=0, width=1.2, depth=.6, height=2.0,
                   price_kzt=1000, category="wardrobe")
    assert verify(room, [], [under]).problems == ["market_kz:W: blocks a door or window"]
