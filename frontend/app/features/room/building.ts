import type { Wall } from "../../../src/lib/types";
import type { ApartmentState, Box } from "../../services/apartment";
import { defaultFloor, floorOf, type Floor } from "../../services/floors";
import { DOOR_HEIGHT, wallLength, wallPieces, WALLS, type PlannerRoom, type Span } from "../../services/openings";
import { apertureFrame, skirting, structure } from "../../services/structure";
import { THICKNESS, wallRect, wallSolids, type InnerWall } from "../../services/walls";

/** Outer walls of a single room, in metres. Apartments keep the thickness on their plan. */
export const OUTER = .2;
export const SKIRTING = { height: .08, depth: .016 };

/**
 * Where a wall lies from the middle of the edited room, as signs of x and z. The cutaway view lowers
 * walls on the viewer's side. [0, 0] is a wall inside the room, which would hide what is behind it.
 */
export type Facing = readonly [number, number];
export interface Solid extends Box { y0: number; y1: number; facing: Facing }

/** An opening's place: the middle of the hole on the room-side face, with local +z into the room. */
interface Spot { x: number; z: number; rotation: number; width: number; depth: number; facing: Facing }
export interface DoorSpot extends Spot { height: number; angle: number }
export interface WindowSpot extends Spot { sill: number; height: number }

/** Everything that is built rather than furnished, in the coordinates of the edited room. */
export interface Building {
  height: number;
  slab: Box;
  solids: Solid[];
  doors: DoorSpot[];
  windows: WindowSpot[];
  skirting: Box[];
  floors: (Box & { y: number; floor: Floor })[];
}

const facings: Record<Wall, Facing> = { back: [0, -1], front: [0, 1], left: [-1, 0], right: [1, 0] };
const turns: Record<Wall, number> = { back: 0, front: Math.PI, left: Math.PI / 2, right: -Math.PI / 2 };

/** A stretch of an outer wall as a box on the plan, reaching from `near` to `far` outside the room. */
export function along(room: PlannerRoom, wall: Wall, from: number, to: number, near = 0, far = OUTER): Box {
  switch (wall) {
    case "back": return { x0: from, x1: to, z0: -far, z1: -near };
    case "front": return { x0: from, x1: to, z0: room.length + near, z1: room.length + far };
    case "left": return { x0: -far, x1: -near, z0: from, z1: to };
    case "right": return { x0: room.width + near, x1: room.width + far, z0: from, z1: to };
  }
}

const ends = (o: Span) => [o.offset - o.width / 2, o.offset + o.width / 2] as const;

function spot(room: PlannerRoom, o: Span): Spot {
  const at = { back: [o.offset, 0], front: [o.offset, room.length], left: [0, o.offset], right: [room.width, o.offset] }[o.wall];
  return { x: at[0], z: at[1], rotation: turns[o.wall], width: o.width, depth: OUTER, facing: facings[o.wall] };
}

/** Interior walls with their doors, moved by x and z. The cutaway view keeps them low. */
function partitions(room: PlannerRoom, x = 0, z = 0): Pick<Building, "solids" | "doors" | "skirting"> {
  const out: Pick<Building, "solids" | "doors" | "skirting"> = { solids: [], doors: [], skirting: [] };
  const { height } = room, facing: Facing = [0, 0], lintel = Math.min(DOOR_HEIGHT, height - .05), d = SKIRTING.depth;
  const move = (b: Box) => ({ x0: b.x0 + x, x1: b.x1 + x, z0: b.z0 + z, z1: b.z1 + z });
  for (const w of room.walls ?? []) {
    for (const b of wallSolids(w).map(move)) {
      out.solids.push({ ...b, y0: 0, y1: height, facing });
      if (w.along === "x") out.skirting.push({ ...b, z0: b.z0 - d, z1: b.z0 }, { ...b, z0: b.z1, z1: b.z1 + d });
      else out.skirting.push({ ...b, x0: b.x0 - d, x1: b.x0 }, { ...b, x0: b.x1, x1: b.x1 + d });
    }
    for (const door of w.doors) out.doors.push(innerDoor(w, door, x, z, lintel));
    for (const { offset, width } of w.doors) {
      const b = move(wallRect({ ...w, from: offset - width / 2, to: offset + width / 2 }));
      out.solids.push({ ...b, y0: lintel, y1: height, facing });
    }
  }
  return out;
}

function innerDoor(w: InnerWall, { offset, width }: InnerWall["doors"][number], x: number, z: number, height: number): DoorSpot {
  const face = w.at + THICKNESS / 2;
  return { x: x + (w.along === "x" ? offset : face), z: z + (w.along === "x" ? face : offset),
    rotation: w.along === "x" ? 0 : Math.PI / 2, width, depth: THICKNESS, facing: [0, 0], height, angle: 24 };
}

/** One room standing alone, with walls outside its floor. */
export function roomBuilding(room: PlannerRoom): Building {
  const { width, length, height } = room;
  const windows = room.windows ?? [], open = room.open ?? [];
  const lintel = Math.min(DOOR_HEIGHT, height - .05);
  const solids: Solid[] = [], strips: Box[] = [];
  /** Which ends of each wall are standing, to close the corners. */
  const reaches: Record<string, boolean> = {};
  for (const wall of WALLS) {
    const total = wallLength(room, wall), facing = facings[wall];
    const holes: [number, number, number, number][] = [
      ...open.filter(o => o.wall === wall).map((o): [number, number, number, number] => [...ends(o), 0, height]),
      ...room.doors.filter(o => o.wall === wall).map((o): [number, number, number, number] => [...ends(o), 0, lintel]),
      ...windows.filter(o => o.wall === wall).map((o): [number, number, number, number] => [...ends(o), o.sill, o.sill + o.height]),
    ];
    const pieces = wallPieces(total, height, holes);
    for (const [a, b, y0, y1] of pieces) {
      if (b - a > 1e-4 && y1 - y0 > 1e-4) solids.push({ ...along(room, wall, a, b), y0, y1, facing });
    }
    reaches[wall + "0"] = pieces.some(([a, , y0]) => a < 1e-4 && y0 === 0);
    reaches[wall + "1"] = pieces.some(([, b, y0]) => b > total - 1e-4 && y0 === 0);
    for (const [a, b] of wallPieces(total, SKIRTING.height, holes.filter(h => h[2] === 0))) {
      if (b - a > .02) strips.push(along(room, wall, a, b, -SKIRTING.depth, 0));
    }
  }
  for (const side of ["left", "right"] as const) {
    for (const end of ["back", "front"] as const) {
      const a = reaches[side + (end === "back" ? 0 : 1)], b = reaches[end + (side === "left" ? 0 : 1)];
      if (!a && !b) continue;
      const x = along(room, side, 0, 1), z = along(room, end, 0, 1);
      solids.push({ x0: x.x0, x1: x.x1, z0: z.z0, z1: z.z1, y0: 0, y1: height,
        facing: [a ? facings[side][0] : 0, b ? facings[end][1] : 0] });
    }
  }
  const floor = floorOf(room), inside = partitions(room);
  return {
    height, solids: [...solids, ...inside.solids], skirting: [...strips, ...inside.skirting],
    slab: { x0: -OUTER, z0: -OUTER, x1: width + OUTER, z1: length + OUTER },
    doors: [...room.doors.map(o => ({ ...spot(room, o), height: lintel, angle: 24 })), ...inside.doors],
    windows: windows.map(o => ({ ...spot(room, o), sill: o.sill, height: o.height })),
    // The floor runs on through doorways and open sides, under the wall that is missing there.
    floors: [{ x0: 0, z0: 0, x1: width, z1: length, y: 0, floor },
      ...[...room.doors, ...open].map(o => ({ ...along(room, o.wall, ...ends(o)), y: 0, floor }))],
  };
}

/** The whole apartment around the edited room, whose back left corner is the origin. */
export function apartmentBuilding(apartment: ApartmentState, room: PlannerRoom): Building {
  const { plan, focus } = apartment;
  const target = plan.rooms.find(r => r.id === focus)!;
  const { height } = room;
  const { walls, openings } = structure(apartment, room);
  const shift = <T extends Box>(b: T): T =>
    ({ ...b, x0: b.x0 - target.x, x1: b.x1 - target.x, z0: b.z0 - target.z, z1: b.z1 - target.z });
  const facing = (b: Box): Facing => b.x1 - b.x0 >= b.z1 - b.z0
    ? [0, b.z0 + b.z1 < 2 * target.z + target.length ? -1 : 1]
    : [b.x0 + b.x1 < 2 * target.x + target.width ? -1 : 1, 0];
  const out: Building = {
    height, doors: [], windows: [],
    slab: shift({ x0: 0, z0: 0, x1: plan.width, z1: plan.length }),
    solids: walls.map(b => ({ ...shift(b), y0: 0, y1: height, facing: facing(b) })),
    skirting: skirting(walls, openings, plan.rooms).map(shift),
    floors: [{ ...shift({ x0: 0, z0: 0, x1: plan.width, z1: plan.length }), y: 0, floor: defaultFloor() },
      ...plan.rooms.map(r => ({ ...shift({ x0: r.x, z0: r.z, x1: r.x + r.width, z1: r.z + r.length }), y: .002,
        floor: floorOf(r.id === focus ? room : apartment.visited[r.id]?.room, r.name) }))],
  };
  for (const o of openings) {
    const { width, depth, rotation, x, z, side } = apertureFrame(o, target);
    const lies = facing(o), box = shift(o);
    const place = { x: x - target.x, z: z - target.z, rotation, width, depth, facing: lies };
    const door = o.kind === "door";
    const sill = door ? 0 : Math.min(o.sill ?? .9, height - .35);
    const top = Math.min(height - .05, door ? DOOR_HEIGHT : sill + (o.height ?? 1.5));
    if (sill > 0) out.solids.push({ ...box, y0: 0, y1: sill, facing: lies });
    if (top < height) out.solids.push({ ...box, y0: top, y1: height, facing: lies });
    if (door) {
      // Doors of the edited room stand ajar, the others are closed.
      const edge = { back: place.z, front: place.z - room.length, left: place.x, right: place.x - room.width }[side];
      const mine = Math.abs(edge) < .16 && room.doors.some(d => d.wall === side &&
        Math.abs((side === "back" || side === "front" ? place.x : place.z) - d.offset) < .15);
      out.doors.push({ ...place, height: top, angle: mine ? 24 : 0 });
    } else out.windows.push({ ...place, sill, height: top - sill });
  }
  for (const r of plan.rooms) {
    const own = r.id === focus ? room : apartment.visited[r.id] && { ...apartment.visited[r.id].room, height };
    if (!own) continue;
    const inside = partitions(own, r.x - target.x, r.z - target.z);
    out.solids.push(...inside.solids);
    out.doors.push(...inside.doors);
    out.skirting.push(...inside.skirting);
  }
  return out;
}
