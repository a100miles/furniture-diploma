import type { PlacedItem, Wall } from "../../src/lib/types";
import { LIMITS, openingProblem, WALLS, wallLength, type PlannerRoom, type Span, type Window } from "./openings";

/** Metres from the top-left corner of the apartment's walls, x to the right and z down the drawing. */
export interface Box { x0: number; z0: number; x1: number; z1: number }

export interface FlatRoom {
  id: string;
  name: string;
  /** Top-left corner of the floor, in apartment metres. */
  x: number;
  z: number;
  width: number;
  length: number;
  /** The size was read from the plan rather than measured from the drawing. */
  printed: boolean;
  note?: string | null;
  /** Along each wall from the room's own left or back corner, as planner doors. */
  doors: Span[];
  windows: Span[];
  /** Stretches of an edge with no wall: open-plan boundaries. */
  open: Span[];
}

/** A whole apartment recreated from a floor plan: walls, openings in them, and rooms. */
export interface Flat {
  width: number;
  length: number;
  height: number;
  walls: Box[];
  openings: (Box & { kind: "door" | "window" })[];
  rooms: FlatRoom[];
}

/** A room already opened in the planner keeps its own edits and furniture. */
export interface Visit { room: PlannerRoom; items: PlacedItem[] }

export interface ApartmentState {
  plan: Flat;
  /** The room shown in the editor. Its room and items live in the project itself. */
  focus: string;
  visited: Record<string, Visit>;
}

export const SILL = .9;
const round = (value: number) => Math.round(value * 1000) / 1000;
/** A size as it is shown, to the centimetre. */
export const cm = (value: number) => Math.round(value * 100) / 100;
const clamp = (value: number, low: number, high: number) => Math.min(high, Math.max(low, value));

/** Rooms smaller than the planner's 1 m minimum are shown but cannot be opened. */
export function focusable(room: FlatRoom) {
  return room.width >= 1 && room.length >= 1 && room.width <= 50 && room.length <= 50;
}

/**
 * The planner room for one apartment room: detected doors and windows clamped to the planner's
 * limits, dropping any that still break its checks, and open spans that cross none of them.
 */
export function plannerRoom(room: FlatRoom, height: number): PlannerRoom {
  const out: PlannerRoom = { width: room.width, length: room.length, height, doors: [], windows: [], open: [] };
  const fit = (o: Span, kind: "door" | "window") => {
    const side = wallLength(out, o.wall);
    const width = round(clamp(o.width, LIMITS[kind].min, Math.min(LIMITS[kind].max, side)));
    return { wall: o.wall, width, offset: round(clamp(o.offset, width / 2, side - width / 2)) };
  };
  for (const o of room.doors) {
    const door = fit(o, "door");
    if (out.doors.length < LIMITS.door.count && !openingProblem(out, "door", door, [...out.doors, ...out.windows!])) {
      out.doors.push(door);
    }
  }
  const glazing = Math.round(Math.min(1.5, height - .05 - SILL) * 100) / 100;
  for (const o of room.windows) {
    const window: Window = { ...fit(o, "window"), sill: SILL, height: glazing };
    if (glazing >= .3 && out.windows!.length < LIMITS.window.count &&
        !openingProblem(out, "window", window, [...out.doors, ...out.windows!])) out.windows!.push(window);
  }
  for (const o of room.open) {
    const side = wallLength(out, o.wall);
    const a = clamp(o.offset - o.width / 2, 0, side), b = clamp(o.offset + o.width / 2, 0, side);
    const span = { wall: o.wall, offset: (a + b) / 2, width: b - a };
    const taken = [...out.doors, ...out.windows!, ...out.open!].some(x => x.wall === span.wall &&
      Math.abs(x.offset - span.offset) < (x.width + span.width) / 2 - 1e-6);
    if (span.width >= .3 && !taken) out.open!.push(span);
  }
  return out;
}

/** The apartment at a different scale, for a corrected measurement. */
export function rescaled(flat: Flat, factor: number): Flat {
  const box = <T extends Box>(b: T): T => ({ ...b, x0: round(b.x0 * factor), z0: round(b.z0 * factor),
    x1: round(b.x1 * factor), z1: round(b.z1 * factor) });
  const span = (o: Span): Span => ({ ...o, offset: round(o.offset * factor), width: round(o.width * factor) });
  return {
    ...flat, width: round(flat.width * factor), length: round(flat.length * factor),
    walls: flat.walls.map(box), openings: flat.openings.map(box),
    rooms: flat.rooms.map(r => ({ ...r, x: round(r.x * factor), z: round(r.z * factor),
      width: round(r.width * factor), length: round(r.length * factor),
      doors: r.doors.map(span), windows: r.windows.map(span), open: r.open.map(span) })),
  };
}

/** Parts of a box outside a cut-out rectangle: up to four boxes. */
export function subtract(b: Box, cut: Box): Box[] {
  if (cut.x0 >= b.x1 || cut.x1 <= b.x0 || cut.z0 >= b.z1 || cut.z1 <= b.z0) return [b];
  const out: Box[] = [];
  if (cut.z0 > b.z0) out.push({ ...b, z1: cut.z0 });
  if (cut.z1 < b.z1) out.push({ ...b, z0: cut.z1 });
  const z0 = Math.max(b.z0, cut.z0), z1 = Math.min(b.z1, cut.z1);
  if (cut.x0 > b.x0) out.push({ ...b, x1: cut.x0, z0, z1 });
  if (cut.x1 < b.x1) out.push({ ...b, x0: cut.x1, z0, z1 });
  return out.filter(p => p.x1 - p.x0 > 1e-3 && p.z1 - p.z0 > 1e-3);
}

const finite = (...values: unknown[]) => values.every(v => typeof v === "number" && Number.isFinite(v));
const isBox = (b: Box) => b && finite(b.x0, b.z0, b.x1, b.z1) && b.x1 > b.x0 && b.z1 > b.z0;
const isSpan = (o: Span) => o && WALLS.includes(o.wall as Wall) && finite(o.offset, o.width) && o.width > 0;

/** A recreated apartment from the service or a saved project, checked before use. */
export function validFlat(flat: Flat): boolean {
  if (!flat || !finite(flat.width, flat.length, flat.height) || flat.width <= 0 || flat.width > 200 ||
      flat.length <= 0 || flat.length > 200 || !Array.isArray(flat.walls) || !Array.isArray(flat.openings) ||
      !Array.isArray(flat.rooms) || flat.walls.length > 2000 || flat.openings.length > 500 || flat.rooms.length > 100) {
    return false;
  }
  const ids = new Set(flat.rooms.map(r => r?.id));
  return ids.size === flat.rooms.length && flat.walls.every(isBox) &&
    flat.openings.every(o => isBox(o) && (o.kind === "door" || o.kind === "window")) &&
    flat.rooms.every(r => r && typeof r.id === "string" && r.id && typeof r.name === "string" &&
      finite(r.x, r.z, r.width, r.length) && r.width > 0 && r.length > 0 &&
      [r.doors, r.windows, r.open].every(list => Array.isArray(list) && list.every(isSpan)));
}
