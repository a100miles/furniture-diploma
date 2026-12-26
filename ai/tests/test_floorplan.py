"""Floor plan geometry on a synthetic CNN output: no model file or GPU needed."""
import base64
import io

import numpy as np
import pytest
from fastapi.testclient import TestClient
from PIL import Image

from ai import api, floorplan
from ai.index import Unavailable

WALL, OPENING = floorplan.WALL, floorplan.OPENING


def synthetic():
    """Two rooms side by side in a 512 px model grid.

    Outer walls 8 px, interior wall 4 px at x=250..254 with a 60 px doorway at y=180..240.
    A 60 px window (opening class) in the left room's top wall. Bedroom left, living right.
    """
    boundary = np.zeros((512, 512), int)
    boundary[100:108, 50:450] = WALL
    boundary[392:400, 50:450] = WALL
    boundary[100:400, 50:58] = WALL
    boundary[100:400, 442:450] = WALL
    boundary[108:392, 250:254] = WALL
    boundary[180:240, 250:254] = 0
    boundary[100:108, 120:180] = OPENING
    rooms = np.zeros((512, 512), int)
    rooms[108:392, 58:250] = 4
    rooms[108:392, 254:442] = 3
    return rooms, boundary


class FakeSegmenter:
    name = "fake"

    def __init__(self, maps=None):
        self.maps = maps or synthetic()

    def __call__(self, pixels):
        assert pixels.shape == (512, 512, 3) and pixels.dtype == np.float32
        return self.maps


def png(width=512, height=512, fmt="PNG"):
    buffer = io.BytesIO()
    Image.new("RGB", (width, height), "white").save(buffer, fmt)
    return base64.b64encode(buffer.getvalue()).decode()


def test_rooms_doorway_window_and_scale_from_the_door():
    result = floorplan.analyze(Image.new("RGB", (1024, 512), "white"), FakeSegmenter())
    assert [r.type for r in result.rooms] == ["bedroom", "living"]
    # Image is twice as wide as the model grid: the 60 px vertical doorway stays 60 image px tall.
    assert result.scale.metres_per_pixel == pytest.approx(.85 / 60)
    assert result.scale.doors_used == 1 and result.scale.confidence == "low"
    bedroom, living = result.rooms
    assert bedroom.x == pytest.approx(58 * 2) and bedroom.width == pytest.approx(192 * 2)
    assert bedroom.width_m == pytest.approx(round(384 * .85 / 60, 2))
    door = next(o for o in bedroom.openings if o.kind == "door")
    window = next(o for o in bedroom.openings if o.kind == "window")
    assert door.wall == "right" and door.centre == pytest.approx((210 - 108) / 284, abs=.01)
    assert window.wall == "back" and window.span == pytest.approx(60 / 192, abs=.01)
    assert [o.wall for o in living.openings if o.kind == "door"] == ["left"]


class FakeReader:
    def __init__(self, lines):
        self.lines = lines

    def __call__(self, image):
        return self.lines


def test_printed_sizes_set_the_scale_and_their_own_rooms():
    # Bedroom is 192 x 284 model px = 384 x 284 image px. "3.84 x 2.84" in mm, rotated, inside it.
    lines = [("BEDROOM", 300, 240), ("2840 x 3840", 300, 252), ("ENTRANCE", 900, 480)]
    result = floorplan.analyze(Image.new("RGB", (1024, 512), "white"), FakeSegmenter(), FakeReader(lines))
    bedroom, living = result.rooms
    assert result.scale.source == "printed" and result.scale.labels_used == 1
    assert result.scale.confidence == "medium" and "2840 x 3840" in result.scale.basis
    assert result.scale.metres_per_pixel == pytest.approx(.01)
    assert bedroom.printed and (bedroom.width_m, bedroom.length_m) == (3.84, 2.84)
    assert not living.printed and living.width_m == pytest.approx(3.76)
    assert any("read from text" in w for w in result.warnings)


def test_labels_on_walls_or_against_the_room_shape_are_ignored():
    on_wall = ("3.0 x 3.0 m", 2 * 252, 250)       # the interior wall at model x 250..254
    wrong_shape = ("1.0 x 9.0 m", 300, 250)       # a 1 x 9 m room cannot be drawn 384 x 284
    result = floorplan.analyze(Image.new("RGB", (1024, 512), "white"), FakeSegmenter(),
                               FakeReader([on_wall, wrong_shape]))
    assert result.scale.source == "doors" and not any(r.printed for r in result.rooms)


def test_ocr_failure_keeps_the_door_scale():
    def broken(image):
        raise Unavailable("OCR failed.")

    result = floorplan.analyze(Image.new("RGB", (1024, 512), "white"), FakeSegmenter(), broken)
    assert result.scale.source == "doors" and any("OCR failed" in w for w in result.warnings)


def test_closed_wall_falls_back_to_typical_room_areas():
    rooms, boundary = synthetic()
    boundary[180:240, 250:254] = WALL
    result = floorplan.analyze(Image.new("RGB", (512, 512), "white"), FakeSegmenter((rooms, boundary)))
    assert result.scale.doors_used == 0 and result.scale.confidence == "low"
    assert "typical room areas" in result.scale.basis
    assert all(o.kind == "window" for r in result.rooms for o in r.openings)


def test_an_l_shaped_room_uses_its_largest_inner_rectangle():
    rooms, boundary = synthetic()
    boundary[300:392, 58:150] = WALL  # fill the bedroom's lower-left corner
    result = floorplan.analyze(Image.new("RGB", (512, 512), "white"), FakeSegmenter((rooms, boundary)))
    bedroom = next(r for r in result.rooms if r.type == "bedroom")
    assert not bedroom.rectangular and bedroom.width * bedroom.height < 192 * 284
    assert any("not rectangular" in w for w in result.warnings)


def test_nothing_enclosed_reports_no_rooms():
    empty = np.zeros((512, 512), int)
    result = floorplan.analyze(Image.new("RGB", (512, 512), "white"), FakeSegmenter((empty, empty)))
    assert result.rooms == [] and result.scale.confidence == "none"


@pytest.mark.parametrize("data", ["not base64!!", "data:text/plain;base64,aGVsbG8=", png(20, 20),
                                  base64.b64encode(b"GIF89a" + b"0" * 64).decode()])
def test_decode_rejects_bad_images(data):
    with pytest.raises(ValueError):
        floorplan.decode(data)


def test_decode_flattens_transparency_on_white():
    buffer = io.BytesIO()
    Image.new("RGBA", (64, 64), (0, 0, 0, 0)).save(buffer, "PNG")
    image = floorplan.decode("data:image/png;base64," + base64.b64encode(buffer.getvalue()).decode())
    assert image.mode == "RGB" and image.getpixel((5, 5)) == (255, 255, 255)


@pytest.fixture
def client():
    yield TestClient(api.app)
    api.app.dependency_overrides = {}


def test_endpoint_returns_rooms_in_image_pixels(client):
    api.app.dependency_overrides[api.get_segmenter] = FakeSegmenter
    api.app.dependency_overrides[api.get_reader] = lambda: None
    data = client.post("/v1/floorplan", json={"image": "data:image/jpeg;base64," + png(fmt="JPEG")}).json()
    assert data["image_width"] == 512 and len(data["rooms"]) == 2 and data["model"] == "fake"


def test_endpoint_rejects_bad_images_and_reports_a_missing_model(client):
    api.app.dependency_overrides[api.get_segmenter] = FakeSegmenter
    api.app.dependency_overrides[api.get_reader] = lambda: None
    assert client.post("/v1/floorplan", json={"image": "x" * 40}).status_code == 422

    def missing():
        raise Unavailable("The floor plan model is not installed. Run ai/convert_floorplan.py.")

    api.app.dependency_overrides[api.get_segmenter] = missing
    response = client.post("/v1/floorplan", json={"image": png()})
    assert response.status_code == 503 and "not installed" in response.json()["detail"]


def test_segmenter_without_a_model_file_is_unavailable(tmp_path):
    with pytest.raises(Unavailable):
        floorplan.Segmenter(tmp_path / "missing.onnx")


class Session:
    """Stands in for our exported network: the synthetic plan with its doorway marked, 2 cm per view pixel."""
    def __init__(self, scale=.02, spread=.04, change=lambda parts, rooms: None):
        self.scale, self.spread, self.change = scale, spread, change

    def run(self, names, feed):
        assert names == ["boundary", "rooms", "scale"] and feed["image"].shape == (1, 3, 512, 512)
        rooms, old = synthetic()
        parts = np.where(old == WALL, 3, np.where(old == OPENING, 2, 0))
        parts[180:240, 250:254] = 1
        self.change(parts, rooms)
        one_hot = lambda a, n: (np.arange(n)[:, None, None] == a)[None].astype(np.float32)  # noqa: E731
        return one_hot(parts, 4), one_hot(rooms, 9), np.log([[self.scale, self.spread]]).astype(np.float32)


def network(**options):
    net = floorplan.PlanNet.__new__(floorplan.PlanNet)
    net.session = Session(**options)
    return net


def test_our_network_sees_the_plan_in_its_own_proportions():
    image = Image.new("RGB", (1024, 600), (250, 240, 230))
    image.paste((0, 0, 0), (100, 100, 200, 200))
    view, sx, sy = floorplan.prepare(image, padded=True)
    assert sx == sy == 2 and view.shape == (512, 512, 3)
    assert view[75, 75].max() == 0 and view[500, 10] == pytest.approx(np.array([250, 240, 230]) / 255)


def test_our_network_gives_scale_doors_and_windows():
    result = floorplan.analyze(Image.new("RGB", (1024, 1024), "white"), network())
    assert result.scale.source == "learned" and result.scale.confidence == "medium"
    assert result.scale.metres_per_pixel == pytest.approx(.01)  # two image pixels per view pixel
    bedroom, living = result.rooms
    assert bedroom.width_m == pytest.approx(192 * .02, abs=.1) and bedroom.length_m == pytest.approx(284 * .02, abs=.1)
    assert {(o.kind, o.wall) for o in bedroom.openings} == {("door", "right"), ("window", "back")}
    assert floorplan.analyze(Image.new("RGB", (512, 512), "white"), network(spread=.3)).scale.confidence == "low"


def test_printed_areas_beat_the_networks_scale():
    # 192 x 284 and 188 x 284 view pixels at 2.2 cm.
    lines = [("26,4 м²", 150, 250), ("25,8 м²", 340, 250)]
    result = floorplan.analyze(Image.new("RGB", (512, 512), "white"), network(), FakeReader(lines))
    assert result.scale.source == "printed" and result.scale.labels_used == 2
    assert result.scale.metres_per_pixel == pytest.approx(.022, rel=.02)


def test_a_misread_size_does_not_beat_the_network():
    lines = [("13.8 m x 20.4 m", 150, 250)]
    result = floorplan.analyze(Image.new("RGB", (512, 512), "white"), network(), FakeReader(lines))
    assert result.scale.source == "learned" and not any(r.printed for r in result.rooms)


def seen(change=lambda parts, rooms: None):
    return network(change=change)(np.zeros((512, 512, 3), np.float32))


def test_only_narrow_breaks_separate_rooms_when_doors_are_marked():
    def broken(width):
        def change(parts, rooms):
            parts[180:240, 250:254] = 3
            parts[180:180 + width, 250:254] = 0
        reading = seen(change)
        return len(floorplan.segment_rooms(reading, 6)[0])
    assert broken(40) == 2  # .8 m without a mark: a doorway the model missed
    assert broken(65) == 1  # 1.3 m: an open passage


def test_marked_openings_take_the_walls_thickness():
    def change(parts, rooms):
        parts[180:240, 247:258] = 1  # a door drawn wider than its 4 px wall
    reading = seen(change)
    openings = floorplan.model_openings(reading, reading.boundary == WALL, 6)
    assert [(o.door, o.x0, o.y0, o.x1, o.y1) for o in openings] == [(True, 250, 180, 254, 240), (False, 120, 100, 180, 108)]


def test_the_total_floor_area_sets_the_scale_when_rooms_have_no_sizes():
    # Inside the outer walls: 384 x 284 view pixels, at 2.2 cm 52.8 m².
    lines = [("Total area 52,8 м²", 250, 450)]
    result = floorplan.analyze(Image.new("RGB", (512, 512), "white"), network(), FakeReader(lines))
    assert result.scale.source == "printed" and result.scale.metres_per_pixel == pytest.approx(.022, rel=.02)
