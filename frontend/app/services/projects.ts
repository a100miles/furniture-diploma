import { STYLES, type PlacedItem, type Style } from "../../src/lib/types";
import { validRates, type Rates } from "./estimate";
import { focusable, validFlat, type ApartmentState } from "./apartment";
import { products, type Product } from "./catalog";
import { checkListing, listingProduct, type Listing } from "./listing";
import { LIMITS, WALLS, defaultWindow, openingProblem, wallLength, type PlannerRoom, type Window } from "./openings";
import { validDecor } from "./decor";
import { isFloor } from "./floors";
import { wallsProblem } from "./walls";

const has = (record: object, key: string) => Object.prototype.hasOwnProperty.call(record, key);

export interface Design {
  watercolor: boolean;
  detailed: boolean;
  light: { direction: number; elevation: number };
  /** The room after dark. Without a choice it follows the theme of the page. */
  night?: boolean;
  /** The light on the ceiling at night; on unless it was switched off. */
  ceiling?: boolean;
}

function validDesign(design: Design) {
  const { direction, elevation } = design?.light ?? {};
  return typeof design?.watercolor === "boolean" && typeof design.detailed === "boolean" &&
    [design.night, design.ceiling].every(v => v === undefined || typeof v === "boolean") &&
    Number.isFinite(direction) && direction >= -55 && direction <= 55 &&
    Number.isFinite(elevation) && elevation >= 15 && elevation <= 80;
}

export interface Project {
  design?: Design;
  /** Saves made before windows could be edited have no `windows`; they get the window they always showed. */
  room: PlannerRoom;
  budget: number;
  style: Style | "";
  items: PlacedItem[];
  /**
   * Snapshots of real marketplace products used in the room, keyed by stable ID, with the
   * price and dimensions shown when they were added. Saves made before real products have none.
   */
  listings?: Record<string, Listing>;
  /**
   * A whole apartment recreated from a floor plan. `room` and `items` are then its focused
   * room; the other rooms keep theirs in `visited`. Single-room projects have none.
   */
  apartment?: ApartmentState;
  rates?: Rates;
}

const emptyRoom: PlannerRoom = {
  width: 5, length: 4, height: 2.7,
  doors: [{ wall: "back", offset: 4.3, width: .9 }],
};
export const emptyProject: Project = {
  room: { ...emptyRoom, windows: [defaultWindow(emptyRoom)] },
  budget: 600000,
  style: "",
  items: [],
  listings: {},
};

export function validDimension(value: number) {
  return Number.isFinite(value) && value >= 1 && value <= 50;
}

export function validBudget(value: number) {
  return Number.isSafeInteger(value) && value > 0;
}

/** Sample products plus every saved marketplace snapshot in this project. */
export function catalogFor(project: Pick<Project, "listings">): Record<string, Product> {
  const listed = Object.values(project.listings ?? {}).map(listingProduct);
  return { ...products, ...Object.fromEntries(listed.map(p => [p.id, p])) };
}

export function readProject(json: string): Project {
  const data: Project = JSON.parse(json);
  const { room, style, budget, items } = data;
  const listings = data.listings ?? {};
  if (typeof listings !== "object" || Array.isArray(listings) ||
      Object.entries(listings).some(([id, row]) => checkListing(row).id !== id || has(products, id))) {
    throw new Error("Invalid project");
  }
  const known = catalogFor({ listings });
  if ((data.design !== undefined && !validDesign(data.design)) ||
      (data.rates !== undefined && !validRates(data.rates)) || !validRoom(room) || !validBudget(budget) || (style !== "" && !STYLES.includes(style)) ||
      !validItems(items, known) || (data.apartment !== undefined && !validApartment(data.apartment, known))) {
    throw new Error("Invalid project");
  }
  return { ...data, listings, room: { ...room, windows: room.windows ?? [defaultWindow(room)] } };
}

function validRoom(room: PlannerRoom) {
  return Boolean(room) && [room.width, room.length, room.height].every(validDimension) && validOpenings(room) && validWalls(room) &&
    (room.floor === undefined || isFloor(room.floor)) && (room.decor === undefined || validDecor(room.decor, room)) &&
    (room.open === undefined || (Array.isArray(room.open) && room.open.length <= 32 &&
      room.open.every((o, i) => o && WALLS.includes(o.wall) && [o.offset, o.width].every(Number.isFinite) &&
        o.width > 0 && o.offset >= o.width / 2 - 1e-6 && o.offset + o.width / 2 <= wallLength(room, o.wall) + 1e-6 &&
        ![...room.doors, ...(room.windows ?? []), ...room.open!.slice(0, i)].some(b => b.wall === o.wall &&
          Math.abs(o.offset - b.offset) < (o.width + b.width) / 2 - 1e-6))));
}

function validWalls(room: PlannerRoom) {
  const walls: unknown = room.walls ?? [];
  return Array.isArray(walls) && walls.every(w => w && typeof w.id === "string" && w.id && (w.along === "x" || w.along === "z") &&
    Array.isArray(w.doors) && w.doors.every((d: unknown) => d && typeof d === "object")) &&
    new Set(walls.map(w => w.id)).size === walls.length && !wallsProblem(room);
}

function validItems(items: PlacedItem[], known: Record<string, Product>) {
  return Array.isArray(items) &&
    !items.some(i => !i || typeof i.item_id !== "string" || !has(known, i.item_id) ||
      typeof i.uid !== "string" || !i.uid || !Number.isFinite(i.x) || !Number.isFinite(i.z) ||
      ![0, 90, 180, 270].includes(i.rotation)) &&
    new Set(items.map(i => i.uid)).size === items.length;
}

function validApartment(apartment: ApartmentState, known: Record<string, Product>) {
  if (!apartment || !validFlat(apartment.plan) || typeof apartment.visited !== "object" ||
      Array.isArray(apartment.visited) || !apartment.visited) return false;
  const rooms = new Map(apartment.plan.rooms.map(r => [r.id, r]));
  const focus = rooms.get(apartment.focus);
  return Boolean(focus && focusable(focus)) && Object.entries(apartment.visited).every(([id, visit]) =>
    id !== apartment.focus && rooms.has(id) && visit && validRoom(visit.room) && validItems(visit.items, known));
}

/** Every placed item in the project: the focused room's and, in an apartment, the other rooms'. */
export function allItems(project: Pick<Project, "items" | "apartment">): PlacedItem[] {
  return [...project.items, ...Object.values(project.apartment?.visited ?? {}).flatMap(v => v.items)];
}

function validOpenings(room: PlannerRoom) {
  const doors: unknown = room.doors, windows: unknown = room.windows ?? [];
  if (!Array.isArray(doors) || !Array.isArray(windows) || doors.length > LIMITS.door.count ||
      windows.length > LIMITS.window.count) return false;
  const all: ["door" | "window", Window][] = [...doors.map(d => ["door", d] as ["door", Window]),
    ...windows.map(w => ["window", w] as ["window", Window])];
  return all.every(([kind, o], i) => o && typeof o === "object" &&
    !openingProblem(room, kind, o, all.filter((_, j) => j !== i).map(([, x]) => x)));
}

/** Keep only the snapshots that placed items still use. */
export function compact(project: Project): Project {
  const used = new Set(allItems(project).map(i => i.item_id));
  const listings = Object.fromEntries(Object.entries(project.listings ?? {}).filter(([id]) => used.has(id)));
  return { ...project, listings };
}
