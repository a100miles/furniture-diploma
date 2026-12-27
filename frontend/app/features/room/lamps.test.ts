import { describe, expect, it } from "vitest";
import type { Decor } from "../../services/decor";
import type { PlannerRoom } from "../../services/openings";
import { lampsIn, LAMP_LIMIT, spaces } from "./lamps";
import { ShaderChunk } from "three";
import "./lighting";

const room: PlannerRoom = { width: 6, length: 4, height: 2.7, doors: [], windows: [] };
const decor = (part: Partial<Decor>): Decor => ({ id: "a", kind: "floor_lamp", model: "B07DBJJ5Q9", size: [.4, 1.5, .4], x: 1, z: 1, rotation: 0, ...part });

describe("spaces of a room", () => {
  it("is the whole room when no wall divides it", () => {
    const [only, ...rest] = spaces(room);
    expect(rest).toHaveLength(0);
    expect(only.x).toBeCloseTo(3);
    expect(only.z).toBeCloseTo(2);
    expect(only.area).toBeCloseTo(24);
  });
  it("divides at a wall from side to side, even at its door, and not at a wall that ends in the room", () => {
    const wall = { id: "w", along: "z" as const, at: 2, from: 0, to: 4, doors: [{ offset: 2, width: .9 }] };
    const [large, small] = spaces({ ...room, walls: [wall] });
    expect(large.area).toBeCloseTo(16);
    expect(large.x).toBeCloseTo(4);
    expect(small.area).toBeCloseTo(8);
    expect(small.x).toBeCloseTo(1);
    expect(spaces({ ...room, walls: [{ ...wall, to: 2.5, doors: [] }] })).toHaveLength(1);
  });
});

describe("lamps after dark", () => {
  it("lights every space from its ceiling, and a pendant takes the place of that light", () => {
    const walls = [{ id: "w", along: "z" as const, at: 3, from: 0, to: 4, doors: [] }];
    expect(lampsIn({ ...room, walls }, [], {}, {}, true)).toHaveLength(2);
    expect(lampsIn({ ...room, walls }, [], {}, {}, false)).toHaveLength(0);
    const hung = lampsIn({ ...room, walls, decor: [decor({ kind: "pendant", size: [.5, 1, .5], x: 1.5, z: 2 })] }, [], {}, {}, true);
    expect(hung).toHaveLength(2);
    expect(hung.filter(l => l.x > 3)).toHaveLength(1);
    expect(hung.find(l => l.x < 3)!.y).toBeCloseTo(2.7 - 1 + .15);
  });
  it("shines from the light of the model, turned with the lamp", () => {
    const index = { floor_lamp: [{ id: "B07DBJJ5Q9", light: [0, 1.6, .5] }] } as never;
    const [lamp] = lampsIn({ ...room, decor: [decor({ rotation: 90 })] }, [], {}, index, false);
    // At 90° the lamp faces the left wall.
    expect(lamp.x).toBeCloseTo(.5);
    expect(lamp.z).toBeCloseTo(1);
    expect(lamp.y).toBeCloseTo(1.6);
  });
  it("keeps the strongest lamps when there are many", () => {
    const many = Array.from({ length: 8 }, (_, i) => decor({ id: String(i), kind: i ? "table_lamp" : "floor_lamp", x: 1 + i * .5 }));
    const lamps = lampsIn({ ...room, decor: many }, [], {}, {}, true);
    expect(lamps).toHaveLength(LAMP_LIMIT);
    expect(lamps[0].y).toBeCloseTo(2.48);
    expect(lamps[1].x).toBeCloseTo(1);
  });
});

it("still finds the parts of the library's shaders that it replaces with loops", () => {
  // If this fails after an update of three.js, rooms still look right but take longer to open.
  expect(ShaderChunk.shadowmap_pars_fragment).toContain("i < 12");
  expect(ShaderChunk.shadowmap_pars_fragment).toContain("i < 9");
  expect(ShaderChunk.lights_fragment_begin).toContain("if (!directLight.visible) continue;");
});
