import type { Wall } from "../../src/lib/types";
import { plannerRoom, subtract, type ApartmentState, type Box, type Flat, type FlatRoom } from "./apartment";
import { edgeSpan, WALLS, type PlannerRoom, type Span, type Window } from "./openings";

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

/** Stretches of wall taken down since the plan was drawn: open edges that the plan does not have. */
export function removed(target: FlatRoom, current: PlannerRoom) {
  const drawn = plannerRoom(target, current.height).open ?? [];
  return (current.open ?? []).filter(o => !drawn.some(d => d.wall === o.wall &&
    Math.abs(d.offset - o.offset) < 1e-6 && Math.abs(d.width - o.width) < 1e-6));
}

const OPPOSITE: Record<Wall, Wall> = { back: "front", front: "back", left: "right", right: "left" };

/** Where a wall of one room has another room behind it: each stretch as both rooms measure it. */
export function shared(plan: Flat, target: FlatRoom, wall: Wall): { mine: Span; room: FlatRoom; theirs: Span }[] {
  const level = wall === "back" || wall === "front";
  const start = level ? target.x : target.z, end = start + (level ? target.width : target.length);
  return plan.rooms.flatMap(room => {
    if (room.id === target.id) return [];
    const depth = { back: target.z - room.z - room.length, front: room.z - target.z - target.length,
      left: target.x - room.x - room.width, right: room.x - target.x - target.width }[wall];
    const from = level ? room.x : room.z;
    const a = Math.max(start, from), b = Math.min(end, from + (level ? room.width : room.length));
    // Farther apart than any wall is thick, or only touching at a corner.
    if (depth < -.05 || depth > .5 || b - a < .3) return [];
    const span = (side: Wall, origin: number) => ({ wall: side, offset: (a + b) / 2 - origin, width: b - a });
    return [{ mine: span(wall, start), room, theirs: span(OPPOSITE[wall], from) }];
  });
}

type Stretch = [number, number];
const stretch = (o: Span): Stretch => [o.offset - o.width / 2, o.offset + o.width / 2];

/** The room with these stretches of its walls taken down, or put back as the plan has them. */
export function withGaps(room: PlannerRoom, target: FlatRoom, gaps: Span[], down: boolean): PlannerRoom {
  const drawn = plannerRoom(target, room.height).open ?? [];
  const open = WALLS.flatMap(wall => {
    const on = (list: Span[] = []) => list.filter(o => o.wall === wall);
    const cuts = on(gaps).map(stretch);
    if (!cuts.length) return on(room.open);
    let parts = on(room.open).map(stretch);
    if (down) parts.push(...cuts);
    else {
      for (const [a, b] of cuts) parts = parts.flatMap(([c, d]): Stretch[] => [[c, Math.min(d, a)], [Math.max(c, b), d]]);
      parts.push(...on(drawn).map(stretch));
    }
    const joined: Stretch[] = [];
    for (const [a, b] of parts.filter(([a, b]) => b - a > .02).sort((p, q) => p[0] - q[0])) {
      const last = joined[joined.length - 1];
      if (last && a <= last[1] + 1e-6) last[1] = Math.max(last[1], b);
      else joined.push([a, b]);
    }
    return joined.map(([a, b]) => ({ wall, offset: (a + b) / 2, width: b - a }));
  });
  if (!down) return { ...room, open };
  const stands = (o: Span) => !gaps.some(g => g.wall === o.wall && Math.abs(g.offset - o.offset) < (g.width + o.width) / 2 - 1e-6);
  return { ...room, open, doors: room.doors.filter(stands), windows: room.windows?.filter(stands) };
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
  for (const target of plan.rooms) {
    const current = target.id === focus ? room : visited[target.id]?.room;
    if (!current) continue;
    for (const o of removed(target, current)) {
      const gap = project(o, target, [...walls, ...openings]);
      walls = walls.flatMap(b => subtract(b, gap));
      for (let i = openings.length - 1; i >= 0; i--) if (subtract(openings[i], gap)[0] !== openings[i]) openings.splice(i, 1);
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
