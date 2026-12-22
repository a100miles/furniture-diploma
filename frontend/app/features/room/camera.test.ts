import { describe, expect, it } from "vitest";
import { flat } from "../../services/apartment.fixture";
import { homeView, orbitFrom, projectedSize, visibleWalls, wallHeight } from "./camera";

describe("apartment camera", () => {
  it("makes complete turns in both directions and keeps the eye above ground", () => {
    const turn = 155 * 2 * Math.PI;
    const left = orbitFrom(homeView, turn, 1000);
    const right = orbitFrom(homeView, -turn, -1000);
    expect(left.azimuth).toBeCloseTo(homeView.azimuth - 2 * Math.PI);
    expect(right.azimuth).toBeCloseTo(homeView.azimuth + 2 * Math.PI);
    expect(left.elevation).toBeLessThan(Math.PI / 2);
    expect(right.elevation).toBeGreaterThan(0);
    expect(visibleWalls(left.azimuth)).toEqual(visibleWalls(homeView.azimuth));
    expect(visibleWalls(homeView.azimuth + Math.PI)).toEqual(["right", "front"]);
  });

  it("keeps every corner inside the projected bounds in every quadrant", () => {
    const { width, length, height } = flat;
    for (let i = 0; i < 24; i++) {
      const a = i * Math.PI / 12, e = .8;
      const [w, h] = projectedSize(width, length, height, { azimuth: a, elevation: e });
      for (const x of [-width, width]) for (const z of [-length, length]) for (const y of [-height, height]) {
        const depth = x * Math.sin(a) + z * Math.cos(a);
        expect(Math.abs(x * Math.cos(a) - z * Math.sin(a))).toBeLessThan(w);
        expect(Math.abs(y * Math.cos(e) - depth * Math.sin(e))).toBeLessThan(h);
      }
    }
  });

  it("cuts the partition only when it hides the active room", () => {
    const height = (a: number, mode: "full" | "low" | "cut") =>
      wallHeight(flat.walls[2], flat.rooms[0], 2.7, a, mode);
    expect(height(Math.PI / 2, "cut")).toBe(2.7);
    expect(height(-Math.PI / 2, "cut")).toBe(.22);
    expect(height(-Math.PI / 2, "full")).toBe(2.7);
    expect(height(Math.PI / 2, "low")).toBe(.22);
  });
});
