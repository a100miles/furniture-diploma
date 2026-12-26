import { describe, expect, it } from "vitest";
import { detectRooms } from "./floorPlan";

function raster() {
  const width = 400, height = 230;
  const data = new Uint8ClampedArray(width * height * 4).fill(255);
  function wall(x: number, y: number, w: number, h: number) {
    for (let j = y; j < y + h; j++) {
      for (let i = x; i < x + w; i++) data.set([20, 20, 20, 255], (j * width + i) * 4);
    }
  }
  return { width, height, data, wall };
}

describe("floor plan extraction", () => {
  it("finds two interior regions and suggests the gap along the bottom wall", () => {
    const image = raster();
    image.wall(10, 10, 380, 6);
    image.wall(10, 214, 160, 6);
    image.wall(212, 214, 178, 6);
    for (const x of [10, 250, 384]) image.wall(x, 10, 6, 210);
    const rooms = detectRooms(image);
    expect(rooms).toHaveLength(2);
    expect(rooms[0]).toMatchObject({ x: 16, y: 16, width: 234, height: 198, entrance: { wall: "front" } });
    expect(rooms[0].entrance?.fraction).toBeCloseTo((191 - 16) / 234);
    expect(rooms[1].entrance).toBeUndefined();
  });

  it("does not treat a blank sheet or open outline as a room", () => {
    const image = raster();
    expect(detectRooms(image)).toEqual([]);
    image.wall(10, 10, 380, 6);
    image.wall(10, 10, 6, 210);
    image.wall(384, 10, 6, 210);
    expect(detectRooms(image)).toEqual([]);
  });
});
