import { describe, expect, it } from "vitest";
import { products } from "./catalog";
import {
  blocked, conflicts, defaultWindow, doorSwing, edgeSpan, freeOpening, openingProblem, refit, serviceRoom,
  wallPieces, type PlannerRoom, type Window,
} from "./openings";
import { emptyProject, readProject } from "./projects";

const room: PlannerRoom = { width: 5, length: 4, height: 2.7, doors: [], windows: [] };
const window: Window = { wall: "back", offset: 2.5, width: 1.2, sill: .9, height: 1.4 };

describe("doors and windows", () => {
  it("cuts holes out of a wall as boxes around them", () => {
    expect(wallPieces(5, 2.7, [[2, 3, .9, 2.3]])).toEqual([[0, 2, 0, 2.7], [2, 3, 0, .9], [2, 3, 2.3, 2.7], [3, 5, 0, 2.7]]);
    // A door reaches the floor, so nothing is left below it; holes are taken in order.
    expect(wallPieces(5, 2.7, [[3, 4, .9, 2.3], [0, 1, 0, 2.05]]))
      .toEqual([[0, 1, 2.05, 2.7], [1, 3, 0, 2.7], [3, 4, 0, .9], [3, 4, 2.3, 2.7], [4, 5, 0, 2.7]]);
  });

  it("explains why a door or window does not fit", () => {
    expect(openingProblem(room, "window", window, [])).toBe("");
    expect(openingProblem(room, "window", { ...window, offset: 4.6 }, [])).toBe("It must fit within the 5 m wall.");
    expect(openingProblem(room, "window", { ...window, wall: "left", offset: 3.6 }, []))
      .toBe("It must fit within the 4 m wall.");
    expect(openingProblem(room, "door", { wall: "back", offset: 1, width: .4 }, [])).toBe("Doors are 0.6–1.6 m wide.");
    expect(openingProblem(room, "window", { ...window, height: 1.8 }, []))
      .toBe("The window must fit between the floor and the ceiling.");
    expect(openingProblem(room, "window", { ...window, offset: NaN }, [])).toBe("Enter numbers in metres.");
    expect(openingProblem(room, "door", { wall: "back", offset: 3, width: .9 }, [window]))
      .toBe("It overlaps another door or window on this wall.");
    expect(openingProblem(room, "door", { wall: "front", offset: 3, width: .9 }, [window])).toBe("");
  });

  it("keeps openings on their walls when the room is resized", () => {
    const wide = { ...room, windows: [{ ...window, offset: 4 }], doors: [{ wall: "left" as const, offset: 3.4, width: .9 }] };
    expect(refit(wide, { ...room, width: 4.2, length: 3, height: 2.2 })).toEqual({
      doors: [{ wall: "left", offset: 2.55, width: .9 }],
      windows: [{ ...window, offset: 3.6, height: 1.25 }],
    });
    expect(refit(wide, { ...room, width: 1 })).toMatch(/window on the back wall won’t fit/);
  });

  it("keeps pieces taller than the sill out of the strip in front of a window", () => {
    const withWindow = { ...room, windows: [window] };
    const low = { uid: "a", item_id: "oslo", x: 2.5, z: .5, rotation: 0 };
    expect(products.oslo.height).toBeLessThan(window.sill);
    expect(conflicts(withWindow, [low], products).size).toBe(0);
    expect(conflicts({ ...withWindow, windows: [{ ...window, sill: .3 }] }, [low], products).size).toBe(1);
    expect(blocked(withWindow, 2)).toEqual([{ x0: 1.9, z0: 0, x1: 3.1, z1: .5 }]);
    expect(blocked(withWindow, .5)).toEqual([]);
  });

  it("draws openings on the edge of the plan and swings doors into the room", () => {
    const door = { wall: "back" as const, offset: 1, width: .8 };
    expect(edgeSpan(room, door)).toEqual([.6, 0, 1.4, 0]);
    expect(edgeSpan(room, { ...door, wall: "right" })).toEqual([5, .6, 5, 1.4]);
    expect(doorSwing(room, door)).toEqual({ hinge: [.6, 0], leaf: [.6, .8], jamb: [1.4, 0] });
    for (const wall of ["back", "left", "front", "right"] as const) {
      const { hinge, leaf, jamb } = doorSwing(room, { ...door, wall });
      expect(leaf.every((v, i) => v >= 0 && v <= [5, 4][i])).toBe(true);
      expect(Math.hypot(jamb[0] - hinge[0], jamb[1] - hinge[1])).toBeCloseTo(.8);
    }
  });

  it("adds a new opening at the first free place", () => {
    expect(freeOpening(room, "door")).toEqual({ wall: "back", offset: 2.5, width: .9 });
    const busy = { ...room, windows: [{ ...window, width: 4, offset: 2.5 }] };
    expect(freeOpening(busy, "window")).toEqual({ wall: "left", offset: 2, width: 1.2, sill: .9, height: 1.4 });
    const tiny = { ...room, width: 1, length: 1 };
    expect(freeOpening(tiny, "window")).toBeNull();
  });

  it("gives older saves the window they always showed and sends windows to the AI service", () => {
    const old = JSON.parse(JSON.stringify(emptyProject));
    delete old.room.windows;
    expect(readProject(JSON.stringify(old)).room.windows).toEqual([defaultWindow(emptyProject.room)]);
    const bad = { ...emptyProject, room: { ...emptyProject.room, windows: [{ ...window, offset: 9 }] } };
    expect(() => readProject(JSON.stringify(bad))).toThrow();
    expect(serviceRoom({ ...room, windows: [window] }).windows)
      .toEqual([{ wall: "back", offset: 2.5, width: 1.2, sill: .9, clearance: .5 }]);
  });
});
