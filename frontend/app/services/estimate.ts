import { plannerRoom } from "./apartment";
import { floorOf, floors, isWet } from "./floors";
import { DOOR_HEIGHT, type PlannerRoom } from "./openings";
import type { Project } from "./projects";
import type { Product } from "./catalog";

export const sources = {
  labour: { name: "Remstroymebel", url: "https://remstroymebel.kz/rascenki/" },
  paint: { name: "StroyDK", url: "https://stroydk.kz/tovary/kraski/interernaya-kraska/kraska-interernaya-belosnezhka-15-kg" },
  boards: { name: "Snabdi", url: "https://snabdi.kz/" },
};
export const defaultRates = {
  walls: 1500, ceiling: 2000, floor: 2500, skirting: 900, paint: 8850, boards: 4465,
};
export type Rates = typeof defaultRates;
export type RateKey = keyof Rates;
export const validRates = (rates: Rates) => rates && (Object.keys(defaultRates) as RateKey[]).every(key =>
  Number.isSafeInteger(rates[key]) && rates[key] >= 0 && rates[key] <= 10000000);

export function surfaces(room: PlannerRoom) {
  const perimeter = 2 * (room.width + room.length);
  const doors = room.doors.reduce((n, o) => n + o.width, 0);
  const gaps = (room.open ?? []).reduce((n, o) => n + o.width, 0);
  const windows = (room.windows ?? []).reduce((n, o) => n + o.width * o.height, 0);
  // Interior walls are painted and get skirting on both sides.
  const inner = 2 * (room.walls ?? []).reduce((n, w) => n + w.to - w.from, 0);
  const passages = 2 * (room.walls ?? []).reduce((n, w) => n + w.doors.reduce((m, d) => m + d.width, 0), 0);
  return {
    floor: room.width * room.length,
    walls: Math.max(0, (perimeter - gaps + inner) * room.height - (doors + passages) * Math.min(DOOR_HEIGHT, room.height) - windows),
    skirting: Math.max(0, perimeter - gaps - doors + inner - passages),
  };
}

export function estimate(project: Project, products: Record<string, Product>, all: boolean, rates: Rates) {
  const { apartment, room, items } = project;
  const target = apartment?.plan.rooms.find(r => r.id === apartment.focus);
  const current = { name: target?.name ?? "Room", room, items };
  const rooms = all && apartment ? apartment.plan.rooms.map(r => {
    if (r.id === apartment.focus) return current;
    const visit = apartment.visited[r.id];
    return { name: r.name, room: visit ? { ...visit.room, height: room.height } : plannerRoom(r, room.height),
      items: visit?.items ?? [] };
  }) : [current];
  let floor = 0, walls = 0, skirting = 0, dryFloor = 0;
  const pieces = new Map<Product, number>();
  for (const r of rooms) {
    const s = surfaces(r.room);
    floor += s.floor;
    walls += s.walls;
    if (floors[floorOf(r.room, r.name)].group === "Wood") dryFloor += s.floor;
    if (!isWet(r.name)) skirting += s.skirting;
    for (const item of r.items) {
      const p = products[item.item_id];
      pieces.set(p, (pieces.get(p) ?? 0) + 1);
    }
  }
  // Pool across rooms before rounding to full packs. Two coats at 140 g/m² per coat.
  const paint = Math.ceil((walls + floor) * .28 / 15 - 1e-9);
  const packs = Math.ceil(dryFloor * 1.1 / 2.131 - 1e-9);
  /** title and unit are English; the estimate dialog translates them, filling title's {placeholders} from vars. */
  function line(key: RateKey, title: string, quantity: number, unit: string, source: keyof typeof sources,
    vars?: Record<string, number>) {
    const qty = Math.round(quantity * 1000) / 1000;
    return { key, title, vars, qty, unit, source, cost: Math.round(qty * rates[key]) };
  }
  const labour = [
    line("walls", "Paint walls", walls, "m²", "labour"),
    line("ceiling", "Paint ceilings", floor, "m²", "labour"),
    line("floor", "Lay laminate", dryFloor, "m²", "labour"),
    line("skirting", "Fit skirting", skirting, "m", "labour"),
  ];
  const materials = [
    line("paint", "Белоснежка · 15 kg", paint, "tins", "paint"),
    line("boards", "Floorpan Indigo LM-024 · {n} packs", packs * 2.131, "m²", "boards", { n: packs }),
  ];
  const sum = (rows: { cost: number }[]) => rows.reduce((n, r) => n + r.cost, 0);
  const renovation = sum(materials) + sum(labour);
  const furniture = Array.from(pieces, ([product, quantity]) => ({ product, quantity, cost: product.price * quantity }));
  const furnishing = sum(furniture);
  return { floor, walls, dryFloor, rooms: rooms.length, materials, labour, furniture, furnishing,
    materialsTotal: sum(materials), labourTotal: sum(labour), renovation, total: renovation + furnishing };
}
