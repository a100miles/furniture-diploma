"""Whole-apartment reconstruction on the synthetic two-room CNN output from test_floorplan."""
import numpy as np
import pytest
from fastapi.testclient import TestClient
from PIL import Image

from ai import api
from ai.apartment import reconstruct, wall_boxes
from ai.tests.test_floorplan import WALL, FakeReader, FakeSegmenter, network, png, synthetic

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


def test_a_drawn_partition_becomes_a_wall_and_shrinks_the_room_it_cuts():
    # A grey line from the top wall to the bottom wall, 100 image px into the bedroom: a wardrobe.
    image = Image.new("RGB", (1024, 512), "white")
    image.paste((110, 110, 110), (198, 108, 201, 392))
    flat = reconstruct(image, FakeSegmenter(), FakeReader(LINES))
    assert flat.scale.labels_used == 2  # the partition does not change the scale
    assert any(w.x1 - w.x0 < .1 and w.z1 - w.z0 > 2.5 for w in flat.walls)
    bedroom = next(r for r in flat.rooms if r.name == "BEDROOM")
    assert not bedroom.printed and "wardrobe" in bedroom.note
    # Rooms may end up to 3 cells past a wall, the tolerance for ragged CNN wall edges.
    assert 2.9 <= bedroom.width <= 3.1 and bedroom.length == pytest.approx(2.84, abs=.05)


def test_dashed_lines_and_short_strokes_are_not_partitions():
    image = Image.new("RGB", (1024, 512), "white")
    for y in range(108, 392, 8):
        image.paste((110, 110, 110), (198, y, 201, y + 4))  # dashed
    image.paste((110, 110, 110), (600, 150, 603, 220))       # a door leaf, 0.7 m
    flat = reconstruct(image, FakeSegmenter(), FakeReader(LINES))
    assert all(w.x1 - w.x0 >= .05 for w in flat.walls)
    assert next(r for r in flat.rooms if r.name == "BEDROOM").printed


def test_a_door_can_end_at_a_perpendicular_wall():
    rooms, boundary = synthetic()
    boundary[108:204, 340:344] = WALL   # a cupboard side wall in the living room, ending at y=204
    boundary[200:204, 380:442] = WALL   # its front wall, from the outer wall to x=380
    flat = build(maps=(rooms, boundary))
    doors = [o for o in flat.openings if o.kind == "door"]
    # 36 model px between them at 2 cm each.
    assert any(o.x1 - o.x0 == pytest.approx(.72, abs=.03) and o.z1 - o.z0 < .1 for o in doors)


def test_a_door_between_two_wall_ends_level_with_each_other():
    rooms, boundary = synthetic()
    boundary[280:284, 58:120] = WALL    # a closet in the bedroom: two walls from the outer wall,
    boundary[350:354, 58:120] = WALL    # both stopping at x=120
    flat = build(maps=(rooms, boundary))
    doors = [o for o in flat.openings if o.kind == "door"]
    assert any(o.z1 - o.z0 == pytest.approx(.66, abs=.03) and o.x1 - o.x0 < .1 for o in doors)


def test_large_images_are_reduced_and_reported_in_their_own_pixels():
    # OCR reads the reduced 1100 x 550 image, so the fake reader answers in its pixels.
    big = Image.new("RGB", (2200, 1100), "white")
    lines = [(t, x * 1100 / 1024, y * 1100 / 1024) for t, x, y in LINES]
    flat = reconstruct(big, FakeSegmenter(), FakeReader(lines))
    small = build()
    assert (flat.width, flat.length, len(flat.rooms)) == (small.width, small.length, len(small.rooms))
    # Reported in the 2200 px input's pixels: 1024 / 2200 of a working-size pixel each.
    assert flat.scale.metres_per_pixel == pytest.approx(small.scale.metres_per_pixel * 1024 / 2200, rel=.02)
    assert flat.image["x"] == pytest.approx(small.image["x"] * 2200 / 1024, rel=.02)


# The network keeps the proportions, so here one view pixel is one image pixel, 2 cm.
SQUARE = Image.new("RGB", (512, 512), "white")


def test_our_networks_marks_are_the_doors_and_windows():
    def change(parts, rooms):
        parts[280:330, 250:254] = 0  # a break without a mark is no door
    flat = reconstruct(SQUARE, network(change=change))
    assert flat.scale.source == "learned"
    assert sorted((o.kind, round(max(o.x1 - o.x0, o.z1 - o.z0), 2)) for o in flat.openings) == [("door", 1.2), ("window", 1.2)]
    bedroom = next(r for r in flat.rooms if r.name == "Bedroom")
    assert [d.wall for d in bedroom.doors] == ["right"] and [w.wall for w in bedroom.windows] == ["back"]
    assert bedroom.width == pytest.approx(3.84, abs=.1) and bedroom.length == pytest.approx(5.68, abs=.1)


def test_a_printed_room_keeps_its_size_when_walls_are_drawn_too_thick():
    # The labels say 3.90 x 5.74 and 3.82 x 5.74 m; the walls leave 6 cm less.
    lines = [("BEDROOM", 150, 225), ("3900 x 5740", 150, 250), ("LIVING ROOM", 350, 225), ("3820 x 5740", 350, 250)]
    flat = reconstruct(SQUARE, network(), FakeReader(lines))
    sizes = {r.name: (r.width, r.length, r.printed) for r in flat.rooms}
    assert sizes == {"BEDROOM": (3.9, 5.74, True), "LIVING ROOM": (3.82, 5.74, True)}
    for r in flat.rooms:
        assert not any(b.x0 < r.x + r.width - .002 and b.x1 > r.x + .002 and b.z0 < r.z + r.length - .002 and b.z1 > r.z + .002
                       for b in [*flat.walls, *flat.openings])


def test_a_partition_is_found_where_it_is_drawn_on_a_wide_plan():
    # 1024 x 600: the view is padded below, so rows and columns share one step of 2 px.
    image = Image.new("RGB", (1024, 860), "white")
    image.paste((110, 110, 110), (216, 216, 219, 784))
    lines = [("BEDROOM", 330, 480), ("3840 x 5680", 330, 500), ("LIVING ROOM", 700, 480), ("3760 x 5680", 700, 500)]
    flat = reconstruct(image, network(), FakeReader(lines))
    bedroom = next(r for r in flat.rooms if r.name == "BEDROOM")
    assert bedroom.width == pytest.approx(2.8, abs=.1) and bedroom.length == pytest.approx(5.68, abs=.1)


def test_a_pillar_does_not_thicken_the_whole_wall():
    walls = np.zeros((512, 512), bool)
    walls[100:108, 50:450] = True
    walls[108:140, 400:450] = True
    boxes = wall_boxes(walls, 8)
    covered = np.zeros_like(walls)
    for b in boxes:
        covered[b.y0:b.y1, b.x0:b.x1] = True
    assert (covered & ~walls).sum() == 0 and (walls & ~covered).sum() < 40


def test_a_room_that_matches_on_both_sides_outweighs_single_sides():
    from ai.apartment import vote_scale
    from ai.dimensions import labels
    from ai.floorplan import Box

    def room(w, h, fill=1.):
        return dict(bbox=Box(0, 0, w, h), fill=fill, area=w * h * fill)
    found = labels([("4.00 x 5.00 m", 0, 0), ("3.00 x 3.50 m", 0, 100), ("3.00 x 2.60 m", 0, 200), ("2.60 x 2.60 m", 0, 300)])
    rooms = {1: room(400, 500), 2: room(300, 350), 3: room(334, 286, .7), 4: room(290, 200)}
    mpp, voters = vote_scale({i: [label] for i, label in enumerate(found, start=1)}, rooms, 1, 1)
    assert mpp == pytest.approx(.01) and voters == 2
