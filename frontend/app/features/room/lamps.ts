import type { PlacedItem } from "../../../src/lib/types";
import type { Product } from "../../services/catalog";
import { decorHeight, type Decor } from "../../services/decor";
import type { PlannerRoom } from "../../services/openings";
import type { DecorIndex } from "./generic";

/** A light in the room after dark: where it is in metres, how strong in candela, its colour, and the radius of what shines. */
export interface Lamp { x: number; y: number; z: number; power: number; color: string; size: number }

/** More than these would slow every material down. The strongest are kept. */
export const LAMP_LIMIT = 5;
const kinds = {
  floor_lamp: { power: 6, size: .13, at: .82 },
  table_lamp: { power: 3.4, size: .09, at: .75 },
  pendant: { power: 11, size: .14, at: .15 },
} as const;
const isLamp = (kind: string): kind is keyof typeof kinds => kind in kinds;

/** The middle and the area of every space that interior walls divide a room into. A wall that ends in the room divides nothing. */
export function spaces({ width, length, walls = [] }: Pick<PlannerRoom, "width" | "length" | "walls">) {
  const step = .25, columns = Math.max(1, Math.round(width / step)), rows = Math.max(1, Math.round(length / step));
  const x = (i: number) => (i % columns + .5) * width / columns, z = (i: number) => (Math.floor(i / columns) + .5) * length / rows;
  const between = (at: number, a: number, b: number) => at > Math.min(a, b) && at <= Math.max(a, b);
  const open = (a: number, b: number) => !walls.some(w => w.along === "x"
    ? between(w.at, z(a), z(b)) && x(a) > w.from && x(a) < w.to : between(w.at, x(a), x(b)) && z(a) > w.from && z(a) < w.to);
  const seen = new Set<number>(), found: { x: number; z: number; area: number }[] = [];
  for (let first = 0; first < columns * rows; first++) {
    if (seen.has(first)) continue;
    const cells = [first];
    seen.add(first);
    for (const cell of cells) {
      for (const [next, inside] of [[cell - 1, cell % columns > 0], [cell + 1, cell % columns < columns - 1], [cell - columns, cell >= columns], [cell + columns, cell < columns * (rows - 1)]] as const) {
        if (!inside || seen.has(next) || !open(cell, next)) continue;
        seen.add(next);
        cells.push(next);
      }
    }
    const mean = (of: (i: number) => number) => cells.reduce((sum, i) => sum + of(i), 0) / cells.length;
    // The middle of an angled space may lie behind the wall: take the nearest place that is in it.
    const [mx, mz] = [mean(x), mean(z)], off = (i: number) => Math.hypot(x(i) - mx, z(i) - mz);
    const at = off(cells.reduce((a, b) => off(b) < off(a) ? b : a)) > step ? cells.reduce((a, b) => off(b) < off(a) ? b : a) : -1;
    found.push({ x: at < 0 ? mx : x(at), z: at < 0 ? mz : z(at), area: cells.length * width * length / columns / rows });
  }
  return found.sort((a, b) => b.area - a.area);
}

/** Where a lamp shines from: its own light point, turned with it. */
function shining(item: Decor, base: number, index: DecorIndex): Lamp | null {
  if (!isLamp(item.kind)) return null;
  const { power, size, at } = kinds[item.kind];
  const [lx, ly, lz] = index[item.kind]?.find(m => m.id === item.model)?.light ?? [0, item.size[1] * at, 0];
  const turn = -item.rotation * Math.PI / 180, cos = Math.cos(turn), sin = Math.sin(turn);
  return { x: item.x + lx * cos + lz * sin, y: base + ly, z: item.z - lx * sin + lz * cos, power, size, color: "#ffd2a0" };
}

/** Everything that shines in a room at night: its lamps, and a light in the middle of the ceiling of every space without a pendant. */
export function lampsIn(room: PlannerRoom, items: PlacedItem[], products: Record<string, Product>, index: DecorIndex, ceiling: boolean): Lamp[] {
  const decor = room.decor ?? [];
  const own = decor.flatMap(d => shining(d, isLamp(d.kind) ? decorHeight(d, room, items, products) : 0, index) ?? []);
  const hung = decor.filter(d => d.kind === "pendant");
  const above = !ceiling ? [] : spaces(room).filter(s => s.area > 1)
    .filter((s, _, all) => !hung.some(p => all.every(o => Math.hypot(o.x - p.x, o.z - p.z) >= Math.hypot(s.x - p.x, s.z - p.z) - 1e-6)))
    // With other lamps in the room the ceiling is only there to fill in.
    .map(({ x, z, area }): Lamp => ({ x, z, y: room.height - .22, size: .2, color: "#ffe4c6", power: Math.min(24, 4 + .6 * area) * (own.length ? .55 : 1) }));
  return [...above, ...own].sort((a, b) => b.power - a.power).slice(0, LAMP_LIMIT);
}
