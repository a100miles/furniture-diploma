import { footprint, footprintSize, intersects, snapInside } from "../../src/lib/geometry";
import type { PlacedItem, Room } from "../../src/lib/types";
import { products, type Product } from "../services/catalog";

export function position(item: PlacedItem, room: Room, x: number, z: number, rotation = item.rotation) {
  const product = products[item.item_id];
  const [width, depth] = footprintSize(product, rotation);
  if (width > room.width || depth > room.length || product.height > room.height) return null;
  const [nextX, nextZ] = snapInside(product, room, x, z, rotation);
  return { ...item, x: nextX, z: nextZ, rotation };
}

export function newItem(product: Product, room: Room, items: PlacedItem[], uid: string) {
  const rotation = product.width > room.width || product.depth > room.length ? 90 : 0;
  const [width, depth] = footprintSize(product, rotation);
  const item = { uid, item_id: product.id, rotation, x: 0, z: 0 };
  const occupied = items.map(i => footprint(products[i.item_id], i));
  // Prefer the centre, then a free spot alongside an existing piece.
  const xs = [room.width / 2, width / 2, room.width - width / 2];
  const zs = [room.length / 2, depth / 2, room.length - depth / 2];
  for (const other of items) {
    const [w, d] = footprintSize(products[other.item_id], other.rotation);
    xs.push(other.x + (w + width) / 2 + .1, other.x - (w + width) / 2 - .1);
    zs.push(other.z + (d + depth) / 2 + .1, other.z - (d + depth) / 2 - .1);
  }
  for (const z of zs) {
    for (const x of xs) {
      const candidate = position(item, room, x, z);
      if (!candidate) return null;
      const bounds = footprint(product, candidate);
      if (!occupied.some(rect => intersects(rect, bounds))) return candidate;
    }
  }
  return null;
}
