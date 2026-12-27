import { expect, it } from "vitest";
import { plannerRoom } from "./apartment";
import { flat } from "./apartment.fixture";
import { apertureFrame, shared, skirting, structure, withGaps } from "./structure";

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

it("takes down the wall between two rooms for both of them, and puts it back as the plan has it", () => {
  const [living, bedroom] = flat.rooms;
  const sides = shared(flat, living, "left");
  expect(sides).toHaveLength(1);
  expect(sides[0].room.id).toBe("room2");
  expect(sides[0].theirs).toMatchObject({ wall: "right", width: 5.5 });
  // Nothing is behind the outside walls.
  for (const wall of ["back", "front", "right"] as const) expect(shared(flat, living, wall)).toEqual([]);

  const open = withGaps(room, living, sides.map(s => s.mine), true);
  expect(open.doors).toEqual([]);
  expect(open.open).toContainEqual({ wall: "left", offset: 2.75, width: 5.5 });
  const next = plannerRoom(bedroom, flat.height), other = withGaps(next, bedroom, [sides[0].theirs], true);
  // The gap the plan had in this wall is part of the new one.
  expect(other.open!.filter(o => o.wall === "right")).toEqual([{ wall: "right", offset: 2.75, width: 5.5 }]);
  const result = structure({ ...apartment, visited: { room2: { room: other, items: [] } } }, open);
  expect(result.walls.some(w => w.x0 >= 4 && w.x1 <= 4.15 && w.z0 < 5 && w.z1 > 1)).toBe(false);
  expect(result.openings.map(o => o.kind)).toEqual(["window"]);

  const back = withGaps(open, living, sides.map(s => s.mine), false);
  expect(back.open).toEqual(room.open);
  expect(withGaps(other, bedroom, [sides[0].theirs], false).open).toEqual(next.open);
  // The wall is whole again: its door went with it.
  expect(structure(apartment, back).walls.some(w => w.x0 === 4 && w.z0 <= .25 && w.z1 >= 5.7)).toBe(true);
});
