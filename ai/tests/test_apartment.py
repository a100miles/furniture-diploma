"""Whole-apartment reconstruction on the synthetic two-room CNN output from test_floorplan."""
import numpy as np
import pytest
from fastapi.testclient import TestClient
from PIL import Image

from ai import api
from ai.apartment import reconstruct
from ai.tests.test_floorplan import WALL, FakeReader, FakeSegmenter, png, synthetic

# The image is 1024 x 512, so one model pixel is 2 image px wide and 1 tall. Bedroom: 192 x 284
# model px = 384 x 284 image px; living: 188 x 284 model px = 376 x 284 image px. At 1 cm per
# image pixel these are the printed sizes below.
LINES = [("BEDROOM", 300, 225), ("3840 x 2840", 300, 250),
         ("LIVING ROOM", 700, 225), ("3760 x 2840", 700, 250)]


def build(lines=LINES, maps=None):
    return reconstruct(Image.new("RGB", (1024, 512), "white"), FakeSegmenter(maps), FakeReader(lines))


def test_printed_sizes_give_the_scale_walls_and_rooms_in_metres():
    flat = build()
    assert flat.scale.source == "printed" and flat.scale.confidence == "high" and flat.scale.labels_used == 2
    assert flat.scale.metres_per_pixel == pytest.approx(.01, rel=.02)
    # Walls span model px 50..450 x 100..400 = 800 x 300 image px.
    assert flat.width == pytest.approx(8, abs=.05) and flat.length == pytest.approx(3, abs=.05)
    assert all(w.x0 >= 0 and w.z0 >= 0 and w.x1 <= flat.width + .01 for w in flat.walls)
    rooms = {r.name: r for r in flat.rooms}
    assert set(rooms) == {"BEDROOM", "LIVING ROOM"}
    bedroom, living = rooms["BEDROOM"], rooms["LIVING ROOM"]
    assert bedroom.printed and (bedroom.width, bedroom.length) == (3.84, 2.84)
    assert (living.width, living.length) == (3.76, 2.84)
    assert bedroom.x == pytest.approx(.16, abs=.05) and bedroom.z == pytest.approx(.08, abs=.05)
    assert living.x > bedroom.x + bedroom.width - .05


def test_doorway_and_window_are_found_and_assigned_to_rooms():
    flat = build()
    kinds = sorted(o.kind for o in flat.openings)
    assert kinds == ["door", "window"]
    rooms = {r.name: r for r in flat.rooms}
    bedroom, living = rooms["BEDROOM"], rooms["LIVING ROOM"]
    assert [d.wall for d in bedroom.doors] == ["right"] and [d.wall for d in living.doors] == ["left"]
    assert bedroom.doors[0].width == pytest.approx(.6, abs=.05)
    assert [w.wall for w in bedroom.windows] == ["back"] and bedroom.windows[0].width == pytest.approx(1.2, abs=.05)
    assert not living.windows and not bedroom.open and not living.open


def test_an_entrance_turns_its_outer_opening_into_a_door():
    flat = build([("ENTRANCE", 300, 225), ("3840 x 2840", 300, 250), ("LIVING ROOM", 700, 225),
                  ("3760 x 2840", 700, 250)])
    entrance = next(r for r in flat.rooms if r.name == "ENTRANCE")
    assert not entrance.windows and {d.wall for d in entrance.doors} == {"back", "right"}


def test_open_plan_rooms_share_an_undrawn_boundary():
    rooms, boundary = synthetic()
    boundary[108:392, 250:254] = 0  # no interior wall: one area, two printed rooms
    boundary[100:108, 120:180] = WALL
    flat = build(maps=(rooms, boundary))
    named = {r.name: r for r in flat.rooms}
    assert set(named) == {"BEDROOM", "LIVING ROOM"}
    assert [s.wall for s in named["BEDROOM"].open] == ["right"]
    assert [s.wall for s in named["LIVING ROOM"].open] == ["left"]


def test_without_printed_sizes_the_door_sets_the_scale():
    flat = build([])
    assert flat.scale.source == "doors" and len(flat.rooms) == 2
    assert all(not r.printed for r in flat.rooms)


def test_without_walls_nothing_is_built():
    flat = build(maps=(np.zeros((512, 512), int), np.zeros((512, 512), int)))
    assert not flat.rooms and flat.warnings


@pytest.fixture
def client():
    yield TestClient(api.app)
    api.app.dependency_overrides = {}


def test_endpoint(client):
    api.app.dependency_overrides[api.get_segmenter] = FakeSegmenter
    api.app.dependency_overrides[api.get_reader] = lambda: None
    data = client.post("/v1/apartment", json={"image": png(1024, 512)}).json()
    assert data["model"] == "fake" and len(data["rooms"]) == 2 and data["walls"]
    assert client.post("/v1/apartment", json={"image": "bm90IGFuIGltYWdl"}).status_code == 422
