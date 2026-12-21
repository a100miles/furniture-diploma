import { doorZone, footprint, footprintSize, inside, intersects, snapInside } from "../../src/lib/geometry";
import type { PlacedItem, Placement, Room } from "../../src/lib/types";
import { products, type Product } from "../services/catalog";

/** Sample products plus any real listings in the project. Defaults to the samples. */
export type Registry = Record<string, Product>;

export function position(item: PlacedItem, room: Room, x: number, z: number, rotation = item.rotation,
  catalog: Registry = products) {
  const product = catalog[item.item_id];
  const [width, depth] = footprintSize(product, rotation);
  if (width > room.width || depth > room.length || product.height > room.height) return null;
  const [nextX, nextZ] = snapInside(product, room, x, z, rotation);
  return { ...item, x: nextX, z: nextZ, rotation };
}

export function newItem(product: Product, room: Room, items: PlacedItem[], uid: string, catalog: Registry = products) {
  const lookup = { ...catalog, [product.id]: product };
  const rotation = product.width > room.width || product.depth > room.length ? 90 : 0;
  const [width, depth] = footprintSize(product, rotation);
  const item = { uid, item_id: product.id, rotation, x: 0, z: 0 };
  const occupied = items.map(i => footprint(lookup[i.item_id], i));
  // Prefer the centre, then a free spot alongside an existing piece.
  const xs = [room.width / 2, width / 2, room.width - width / 2];
  const zs = [room.length / 2, depth / 2, room.length - depth / 2];
  for (const other of items) {
    const [w, d] = footprintSize(lookup[other.item_id], other.rotation);
    xs.push(other.x + (w + width) / 2 + .1, other.x - (w + width) / 2 - .1);
    zs.push(other.z + (d + depth) / 2 + .1, other.z - (d + depth) / 2 - .1);
  }
  for (const z of zs) {
    for (const x of xs) {
      const candidate = position(item, room, x, z, rotation, lookup);
      if (!candidate) return null;
      const bounds = footprint(product, candidate);
      if (!occupied.some(rect => intersects(rect, bounds))) return candidate;
    }
  }
  return null;
}

/**
 * Whether a placement suggested by the AI service is still valid in the room as it is now:
 * inside the walls, under the ceiling, clear of doors and of every placed piece.
 */
export function fitsAt(product: Product, spot: Placement, room: Room, items: PlacedItem[], catalog: Registry) {
  if (![0, 90, 180, 270].includes(spot.rotation) || product.height > room.height) return false;
  const bounds = footprint(product, spot);
  return inside(bounds, room) && !room.doors.some(door => intersects(bounds, doorZone(room, door))) &&
    !items.some(i => intersects(bounds, footprint(catalog[i.item_id], i)));
}
