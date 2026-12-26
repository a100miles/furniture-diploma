import type { Flat } from "./apartment";

/** A small two-room flat for tests, in apartment metres. */
export const flat: Flat = {
  width: 8, length: 6, height: 2.7,
  walls: [{ x0: 0, z0: 0, x1: 8, z1: .25 }, { x0: 0, z0: 0, x1: .25, z1: 6 }, { x0: 4, z0: 0, x1: 4.15, z1: 6 }],
  openings: [{ x0: 4, z0: 2, x1: 4.15, z1: 2.9, kind: "door" }, { x0: 7.8, z0: 1, x1: 8, z1: 3, kind: "window" }],
  rooms: [
    { id: "room1", name: "Living Room", x: 4.15, z: .25, width: 3.65, length: 5.5, printed: true,
      doors: [{ wall: "left", offset: 2.2, width: .9 }], windows: [{ wall: "right", offset: 1.75, width: 2 }],
      open: [{ wall: "front", offset: 1, width: 1.5 }] },
    { id: "room2", name: "Bedroom", x: .25, z: .25, width: 3.75, length: 5.5, printed: false,
      doors: [{ wall: "right", offset: 2.2, width: .45 }, { wall: "right", offset: 2.4, width: .9 }],
      windows: [], open: [{ wall: "right", offset: 2.3, width: 1 }] },
    { id: "room3", name: "Closet", x: 0, z: 0, width: .8, length: .9, printed: false, doors: [], windows: [], open: [] },
  ],
};
