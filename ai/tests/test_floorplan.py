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
    data = client.post("/v1/floorplan", json={"image": "data:image/jpeg;base64," + png(fmt="JPEG")}).json()
    assert data["image_width"] == 512 and len(data["rooms"]) == 2 and data["model"] == "fake"


def test_endpoint_rejects_bad_images_and_reports_a_missing_model(client):
    api.app.dependency_overrides[api.get_segmenter] = FakeSegmenter
    assert client.post("/v1/floorplan", json={"image": "x" * 40}).status_code == 422

    def missing():
        raise Unavailable("The floor plan model is not installed. Run ai/convert_floorplan.py.")

    api.app.dependency_overrides[api.get_segmenter] = missing
    response = client.post("/v1/floorplan", json={"image": png()})
    assert response.status_code == 503 and "not installed" in response.json()["detail"]


def test_segmenter_without_a_model_file_is_unavailable(tmp_path):
    with pytest.raises(Unavailable):
        floorplan.Segmenter(tmp_path / "missing.onnx")
