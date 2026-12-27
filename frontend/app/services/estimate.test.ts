import { expect, it } from "vitest";
import { plannerRoom } from "./apartment";
import { flat } from "./apartment.fixture";
import { products } from "./catalog";
import { defaultRates, estimate, surfaces } from "./estimate";
import type { Floor } from "./floors";
import { emptyProject, readProject } from "./projects";

it("deducts door leaves, window glazing and full-height open passages", () => {
  const area = surfaces({ width: 5, length: 4, height: 2.7, doors: [{ wall: "front", offset: 1, width: .9 }],
    windows: [{ wall: "left", offset: 2, width: 2, height: 1.5, sill: .9 }],
    open: [{ wall: "right", offset: 2, width: 2 }] });
  expect(area.floor).toBe(20);
  expect(area.walls).toBeCloseTo(16 * 2.7 - .9 * 2.05 - 3);
  expect(area.skirting).toBeCloseTo(15.1);
});

it("rounds up to whole tins and packs and applies edited rates without affecting other lines", () => {
  const base = estimate(emptyProject, products, false, defaultRates);
  expect(base.materials[0].qty).toBe(2);
  expect(base.materials[1].qty).toBeCloseTo(11 * 2.131);
  expect(base.renovation).toBe(base.labourTotal + base.materialsTotal);
  const rates = { ...defaultRates, ceiling: 0 };
  expect(estimate(emptyProject, products, false, rates).total).toBe(base.total - 20 * defaultRates.ceiling);
  expect(readProject(JSON.stringify({ ...emptyProject, rates })).rates).toEqual(rates);
  expect(() => readProject(JSON.stringify({ ...emptyProject, rates: { ...rates, boards: -1 } }))).toThrow();
});

it("prices boards only where the chosen floor is made of them", () => {
  const boards = (floor?: Floor) => {
    const { dryFloor, floor: area, materials, labour } = estimate({ ...emptyProject, room: { ...emptyProject.room, floor } }, products, false, defaultRates);
    return [area, dryFloor, materials[1].cost + labour[2].cost > 0];
  };
  expect(boards()).toEqual([20, 20, true]);
  expect(boards("herringbone")).toEqual([20, 20, true]);
  expect(boards("carpet-cream")).toEqual([20, 0, false]);
});

it("counts placed pieces once per room and skips laminate in the bathroom", () => {
  const item = { uid: "a", item_id: "lund", x: 1, z: 1, rotation: 0 };
  const plan = { ...flat, rooms: [flat.rooms[0], { ...flat.rooms[1], name: "Bathroom" }] };
  const project = { ...emptyProject, room: plannerRoom(plan.rooms[0], 2.7), items: [item],
    apartment: { plan, focus: "room1", visited: { room2: {
      room: plannerRoom(plan.rooms[1], 2.7), items: [{ ...item, uid: "b" }] } } } };
  const room = estimate(project, products, false, defaultRates);
  const all = estimate(project, products, true, defaultRates);
  expect(all.floor).toBeGreaterThan(room.floor);
  expect(all.dryFloor).toBe(room.floor);
  expect(all.furnishing).toBe(2 * products.lund.price);
  expect(all.total).toBe(all.renovation + all.furnishing);
});
