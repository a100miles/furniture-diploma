import { doorZone, intersects, type Rect } from "../../src/lib/geometry";
import type { Room } from "../../src/lib/types";
import { tr } from "../i18n";
import { LIMITS, windowZone, type PlannerRoom } from "./openings";

/**
 * A wall inside the room, along x or z. `at` is its middle line on the other axis; `from`, `to` and
 * the centres of its doors are measured along it. All in metres from the room's back left corner.
 */
export interface InnerWall {
  id: string;
  along: "x" | "z";
  at: number;
  from: number;
  to: number;
  doors: { offset: number; width: number }[];
}

/** A plasterboard partition. */
export const THICKNESS = .1;
export const WALL_LIMITS = { length: .3, count: 8, doors: 3 } as const;
/** Wall that has to stay beside a doorway, and free floor between a wall and a window. */
const JAMB = .05, GLASS = .3;
const EPS = 1e-6;

const cm = (v: number) => Math.round(v * 100) / 100;
const clamp = (v: number, low: number, high: number) => Math.min(Math.max(v, low), high);
/** The room's size along the wall, and across it. */
const spans = (room: Room, along: InnerWall["along"]) => along === "x" ? [room.width, room.length] : [room.length, room.width];

function strip(w: Pick<InnerWall, "along" | "at">, from: number, to: number, half = THICKNESS / 2): Rect {
  return w.along === "x" ? { x0: from, x1: to, z0: w.at - half, z1: w.at + half }
    : { z0: from, z1: to, x0: w.at - half, x1: w.at + half };
}

export const wallRect = (w: InnerWall) => strip(w, w.from, w.to);

/** What is left of the wall between its doorways. */
export function wallSolids(w: InnerWall): Rect[] {
  const out: Rect[] = [];
  let at = w.from;
  for (const d of [...w.doors].sort((a, b) => a.offset - b.offset)) {
    if (d.offset - d.width / 2 - at > EPS) out.push(strip(w, at, d.offset - d.width / 2));
    at = d.offset + d.width / 2;
  }
  if (w.to - at > EPS) out.push(strip(w, at, w.to));
  return out;
}

/** The square a door needs, on both sides: the leaf opens to one, and people come from the other. */
export const wallDoorZones = (w: InnerWall): Rect[] =>
  w.doors.map(d => strip(w, d.offset - d.width / 2, d.offset + d.width / 2, THICKNESS / 2 + d.width));

/** Everything interior walls keep furniture away from. */
export const wallZones = (room: PlannerRoom) =>
  (room.walls ?? []).flatMap(w => [...wallSolids(w), ...wallDoorZones(w)]);

/** Why this wall cannot stand there, or "" if it can. */
export function wallProblem(room: PlannerRoom, wall: InnerWall,
  others = (room.walls ?? []).filter(w => w.id !== wall.id)): string {
  const { from, to, at, doors } = wall;
  if (![from, to, at, ...doors.flatMap(d => [d.offset, d.width])].every(Number.isFinite)) return tr("Enter numbers in metres.");
  const [length, across] = spans(room, wall.along);
  if (to - from < WALL_LIMITS.length - EPS) return tr("A wall is at least {n} m long.", { n: WALL_LIMITS.length });
  if (from < -EPS || to > length + EPS || at < THICKNESS / 2 - EPS || at > across - THICKNESS / 2 + EPS) {
    return tr("The wall must stay inside the room.");
  }
  for (const [i, d] of doors.entries()) {
    if (d.width < LIMITS.door.min || d.width > LIMITS.door.max) return tr("Doors are {min}–{max} m wide.", LIMITS.door);
    if (d.offset - d.width / 2 < from + JAMB - EPS || d.offset + d.width / 2 > to - JAMB + EPS) {
      return tr("The wall is too short for its door.");
    }
    if (doors.slice(0, i).some(o => Math.abs(o.offset - d.offset) < (o.width + d.width) / 2 + JAMB - EPS)) {
      return tr("It overlaps another door in this wall.");
    }
  }
  const solids = wallSolids(wall), zones = wallDoorZones(wall);
  const meets = (a: Rect[], b: Rect[]) => a.some(r => b.some(q => intersects(r, q)));
  if (meets(solids, (room.windows ?? []).map(w => windowZone(room, w, GLASS)))) return tr("The wall would block a window.");
  if (meets(solids, room.doors.map(d => doorZone(room, d))) ||
      others.some(o => meets(solids, wallDoorZones(o)) || meets(wallSolids(o), zones))) return tr("Keep the door swing clear.");
  if (others.some(o => o.along === wall.along && intersects(wallRect(o), wallRect(wall)))) return tr("It overlaps another wall.");
  return "";
}

/** All the room's interior walls checked together; "" if they can stand. */
export function wallsProblem(room: PlannerRoom): string {
  const walls = room.walls ?? [];
  if (walls.length > WALL_LIMITS.count) return tr("A room can have up to {n} interior walls.", { n: WALL_LIMITS.count });
  for (const wall of walls) {
    const problem = wall.doors.length > WALL_LIMITS.doors ? tr("The wall is too short for its door.") : wallProblem(room, wall);
    if (problem) return problem;
  }
  return "";
}

/**
 * Interior walls after a resize, moved by `shift` when the back or left wall moved. Walls that
 * reached an outer wall still do. null: one no longer fits.
 */
export function refitWalls(room: PlannerRoom, next: PlannerRoom, shift = { x: 0, z: 0 }): InnerWall[] | null {
  const walls = (room.walls ?? []).map(w => {
    const [was] = spans(room, w.along), [length, across] = spans(next, w.along);
    const [run, side] = w.along === "x" ? [shift.x, shift.z] : [shift.z, shift.x];
    const from = w.from < .02 ? 0 : Math.max(0, w.from + run);
    const to = w.to > was - .02 ? length : Math.min(w.to + run, length);
    return { ...w, from: cm(from), to: cm(to), at: cm(clamp(w.at + side, THICKNESS / 2, across - THICKNESS / 2)),
      doors: w.doors.map(d => ({ ...d, offset: cm(clamp(d.offset + run, from + JAMB + d.width / 2, to - JAMB - d.width / 2)) })) };
  });
  return wallsProblem({ ...next, walls }) ? null : walls;
}

export type WallPart = "body" | "from" | "to";

/**
 * The wall after moving it, or one of its ends, by dx and dz. It keeps to a 5 cm grid, and when dragged
 * its ends stick to the walls they come close to. Doors move with the wall and stay inside it.
 */
export function movedWall(room: PlannerRoom, wall: InnerWall, part: WallPart, dx: number, dz: number, sticky = true): InnerWall {
  const [length, across] = spans(room, wall.along);
  const [run, side] = wall.along === "x" ? [dx, dz] : [dz, dx];
  const grid = (v: number) => cm(Math.round(v / .05) * .05);
  const stops = [0, length, ...(room.walls ?? []).filter(w => w.id !== wall.id && w.along !== wall.along)
    .flatMap(w => [w.at - THICKNESS / 2, w.at + THICKNESS / 2])];
  const stick = (v: number) => stops.find(s => Math.abs(s - v) < (sticky ? .12 : .024)) ?? grid(v);
  if (part !== "body") {
    const end = clamp(stick(wall[part] + run), 0, length);
    const next = { ...wall, [part]: end };
    if (next.to - next.from < WALL_LIMITS.length) return wall;
    return { ...next, doors: next.doors.map(d => {
      const low = next.from + JAMB + d.width / 2, high = next.to - JAMB - d.width / 2;
      return { ...d, offset: low > high ? d.offset : cm(clamp(d.offset, low, high)) };
    }) };
  }
  const long = wall.to - wall.from;
  // A wall from side to side only moves across the room.
  const whole = wall.from < EPS && wall.to > length - EPS;
  const from = whole ? wall.from : clamp(stick(wall.from + run), 0, length - long);
  const shift = from - wall.from;
  return { ...wall, from, to: whole ? wall.to : from + long, at: clamp(grid(wall.at + side), THICKNESS / 2, across - THICKNESS / 2),
    doors: wall.doors.map(d => ({ ...d, offset: d.offset + shift })) };
}

/** The wall turned by 90° about its middle and kept inside the room. One from side to side stays so. */
export function turnedWall(room: PlannerRoom, wall: InnerWall): InnerWall {
  const along = wall.along === "x" ? "z" : "x";
  const [was] = spans(room, wall.along), [length, across] = spans(room, along);
  const long = wall.to - wall.from, whole = wall.from < EPS && wall.to > was - EPS;
  const next = whole ? length : Math.min(long, length);
  const from = cm(clamp(wall.at - next / 2, 0, length - next));
  return { ...wall, along, from, to: cm(from + next), at: cm(clamp((wall.from + wall.to) / 2, THICKNESS / 2, across - THICKNESS / 2)),
    doors: wall.doors.map(d => ({ ...d, offset: cm(clamp(from + (d.offset - wall.from) * next / long,
      from + JAMB + d.width / 2, from + next - JAMB - d.width / 2)) })) };
}

/** The first place for one more door in the wall, nearest to its middle. */
export function freeWallDoor(room: PlannerRoom, wall: InnerWall): InnerWall | null {
  for (const width of [.8, .7, .6]) {
    const middle = (wall.from + wall.to) / 2, reach = (wall.to - wall.from - width) / 2;
    for (let i = 0; i * .05 <= 2 * reach; i++) {
      const offset = cm(middle + (i % 2 ? 1 : -1) * Math.ceil(i / 2) * .05);
      const next = { ...wall, doors: [...wall.doors, { offset, width }] };
      if (!wallProblem(room, next)) return next;
    }
  }
  return null;
}

/**
 * A new wall with a door that divides the longer side of the room, as near to its middle as walls
 * and openings allow. It avoids furniture as far as it can.
 */
export function freeWall(room: PlannerRoom, id: string, furniture: Rect[]): InnerWall | null {
  let spare: InnerWall | null = null, fewest = Infinity;
  const axes = room.width >= room.length ? ["z", "x"] as const : ["x", "z"] as const;
  for (const along of axes) {
    const [length, across] = spans(room, along);
    for (let i = 0; i * .1 <= across - 1.2; i++) {
      const at = cm(across / 2 + (i % 2 ? 1 : -1) * Math.ceil(i / 2) * .1);
      const plain: InnerWall = { id, along, at, from: 0, to: length, doors: [] };
      if (at < .6 || at > across - .6 || wallProblem(room, plain)) continue;
      const wall = freeWallDoor(room, plain) ?? plain;
      const own = [...wallSolids(wall), ...wallDoorZones(wall)];
      const taken = furniture.filter(f => own.some(r => intersects(r, f))).length;
      if (!taken) return wall;
      if (taken < fewest) [spare, fewest] = [wall, taken];
    }
  }
  return spare;
}

/** The nearest place beside interior walls for a footprint that stands in one, or null if there is none. */
export function besideWalls(room: PlannerRoom, r: Rect): [number, number] | null {
  const solids = (room.walls ?? []).flatMap(wallSolids);
  if (!solids.some(s => intersects(s, r))) return [0, 0];
  const moves = solids.filter(s => intersects(s, r)).flatMap((s): [number, number][] =>
    [[s.x0 - r.x1, 0], [s.x1 - r.x0, 0], [0, s.z0 - r.z1], [0, s.z1 - r.z0]]);
  return moves.sort((a, b) => Math.abs(a[0] + a[1]) - Math.abs(b[0] + b[1])).find(([x, z]) => {
    const next = { x0: r.x0 + x, x1: r.x1 + x, z0: r.z0 + z, z1: r.z1 + z };
    return next.x0 >= -EPS && next.z0 >= -EPS && next.x1 <= room.width + EPS && next.z1 <= room.length + EPS &&
      !solids.some(s => intersects(s, next));
  }) ?? null;
}
