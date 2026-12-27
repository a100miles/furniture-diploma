import { describe, expect, it } from "vitest";
import type { Box } from "../../services/apartment";
import { flat } from "../../services/apartment.fixture";
import { plannerRoom } from "../../services/apartment";
import { DOOR_HEIGHT, WALLS, wallLength, type PlannerRoom } from "../../services/openings";
import { buildGeometry, disposeGeometries } from "./architecture";
import { apartmentBuilding, OUTER, roomBuilding, type Building } from "./building";

const room: PlannerRoom = {
  width: 5, length: 4, height: 2.7,
  doors: [{ wall: "back", offset: 1, width: .9 }, { wall: "left", offset: 3, width: .8 }],
  windows: [{ wall: "right", offset: 2, width: 1.6, height: 1.4, sill: .9 }],
};
const volume = (b: Building) => b.solids.reduce((sum, s) => sum + (s.x1 - s.x0) * (s.z1 - s.z0) * (s.y1 - s.y0), 0);
const solidAt = (b: Building, x: number, y: number, z: number) =>
  b.solids.filter(s => x > s.x0 && x < s.x1 && z > s.z0 && z < s.z1 && y > s.y0 && y < s.y1).length;
const area = (b: Box) => (b.x1 - b.x0) * (b.z1 - b.z0);

describe("room as a building", () => {
  it("leaves real holes for doors and windows and fills everything else once", () => {
    const b = roomBuilding(room);
    // Doorways reach the floor, windows stand on a sill, and there is wall above both.
    expect(solidAt(b, 1, 1, -.1)).toBe(0);
    expect(solidAt(b, 1, DOOR_HEIGHT + .1, -.1)).toBe(1);
    expect(solidAt(b, 5.1, 1.5, 2)).toBe(0);
    expect(solidAt(b, 5.1, .5, 2)).toBe(1);
    expect(solidAt(b, 5.1, 2.5, 2)).toBe(1);
    const walls = (2 * (5 + 4) * OUTER + 4 * OUTER * OUTER) * 2.7;
    const holes = ((.9 + .8) * DOOR_HEIGHT + 1.6 * 1.4) * OUTER;
    expect(volume(b)).toBeCloseTo(walls - holes);
  });

  it("knows which side every wall is on, so the view can lower the near ones", () => {
    const b = roomBuilding({ ...room, doors: [], windows: [] });
    for (const wall of WALLS) {
      const [x, z] = { back: [0, -1], front: [0, 1], left: [-1, 0], right: [1, 0] }[wall];
      const pieces = b.solids.filter(s => s.facing[0] === x && s.facing[1] === z);
      expect(pieces.reduce((sum, s) => sum + area(s), 0)).toBeCloseTo(wallLength(room, wall) * OUTER);
    }
    expect(b.solids.filter(s => s.facing[0] && s.facing[1])).toHaveLength(4);
  });

  it("drops the corner post between two open sides", () => {
    const open: PlannerRoom["open"] = [{ wall: "front", offset: 2.5, width: 5 }, { wall: "right", offset: 2, width: 4 }];
    const b = roomBuilding({ ...room, windows: [], doors: [], open });
    expect(solidAt(b, 5.1, 1, 4.1)).toBe(0);
    expect(solidAt(b, 5.1, 1, -.1)).toBe(1);
    // The floor runs on where a wall is missing.
    expect(b.floors.reduce((sum, f) => sum + area(f), 0)).toBeCloseTo(20 + 9 * OUTER);
  });

  it("gives doors and windows the full depth of the wall and turns them into the room", () => {
    const { doors: [door], windows: [window] } = roomBuilding(room);
    expect(door).toMatchObject({ x: 1, z: 0, rotation: 0, depth: OUTER, height: DOOR_HEIGHT });
    expect(window).toMatchObject({ x: 5, z: 2, rotation: -Math.PI / 2, sill: .9, height: 1.4 });
  });
});

describe("floors", () => {
  it("use what was chosen for the room, or what suits its name", () => {
    expect(roomBuilding(room).floors.every(f => f.floor === "oak")).toBe(true);
    expect(roomBuilding({ ...room, floor: "terrazzo" }).floors.every(f => f.floor === "terrazzo")).toBe(true);
    const [living, bedroom, closet] = flat.rooms;
    const plan = { ...flat, rooms: [living, bedroom, { ...closet, name: "Bathroom" }] };
    const visited = { room2: { room: { ...plannerRoom(bedroom, 2.7), floor: "carpet-grey" as const }, items: [] } };
    const own = { ...plannerRoom(living, 2.7), floor: "walnut" as const };
    expect(apartmentBuilding({ plan, focus: "room1", visited }, own).floors.slice(1).map(f => f.floor))
      .toEqual(["walnut", "carpet-grey", "tile-white"]);
  });
});

describe("interior walls as a building", () => {
  const inside: PlannerRoom = { ...room, walls: [{ id: "w", along: "x", at: 2.5, from: 0, to: 3, doors: [{ offset: 1, width: .8 }] }] };

  it("stand in the room with a real doorway, and are always low in the cutaway view", () => {
    const plain = roomBuilding(room), b = roomBuilding(inside);
    expect(solidAt(b, 2, 1, 2.5)).toBe(1);
    expect(solidAt(b, 1, 1, 2.5)).toBe(0);
    expect(solidAt(b, 1, DOOR_HEIGHT + .1, 2.5)).toBe(1);
    expect(volume(b) - volume(plain)).toBeCloseTo((3 * 2.7 - .8 * DOOR_HEIGHT) * .1);
    expect(b.solids.slice(plain.solids.length).every(s => s.facing[0] === 0 && s.facing[1] === 0)).toBe(true);
    expect(b.doors[2]).toMatchObject({ x: 1, z: 2.55, depth: .1, rotation: 0 });
    // Skirting on both faces, not across the doorway.
    const strips = b.skirting.slice(plain.skirting.length);
    expect(strips.reduce((sum, s) => sum + s.x1 - s.x0, 0)).toBeCloseTo(2 * 2.2);
  });

  it("are drawn in every room of an apartment, where that room is", () => {
    const [living, bedroom] = flat.rooms, height = flat.height;
    const wall = { id: "w", along: "x" as const, at: 4, from: 0, to: 2, doors: [] };
    const visited = { room2: { room: { ...plannerRoom(bedroom, height), walls: [wall] }, items: [] } };
    const b = apartmentBuilding({ plan: flat, focus: "room1", visited }, plannerRoom(living, height));
    expect(solidAt(b, bedroom.x - living.x + 1, 1, bedroom.z - living.z + 4)).toBe(1);
  });
});

describe("apartment as a building", () => {
  const target = flat.rooms[0], inner = plannerRoom(target, flat.height);
  const b = apartmentBuilding({ plan: flat, focus: target.id, visited: {} }, inner);

  it("keeps the shared partition once, with its doorway, in the coordinates of the edited room", () => {
    expect(solidAt(b, -.07, 1, 1)).toBe(1);
    expect(solidAt(b, -.07, 1, 2.2)).toBe(0);
    expect(solidAt(b, -.07, 2.4, 2.2)).toBe(1);
    expect(b.doors).toHaveLength(1);
    expect(b.windows).toHaveLength(1);
  });

  it("lowers the partition only when it hides the edited room", () => {
    const partition = (focus: typeof target) => apartmentBuilding({ plan: flat, focus: focus.id, visited: {} }, plannerRoom(focus, flat.height))
      .solids.find(s => s.x1 - s.x0 < .16 && s.y0 === 0)!.facing;
    expect(partition(flat.rooms[0])).toEqual([-1, 0]);
    expect(partition(flat.rooms[1])).toEqual([1, 0]);
  });
});

describe("geometry", () => {
  const building = roomBuilding(room), shapes = buildGeometry(building);
  const { floors, ...parts } = shapes;

  it("stays finite, indexed and close to the walls it belongs to", () => {
    for (const [name, g] of Object.entries(parts)) {
      const { position, normal, cut } = g.attributes;
      if (name !== "slab") expect(cut.count, name).toBe(position.count);
      expect(Math.max(...g.index!.array), name).toBeLessThan(position.count);
      g.computeBoundingBox();
      const { min, max } = g.boundingBox!;
      expect(Number.isFinite(min.length() + max.length()), name).toBe(true);
      expect(min.x, name).toBeGreaterThan(-OUTER - .1);
      expect(max.x, name).toBeLessThan(5 + OUTER + .1);
      expect(max.y, name).toBeLessThan(2.7001);
      for (let i = 0; i < normal.count; i += 7) {
        expect(Math.hypot(normal.getX(i), normal.getY(i), normal.getZ(i)), name).toBeCloseTo(1);
      }
    }
    expect(floors.map(f => f.floor)).toEqual(["oak"]);
  });

  it("faces every triangle outwards", () => {
    for (const g of [shapes.walls, shapes.paint, shapes.wood, shapes.slab]) {
      const { position: p, normal: n } = g.attributes, index = g.index!.array;
      for (let i = 0; i < index.length; i += 3) {
        const [a, b, c] = [index[i], index[i + 1], index[i + 2]];
        const u = [p.getX(b) - p.getX(a), p.getY(b) - p.getY(a), p.getZ(b) - p.getZ(a)];
        const v = [p.getX(c) - p.getX(a), p.getY(c) - p.getY(a), p.getZ(c) - p.getZ(a)];
        const face = [u[1] * v[2] - u[2] * v[1], u[2] * v[0] - u[0] * v[2], u[0] * v[1] - u[1] * v[0]];
        const m = [n.getX(a) + n.getX(b) + n.getX(c), n.getY(a) + n.getY(b) + n.getY(c), n.getZ(a) + n.getZ(b) + n.getZ(c)];
        expect(face[0] * m[0] + face[1] * m[1] + face[2] * m[2]).toBeGreaterThanOrEqual(-1e-9);
      }
    }
  });

  it("marks only cut faces as the section through a wall", () => {
    const { position, color, normal } = shapes.walls.attributes;
    let caps = 0;
    for (let i = 0; i < position.count; i++) {
      if (color.getX(i) === 0 && normal.getY(i) > .5) {
        expect(position.getY(i)).toBeCloseTo(2.7);
        caps++;
      }
    }
    expect(caps).toBeGreaterThan(0);
    disposeGeometries(shapes);
  });
});
