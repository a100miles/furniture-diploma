import { footprint, intersects, type Rect } from "../../src/lib/geometry";
import type { PlacedItem, Wall } from "../../src/lib/types";
import type { Product } from "./catalog";
import { serviceCategory, type ListingCategory } from "./listing";
import { blocked, wallLength, WALLS, type PlannerRoom } from "./openings";
import { besideWalls, THICKNESS } from "./walls";

/**
 * Things around the furniture. They are sample models: no shop sells them here, so they have no
 * price and take no part in the budget, the estimate or the automatic arrangement.
 */
export const decorKinds = {
  floor_lamp: { label: "Floor lamp", level: "stand" },
  table_lamp: { label: "Table lamp", level: "top" },
  pendant: { label: "Pendant lamp", level: "hang" },
  rug: { label: "Rug", level: "flat" },
  plant: { label: "Plant", level: "stand" },
  vase: { label: "Vase", level: "top" },
  picture: { label: "Picture", level: "wall" },
  mirror: { label: "Mirror", level: "wall" },
  ottoman: { label: "Ottoman", level: "stand" },
  dining_table: { label: "Dining table", level: "stand" },
  dining_chair: { label: "Dining chair", level: "stand" },
} as const;
export type DecorKind = keyof typeof decorKinds;
export const DECOR_KINDS = Object.keys(decorKinds) as DecorKind[];
export const DECOR_LIMIT = 40;

export interface Decor {
  id: string;
  kind: DecorKind;
  /** ABO model. Its size is kept with it, so that a plan can be drawn without the model. */
  model: string;
  /** Width, height and depth in metres, always the real ones. */
  size: [number, number, number];
  x: number;
  z: number;
  rotation: number;
}
/** The pots come without plants. This says how far a plant rises above its pot, and how wide it grows. */
export const growth = ([, height]: Decor["size"]) => height > .4 ? { up: .85, spread: .62, broad: true } : { up: .62, spread: .42, broad: false };

/** The size in the room: that of the model, or of a pot with its plant. */
export function decorSize(kind: DecorKind, model: Decor["size"]): Decor["size"] {
  if (kind !== "plant") return model;
  const { up, spread } = growth(model);
  return [Math.max(model[0], spread), +(model[1] + up).toFixed(2), Math.max(model[2], spread)];
}

type Products = Record<string, Product>;
type Spot = Pick<Decor, "x" | "z" | "rotation">;

const levelOf = (d: Pick<Decor, "kind">) => decorKinds[d.kind].level;
const clamp = (v: number, lo: number, hi: number) => Math.min(Math.max(v, lo), hi);
const within = (r: Rect, p: { x: number; z: number }) => p.x > r.x0 && p.x < r.x1 && p.z > r.z0 && p.z < r.z1;
/** Where a piece faces. The view turns pieces clockwise, and at 0° they face the front wall. */
const facing = (rotation: number): [number, number] => [[0, 1], [-1, 0], [0, -1], [1, 0]][rotation / 90 % 4] as [number, number];
/** A step in a piece's own directions, on the floor. */
const turned = (x: number, z: number, rotation: number): [number, number] =>
  [[x, z], [-z, x], [-x, -z], [z, -x]][rotation / 90 % 4] as [number, number];

export function decorRect({ size: [w, , d], x, z, rotation }: Pick<Decor, "size"> & Spot): Rect {
  const [a, b] = rotation % 180 ? [d, w] : [w, d];
  return { x0: x - a / 2, x1: x + a / 2, z0: z - b / 2, z1: z + b / 2 };
}

/** Pieces with a flat top that something can stand on. */
const TOPS = new Set<ListingCategory>(["nightstand", "desk", "tv_stand", "coffee_table"]);

/** How high the item's lowest point is above the floor. */
export function decorHeight(item: Decor, room: PlannerRoom, items: PlacedItem[], products: Products) {
  const h = item.size[1];
  switch (levelOf(item)) {
    case "hang": return Math.max(.2, room.height - h);
    // A tall mirror stands on the floor. Anything else hangs with its middle at eye level.
    case "wall": return h > 1.4 ? .02 : clamp(1.55 - h / 2, .95, Math.max(.95, room.height - h - .08));
    case "top": return Math.max(0,
      ...items.filter(i => TOPS.has(serviceCategory(products[i.item_id])) && within(footprint(products[i.item_id], i), item)).map(i => products[i.item_id].height),
      ...(room.decor ?? []).filter(d => d.kind === "dining_table" && within(decorRect(d), item)).map(d => d.size[1]));
    default: return 0;
  }
}

/** The outer wall that a picture or a mirror hangs on, or "inner" for a wall inside the room. */
export function wallOf(item: Decor, room: PlannerRoom): Wall | "inner" {
  const { x, z, rotation } = item, near = .12;
  if (rotation === 0 && z < near) return "back";
  if (rotation === 180 && z > room.length - near) return "front";
  if (rotation === 270 && x < near) return "left";
  if (rotation === 90 && x > room.width - near) return "right";
  return "inner";
}

/** One side of a wall, and the stretches of it that are taken by doors, windows or other walls. */
interface Face { along: "x" | "z"; at: number; to: number; from: number; out: 1 | -1; taken: [number, number][] }
const MARGIN = .1;

function faces(room: PlannerRoom): Face[] {
  const inner = room.walls ?? [];
  const span = (o: { offset: number; width: number }): [number, number] => [o.offset - o.width / 2 - MARGIN, o.offset + o.width / 2 + MARGIN];
  const crossing = (along: "x" | "z", at: number) => inner.filter(w => w.along !== along && w.from < at + .02 && w.to > at - .02)
    .map((w): [number, number] => [w.at - THICKNESS / 2, w.at + THICKNESS / 2]);
  return [
    ...WALLS.map((wall): Face => {
      const along = wall === "back" || wall === "front" ? "x" : "z";
      const at = wall === "front" ? room.length : wall === "right" ? room.width : 0;
      return { along, at, from: 0, to: wallLength(room, wall), out: at ? -1 : 1,
        taken: [...[...room.doors, ...(room.windows ?? []), ...(room.open ?? [])].filter(o => o.wall === wall).map(span), ...crossing(along, at)] };
    }),
    ...inner.flatMap(w => ([-1, 1] as const).map((out): Face => {
      const at = w.at + out * THICKNESS / 2;
      return { along: w.along, at, from: w.from, to: w.to, out, taken: [...w.doors.map(span), ...crossing(w.along, at)] };
    })),
  ];
}

/** The nearest free stretch of wall for something that hangs on one. The item stays as it is when there is none. */
function onWall(item: Decor, room: PlannerRoom, x: number, z: number): Decor {
  const [w, , d] = item.size, half = w / 2 + .02;
  const others = (room.decor ?? []).filter(o => o.id !== item.id && levelOf(o) === "wall");
  let best: Decor | undefined, least = Infinity;
  for (const face of faces(room)) {
    const flat = face.along === "x";
    const rotation = flat ? (face.out > 0 ? 0 : 180) : face.out > 0 ? 270 : 90;
    const taken = [...face.taken, ...others.filter(o => o.rotation === rotation && Math.abs((flat ? o.z : o.x) - face.at) < .15)
      .map((o): [number, number] => { const c = flat ? o.x : o.z; return [c - o.size[0] / 2 - .04, c + o.size[0] / 2 + .04]; })];
    const wanted = clamp(flat ? x : z, face.from + half, face.to - half);
    for (const at of [wanted, ...taken.flatMap(([a, b]) => [a - half, b + half])]) {
      if (at < face.from + half - 1e-6 || at > face.to - half + 1e-6 || taken.some(([a, b]) => at + half > a + 1e-6 && at - half < b - 1e-6)) continue;
      const cost = Math.hypot(at - (flat ? x : z), face.at - (flat ? z : x));
      if (cost < least) {
        least = cost;
        const off = face.at + face.out * (d / 2 + .004);
        best = { ...item, rotation, ...(flat ? { x: at, z: off } : { x: off, z: at }) };
      }
    }
  }
  return best ?? item;
}

/** The item as near to a point as it can be: inside the room and beside its walls, or on the nearest free stretch of wall. */
export function placeDecor(item: Decor, room: PlannerRoom, x: number, z: number): Decor {
  if (levelOf(item) === "wall") return onWall(item, room, x, z);
  const [w, d] = item.rotation % 180 ? [item.size[2], item.size[0]] : [item.size[0], item.size[2]];
  const fit = (v: number, side: number, length: number) => side >= length ? length / 2 : clamp(Math.round(v * 20) / 20, side / 2, length - side / 2);
  const next = { ...item, x: fit(x, w, room.width), z: fit(z, d, room.length) };
  if (levelOf(item) !== "stand") return next;
  const [dx, dz] = besideWalls(room, decorRect(next)) ?? [0, 0];
  return { ...next, x: next.x + dx, z: next.z + dz };
}

/** What stood on a piece goes along when the piece is moved or turned. */
export function carry(decor: Decor[], product: Product, from: PlacedItem, to: PlacedItem): Decor[] {
  if (!TOPS.has(serviceCategory(product))) return decor;
  const box = footprint(product, from), turn = (to.rotation - from.rotation + 360) % 360;
  const rides = (d: Decor) => levelOf(d) === "top" && within(box, d);
  return decor.some(rides) ? decor.map(d => {
    if (!rides(d)) return d;
    const [x, z] = turned(d.x - from.x, d.z - from.z, turn);
    return { ...d, x: to.x + x, z: to.z + z, rotation: (d.rotation + turn) % 360 };
  }) : decor;
}

/** The free place with the lowest cost on a 15 cm grid, clear of furniture, doors, windows and other things that stand. */
function freePlace(item: Decor, room: PlannerRoom, items: PlacedItem[], products: Products, cost: (x: number, z: number) => number, around = 0): Decor | null {
  const taken = [...blocked(room, item.size[1]), ...items.map(i => footprint(products[i.item_id], i)),
    ...(room.decor ?? []).filter(d => d.id !== item.id && levelOf(d) === "stand").map(decorRect)];
  let best: Decor | null = null, least = Infinity;
  for (let x = 0; x <= room.width; x += .15) for (let z = 0; z <= room.length; z += .15) {
    const spot = placeDecor(item, room, x, z), price = cost(spot.x, spot.z);
    if (price >= least) continue;
    const r = decorRect(spot);
    const wide = { x0: r.x0 - around, x1: r.x1 + around, z0: r.z0 - around, z1: r.z1 + around };
    if (taken.some(t => intersects(t, wide))) continue;
    [best, least] = [spot, price];
  }
  return best;
}

/** Chairs around a table: along its long sides and at its ends, slid a little under the top and facing it. */
function seats(table: Decor, [, , depth]: Decor["size"]): Spot[] {
  const [w, , d] = table.size, slid = depth / 2 - .16, n = Math.max(1, Math.floor(w / .62));
  const side = Array.from({ length: n }, (_, i) => (i - (n - 1) / 2) * w / n);
  const local: Spot[] = [...side.flatMap(x => [{ x, z: -d / 2 - slid, rotation: 0 }, { x, z: d / 2 + slid, rotation: 180 }]),
    { x: -w / 2 - slid, z: 0, rotation: 270 }, { x: w / 2 + slid, z: 0, rotation: 90 }];
  return local.map(s => {
    const [x, z] = turned(s.x, s.z, table.rotation);
    return { x: table.x + x, z: table.z + z, rotation: (s.rotation + table.rotation) % 360 };
  });
}

/** A new item where such a thing usually goes: a rug by the sofa, a lamp in a corner, a picture over the bed. */
export function newDecor(kind: DecorKind, model: { id: string; size: Decor["size"] }, room: PlannerRoom, items: PlacedItem[], products: Products, id: string): Decor {
  const decor = room.decor ?? [];
  const item: Decor = { id, kind, model: model.id, size: model.size, x: room.width / 2, z: room.length / 2, rotation: 0 };
  const find = (...kinds: ListingCategory[]) => kinds.flatMap(k => items.filter(i => serviceCategory(products[i.item_id]) === k));
  const middle = { x: room.width / 2, z: room.length / 2 };
  const from = (p: { x: number; z: number }) => (x: number, z: number) => Math.hypot(x - p.x, z - p.z);
  const inCorner = (near?: PlacedItem) => (x: number, z: number) =>
    Math.min(x, room.width - x) + Math.min(z, room.length - z) + (near ? .25 * from(near)(x, z) : 0);
  const seat = find("sofa", "bed", "armchair")[0], fallback = () => placeDecor(item, room, middle.x, middle.z);
  switch (kind) {
    case "rug": {
      const table = find("coffee_table")[0], by = table ?? find("sofa", "bed")[0];
      if (!by) return placeDecor({ ...item, rotation: (model.size[0] > model.size[2]) === (room.width >= room.length) ? 0 : 90 }, room, middle.x, middle.z);
      const [dx, dz] = facing(by.rotation), step = by === table ? 0 : products[by.item_id].depth / 2 + model.size[2] / 2 - .35;
      const across = (table && seat ? seat : by).rotation % 180;
      return placeDecor({ ...item, rotation: model.size[0] >= model.size[2] ? across : 90 - across }, room, by.x + dx * step, by.z + dz * step);
    }
    case "floor_lamp": case "plant":
      return freePlace(item, room, items, products, inCorner(kind === "floor_lamp" ? seat : undefined), .02) ?? fallback();
    case "ottoman":
      return freePlace(item, room, items, products, from(find("coffee_table", "armchair", "sofa")[0] ?? middle), .1) ?? fallback();
    case "dining_table":
      return freePlace(item, room, items, products, from(middle), .5) ?? freePlace(item, room, items, products, from(middle)) ?? fallback();
    case "dining_chair": {
      const chairs = decor.filter(d => d.kind === kind);
      const free = decor.filter(d => d.kind === "dining_table").flatMap(t => seats(t, model.size)).find(s => {
        const r = decorRect({ ...item, ...s });
        return !chairs.some(c => Math.hypot(c.x - s.x, c.z - s.z) < .35) && r.x0 >= 0 && r.z0 >= 0 && r.x1 <= room.width && r.z1 <= room.length &&
          !items.some(i => intersects(footprint(products[i.item_id], i), r));
      });
      return free ? { ...item, ...free } : freePlace(item, room, items, products, from(middle)) ?? fallback();
    }
    case "table_lamp": case "vase": {
      const order = kind === "vase" ? find("coffee_table", "tv_stand", "desk", "nightstand") : find("nightstand", "desk", "tv_stand", "coffee_table");
      const top = order.find(i => !decor.some(d => levelOf(d) === "top" && within(footprint(products[i.item_id], i), d)));
      if (top) {
        // To one side of a desk or a TV stand, and in the middle of anything small.
        const { width } = products[top.item_id];
        const [x, z] = turned(width > .8 ? width / 2 - model.size[0] / 2 - .08 : 0, 0, top.rotation);
        return { ...item, x: top.x + x, z: top.z + z, rotation: top.rotation };
      }
      const table = decor.find(d => d.kind === "dining_table" && !decor.some(o => levelOf(o) === "top" && within(decorRect(d), o)));
      return table ? { ...item, x: table.x, z: table.z } : freePlace(item, room, items, products, inCorner(), .02) ?? fallback();
    }
    case "pendant": {
      const over = decor.find(d => d.kind === "dining_table") ?? find("coffee_table")[0] ?? middle;
      return placeDecor(item, room, over.x, over.z);
    }
    case "picture": case "mirror": {
      const wanted = kind === "mirror" ? [] : find("sofa", "bed", "desk").map(i => {
        const [dx, dz] = facing(i.rotation), back = products[i.item_id].depth / 2 + .2;
        return { x: i.x - dx * back, z: i.z - dz * back };
      });
      const lonely = wanted.find(p => !decor.some(d => levelOf(d) === "wall" && from(p)(d.x, d.z) < .9));
      const { x, z } = lonely ?? { x: room.width / 2, z: 0 };
      return onWall({ ...item, x, z }, room, x, z);
    }
  }
}

/** Decor after the room or its walls changed: everything keeps its place where that is still possible. */
export function settleDecor(room: PlannerRoom, shift = { x: 0, z: 0 }): PlannerRoom {
  if (!room.decor?.length) return room;
  const decor = room.decor.map(d => ({ ...d, x: d.x + shift.x, z: d.z + shift.z }));
  return { ...room, decor: decor.map(d => placeDecor(d, { ...room, decor }, d.x, d.z)) };
}

export function validDecor(decor: unknown, room: PlannerRoom) {
  return Array.isArray(decor) && decor.length <= DECOR_LIMIT && new Set(decor.map(d => d?.id)).size === decor.length &&
    decor.every(d => d && typeof d.id === "string" && d.id && Object.prototype.hasOwnProperty.call(decorKinds, d.kind) &&
      typeof d.model === "string" && /^[A-Z0-9]{10}$/.test(d.model) &&
      Array.isArray(d.size) && d.size.length === 3 && d.size.every((v: unknown) => Number.isFinite(v) && (v as number) > 0 && (v as number) < 5) &&
      Number.isFinite(d.x) && d.x >= 0 && d.x <= room.width && Number.isFinite(d.z) && d.z >= 0 && d.z <= room.length &&
      [0, 90, 180, 270].includes(d.rotation));
}
