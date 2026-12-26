import type { Room, Wall } from "../../../src/lib/types";
import { wallLength, WALLS, type PlannerRoom, type Window } from "../../services/openings";

export type Point = [number, number, number];
export const defaultLight = { elevation: 39, direction: 14 };
export type LightAngles = typeof defaultLight;

/** Local x follows the inner face, z points into the room and y is up. */
export function frame(wall: Wall, w: number, d: number): {
  position: Point; rotation: number; along: (o: number) => number;
} {
  switch (wall) {
    case "back": return { position: [0, 0, 0], rotation: 0, along: o => o };
    case "left": return { position: [0, 0, d], rotation: Math.PI / 2, along: o => d - o };
    case "front": return { position: [w, 0, d], rotation: Math.PI, along: o => w - o };
    case "right": return { position: [w, 0, 0], rotation: -Math.PI / 2, along: o => o };
  }
}

/** Frame, sashes and clear glass of a window. Wide windows get more sashes, as real ones do. */
export function casement({ width, height }: Pick<Window, "width" | "height">) {
  const leaves = width < 1.1 ? 1 : width < 2.05 ? 2 : width < 3.1 ? 3 : 4;
  const bar = .06, sash = .05, mullion = .05;
  const inner = width - 2 * bar;
  const leaf = (inner - (leaves - 1) * mullion) / leaves;
  const light = height >= 1.5 ? Math.min(.45, height * .24) : 0;
  const transom = height - bar - light - bar;
  const h = (light ? transom : height - bar) - bar;
  const centres = Array.from({ length: leaves }, (_, i) => -inner / 2 + leaf / 2 + i * (leaf + mullion));
  const panes = centres.map(x => ({ x, bottom: bar + sash, width: leaf - 2 * sash, height: h - 2 * sash }));
  if (light) panes.push({ x: 0, bottom: transom + bar, width: inner, height: light });
  return { bar, sash, mullion, inner, leaf, light, transom, h, centres, panes };
}

/** Clear glass in local wall coordinates, wall by wall. */
export function daylightWalls(room: PlannerRoom) {
  return WALLS.map(wall => {
    const f = frame(wall, room.width, room.length);
    const panes = (room.windows ?? []).filter(w => w.wall === wall).flatMap(w =>
      casement(w).panes.map(p => ({ ...p, x: f.along(w.offset) + p.x, bottom: w.sill + p.bottom })));
    return { wall, ...f, panes, length: wallLength(room, wall) };
  });
}

/** The wall with the most glass, which the sun shines through. */
export function sunnyWall(room: PlannerRoom) {
  const area = (w: { panes: { width: number; height: number }[] }) => w.panes.reduce((n, p) => n + p.width * p.height, 0);
  return daylightWalls(room).filter(w => w.panes.length).sort((a, b) => area(b) - area(a))[0];
}

/** The sun as a parallel light. Angles are relative to the wall it shines through, independent of the camera. */
export function lightPosition(room: Room, rotation: number, angles: LightAngles): Point {
  const azimuth = rotation + angles.direction * Math.PI / 180;
  const altitude = angles.elevation * Math.PI / 180;
  const distance = Math.hypot(room.width, room.height, room.length);
  const run = distance * Math.cos(altitude);
  return [
    room.width / 2 - run * Math.sin(azimuth),
    room.height / 2 + distance * Math.sin(altitude),
    room.length / 2 - run * Math.cos(azimuth),
  ];
}
