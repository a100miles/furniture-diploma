import type { Wall } from "../../src/lib/types";
import { tr } from "../i18n";

export type Region = { x: number; y: number; width: number; height: number };
export type Entrance = { wall: Wall; fraction: number; span: number };
/** centre and span are fractions of the wall, from its left or back end. */
export type PlanOpening = { kind: "door" | "window"; wall: Wall; centre: number; span: number };
export const ROOM_TYPES = ["closet", "bathroom", "living", "bedroom", "hall", "balcony", "kitchen", "room"] as const;
export type RoomType = typeof ROOM_TYPES[number];
/** A room found in the preview image. CNN results add a type, estimated metres and openings. */
export type DetectedRoom = Region & {
  entrance?: Entrance; type?: RoomType; widthM?: number; lengthM?: number; openings?: PlanOpening[];
  /** The size was printed on the plan inside this room and read by OCR. */
  printed?: boolean;
};
type Gap = { horizontal: boolean; line: number; start: number; end: number };

/** Look for breaks in the wall runs bordering a room. A break could also be a
 * window, so treat the best match as a suggestion the user must review. */
function entrance(box: Region, gaps: Gap[]): Entrance | undefined {
  let best: Entrance | undefined;
  let score = Infinity;
  for (const { horizontal, line, start, end } of gaps) {
    const along = horizontal ? box.x : box.y;
    const cross = horizontal ? box.y : box.x;
    const length = horizontal ? box.width : box.height;
    const far = cross + (horizontal ? box.height : box.width);
    const distance = Math.min(Math.abs(line - cross), Math.abs(line - far));
    const span = (end - start) / length;
    if (distance > 5 || start < along - 2 || end > along + length + 2 || span < .08 || span > .55) continue;
    const cost = distance + Math.abs(span - .22) * 10;
    if (cost >= score) continue;
    score = cost;
    const near = line < (cross + far) / 2;
    const wall = horizontal ? (near ? "back" : "front") : (near ? "left" : "right");
    best = { wall, fraction: ((start + end) / 2 - along) / length, span };
  }
  return best;
}

/** Find enclosed, mostly rectangular rooms on a light, axis-aligned plan.
 * Retain long ink runs, bridge small collinear gaps, then flood-fill the voids.
 * Coordinates refer to the downsampled image. No physical scale is assumed. */
export function detectRooms(image: Pick<ImageData, "data" | "width" | "height">): DetectedRoom[] {
  const { data, width, height } = image;
  const ink = new Uint8Array(width * height);
  const mask = new Uint8Array(ink.length);
  const gaps: Gap[] = [];
  const minRun = Math.max(6, Math.round(Math.min(width, height) * .035));
  for (let i = 0; i < ink.length; i++) {
    const j = i * 4;
    if (data[j + 3] > 128 && data[j] + data[j + 1] + data[j + 2] < 510) ink[i] = 1;
  }
  for (const horizontal of [true, false]) {
    const length = horizontal ? width : height;
    const count = horizontal ? height : width;
    const index = (line: number, t: number) => horizontal ? line * width + t : t * width + line;
    for (let line = 0; line < count; line++) {
      let previous = -1;
      for (let t = 0; t < length;) {
        if (!ink[index(line, t)]) { t++; continue; }
        const start = t;
        while (t < length && ink[index(line, t)]) t++;
        if (t - start < minRun) continue;
        const bridge = previous >= 0 && start - previous <= length * .19;
        if (bridge && start - previous >= minRun) gaps.push({ horizontal, line, start: previous, end: start });
        for (let k = bridge ? previous : start; k < t; k++) mask[index(line, k)] = 1;
        previous = t;
      }
    }
  }

  const rooms: DetectedRoom[] = [];
  const queue = new Int32Array(mask.length);
  for (let start = 0; start < mask.length; start++) {
    if (mask[start]) continue;
    let x0 = width, x1 = 0, y0 = height, y1 = 0, count = 0;
    function visit(pixel: number) {
      if (mask[pixel]) return;
      mask[pixel] = 1;
      queue[count++] = pixel;
    }
    visit(start);
    for (let head = 0; head < count; head++) {
      const pixel = queue[head];
      const x = pixel % width, y = Math.floor(pixel / width);
      x0 = Math.min(x0, x); x1 = Math.max(x1, x);
      y0 = Math.min(y0, y); y1 = Math.max(y1, y);
      if (x > 0) visit(pixel - 1);
      if (x < width - 1) visit(pixel + 1);
      if (y > 0) visit(pixel - width);
      if (y < height - 1) visit(pixel + width);
    }
    if (x0 === 0 || y0 === 0 || x1 === width - 1 || y1 === height - 1) continue;
    const box = { x: x0, y: y0, width: x1 - x0 + 1, height: y1 - y0 + 1 };
    if (count < mask.length * .007 || count < box.width * box.height * .8 ||
        Math.min(box.width, box.height) < minRun * 2) continue;
    rooms.push({ ...box, entrance: entrance(box, gaps) });
  }
  return rooms.sort((a, b) => b.width * b.height - a.width * a.height).slice(0, 30);
}

export async function readFloorPlan(file: File) {
  if (!["image/png", "image/jpeg", "image/webp"].includes(file.type) || file.size > 15 * 1024 ** 2) {
    throw new Error(tr("Choose a PNG, JPEG or WebP image up to 15 MB."));
  }
  const bitmap = await createImageBitmap(file).catch(() => null);
  if (!bitmap) throw new Error(tr("Couldn’t decode the floor plan. Try another image."));
  try {
    const scale = Math.min(1, 1100 / Math.max(bitmap.width, bitmap.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(bitmap.width * scale);
    canvas.height = Math.round(bitmap.height * scale);
    const ctx = canvas.getContext("2d");
    if (!ctx || Math.min(canvas.width, canvas.height) < 48) throw new Error(tr("Use a larger floor plan image."));
    ctx.fillStyle = "white";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
    const rooms = detectRooms(ctx.getImageData(0, 0, canvas.width, canvas.height));
    return { width: canvas.width, height: canvas.height, preview: canvas.toDataURL(), rooms };
  } finally {
    bitmap.close();
  }
}
