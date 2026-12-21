import { describe, expect, it } from "vitest";
import { products } from "./catalog";
import { focusable, plannerRoom, rescaled, subtract, validFlat } from "./apartment";
import { flat } from "./apartment.fixture";
import { emptyProject, readProject } from "./projects";

describe("apartment rooms in the planner", () => {
  it("turns detected openings into doors, windows and open spans that pass the planner checks", () => {
    const living = plannerRoom(flat.rooms[0], 2.7);
    expect(living).toMatchObject({ width: 3.65, length: 5.5, height: 2.7,
      doors: [{ wall: "left", offset: 2.2, width: .9 }],
      windows: [{ wall: "right", offset: 1.75, width: 2, sill: .9, height: 1.5 }],
      open: [{ wall: "front", offset: 1, width: 1.5 }] });
  });

  it("widens narrow doors to the minimum and drops overlapping ones and open spans", () => {
    const bedroom = plannerRoom(flat.rooms[1], 2.7);
    expect(bedroom.doors).toEqual([{ wall: "right", offset: 2.2, width: .6 }]);
    expect(bedroom.open).toEqual([]);
  });

  it("keeps rooms under a metre out of the planner", () => {
    expect(flat.rooms.map(focusable)).toEqual([true, true, false]);
  });

  it("rescales every wall, opening and room together", () => {
    const big = rescaled(flat, 1.1);
    expect(big.width).toBeCloseTo(8.8);
    expect(big.walls[2]).toEqual({ x0: 4.4, z0: 0, x1: 4.565, z1: 6.6 });
    expect(big.rooms[0]).toMatchObject({ x: 4.565, width: 4.015, doors: [{ offset: 2.42, width: .99 }] });
    expect(big.openings[0].kind).toBe("door");
  });

  it("cuts a rectangle out of a wall", () => {
    const wall = { x0: 0, z0: 0, x1: 4, z1: 1 };
    expect(subtract(wall, { x0: 5, z0: 0, x1: 6, z1: 1 })).toEqual([wall]);
    expect(subtract(wall, { x0: 1, z0: -1, x1: 2, z1: 2 })).toEqual([{ x0: 0, z0: 0, x1: 1, z1: 1 }, { x0: 2, z0: 0, x1: 4, z1: 1 }]);
    expect(subtract(wall, { x0: -1, z0: -1, x1: 5, z1: 2 })).toEqual([]);
  });

  it("rejects malformed apartments", () => {
    expect(validFlat(flat)).toBe(true);
    expect(validFlat({ ...flat, walls: [{ x0: 1, z0: 0, x1: 0, z1: 1 }] })).toBe(false);
    expect(validFlat({ ...flat, rooms: [flat.rooms[0], flat.rooms[0]] })).toBe(false);
    expect(validFlat({ ...flat, rooms: [{ ...flat.rooms[0], doors: [{ wall: "up" as never, offset: 1, width: 1 }] }] })).toBe(false);
  });

  it("saves and reloads an apartment with furniture in other rooms", () => {
    const room = plannerRoom(flat.rooms[0], 2.7);
    const bedroom = plannerRoom(flat.rooms[1], 2.7);
    const bed = { uid: "b", item_id: Object.keys(products)[0], x: 1.5, z: 1.5, rotation: 0 };
    const project = { ...emptyProject, room, apartment: { plan: flat, focus: "room1",
      visited: { room2: { room: bedroom, items: [bed] } } } };
    expect(readProject(JSON.stringify(project)).apartment?.visited.room2.items).toEqual([bed]);
    for (const apartment of [{ ...project.apartment, focus: "room3" }, { ...project.apartment, focus: "nope" },
      { ...project.apartment, visited: { room1: { room, items: [] } } },
      { ...project.apartment, visited: { room2: { room: bedroom, items: [{ ...bed, item_id: "missing" }] } } }]) {
      expect(() => readProject(JSON.stringify({ ...project, apartment }))).toThrow("Invalid project");
    }
  });
});
