import { STYLES, type PlacedItem, type Room, type Style } from "../../src/lib/types";
import { products } from "./catalog";

export interface Project {
  room: Room;
  budget: number;
  style: Style | "";
  items: PlacedItem[];
}

export const emptyProject: Project = {
  room: { width: 5, length: 4, height: 2.7, doors: [] },
  budget: 600000,
  style: "",
  items: [],
};

export function validDimension(value: number) {
  return Number.isFinite(value) && value >= 1 && value <= 50;
}

export function validBudget(value: number) {
  return Number.isSafeInteger(value) && value > 0;
}

export function readProject(json: string): Project {
  const data: Project = JSON.parse(json);
  const { room, style, budget, items } = data;
  if (!room || ![room.width, room.length, room.height].every(validDimension) ||
      !Array.isArray(room.doors) || room.doors.length || !validBudget(budget) ||
      (style !== "" && !STYLES.includes(style)) || !Array.isArray(items) ||
      items.some(i => !i || typeof i.item_id !== "string" || !Object.prototype.hasOwnProperty.call(products, i.item_id) ||
        typeof i.uid !== "string" || !i.uid || !Number.isFinite(i.x) || !Number.isFinite(i.z) ||
        ![0, 90, 180, 270].includes(i.rotation)) ||
      new Set(items.map(i => i.uid)).size !== items.length) {
    throw new Error("Invalid project");
  }
  return data;
}

// Retain the original storage key so rooms saved before the rename still load.
const key = "arca.sample-project.v1";

export const localProjects = {
  load() {
    try {
      const stored = localStorage.getItem(key);
      return { project: stored ? readProject(stored) : emptyProject, saved: !!stored, error: "" };
    } catch {
      return { project: emptyProject, saved: false, error: "Couldn’t open the local save. Starting with an empty room." };
    }
  },
  save(project: Project) {
    localStorage.setItem(key, JSON.stringify(project));
  },
};
