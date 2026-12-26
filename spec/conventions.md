# Conventions and attachments

Normative for every implementation (Go engine, TypeScript client, Python tools). The Go package `core/internal/designer/model` is the reference implementation of this file; its tests pin the conventions.

## 1. Units and frames

- Lengths: integer millimetres. Rotation: integer degrees. Prices: integer KZT.
- Item dimensions `dims_mm = [w, d, h]`: `w` runs along the wall the item backs onto, `d` is the depth into the room, `h` the height. `w` and `d` are even numbers, so the centre of the bounding box is integral.
- Floor plane: `x` to the right, `z` towards the viewer (down in plan view).
- `pose = {x_mm, z_mm, rot_deg}` is the centre of the item's bounding box and its rotation.
- Rotation 0: the front faces `+z`. Rotation equals three.js `rotation.y`, so the front direction is `(sin r, cos r)`: 90 faces `+x`, 180 faces `-z`, 270 faces `-x`.
- Item local frame: `+z` is the front, `+x` is the **right** side as seen by a person standing in front of the item and facing it, `-x` is the **left** side.

  `world = pos + lx * (cos r, -sin r) + lz * (sin r, cos r)`

  | rot | (lx, lz) maps to |
  |-----|------------------|
  | 0   | (x + lx, z + lz) |
  | 90  | (x + lz, z - lx) |
  | 180 | (x - lx, z - lz) |
  | 270 | (x - lz, z + lx) |

- Bounding box in the local frame: `[-w/2, w/2] x [-d/2, d/2]`. The back is at `lz = -d/2`.
- Footprint: by default the bounding box. An L-shaped product has `rects_mm`, two local rectangles `[x0, z0, x1, z1]` inside the bounding box, given with the chaise on the right. `mirror: true` mirrors them (`x -> -x`). Zones are never mirrored.
- A *side rectangle* of depth `k` is attached to one side of the bounding box and spans that side: front `[-w/2, d/2, w/2, d/2 + k]`, back `[-w/2, -d/2 - k, w/2, -d/2]`, right `[w/2, -d/2, w/2 + k, d/2]`, left `[-w/2 - k, -d/2, -w/2, d/2]`.

## 2. Room

- `polygon_mm`: vertices `[x, z]` ordered so that for an edge with direction `(dx, dz)` the inward normal is `(-dz, dx)`. Equivalently the shoelace sum `sum(x_i * z_(i+1) - x_(i+1) * z_i)` is positive. `[[0,0],[W,0],[W,L],[0,L]]` is in the right order. `Room.Normalize()` reverses a polygon given the other way; indices always refer to the normalized order.
- **Wall `i`** is the edge from vertex `i` to vertex `i+1` (the last wall closes the polygon). Its frame: origin `O` = vertex `i`, unit direction `D`, unit inward normal `N = (-D.z, D.x)`, length.
- An item with its back against wall `i` has `rot = atan2(N.x, N.z)`; its local `+x` then equals `D`. For the rectangle above: wall 0 (`z = 0`) gives rot 0, wall 1 (`x = W`) gives 270, wall 2 (`z = L`) gives 180, wall 3 (`x = 0`) gives 90.
- Opening (`door` or `window`): `wall`, `offset_mm` = distance along the wall from vertex `i` to the **centre** of the opening, `width_mm`; window: `sill_mm`; door: `opens` = `in` (default), `out` or `none`, `height_mm` (default 2000).
- Obstacle: `id`, world rectangle `rect_mm`, `bottom_mm`, `top_mm`, optional `walkable`. A walkable obstacle is an area that must stay free of furniture (rule H2) but blocks neither a person (H6) nor a use zone (H5).
- Version 1 supports rectilinear rooms (every wall axis-aligned): rectangles and L-shapes.

## 3. Attachments

A node stores an `attach` object; its pose is a pure function of the attachment, the room, the reference node's pose and dimensions, and its own dimensions `(w, d)`. Results are rounded to the nearest millimetre (half away from zero). Attachments form a forest: evaluate references before dependents; a cycle or a missing reference is an error.

Let `(wR, dR)`, `PR`, `rR` be the reference node's dimensions, pose and rotation, and `L2W(P, lx, lz)` the local-to-world map of section 1.

| kind | fields | pose |
|------|--------|------|
| `wall` | `wall`, `anchor_mm`, `align` (`start`, `center`, `end`), `gap_mm`, `snap` | `s = anchor_mm + (w/2 for start, 0 for center, -w/2 for end)`; `pos = O + D*s + N*(gap_mm + d/2)`; `rot` = wall rotation |
| `beside` | `ref`, `side` (`left`, `right`), `align` (`back`, `front`, `center`), `gap_mm` | `lx = +(wR/2 + gap_mm + w/2)` for right, negative for left; `lz = -dR/2 + d/2` for back, `dR/2 - d/2` for front, `0` for center; `pos = L2W(PR, lx, lz)`; `rot = rR` |
| `front_of` | `ref`, `gap_mm`, `offset_mm`, `facing` (`same` default, `ref`) | `pos = L2W(PR, offset_mm, dR/2 + gap_mm + d/2)`; `rot = rR` for same, `rR + 180` for ref |
| `opposite` | `ref`, `wall`, `offset_mm`, `gap_mm` | wall frame `O, D, N` of `wall`; requires `N . front(rR) < 0`; `s = (PR - O) . D + offset_mm`; `pos = O + D*s + N*(gap_mm + d/2)`; `rot` = wall rotation |
| `free` | `x_mm`, `z_mm`, `rot_deg` | as given |

Notes:

- `wall` with `align: start` puts the item's left edge (as seen from the front) at `anchor_mm`; `end` puts its right edge there. `anchor_mm = 0, align: start` is flush to the wall's first corner; `anchor_mm = wall length, align: end` is flush to its second corner; `anchor_mm = wall length / 2, align: center` is centred. Because the anchor is independent of the item's width, changing the product keeps the item flush or centred.
- `snap` is a label that records why the anchor was chosen (`corner_start`, `corner_end`, `wall_center`, `window_center`, `opening_edge`, `beside_node`, `lattice`, `manual`). It does not affect the pose.
- `beside` and `front_of` items face the same way as their reference unless `facing: ref` is set, in which case the item's front points at the reference (an office chair at a desk, an armchair opposite a sofa).
- Defaults: an empty `align` means `start` for `wall` and `back` for `beside`; an empty `facing` means `same`. `beside.side` has no default. Any other unknown value is an error.
- `wall` and `opposite` are errors when the item would reach past either end of the wall (`s - w/2 < 0` or `s + w/2 >` wall length): attached to a wall means standing on it, not on the line through it.
- `opposite` is an error when the wall does not face the reference, including the perpendicular case (`N . front(rR) >= 0`).
- Node ids are unique; a duplicate id is an error.
- Reserved kinds for later layers: `under`, `on_top`, `wall_above`.
