import { describe, expect, it } from "vitest";
import { intersects } from "../../src/lib/geometry";
import { products } from "./catalog";
import { estimate, defaultRates, surfaces } from "./estimate";
import { conflicts, freeOpening, refit, serviceRoom, type PlannerRoom, type Window } from "./openings";
import { emptyProject, readProject } from "./projects";
import { position } from "../state/edit";
import {
  besideWalls, freeWall, freeWallDoor, movedWall, THICKNESS, turnedWall, wallDoorZones, wallProblem, wallRect, wallSolids, wallsProblem,
  type InnerWall,
} from "./walls";

const window: Window = { wall: "left", offset: 2, width: 1.2, sill: .9, height: 1.4 };
/** Across the room at x = 3, with a door in the middle. */
const wall: InnerWall = { id: "a", along: "z", at: 3, from: 0, to: 4, doors: [{ offset: 2, width: .8 }] };
const room: PlannerRoom = { width: 6, length: 4, height: 2.7, doors: [], windows: [], walls: [wall] };

describe("interior walls", () => {
  it("stand as solid pieces beside their doors, with free floor on both sides of each door", () => {
    expect(wallSolids(wall)).toEqual([{ z0: 0, z1: 1.6, x0: 2.95, x1: 3.05 }, { z0: 2.4, z1: 4, x0: 2.95, x1: 3.05 }]);
    const [zone] = wallDoorZones(wall);
    expect([zone.z0, zone.z1]).toEqual([1.6, 2.4]);
    expect(zone.x1 - zone.x0).toBeCloseTo(THICKNESS + 2 * .8);
  });

  it("explains why a wall cannot stand somewhere", () => {
    const problem = (changes: Partial<InnerWall>, base = room) => wallProblem(base, { ...wall, ...changes });
    expect(problem({})).toBe("");
    expect(problem({ at: 6 })).toBe("The wall must stay inside the room.");
    expect(problem({ to: 4.2 })).toBe("The wall must stay inside the room.");
    expect(problem({ to: .2, doors: [] })).toBe("A wall is at least 0.3 m long.");
    expect(problem({ to: 2.3 })).toBe("The wall is too short for its door.");
    expect(problem({ doors: [{ offset: 1, width: .8 }, { offset: 1.7, width: .8 }] })).toBe("It overlaps another door in this wall.");
    expect(problem({ doors: [{ offset: 2, width: .4 }] })).toBe("Doors are 0.6–1.6 m wide.");
    expect(problem({ at: NaN })).toBe("Enter numbers in metres.");
    expect(problem({ at: .2 }, { ...room, windows: [window] })).toBe("The wall would block a window.");
    expect(problem({ doors: [] }, { ...room, doors: [{ wall: "back", offset: 3, width: .9 }] })).toBe("Keep the door swing clear.");
    expect(problem({ id: "b", at: 3.05 })).toBe("It overlaps another wall.");
    // A second wall may end at the first one, but not in its doorway.
    const branch: InnerWall = { id: "b", along: "x", at: 1, from: 3.05, to: 6, doors: [] };
    expect(wallProblem(room, branch)).toBe("");
    expect(wallProblem(room, { ...branch, at: 2 })).toBe("Keep the door swing clear.");
    expect(wallsProblem({ ...room, walls: [wall, branch] })).toBe("");
    expect(wallsProblem({ ...room, walls: Array.from({ length: 9 }, (_, i) => ({ ...wall, id: String(i) })) }))
      .toBe("A room can have up to 8 interior walls.");
  });

  it("move on a 5 cm grid, take their doors along and stick to other walls", () => {
    expect(movedWall(room, wall, "body", .52, 1)).toMatchObject({ at: 3.5, from: 0, to: 4 });
    const short = { ...wall, from: 1, to: 3 };
    const near = movedWall(room, short, "body", 0, -.92);
    expect(near).toMatchObject({ from: 0, to: 2 });
    expect(near.doors[0].offset).toBeCloseTo(1);
    // The arrow keys can take it off the wall again in small steps.
    expect(movedWall({ ...room, walls: [near] }, near, "body", 0, .05, false).from).toBeCloseTo(.05);
    expect(movedWall(room, short, "to", 0, .93).to).toBe(4);
    // The door moves in rather than ending up outside a shorter wall.
    expect(movedWall(room, wall, "to", 0, -1.8)).toMatchObject({ to: 2.2, doors: [{ offset: 1.75, width: .8 }] });
    expect(movedWall(room, wall, "body", 99, 0).at).toBeCloseTo(6 - THICKNESS / 2);
  });

  it("turn about their middle and stay in the room", () => {
    const turned = turnedWall(room, wall);
    expect(turned).toMatchObject({ along: "x", at: 2, from: 0, to: 6, doors: [{ offset: 3, width: .8 }] });
    expect(turnedWall(room, { ...wall, from: 0, to: 1.5, at: 5.8, doors: [] })).toMatchObject({ along: "x", at: .75, from: 4.5, to: 6 });
    expect(wallProblem(room, turned, [])).toBe("");
  });

  it("find a free place for a new wall and for its door", () => {
    const empty = { ...room, walls: [] };
    const made = freeWall(empty, "n", [])!;
    expect(made).toMatchObject({ along: "z", at: 3, from: 0, to: 4, doors: [{ offset: 2, width: .8 }] });
    const sofa = { x0: 2, x1: 4, z0: 0, z1: 1 };
    const beside = freeWall(empty, "n", [sofa])!;
    expect(wallSolids(beside).some(s => intersects(s, sofa))).toBe(false);
    const second = freeWallDoor(room, wall)!;
    expect(second.doors).toHaveLength(2);
    expect(wallProblem(room, second)).toBe("");
    expect(freeWallDoor(room, { ...wall, to: 1.2, doors: [{ offset: .6, width: .8 }] })).toBeNull();
  });

  it("keep furniture out: pieces are marked, pushed aside and never placed inside a wall", () => {
    const item = { uid: "s", item_id: "lund", x: 3, z: .6, rotation: 0 };
    expect(conflicts(room, [item], products).size).toBe(1);
    const next = position(item, room, 3.1, .6)!;
    expect(next.x).toBeCloseTo(3.05 + products.lund.width / 2);
    expect(conflicts(room, [next], products).size).toBe(0);
    // In front of the door it is allowed to go only outside of the free floor.
    expect(conflicts(room, [{ ...item, x: 3.5, z: 2 }], products).size).toBe(1);
    expect(besideWalls(room, wallRect({ ...wall, from: 0, to: 1 }))).not.toEqual([0, 0]);
    expect(besideWalls(room, { x0: 0, x1: 1, z0: 0, z1: 1 })).toEqual([0, 0]);
  });

  it("follow the room when it is resized from any side", () => {
    // The right wall moves out, the front one in: the wall still reaches from back to front.
    expect(refit(room, { ...room, width: 7, length: 3.5 })).toMatchObject({ walls: [{ at: 3, from: 0, to: 3.5 }] });
    // The left wall moves 1 m out: everything keeps its place in the world.
    const wider = refit(room, { ...room, width: 7 }, { x: 1, z: 0 });
    expect(wider).toMatchObject({ walls: [{ at: 4 }] });
    expect(refit({ ...room, windows: [window] }, { ...room, width: 3.2 })).toMatchObject({ walls: [{ at: 3 }] });
    // In a room this narrow the wall would stand in the door's way.
    expect(refit({ ...room, doors: [{ wall: "back", offset: .5, width: .9 }] }, { ...room, width: 1 })).toMatch(/interior wall won’t fit/);
  });

  it("leave new doors and windows a place where nothing is in the way", () => {
    // The first choice, the middle of the back wall, is where the interior wall starts.
    const door = freeOpening(room, "door")!;
    expect(door.wall).toBe("back");
    expect(Math.abs(door.offset - 3)).toBeGreaterThan(.45);
    const open = { ...room, walls: [], open: [{ wall: "back" as const, offset: 3, width: 6 }] };
    expect(freeOpening(open, "door")!.wall).not.toBe("back");
  });

  it("are saved, checked when loaded and sent to the layout service without their ids", () => {
    const project = { ...emptyProject, room };
    expect(readProject(JSON.stringify(project)).room.walls).toEqual([wall]);
    expect(readProject(JSON.stringify(emptyProject)).room.walls).toBeUndefined();
    for (const walls of [[{ ...wall, at: 9 }], [wall, wall], [{ ...wall, along: "y" }], [{ ...wall, doors: null }], {}, [null]]) {
      expect(() => readProject(JSON.stringify({ ...project, room: { ...room, walls } }))).toThrow();
    }
    const { id: _, ...sent } = wall;
    expect(serviceRoom(room).walls).toEqual([sent]);
    expect(serviceRoom({ ...room, walls: [] })).not.toHaveProperty("walls");
  });

  it("are painted on both sides in the estimate", () => {
    const without = surfaces({ ...room, walls: [] }), area = surfaces(room);
    expect(area.walls - without.walls).toBeCloseTo(2 * (4 * 2.7 - .8 * 2.05));
    expect(area.skirting - without.skirting).toBeCloseTo(2 * 3.2);
    const total = (r: PlannerRoom) => estimate({ ...emptyProject, room: r }, products, false, defaultRates).renovation;
    expect(total(room)).toBeGreaterThan(total({ ...room, walls: [] }));
  });
});
