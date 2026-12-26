import { BufferAttribute, BufferGeometry, CylinderGeometry, Matrix4, Vector3 } from "three";
import { floors, type Floor } from "../../services/floors";
import { SKIRTING, type Building, type DoorSpot, type Facing, type WindowSpot } from "./building";
import { casement, type Point } from "./windowLight";

/** Below this height nothing is cut away. */
export const LOW = .22;
/** The bottom of a piece that shows only on top of a lowered wall. */
const MARK = -1;
const VENEER = 1.83; // metres in one repeat of the wood texture

const v = new Vector3(), n = new Vector3();

/**
 * Collects the parts of one material into a single geometry. Every vertex knows the side its wall
 * is on and where its own piece starts, so the vertex shader can lower a wall and drop what was above.
 */
export class Parts {
  private positions: number[] = [];
  private normals: number[] = [];
  private uvs: number[] = [];
  private colors: number[] = [];
  private cuts: number[] = [];
  private indices: number[] = [];
  /** Where the next parts go, and which wall they belong to. */
  at = new Matrix4();
  facing: Facing = [0, 0];

  private vertex(uv: readonly [number, number], tone: Point, base: number) {
    v.applyMatrix4(this.at);
    n.transformDirection(this.at);
    this.positions.push(v.x, v.y, v.z);
    this.normals.push(n.x, n.y, n.z);
    this.uvs.push(uv[0], uv[1]);
    this.colors.push(...tone);
    this.cuts.push(this.facing[0], this.facing[1], base);
    return this.positions.length / 3 - 1;
  }

  /**
   * A box around `centre` with bevelled edges, which is what catches light on real joinery.
   * `grain` is the axis the wood runs along. Texture coordinates are in metres.
   */
  box(centre: Point, size: Point, { bevel = .002, grain = 1, base }: { bevel?: number; grain?: 0 | 1 | 2; base?: number } = {}) {
    const half = size.map(s => s / 2) as Point;
    const r = Math.min(bevel, ...half.map(h => h * .9));
    const bottom = base ?? v.set(centre[0], centre[1] - half[1], centre[2]).applyMatrix4(this.at).y;
    // Different boards, not one sheet: shift the pattern by the part's own position.
    const shift = (centre[0] * 7.3 + centre[1] * 3.1 + centre[2] * 5.7) % 1;
    const corner: number[] = new Array(24);
    for (let axis = 0; axis < 3; axis++) {
      const [a, b] = [0, 1, 2].filter(i => i !== axis) as [number, number];
      for (const side of [-1, 1]) {
        for (const sa of [-1, 1]) for (const sb of [-1, 1]) {
          const p: Point = [0, 0, 0];
          p[axis] = side * half[axis];
          p[a] = sa * (half[a] - r);
          p[b] = sb * (half[b] - r);
          v.set(centre[0] + p[0], centre[1] + p[1], centre[2] + p[2]);
          n.set(axis === 0 ? side : 0, axis === 1 ? side : 0, axis === 2 ? side : 0);
          const lengthwise = grain === axis ? a : grain, across = lengthwise === a ? b : a;
          corner[slot(axis, side, axis === 0 ? 0 : sa, axis === 0 ? sa : axis === 1 ? 0 : sb, axis === 2 ? 0 : sb)] =
            this.vertex([(p[across] / VENEER + shift), p[lengthwise] / VENEER + shift * 1.7], [1, 1, 1], bottom);
        }
      }
    }
    const at = (axis: number, x: number, y: number, z: number) => {
      const s = [x, y, z];
      return corner[slot(axis, s[axis], axis === 0 ? 0 : x, axis === 1 ? 0 : y, axis === 2 ? 0 : z)];
    };
    const quad = (p: number, q: number, s: number, t: number, flip: boolean) => flip
      ? this.indices.push(p, s, q, p, t, s) : this.indices.push(p, q, s, p, s, t);
    for (const s of [-1, 1]) {
      quad(at(0, s, -1, -1), at(0, s, 1, -1), at(0, s, 1, 1), at(0, s, -1, 1), s < 0);
      quad(at(1, -1, s, -1), at(1, -1, s, 1), at(1, 1, s, 1), at(1, 1, s, -1), s < 0);
      quad(at(2, -1, -1, s), at(2, 1, -1, s), at(2, 1, 1, s), at(2, -1, 1, s), s < 0);
    }
    if (r < 5e-4) return;
    for (const p of [-1, 1]) for (const q of [-1, 1]) {
      const flip = p * q < 0;
      quad(at(0, p, q, -1), at(1, p, q, -1), at(1, p, q, 1), at(0, p, q, 1), flip);
      quad(at(1, -1, p, q), at(2, -1, p, q), at(2, 1, p, q), at(1, 1, p, q), flip);
      quad(at(2, p, -1, q), at(0, p, -1, q), at(0, p, 1, q), at(2, p, 1, q), flip);
      for (const s of [-1, 1]) {
        if (p * q * s > 0) this.indices.push(at(0, p, q, s), at(1, p, q, s), at(2, p, q, s));
        else this.indices.push(at(0, p, q, s), at(2, p, q, s), at(1, p, q, s));
      }
    }
  }

  /** A ready-made shape, moved by `place` before the current transform. */
  shape(geometry: BufferGeometry, place: Matrix4, base?: number) {
    const { position, normal, uv } = geometry.attributes;
    const was = this.at;
    this.at = was.clone().multiply(place);
    geometry.computeBoundingBox();
    const bottom = base ?? geometry.boundingBox!.clone().applyMatrix4(this.at).min.y;
    const start = this.positions.length / 3;
    for (let i = 0; i < position.count; i++) {
      v.fromBufferAttribute(position as BufferAttribute, i);
      n.fromBufferAttribute(normal as BufferAttribute, i);
      this.vertex(uv ? [uv.getX(i), uv.getY(i)] : [0, 0], [1, 1, 1], bottom);
    }
    if (geometry.index) for (const i of geometry.index.array) this.indices.push(start + i);
    else for (let i = 0; i < position.count; i++) this.indices.push(start + i);
    geometry.dispose();
    this.at = was;
  }

  /** One flat face from its corners, counter-clockwise from the front. */
  face(corners: Point[], normal: Point, uv: [number, number][], tone: Point = [1, 1, 1], base = 0) {
    const [p, q, r, s] = corners.map((c, i) => {
      v.set(...c);
      n.set(...normal);
      return this.vertex(uv[i], tone, base);
    });
    this.indices.push(p, q, r, p, r, s);
  }

  build() {
    const g = new BufferGeometry();
    g.setAttribute("position", new BufferAttribute(new Float32Array(this.positions), 3));
    g.setAttribute("normal", new BufferAttribute(new Float32Array(this.normals), 3));
    g.setAttribute("uv", new BufferAttribute(new Float32Array(this.uvs), 2));
    g.setAttribute("color", new BufferAttribute(new Float32Array(this.colors), 3));
    g.setAttribute("cut", new BufferAttribute(new Float32Array(this.cuts), 3));
    g.setIndex(this.indices);
    g.computeBoundingSphere();
    return g;
  }
}

/** Index of a box corner on the face across `axis`; the coordinate along that axis is passed as 0. */
function slot(axis: number, side: number, x: number, y: number, z: number) {
  const bits = [x, y, z].filter((_, i) => i !== axis).map(s => s > 0 ? 1 : 0);
  return axis * 8 + (side > 0 ? 4 : 0) + bits[0] * 2 + bits[1];
}

const place = (s: { x: number; z: number; rotation: number }) =>
  new Matrix4().makeRotationY(s.rotation).setPosition(s.x, 0, s.z);

const CASING = { width: .07, depth: .014 };

/** A panelled leaf in a lined opening, with casings on both faces of the wall. */
function door({ width, depth, height: h, angle, ...at }: DoorSpot, paint: Parts, wood: Parts, metal: Parts) {
  const spot = place(at), lining = .028, gap = .003;
  for (const p of [paint, wood, metal]) {
    p.at = spot;
    p.facing = at.facing;
  }
  for (const side of [-1, 1]) {
    paint.box([side * (width - lining) / 2, h / 2, -depth / 2], [lining, h, depth + .004]);
    paint.box([side * (width / 2 - lining - .006), (h - lining) / 2, -.058], [.012, h - lining, .026]);
    for (const z of [-depth - CASING.depth / 2, CASING.depth / 2]) {
      paint.box([side * (width / 2 - .01 + CASING.width / 2), (h + CASING.width - .01) / 2, z],
        [CASING.width, h + CASING.width - .01, CASING.depth], { bevel: .004 });
    }
  }
  paint.box([0, h - lining / 2, -depth / 2], [width - 2 * lining, lining, depth + .004]);
  paint.box([0, h - lining - .006, -.058], [width - 2 * lining, .012, .026]);
  for (const z of [-depth - CASING.depth / 2, CASING.depth / 2]) {
    paint.box([0, h - .01 + CASING.width / 2, z], [width - .02, CASING.width, CASING.depth], { bevel: .004 });
  }

  const leaf = width - 2 * lining - 2 * gap, tall = h - lining - gap - .008, thick = .04;
  const hinge = spot.clone()
    .multiply(new Matrix4().makeTranslation(-width / 2 + lining + gap, .008, 0))
    .multiply(new Matrix4().makeRotationY(-angle * Math.PI / 180))
    .multiply(new Matrix4().makeTranslation(0, 0, -thick / 2 - .002));
  wood.at = metal.at = hinge;
  const stile = Math.min(.11, leaf * .16), rails = [.17, .12, .11], lock = tall * .46;
  for (const x of [stile / 2, leaf - stile / 2]) wood.box([x, tall / 2, 0], [stile, tall, thick], { bevel: .003 });
  const inner = leaf - 2 * stile;
  const levels = [[0, rails[0]], [lock - rails[1] / 2, lock + rails[1] / 2], [tall - rails[2], tall]];
  for (const [a, b] of levels) wood.box([leaf / 2, (a + b) / 2, 0], [inner, b - a, thick - .001], { bevel: .003, grain: 0 });
  for (let i = 0; i < 2; i++) {
    const a = levels[i][1], b = levels[i + 1][0];
    wood.box([leaf / 2, (a + b) / 2, 0], [inner, b - a, thick - .022], { bevel: 0 });
    // The raised field of a classic panel.
    wood.box([leaf / 2, (a + b) / 2, 0], [inner - .07, b - a - .07, thick - .01], { bevel: .009 });
  }
  for (const y of [.18, tall * .5, tall - .18]) {
    metal.shape(new CylinderGeometry(.008, .008, .09, 10), new Matrix4().makeTranslation(-.002, y, thick / 2 + .003));
  }
  const grip = Math.min(1, tall * .5);
  for (const side of [-1, 1]) {
    const face = new Matrix4().makeTranslation(leaf - .06, grip, side * thick / 2);
    const turn = new Matrix4().makeRotationX(Math.PI / 2);
    metal.shape(new CylinderGeometry(.026, .026, .008, 24), face.clone().multiply(new Matrix4().makeTranslation(0, 0, side * .004)).multiply(turn));
    metal.shape(new CylinderGeometry(.009, .009, .045, 12), face.clone().multiply(new Matrix4().makeTranslation(0, 0, side * .026)).multiply(turn));
    metal.box([leaf - .06 - .052, grip, side * (thick / 2 + .047)], [.122, .018, .012], { bevel: .005 });
    metal.shape(new CylinderGeometry(.018, .018, .006, 20), face.clone().multiply(new Matrix4().makeTranslation(0, -.085, side * .003)).multiply(turn));
  }
  wood.at = metal.at = spot;
}

/** White casement windows set back in the wall, with a sill board inside and a metal one outside. */
function window({ width, depth, sill, height, ...at }: WindowSpot, all: Shapes) {
  const { paint, wood, metal, glass, view, marks } = all;
  const spot = place(at);
  for (const p of [paint, wood, metal, glass, view, marks]) {
    p.at = spot;
    p.facing = at.facing;
  }
  const { bar, sash, mullion, inner, leaf, light, transom, h, centres } = casement({ width, height });
  const frame = Math.min(.07, depth * .6), z = -depth + Math.min(.03, depth * .15) + frame / 2;
  const front = z + frame / 2;
  const piece = (x: number, y: number, w: number, tall: number, d = frame, dz = 0) =>
    paint.box([x, sill + y, z + dz], [w, tall, d], { bevel: .003 });
  for (const side of [-1, 1]) piece(side * (width - bar) / 2, height / 2, bar, height);
  piece(0, bar / 2, width - 2 * bar, bar);
  piece(0, height - bar / 2, width - 2 * bar, bar);
  if (light > 0) {
    piece(0, transom + bar / 2, inner, bar);
    pane(0, transom + bar + light / 2, inner, light);
  }
  function pane(x: number, y: number, w: number, tall: number) {
    const [a, b, c, d] = [x - w / 2, x + w / 2, sill + y - tall / 2, sill + y + tall / 2];
    glass.face([[a, c, z], [b, c, z], [b, d, z], [a, d, z]], [0, 0, 1], [[0, 0], [1, 0], [1, 1], [0, 1]], [1, 1, 1], c);
  }
  centres.slice(1).forEach(x => piece(x - (leaf + mullion) / 2, bar + h / 2, mullion, h));
  centres.forEach((x, i) => {
    // Sashes stand a little proud of the frame. The middle one of three is fixed.
    const proud = centres.length === 3 && i === 1 ? 0 : .014, y = bar + h / 2;
    for (const side of [-1, 1]) {
      piece(x + side * (leaf - sash) / 2, y, sash, h, frame, proud);
      piece(x, y + side * (h - sash) / 2, leaf - 2 * sash, sash, frame, proud);
    }
    pane(x, y, leaf - 2 * sash, h - 2 * sash);
    if (!proud) return;
    const meeting = centres.length === 1 || i < centres.length / 2 ? 1 : -1;
    const hx = x + meeting * (leaf / 2 - sash / 2), hy = sill + Math.min(y, .62);
    metal.box([hx, hy, front + proud + .004], [.022, .06, .008], { bevel: .003 });
    metal.box([hx, hy - .04, front + proud + .02], [.015, .12, .012], { bevel: .004 });
  });
  if (sill > .15) {
    const reach = -front + .035;
    wood.box([0, sill + .004, (front + .035) / 2], [width + .07, .028, reach], { bevel: .005, grain: 0 });
    metal.box([0, sill - .003, -depth - .012], [width + .04, .012, .07], { bevel: .003 });
  }
  const [a, b] = [-width / 2, width / 2], back = -depth + .004;
  // The landscape runs on from one window of a wall to the next.
  const along = at.x * Math.cos(at.rotation) - at.z * Math.sin(at.rotation);
  view.face([[a, sill, back], [b, sill, back], [b, sill + height, back], [a, sill + height, back]], [0, 0, 1],
    [[along + a, sill], [along + b, sill], [along + b, sill + height], [along + a, sill + height]], [1, 1, 1], sill);
  marks.box([0, .006, -depth / 2], [width, .01, Math.min(.07, depth * .5)], { bevel: 0, base: MARK });
}

type Shapes = Record<"walls" | "paint" | "wood" | "metal" | "glass" | "view" | "marks", Parts>;
export type Geometries = Record<keyof Shapes | "slab", BufferGeometry> & { floors: { floor: Floor; geometry: BufferGeometry }[] };

/** Black marks the section through a wall, which the shader paints in one even colour. */
const SECTION: Point = [0, 0, 0];

/** The whole building as one geometry per material. */
export function buildGeometry(building: Building): Geometries {
  const all = Object.fromEntries((["walls", "paint", "wood", "metal", "glass", "view", "marks"] as const)
    .map(key => [key, new Parts()])) as Shapes;
  // Where two pieces meet, the face between them is only seen when one is lowered: another section.
  const covered = (x: number, z: number, y: number) => building.solids.some(s =>
    x > s.x0 && x < s.x1 && z > s.z0 && z < s.z1 && y > s.y0 && y < s.y1);
  for (const { x0, x1, z0, z1, y0, y1, facing } of building.solids) {
    const { walls } = all;
    walls.facing = facing;
    const side = (a: Point, b: Point, normal: Point, u0: number, u1: number) => {
      const joint = covered((a[0] + b[0]) / 2 + normal[0] * .004, (a[2] + b[2]) / 2 + normal[2] * .004, (y0 + y1) / 2);
      walls.face([[a[0], y0, a[2]], [b[0], y0, b[2]], [b[0], y1, b[2]], [a[0], y1, a[2]]], normal,
        [[u0, y0], [u1, y0], [u1, y1], [u0, y1]], joint ? SECTION : [1, 1, 1], y0);
    };
    side([x0, 0, z1], [x1, 0, z1], [0, 0, 1], x0, x1);
    side([x1, 0, z0], [x0, 0, z0], [0, 0, -1], x1, x0);
    side([x1, 0, z1], [x1, 0, z0], [1, 0, 0], z1, z0);
    side([x0, 0, z0], [x0, 0, z1], [-1, 0, 0], z0, z1);
    walls.face([[x0, y1, z1], [x1, y1, z1], [x1, y1, z0], [x0, y1, z0]], [0, 1, 0],
      [[x0, z1], [x1, z1], [x1, z0], [x0, z0]], y1 > building.height - .01 ? SECTION : [1, 1, 1], y0);
    if (y0 > 0) {
      walls.face([[x0, y0, z0], [x1, y0, z0], [x1, y0, z1], [x0, y0, z1]], [0, -1, 0],
        [[x0, z0], [x1, z0], [x1, z1], [x0, z1]], [1, 1, 1], y0);
    }
  }
  for (const spot of building.doors) door(spot, all.paint, all.wood, all.metal);
  for (const spot of building.windows) window(spot, all);
  all.paint.at = new Matrix4();
  for (const { x0, x1, z0, z1 } of building.skirting) {
    all.paint.box([(x0 + x1) / 2, SKIRTING.height / 2, (z0 + z1) / 2], [x1 - x0, SKIRTING.height, z1 - z0], { bevel: .004 });
  }
  const { slab } = building, base = new Parts();
  base.box([(slab.x0 + slab.x1) / 2, -.081, (slab.z0 + slab.z1) / 2], [slab.x1 - slab.x0, .16, slab.z1 - slab.z0], { bevel: .004 });
  return { ...Object.fromEntries(Object.entries(all).map(([key, parts]) => [key, parts.build()])) as Record<keyof Shapes, BufferGeometry>,
    slab: base.build(), floors: floorGeometry(building) };
}

/** Floors by covering. `room` holds each floor's own edges, for the soft darkening along walls. */
function floorGeometry({ floors: patches }: Building) {
  const out = new Map<Floor, { position: number[]; uv: number[]; room: number[]; index: number[] }>();
  for (const { x0, x1, z0, z1, y, floor } of patches) {
    if (x1 - x0 < 1e-4 || z1 - z0 < 1e-4) continue;
    const g = out.get(floor) ?? { position: [], uv: [], room: [], index: [] };
    out.set(floor, g);
    const { size, grain } = floors[floor];
    // Boards run along the longer side of the first floor laid, which is the room or the whole flat.
    const [first] = patches, long = first.x1 - first.x0 >= first.z1 - first.z0 ? "u" : "v";
    const turned = grain !== "" && grain !== long;
    const start = g.position.length / 3;
    for (const [x, z] of [[x0, z1], [x1, z1], [x1, z0], [x0, z0]]) {
      g.position.push(x, y, z);
      g.uv.push((turned ? z : x) / size[0], (turned ? x : -z) / size[1]);
      g.room.push(x0, z0, x1, z1);
    }
    g.index.push(start, start + 1, start + 2, start, start + 2, start + 3);
  }
  return [...out].map(([floor, g]) => {
    const geometry = new BufferGeometry();
    geometry.setAttribute("position", new BufferAttribute(new Float32Array(g.position), 3));
    geometry.setAttribute("normal", new BufferAttribute(new Float32Array(g.position.map((_, i) => i % 3 === 1 ? 1 : 0)), 3));
    geometry.setAttribute("uv", new BufferAttribute(new Float32Array(g.uv), 2));
    geometry.setAttribute("room", new BufferAttribute(new Float32Array(g.room), 4));
    geometry.setIndex(g.index);
    geometry.computeBoundingSphere();
    return { floor, geometry };
  });
}

export function disposeGeometries({ floors: list, ...rest }: Geometries) {
  for (const g of [...Object.values(rest), ...list.map(f => f.geometry)]) g.dispose();
}
