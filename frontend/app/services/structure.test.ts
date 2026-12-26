import { expect, it } from "vitest";
import { plannerRoom } from "./apartment";
import { flat } from "./apartment.fixture";
import { apertureFrame, skirting, structure } from "./structure";

const room = plannerRoom(flat.rooms[0], flat.height);
const apartment = { plan: flat, visited: {}, focus: flat.rooms[0].id };

it("preserves a continuous partition and a single doorway when switching rooms", () => {
  const first = structure(apartment, room);
  const second = structure({ ...apartment, focus: flat.rooms[1].id, visited: { room1: { room, items: [] } } },
    plannerRoom(flat.rooms[1], flat.height));
  expect(first).toEqual(second);
  expect(first.openings).toHaveLength(2);
  const partition = first.walls.filter(w => w.x0 === 4);
  expect(partition.map(w => [w.z0, w.z1])).toEqual([[0, 2], [2.9, 6]]);
  const frame = apertureFrame(first.openings[0], flat.rooms[0]);
  expect(frame.side).toBe("left");
  expect(frame.x).toBe(flat.rooms[0].x);
  expect(frame.width).toBeCloseTo(.9);
  expect(frame.depth).toBeCloseTo(.15);
  const trim = skirting(first.walls, first.openings, flat.rooms);
  const middle = trim.filter(b => b.x1 - b.x0 < .03 && (b.x0 === 4.15 || b.x1 === 4));
  expect(middle).toHaveLength(4);
  expect(middle.every(b => b.z1 <= 2 || b.z0 >= 2.9)).toBe(true);
});

it("fills the old hole and cuts a new one without changing the original apartment", () => {
  const edited = { ...room, doors: [{ ...room.doors[0], offset: 4 }] };
  const result = structure(apartment, edited);
  const door = result.openings.find(o => o.kind === "door")!;
  expect(door.z0).toBeCloseTo(3.8);
  expect(door.z1).toBeCloseTo(4.7);
  expect(result.walls.some(w => w.x0 === 4 && w.z0 <= 2 && w.z1 >= 2.9)).toBe(true);
  expect(flat.openings[0].z0).toBe(2);
});
