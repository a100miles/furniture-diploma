import { describe, expect, it } from "vitest";
import { groundDelta, reframe } from "./navigation";

describe("room navigation", () => {
  it("keeps the point under the cursor stationary at both zoom limits", () => {
    const start = { x: -54, y: 90, zoom: 1.5 };
    const anchor = { x: 125, y: 72 };
    for (const factor of [.01, .9, 1, 2, 45]) {
      const end = reframe(start, factor, anchor);
      expect(end.zoom).toBeGreaterThanOrEqual(.45);
      expect(end.zoom).toBeLessThanOrEqual(6);
      for (const k of ["x", "y"] as const) {
        expect((anchor[k] - end[k]) / end.zoom).toBeCloseTo((anchor[k] - start[k]) / start.zoom);
      }
    }
  });

  it("pans and zooms in one pinch", () => {
    expect(reframe({ x: 0, y: 0, zoom: 1 }, 2, { x: 10, y: 20 }, { x: 17, y: 38 }))
      .toEqual({ x: -3, y: -2, zoom: 2 });
  });

  it("follows a furniture drag across camera angles, elevations and zooms", () => {
    for (const azimuth of [0, .71, Math.PI, 4, 5]) for (const elevation of [.23, .8, 1.49]) {
      for (const scale of [35, 82, 240]) {
        const { x, z } = groundDelta({ azimuth, elevation }, 84, -9, scale);
        expect((x * Math.cos(azimuth) - z * Math.sin(azimuth)) * scale).toBeCloseTo(84);
        expect((x * Math.sin(azimuth) + z * Math.cos(azimuth)) * Math.sin(elevation) * scale).toBeCloseTo(-9);
      }
    }
  });
});
