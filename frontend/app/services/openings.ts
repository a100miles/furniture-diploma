import { doorZone, footprint, intersects, invalidIndices, type Rect } from "../../src/lib/geometry";
import { tr } from "../i18n";
import type { Door, PlacedItem, Room, Wall } from "../../src/lib/types";
import type { Product } from "./catalog";
import type { Decor } from "./decor";
import type { Floor } from "./floors";
import { refitWalls, wallsProblem, wallZones, type InnerWall } from "./walls";

/** A window in a wall. offset is the centre along the wall, as for doors; sill and height in metres. */
export interface Window {
  wall: Wall;
  offset: number;
  width: number;
  sill: number;
  height: number;
}

/** The planner's room: the prototype's room plus windows (older saves have none recorded). */
export type PlannerRoom = Room & {
  windows?: Window[];
  /** Full-height gaps to a neighbouring room in an apartment: open-plan boundaries, no wall. */
  open?: Span[];
  /** Partitions built inside the room. */
  walls?: InnerWall[];
  /** The chosen floor covering. Without one the room's name decides. */
  floor?: Floor;
  /** Lamps, rugs, plants and other samples that no shop sells here. */
  decor?: Decor[];
};

export const WALLS: Wall[] = ["back", "left", "front", "right"];
export const DOOR_HEIGHT = 2.05;
/** Depth of the strip in front of a window where nothing may stand higher than the sill. */
export const WINDOW_CLEARANCE = .5;
export const LIMITS = { door: { min: .6, max: 1.6, count: 4 }, window: { min: .4, max: 4, count: 6 } } as const;

export function wallLength(room: Room, wall: Wall) {
  return wall === "back" || wall === "front" ? room.width : room.length;
}

/** The strip in front of a window, inside the room. */
export function windowZone(room: Room, w: Window, c = WINDOW_CLEARANCE): Rect {
  const a = w.offset - w.width / 2, b = w.offset + w.width / 2;
  switch (w.wall) {
    case "back": return { x0: a, z0: 0, x1: b, z1: c };
    case "front": return { x0: a, z0: room.length - c, x1: b, z1: room.length };
    case "left": return { x0: 0, z0: a, x1: c, z1: b };
    case "right": return { x0: room.width - c, z0: a, x1: room.width, z1: b };
  }
}

/** Areas a piece of this height must keep clear: interior walls, door swings, and window strips if it is taller than the sill. */
export function blocked(room: PlannerRoom, height: number): Rect[] {
  return [...room.doors.map(d => doorZone(room, d)), ...wallZones(room),
    ...(room.windows ?? []).filter(w => height > w.sill).map(w => windowZone(room, w))];
}

/** Indices of pieces that break a hard rule: the prototype's checks plus windows and interior walls. */
export function conflicts(room: PlannerRoom, items: PlacedItem[], products: Record<string, Product>) {
  const bad = invalidIndices(room, items, products);
  items.forEach((item, i) => {
    const product = products[item.item_id];
    const rect = footprint(product, item);
    if (blocked(room, product.height).some(zone => intersects(rect, zone))) bad.add(i);
  });
  return bad;
}

/** The window the planner drew before windows could be edited: centred on the left wall. */
export function defaultWindow(room: Room): Window {
  const width = Math.round(Math.min(2.4, room.length * .55) * 10) / 10;
  const height = Math.round(Math.min(1.84, room.height * .67) * 100) / 100;
  const sill = Math.round((room.height * .55 - height / 2) * 100) / 100;
  return { wall: "left", offset: Math.round(room.length / 2 * 100) / 100, width, sill, height };
}

export type Span = { wall: Wall; offset: number; width: number };

/** Why a door or window cannot go there, or "" if it can. */
export function openingProblem(room: PlannerRoom, kind: "door" | "window", opening: Span & Partial<Window>,
  others: Span[]): string {
  const limits = LIMITS[kind];
  const length = wallLength(room, opening.wall);
  if (!WALLS.includes(opening.wall)) return tr("Choose a wall.");
  if (![opening.offset, opening.width].every(Number.isFinite)) return tr("Enter numbers in metres.");
  if (opening.width < limits.min || opening.width > limits.max) {
    return kind === "door" ? tr("Doors are {min}–{max} m wide.", limits) : tr("Windows are {min}–{max} m wide.", limits);
  }
  if (opening.offset - opening.width / 2 < -1e-6 || opening.offset + opening.width / 2 > length + 1e-6) {
    return tr("It must fit within the {length} m wall.", { length });
  }
  if (kind === "window") {
    const { sill = NaN, height = NaN } = opening;
    if (!(sill >= 0 && sill <= 2) || !(height >= .3 && sill + height <= room.height - .05)) {
      return tr("The window must fit between the floor and the ceiling.");
    }
  }
  const overlap = others.some(o => o.wall === opening.wall &&
    Math.abs(o.offset - opening.offset) < (o.width + opening.width) / 2 - 1e-6);
  return overlap ? tr("It overlaps another door or window on this wall.") : "";
}

/**
 * Doors, windows and interior walls after a resize: each keeps its place, moved in just enough
 * to stay in the room. `shift` is how far everything moves from the back left corner when the back
 * or left wall moved. A string names the first one that no longer fits.
 */
export function refit(room: PlannerRoom, next: Room, shift = { x: 0, z: 0 }):
  Pick<PlannerRoom, "doors" | "windows" | "open" | "walls"> | string {
  const move = <T extends Span>(o: T): T => {
    const length = wallLength(next, o.wall);
    const offset = o.offset + (o.wall === "back" || o.wall === "front" ? shift.x : shift.z);
    return { ...o, offset: Math.min(Math.max(offset, o.width / 2), length - o.width / 2) };
  };
  const doors = room.doors.map(move);
  const windows = (room.windows ?? []).map(w => {
    const moved = move(w);
    return { ...moved, height: Math.min(moved.height, Math.floor((next.height - .05 - moved.sill) * 100 + 1e-6) / 100) };
  });
  const all: [string, Span & Partial<Window>][] = [...doors.map(d => ["door", d] as [string, Span]),
    ...windows.map(w => ["window", w] as [string, Window])];
  for (const [i, [kind, o]] of all.entries()) {
    const others = all.filter((_, j) => j !== i).map(([, x]) => x);
    if (openingProblem({ ...next, windows }, kind as "door" | "window", o, others)) {
      const wall = tr(o.wall);
      return kind === "door" ? tr("A door on the {wall} wall won’t fit. Move or remove it first.", { wall })
        : tr("A window on the {wall} wall won’t fit. Move or remove it first.", { wall });
    }
  }
  // A side without a wall stays open along its whole length.
  const open = room.open?.map(o => {
    const was = wallLength(room, o.wall), length = wallLength(next, o.wall);
    return o.width > was - .02 ? { ...o, offset: length / 2, width: length } : move({ ...o, width: Math.min(o.width, length) });
  });
  const walls = room.walls && refitWalls(room, { ...next, doors, windows, open }, shift);
  if (walls === null) return tr("An interior wall won’t fit. Move or remove it first.");
  return { doors, windows, ...(open && { open }), ...(walls && { walls }) };
}

/**
 * Boxes that make up a wall with holes, as [from, to, bottom, top] along the wall.
 * Holes are [from, to, bottom, top] too and must not overlap.
 */
export function wallPieces(length: number, height: number, holes: [number, number, number, number][]) {
  const out: [number, number, number, number][] = [];
  let at = 0;
  for (const [a, b, bottom, top] of [...holes].sort((p, q) => p[0] - q[0])) {
    if (a > at) out.push([at, a, 0, height]);
    if (bottom > 0) out.push([a, b, 0, bottom]);
    if (top < height) out.push([a, b, top, height]);
    at = b;
  }
  if (at < length) out.push([at, length, 0, height]);
  return out;
}

/** The room as the AI service expects it: windows with the same clearance rule. */
export function serviceRoom(room: PlannerRoom) {
  const { width, length, height, doors } = room;
  return { width, length, height, doors,
    ...(room.open?.length ? { open: room.open } : {}),
    ...(room.walls?.length ? { walls: room.walls.map(({ along, at, from, to, doors: gaps }) => ({ along, at, from, to, doors: gaps })) } : {}),
    windows: (room.windows ?? []).map(({ wall, offset, width: w, sill }) =>
      ({ wall, offset, width: w, sill, clearance: WINDOW_CLEARANCE })) };
}

type Point = [number, number];

/** The span an opening covers on the floor's edge, as [x0, z0, x1, z1]. */
export function edgeSpan(room: Room, o: Span): [number, number, number, number] {
  const a = o.offset - o.width / 2, b = o.offset + o.width / 2;
  switch (o.wall) {
    case "back": return [a, 0, b, 0];
    case "front": return [a, room.length, b, room.length];
    case "left": return [0, a, 0, b];
    case "right": return [room.width, a, room.width, b];
  }
}

/**
 * A door drawn open into the room, as the 3D view shows it: the hinge, the tip of the
 * open leaf and the far jamb. The swing between them is the prototype's clearance square.
 */
export function doorSwing(room: Room, d: Door): { hinge: Point; leaf: Point; jamb: Point } {
  const h = d.width / 2, w = d.width;
  const [hinge, inward, along]: [Point, Point, Point] = {
    back: [[d.offset - h, 0], [0, 1], [1, 0]],
    left: [[0, d.offset + h], [1, 0], [0, -1]],
    front: [[d.offset + h, room.length], [0, -1], [-1, 0]],
    right: [[room.width, d.offset - h], [-1, 0], [0, 1]],
  }[d.wall] as [Point, Point, Point];
  return { hinge, leaf: [hinge[0] + w * inward[0], hinge[1] + w * inward[1]],
    jamb: [hinge[0] + w * along[0], hinge[1] + w * along[1]] };
}

/** A new door or window of the usual size at the first free place, walls in order, centres first. */
export function freeOpening(room: PlannerRoom, kind: "door" | "window"): Door | Window | null {
  const { doors, windows = [], open = [] } = room;
  const width = kind === "door" ? .9 : 1.2;
  const sill = Math.min(.9, Math.max(0, room.height - 1.6));
  const height = Math.round(Math.min(1.4, room.height - .05 - sill) * 100) / 100;
  for (const wall of WALLS) {
    const length = wallLength(room, wall);
    const steps = Math.floor((length - width) / 2 / .05);
    for (let i = 0; i <= 2 * steps; i++) {
      const offset = Math.round((length / 2 + (i % 2 ? 1 : -1) * Math.ceil(i / 2) * .05) * 100) / 100;
      const o = kind === "door" ? { wall, offset, width } : { wall, offset, width, sill, height };
      if (openingProblem(room, kind, o, [...doors, ...windows, ...open])) continue;
      if (!wallsProblem(kind === "door" ? { ...room, doors: [...doors, o] } : { ...room, windows: [...windows, o as Window] })) return o;
    }
  }
  return null;
}
