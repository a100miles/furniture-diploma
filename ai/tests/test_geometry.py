"""The Go layout module as the AI service uses it. Its rules are tested in core/internal/arrange."""
import httpx
import pytest

from ai import geometry
from ai.geometry import arrange, as_placed, fits_room, place, problems
from ai.index import Unavailable
from ai.preferences import Preferences
from ai.schemas import Document, Piece, Placed, Product, Room

ROOM = Room(width=4, length=3.5, height=2.7)


def product(category="sofa", width=2.0, depth=.9, height=.85, key="S"):
    return Product(id=f"market_kz:{key}", source="market_kz", external_id=key, category=category, name=key,
                   price_kzt=1000, width=width, depth=depth, height=height, url=f"https://market.kz/test/{key}",
                   collected_at="2026-12-01T10:00:00Z")


TABLE = product("coffee_table", 1.0, .6, .45, "T")


def piece(kind, w, d, h=1):
    return Piece(id=kind, category=kind, width=w, depth=d, height=h)


def test_pieces_are_placed_together_and_verified():
    layout = arrange(ROOM, [], [TABLE, product()])
    assert layout.order == ["market_kz:S", "market_kz:T"] and not layout.unplaced and not layout.missed
    table = layout.spots["market_kz:T"][0]
    assert table.validation == "validated" and table.relationships[0].startswith("in front of sofa (market_kz:S)")
    assert not problems(ROOM, [], [as_placed(product(), layout.spots["market_kz:S"][0]), as_placed(TABLE, table)])


def test_equal_products_get_separate_spots():
    stand = product("nightstand", .45, .4, .5, "N")
    spots = arrange(ROOM, [], [stand, stand]).spots[stand.id]
    assert len(spots) == 2 and (spots[0].x, spots[0].z) != (spots[1].x, spots[1].z)


def test_existing_pieces_are_never_overlapped():
    bed = Placed(item_id="sample", x=2, z=1.75, rotation=0, width=3.8, depth=2.0, height=1, price_kzt=1, category="bed")
    small = product(width=1.5, depth=.7)
    spot = place(ROOM, small, [bed])
    assert spot and not problems(ROOM, [bed], [as_placed(small, spot)])
    assert place(ROOM, product(width=3.9, depth=1.6), [bed]) is None


def test_openings_reach_the_solver():
    room = Room(width=4, length=3.5, height=2.7, doors=[dict(wall="front", offset=1.5, width=.9)],
                windows=[dict(wall="back", offset=2, width=3.6, clearance=.5, sill=.9)])
    wardrobe = product("wardrobe", 1.2, .6, 2.0, "W")
    spot = place(room, wardrobe, [])
    assert spot and not problems(room, [], [as_placed(wardrobe, spot)])
    under = as_placed(wardrobe, spot).model_copy(update=dict(x=2., z=.3, rotation=0))
    assert problems(room, [], [under]) == ["market_kz:W: blocks a door or window"]
    at_door = under.model_copy(update=dict(x=1.5, z=3.1))
    assert problems(room, [], [at_door]) == ["market_kz:W: blocks a door or window"]


def test_interior_walls_reach_the_solver():
    wall = {"along": "z", "at": 2, "from": 0, "to": 3.5, "doors": [dict(offset=1, width=.8)]}
    room = Room(width=4, length=3.5, height=2.7, walls=[wall])
    spot = place(room, TABLE, [])
    assert spot and not problems(room, [], [as_placed(TABLE, spot)])
    assert problems(room, [], [as_placed(TABLE, spot).model_copy(update=dict(x=2., z=2.6))]) == ["market_kz:T: stands in a wall"]
    for wrong in ({"to": 4}, {"at": 5}, {"along": "y"}):
        with pytest.raises(ValueError):
            Room(width=4, length=3.5, height=2.7, walls=[{**wall, **wrong}])


def test_wall_wishes_use_planner_rotations_and_report_what_was_missed():
    room = Room(width=5, length=4, height=2.7, doors=[dict(wall="back", offset=4.3, width=.9)])
    pieces = [piece("sofa", 2.2, .9), piece("tv_stand", 1.5, .4), piece("coffee_table", 1, .6)]
    kinds = {p.category for p in pieces}
    # Actual Qwen output for "Поставь диван у левой стены, напротив него телевизор".
    prefs = Preferences(open_center=False, wishes=[
        dict(category="sofa", location="left_wall", relation="opposite", target="tv_stand"),
        dict(category="coffee_table", location="any", relation="in_front_of", target="sofa"),
    ]).applicable(kinds, kinds, room)
    spots = {k: v[0] for k, v in arrange(room, [], pieces, [], prefs).spots.items()}
    assert spots["sofa"].rotation == 270 and spots["sofa"].x == pytest.approx(.45)
    assert spots["tv_stand"].rotation == 90 and spots["tv_stand"].z == pytest.approx(spots["sofa"].z, abs=.11)
    assert spots["sofa"].x < spots["coffee_table"].x < spots["tv_stand"].x
    blocked = Room(width=5, length=4, height=2.7, windows=[dict(wall="left", offset=2, width=4, sill=.6, clearance=.5)])
    prefs = Preferences(open_center=False, wishes=[dict(category="sofa", location="left_wall", relation="none", target=None)])
    assert "left wall" in arrange(blocked, [], pieces[:1], [], prefs).missed[0]


def test_retrieved_layouts_are_cited():
    doc = Document(collection="spatial", source="procthor", source_id="LivingRoom:coffee_table:sofa", text="x",
                   metadata=dict(kind="aggregated-procedural", room_type="LivingRoom", pair=["coffee_table", "sofa"], rooms=7, total=90))
    other = doc.model_copy(update=dict(metadata=dict(kind="note")))
    note = arrange(ROOM, [], [product(), TABLE], [other, doc]).spots["market_kz:T"][0].relationships[0]
    assert "pair found in 7 of 90 living rooms (procthor:LivingRoom:coffee_table:sofa)" in note


def test_oversized_and_tall_products_do_not_fit():
    assert not fits_room(product(width=4.8, depth=2.0), ROOM)
    assert not fits_room(product("wardrobe", 1.2, .6, 2.9), ROOM)
    assert fits_room(product(width=3.6, depth=.9), Room(width=1.2, length=4, height=2.7))  # rotated
    assert arrange(ROOM, [], [product(width=4.8, depth=2.0)]).unplaced == ["market_kz:S"]


def test_a_stopped_core_is_reported(monkeypatch):
    def refuse(request):
        raise httpx.ConnectError("refused")
    down = httpx.Client(base_url="http://core.test", transport=httpx.MockTransport(refuse))
    monkeypatch.setattr(geometry, "connection", lambda: down)
    with pytest.raises(Unavailable, match="layout service is not running"):
        place(ROOM, product(), [])
