import { describe, expect, it } from "vitest";
import { WALLS, type PlannerRoom, type Window } from "../../services/openings";
import { casement, daylightWalls, lightPosition } from "./windowLight";

const room: PlannerRoom = { width: 6, length: 5, height: 2.7, doors: [] };
const opening: Window = { wall: "left", offset: 1.5, width: .8, height: 1, sill: .6 };

describe("window light", () => {
  it("has no panes for a windowless room, even with a door", () => {
    const walls = daylightWalls({ ...room, doors: [{ wall: "left", offset: 2, width: .9 }], windows: [] });
    expect(walls.flatMap(w => w.panes)).toEqual([]);
  });

  it("keeps the frame, meeting stile and transom out of the lit areas", () => {
    const small = casement({ ...opening, width: .4, height: .3 }).panes;
    expect(small).toHaveLength(1);
    expect(small[0].width).toBeCloseTo(.18);
    expect(small[0].height).toBeCloseTo(.08);
    const [left, right, top] = casement({ ...opening, width: 2, height: 1.8 }).panes;
    expect(right.x - left.x - left.width).toBeCloseTo(.15);
    expect(top.bottom - left.bottom - left.height).toBeCloseTo(.11);
    expect(top.width).toBeCloseTo(1.88);
    expect(top.bottom + top.height).toBeCloseTo(1.74);
  });

  it("adds sashes to wide windows, so that none is wider than a real one", () => {
    const sashes = (width: number) => casement({ width, height: 1.5 }).centres.length;
    expect([.6, 1.4, 2.2, 3.6].map(sashes)).toEqual([1, 2, 3, 4]);
    for (const width of [.6, 1.4, 2.2, 3.6]) expect(casement({ width, height: 1.5 }).leaf).toBeLessThan(1);
  });

  it("moves and resizes the light with each window and groups panes on the same wall", () => {
    const windows = [opening, { ...opening, offset: 3, width: 1.2, sill: .8 }];
    const walls = daylightWalls({ ...room, length: 7, windows }).filter(w => w.panes.length);
    expect(walls).toHaveLength(1);
    const [first, left, right] = walls[0].panes;
    expect(first.x).toBeCloseTo(5.5);
    expect(first.bottom).toBeCloseTo(.71);
    expect((left.x + right.x) / 2).toBeCloseTo(4);
    expect(right.bottom).toBeCloseTo(.91);
  });

  it.each(WALLS)("projects inward from the %s wall at the requested angle", wall => {
    const windows = [{ ...opening, wall }];
    const { position, rotation, panes } = daylightWalls({ ...room, windows }).find(w => w.wall === wall)!;
    const x = position[0] + Math.cos(rotation) * panes[0].x;
    const z = position[2] - Math.sin(rotation) * panes[0].x;
    const [sx, sy, sz] = lightPosition(room, rotation, { elevation: 45, direction: 0 });
    const run = panes[0].bottom / (sy - room.height / 2);
    const floorX = x + (room.width / 2 - sx) * run;
    const floorZ = z + (room.length / 2 - sz) * run;
    expect(floorX).toBeCloseTo(wall === "left" ? .71 : wall === "right" ? 5.29 : 1.5);
    expect(floorZ).toBeCloseTo(wall === "back" ? .71 : wall === "front" ? 4.29 : 1.5);
  });

  it("reverses the slant and shortens the projection as the light rises", () => {
    const [a, low, z] = lightPosition(room, 0, { elevation: 20, direction: 30 });
    const [b, high, z2] = lightPosition(room, 0, { elevation: 70, direction: -30 });
    expect(a).toBeLessThan(room.width / 2);
    expect(b).toBeGreaterThan(room.width / 2);
    expect(high).toBeGreaterThan(low);
    expect(z2).toBeGreaterThan(z);
  });
});
