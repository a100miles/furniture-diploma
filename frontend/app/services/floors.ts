/**
 * Floor coverings. `size` is the real width and length in metres of one repeat of the texture,
 * `grain` the direction its boards run in, `tint` its average colour. Sources are in
 * public/textures/credits.txt.
 */
export const floors = {
  oak: { label: "Light oak", group: "Wood", size: [1.7, 1.7], grain: "u", tint: "#c5ad93" },
  honey: { label: "Natural oak", group: "Wood", size: [2.08, 2.08], grain: "v", tint: "#a68560" },
  walnut: { label: "Walnut", group: "Wood", size: [1.7, 1.7], grain: "v", tint: "#806348" },
  herringbone: { label: "Herringbone", group: "Wood", size: [3.4, 3.4], grain: "v", tint: "#aa8d6e" },
  "tile-white": { label: "White tile", group: "Tile and stone", size: [2.4, 2.4], grain: "", tint: "#e9e8e8" },
  "tile-grey": { label: "Grey tile", group: "Tile and stone", size: [3.6, 3.6], grain: "", tint: "#bcbbbc" },
  limestone: { label: "Limestone", group: "Tile and stone", size: [1.9, 1.9], grain: "", tint: "#bcaf99" },
  marble: { label: "Marble", group: "Tile and stone", size: [2.4, 2.4], grain: "", tint: "#ceced2" },
  checker: { label: "Checkerboard", group: "Tile and stone", size: [2.1, 2.1], grain: "", tint: "#5d5651" },
  terrazzo: { label: "Terrazzo", group: "Tile and stone", size: [.9, .9], grain: "", tint: "#c6c3bc" },
  concrete: { label: "Concrete", group: "Tile and stone", size: [2.8, 1.4], grain: "", tint: "#adaba7" },
  "carpet-cream": { label: "Cream carpet", group: "Carpet", size: [1.7, 1.7], grain: "", tint: "#cdc7b6" },
  "carpet-grey": { label: "Grey carpet", group: "Carpet", size: [.8, .8], grain: "", tint: "#918d87" },
} as const satisfies Record<string, { label: string; group: string; size: [number, number]; grain: "u" | "v" | ""; tint: string }>;

export type Floor = keyof typeof floors;
export const FLOORS = Object.keys(floors) as Floor[];

const wet = /bath|toilet|shower|laundry|\bwc\b|ванн|туалет|сануз|душев|прачеч/i;

/** Rooms that get tiles rather than boards, and no skirting, unless the user chooses otherwise. */
export const isWet = (name: string) => wet.test(name);

/** What a room starts with, judged by its name on the plan. */
export function defaultFloor(name = ""): Floor {
  return isWet(name) ? "tile-white" : /kitchen|кух/i.test(name) ? "tile-grey" : "oak";
}

/** The covering of a room: the chosen one, or what a room with this name starts with. */
export const floorOf = (room: { floor?: Floor } | undefined, name = "") => room?.floor ?? defaultFloor(name);
export const isFloor = (id: unknown): id is Floor => typeof id === "string" && Object.prototype.hasOwnProperty.call(floors, id);
