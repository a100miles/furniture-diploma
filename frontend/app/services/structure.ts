import type { Wall } from "../../src/lib/types";
import { plannerRoom, subtract, type ApartmentState, type Box, type FlatRoom } from "./apartment";
import { edgeSpan, type PlannerRoom, type Span, type Window } from "./openings";

type Aperture = Box & { kind: "door" | "window"; sill?: number; height?: number };

function apertures(room: PlannerRoom) {
  return [...room.doors.map(o => ({ kind: "door" as const, o })),
    ...(room.windows ?? []).map(o => ({ kind: "window" as const, o }))];
}

/** Project a local edit onto the closest parallel wall instead of rebuilding a ring around the room. */
function project(span: Span, target: FlatRoom, walls: Box[]): Box {
  const horizontal = span.wall === "back" || span.wall === "front";
  const [a, b, c, d] = edgeSpan({ ...target, height: 0 }, span);
  const face = horizontal ? target.z + b : target.x + a;
  const start = horizontal ? target.x + a : target.z + b;
  const end = horizontal ? target.x + c : target.z + d;
  const minus = span.wall === "left" || span.wall === "back";
  let lo = face - (minus ? .12 : 0), hi = lo + .12, distance = .16;
  for (const block of walls) {
    const [x0, x1, y0, y1] = horizontal ? [block.x0, block.x1, block.z0, block.z1]
      : [block.z0, block.z1, block.x0, block.x1];
    if (x1 <= start || x0 >= end || y1 - y0 > .5) continue;
    const gap = Math.abs((minus ? y1 : y0) - face);
    if (gap >= distance) continue;
    lo = y0; hi = y1; distance = gap;
  }
  return horizontal ? { x0: start, x1: end, z0: lo, z1: hi } : { z0: start, z1: end, x0: lo, x1: hi };
}

function same(a: Span & Partial<Window>, b: Span & Partial<Window>) {
  return a.wall === b.wall && a.offset === b.offset && a.width === b.width && a.sill === b.sill && a.height === b.height;
}

/** One set of walls for the entire apartment, in both 2D and 3D. Preserve unsplit
 * partitions and the original opening depths unless a user edits an opening. */
export function structure(apartment: ApartmentState, room: PlannerRoom) {
  const { plan, visited, focus } = apartment;
  const openings: Aperture[] = [...plan.openings];
  let walls = [...plan.walls];
  for (const target of plan.rooms) {
    const current = target.id === focus ? room : visited[target.id]?.room;
    if (!current) continue;
    const previous = apertures(plannerRoom(target, current.height));
    const next = apertures(current);
    for (const { kind, o } of previous) {
      if (next.some(n => n.kind === kind && same(n.o, o))) continue;
      const box = project(o, target, [...walls, ...openings]);
      const index = openings.findIndex(b => b.kind === kind && b.x0 < box.x1 && b.x1 > box.x0 &&
        b.z0 < box.z1 && b.z1 > box.z0);
      if (index >= 0) walls.push(...openings.splice(index, 1));
    }
    for (const { kind, o } of next) {
      if (previous.some(n => n.kind === kind && same(n.o, o))) continue;
      const box = project(o, target, walls);
      openings.push({ ...box, kind, ...(kind === "window" ? { sill: o.sill, height: o.height } : {}) });
    }
  }
  for (const o of openings) walls = walls.flatMap(b => subtract(b, o));
  return { openings, walls };
}

/** Local +z points into the room. Face the frame toward the camera's target. */
export function apertureFrame(box: Box, focus: FlatRoom) {
  const w = box.x1 - box.x0, d = box.z1 - box.z0;
  const x = (box.x0 + box.x1) / 2, z = (box.z0 + box.z1) / 2;
  const side: Wall = w >= d
    ? z < focus.z + focus.length / 2 ? "back" : "front"
    : x < focus.x + focus.width / 2 ? "left" : "right";
  return {
    side, width: Math.max(w, d), depth: Math.min(w, d),
    x: side === "left" ? box.x1 : side === "right" ? box.x0 : x,
    z: side === "back" ? box.z1 : side === "front" ? box.z0 : z,
    rotation: { back: 0, front: Math.PI, left: Math.PI / 2, right: -Math.PI / 2 }[side],
  };
}


/** Interior skirting follows actual solid faces, including the wall below a
 * window. A shared partition gets a strip on each occupied side. */
export function skirting(walls: Box[], openings: Aperture[], rooms: FlatRoom[]) {
  const strips: Box[] = [];
  for (const b of [...walls, ...openings.filter(o => o.kind === "window")]) {
    for (const r of rooms) {
      const x0 = Math.max(r.x, b.x0), x1 = Math.min(r.x + r.width, b.x1);
      const z0 = Math.max(r.z, b.z0), z1 = Math.min(r.z + r.length, b.z1);
      if (x1 - x0 > .02) {
        if (Math.abs(r.z - b.z1) < .012) strips.push({ x0, x1, z0: b.z1, z1: b.z1 + .022 });
        if (Math.abs(r.z + r.length - b.z0) < .012) strips.push({ x0, x1, z0: b.z0 - .022, z1: b.z0 });
      }
      if (z1 - z0 > .02) {
        if (Math.abs(r.x - b.x1) < .012) strips.push({ z0, z1, x0: b.x1, x1: b.x1 + .022 });
        if (Math.abs(r.x + r.width - b.x0) < .012) strips.push({ z0, z1, x0: b.x0 - .022, x1: b.x0 });
      }
    }
  }
  return strips;
}
