# Validator: hard rules

Normative. The validator takes a `ValidationInput` and returns a list of `Violation`. An empty list means the scene is valid. Every implementation must return the same violations for the fixtures in `fixtures/validator/`.

Read `conventions.md` first.

## Input

```jsonc
{
  "room": { "polygon_mm": [...], "height_mm": 2700, "openings": [...], "obstacles": [...] },
  "config": { "walkway_mm": 600, "window_zone_mm": 500, "grid_mm": 50,
              "clear_height_mm": 2000, "door_margin_mm": 20, "door_height_mm": 2000 },   // all optional, these are the defaults
  "bodies": [
    { "id": "n1", "role": "bed", "dims_mm": [1600, 2000, 900], "bottom_mm": 0,
      "pose": { "x_mm": 2000, "z_mm": 1000, "rot_deg": 0 },
      "rects_mm": [], "mirror": false,
      "zones":  [ { "side": "left", "depth_mm": 500, "companions": ["nightstand"], "any_of": "" } ],
      "access": [ { "side": "front", "depth_mm": 600 } ],
      "price_kzt": 250000, "ships_assembled": false, "owned": false }
  ],
  "budget_kzt": 900000        // optional
}
```

## Output

`[{ "rule": "H2", "nodes": ["n1", "n2"], "measured_mm": 120, "required_mm": 0, "detail": "" }]`

- `nodes` are body ids and room elements written as `door:<opening index>`, `window:<opening index>`, `obstacle:<id>`, sorted ascending as strings.
- The list is sorted by `rule`, then by `nodes` joined with `,`, then by `detail`. Identical entries are reported once.
- `measured_mm` and `required_mm` are filled for H7 only, where they hold KZT (total and budget).
- Fixtures compare only the set of `(rule, nodes)` pairs. `measured_mm`, `required_mm` and `detail` are informative.

## Geometry definitions

- **Footprint** of a body: its local rectangles (`rects_mm`, mirrored if `mirror`, or the bounding box when empty) transformed by the pose.
- **Overlap** always means an intersection of positive area. Touching edges or corners do not overlap.
  - Both rotations multiples of 90: exact integer rectangles; `a` and `b` overlap iff `a.x0 < b.x1 && b.x0 < a.x1 && a.z0 < b.z1 && b.z0 < a.z1`.
  - Otherwise: separating axis test on the two quads in float64; they overlap iff the penetration on every axis exceeds 0.5 mm.
- **Vertical extent** of a body: `[bottom_mm, bottom_mm + h)`. Two extents meet iff `a.bottom < b.top && b.bottom < a.top`.
- **Inside the room** for a rectangle or quad `q`: (a) every corner of `q` is inside the polygon or on its boundary; (b) no polygon vertex lies strictly inside `q`; (c) no edge of `q` properly crosses a polygon edge (crossing at interior points of both); (d) the centre of `q` is inside the polygon or on its boundary (without it, a rectangle that exactly fills a pocket outside a U-shaped room would pass). Use a tolerance of 0.5 mm for rotated quads and exact arithmetic for axis-aligned ones.
- **Wall strip** of an opening with depth `k`: the rectangle spanning `[offset_mm - width_mm/2, offset_mm + width_mm/2]` along the wall and `[0, k]` along the inward normal. For an odd `width_mm` the half width is rounded up, so the strip grows by 0.5 mm on each side.
- `door:<i>` and `window:<i>` use the index of the opening in `room.openings`.
- Malformed elements are ignored, not errors: a zone or access entry with an unknown side or a non-positive depth, an opening on a wall that does not exist, a rectangle without area.
- The validator expects a normalized room (`conventions.md`, section 2).

## Rules

| Rule | Violated when | `nodes` |
|------|---------------|---------|
| **H1** inside room | any footprint rectangle of a body is not inside the room | `[body]` |
| **H2** no overlap | two bodies have overlapping footprints and meeting vertical extents; or a body and an obstacle do (obstacle extent `[bottom_mm, top_mm)`) | `[a, b]` or `[body, obstacle:<id>]` |
| **H3** door swing | a body's footprint overlaps the wall strip of depth `width_mm` of a door with `opens = in` (also when `opens` is absent), and `bottom_mm` is below the door height | `[body, door:<i>]` |
| **H4** window zone | a body's top `bottom_mm + h` is above the window's `sill_mm` and its footprint overlaps the window's wall strip of depth `window_zone_mm` | `[body, window:<i>]` |
| **H5** use zones | see below | see below |
| **H6** circulation | see below | see below |
| **H7** budget | `budget_kzt` is given and the sum of `price_kzt` over bodies with `owned = false` exceeds it | `[]`, `measured_mm` = total, `required_mm` = budget |
| **H8** delivery | a body with `ships_assembled = true` and `owned = false` fits through no door. With its dimensions sorted `a <= b <= c`, it fits a door iff `a <= width_mm - door_margin_mm` and `b <= door height`. Skipped when the room has no door. | `[body]` |

Doors with `opens = out` or `none` have no swing zone; rule H6 still requires that a person can stand in them.

### H5 use zones

A zone is the side rectangle (conventions, section 1) of depth `depth_mm` on `side`, transformed by the body's pose. A zone **fails** when

1. it is not inside the room, or
2. it overlaps the footprint of another body whose `bottom_mm` is below `clear_height_mm` and whose `role` is not in the zone's `companions`, or
3. it overlaps an obstacle that is not `walkable` and whose `bottom_mm` is below `clear_height_mm`.

Zones may overlap other zones, door strips and window strips.

- A zone with an empty `any_of`: one violation `[owner]` with `detail = "zone_outside_room"` for cause 1, and one violation `[owner, intruder]` per intruding body or obstacle for causes 2 and 3.
- Zones of one body that share a non-empty `any_of` key form a group. If at least one zone of the group does not fail, nothing is reported. If all fail: one violation `[owner]` with `detail = "any_of:<key>"`.

### H6 circulation

Defined for rectilinear rooms. For any other room return one violation `{rule: "H6", nodes: [], detail: "unsupported_room"}`.

1. **Grid.** Let `B` be the bounding rectangle of the room polygon and `g = grid_mm`. Cell `(i, j)` is the square `[B.x0 + i*g, B.x0 + (i+1)*g] x [B.z0 + j*g, B.z0 + (j+1)*g]`, for `i < ceil(width / g)`, `j < ceil(length / g)`.
2. **Blocked cells.** A cell is blocked if it is not inside the room, or it overlaps (positive area) the footprint of a body with `bottom_mm < clear_height_mm`, or a not `walkable` obstacle with `bottom_mm < clear_height_mm`.
3. **Walker.** `k = ceil(walkway_mm / g)`. A *position* `(i, j)` is the block of `k x k` cells whose lowest cell is `(i, j)`. It is passable iff none of its cells is blocked (use a summed-area table). Positions are 4-connected: `(i, j)` is adjacent to `(i±1, j)` and `(i, j±1)`.
4. **Door seeds.** For door `d` on wall `w` with frame `O, D, N`, the seed rectangle spans `[offset_mm - m/2 - g, offset_mm + m/2 + g]` along the wall, with `m = max(width_mm, k*g)`, and `[0, k*g + g]` along the normal. The seeds of `d` are the passable positions whose `k x k` square lies inside the seed rectangle. In words: the walker stands in the doorway, touching the door wall.
5. **Reach.** `reach(d)` is the set of positions connected to a seed of `d`.
6. **Accessibility.** A body with a non-empty `access` list is accessible from door `d` iff some position in `reach(d)` has a square that overlaps (positive area) at least one of the body's access rectangles. An access rectangle is the side rectangle of depth `depth_mm` on `side`, transformed by the pose.
7. **Violations.** For every door `d` (in opening order):
   - no seed: one violation `[door:<i>]` with `detail = "door_blocked"`, and nothing more for this door;
   - otherwise one violation `[body, door:<i>]` for each body with access zones that is not accessible from `d`.
   Bodies with an empty `access` list are not checked. A room without doors produces no H6 violations.

The algorithm uses integers only for scenes whose rotations are multiples of 90, so implementations must agree exactly on such scenes.

## Completeness (not a hard rule)

`C1`: every required slot of the Design Graph has at least `count_min` nodes. It is computed on the graph, reported next to the violations, and never mixed with validity: an empty room is valid and incomplete.

## Fixture format

One JSON file per case in `fixtures/validator/`:

```jsonc
{ "name": "bed_overlaps_nightstand",
  "why": "the nightstand is 100 mm inside the bed footprint",
  "input": { /* ValidationInput */ },
  "expected": [ { "rule": "H2", "nodes": ["bed", "ns"] } ] }
```

Expected values are derived by hand from this document and explained in `why`, never copied from an implementation's output.
