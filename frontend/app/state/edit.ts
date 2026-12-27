import { doorZone, footprint, footprintSize, inside, intersects, snapInside } from "../../src/lib/geometry";
import type { PlacedItem, Placement } from "../../src/lib/types";
import { products, type Product } from "../services/catalog";
import { blocked, type PlannerRoom } from "../services/openings";
import { besideWalls, wallDoorZones } from "../services/walls";

/** Sample products plus any real listings in the project. Defaults to the samples. */
export type Registry = Record<string, Product>;

/** The item at a place inside the room, pushed out of any interior wall. null: it is too large for the room. */
export function position(item: PlacedItem, room: PlannerRoom, x: number, z: number, rotation = item.rotation,
  catalog: Registry = products) {
  const product = catalog[item.item_id];
  const [width, depth] = footprintSize(product, rotation);
  if (width > room.width || depth > room.length || product.height > room.height) return null;
  const [nextX, nextZ] = snapInside(product, room, x, z, rotation);
  const next = { ...item, x: nextX, z: nextZ, rotation };
  const [dx, dz] = besideWalls(room, footprint(product, next)) ?? [0, 0];
  return { ...next, x: next.x + dx, z: next.z + dz };
}

export function blocksDoor(item: PlacedItem, room: PlannerRoom, catalog: Registry) {
  const bounds = footprint(catalog[item.item_id], item);
  return [...room.doors.map(door => doorZone(room, door)), ...(room.walls ?? []).flatMap(wallDoorZones)]
    .some(zone => intersects(bounds, zone));
}

export function newItem(product: Product, room: PlannerRoom, items: PlacedItem[], uid: string, catalog: Registry = products) {
  const occupied = [...blocked(room, product.height), ...items.map(i => footprint(catalog[i.item_id], i))];
  for (const rotation of [0, 90]) {
    const [width, depth] = footprintSize(product, rotation);
    if (width > room.width || depth > room.length || product.height > room.height) continue;
    const xs = [room.width / 2, width / 2, room.width - width / 2];
    const zs = [room.length / 2, depth / 2, room.length - depth / 2];
    for (const other of occupied) {
      xs.push(other.x1 + width / 2 + .1, other.x0 - width / 2 - .1);
      zs.push(other.z1 + depth / 2 + .1, other.z0 - depth / 2 - .1);
    }
    for (const z of zs) for (const x of xs) {
      const [cx, cz] = snapInside(product, room, x, z, rotation);
      const candidate = { uid, item_id: product.id, rotation, x: cx, z: cz };
      const bounds = footprint(product, candidate);
      if (inside(bounds, room) && !occupied.some(rect => intersects(rect, bounds))) return candidate;
    }
  }
  return null;
}

/**
 * Whether a placement suggested by the AI service is still valid in the room as it is now:
 * inside the walls, under the ceiling, clear of doors, below any window it stands in front of,
 * and clear of every placed piece.
 */
export function fitsAt(product: Product, spot: Placement, room: PlannerRoom, items: PlacedItem[], catalog: Registry) {
  if (![spot.x, spot.z].every(Number.isFinite) || ![0, 90, 180, 270].includes(spot.rotation) || product.height > room.height) return false;
  const bounds = footprint(product, spot);
  return inside(bounds, room) && !blocked(room, product.height).some(zone => intersects(bounds, zone)) &&
    !items.some(i => intersects(bounds, footprint(catalog[i.item_id], i)));
}

/**
 * The room with every piece moved to the position given for its uid, or why not: pieces with
 * no position, or a layout that fails the planner's own checks. Never a partial layout.
 */
export function arranged(room: PlannerRoom, items: PlacedItem[], catalog: Registry, placements: Placement[],
  unplaced: string[]): { items: PlacedItem[] } | { missing: PlacedItem[] } | { invalid: true } {
  const spots = new Map(placements.map(p => [p.item_id, p]));
  const missing = items.filter(i => unplaced.includes(i.uid) || !spots.has(i.uid));
  if (missing.length) return { missing };
  if (spots.size !== items.length || placements.length !== items.length) return { invalid: true };
  const next: PlacedItem[] = [];
  for (const i of items) {
    const { x, z, rotation } = spots.get(i.uid)!;
    const candidate = { ...i, x, z, rotation };
    if (!catalog[i.item_id] || !fitsAt(catalog[i.item_id], candidate, room, next, catalog)) return { invalid: true };
    next.push(candidate);
  }
  return { items: next };
}
