"""Clean-up of recognised walls and floors."""
import numpy as np
import pytest

from ai.apartment import fit_floors, join_walls
from ai.floorplan import OPENING
from ai.schemas import Apartment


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
                     rooms=[dict(id="a", name="Bedroom", x=.05, z=0, width=4, length=4, printed=True,
                                 doors=[dict(wall="back", width=.9, offset=1.45)]),
                            dict(id="b", name="Hall", x=4, z=0, width=4, length=4)])
    fit_floors(plan)
    a, b = plan.rooms
    assert not a.printed and a.note
    assert a.x == .2 and a.x + a.width == pytest.approx(b.x)
    assert a.x + a.doors[0].offset == pytest.approx(1.5)
