import { Line } from "@react-three/drei/core/Line";
import { createPortal } from "@react-three/fiber";
import { useState } from "react";
import type { Scene } from "three";
import type { Box } from "../../services/apartment";
import { wallLength, WALLS, type PlannerRoom } from "../../services/openings";
import { wallRect, type InnerWall } from "../../services/walls";
import type { Grip, Walls } from "../../state/useWalls";
import { LOW } from "./architecture";
import { along, OUTER } from "./building";
import type { Point } from "./windowLight";

/** Just above the walls, which stand low while they are edited. */
const TOP = LOW + .01;
const INK = "#15608c", PAPER = "#fffdf3";
/** How much wider than a wall the area is that takes hold of it, in metres. */
const REACH = .3;

const around = (b: Box, y = TOP): Point[] =>
  [[b.x0, y, b.z0], [b.x1, y, b.z0], [b.x1, y, b.z1], [b.x0, y, b.z1], [b.x0, y, b.z0]];
/** The middle line of a wall. */
const middle = (b: Box, y = TOP): Point[] => b.x1 - b.x0 > b.z1 - b.z0
  ? [[b.x0, y, (b.z0 + b.z1) / 2], [b.x1, y, (b.z0 + b.z1) / 2]] : [[(b.x0 + b.x1) / 2, y, b.z0], [(b.x0 + b.x1) / 2, y, b.z1]];

function Ink({ points, width, dashed = false }: { points: Point[]; width: number; dashed?: boolean }) {
  return <>
    <Line points={points} color={PAPER} lineWidth={width + 1.8} depthTest={false} toneMapped={false} />
    <Line points={points} color={INK} lineWidth={width} depthTest={false} toneMapped={false} renderOrder={1}
      dashed={dashed} dashSize={.16} gapSize={.1} />
  </>;
}

/** A dot that keeps its size on screen: a line too short to see, with round ends. */
function Dot({ x, z }: { x: number; z: number }) {
  const points: Point[] = [[x, TOP, z], [x + .001, TOP, z]];
  return <>
    <Line points={points} color={PAPER} lineWidth={19} depthTest={false} toneMapped={false} renderOrder={2} />
    <Line points={points} color={INK} lineWidth={13} depthTest={false} toneMapped={false} renderOrder={3} />
  </>;
}

/** What can be taken hold of, a little larger than the wall itself. */
function Hold({ box, take, over }: { box: Box; take: () => void; over: (on: boolean) => void }) {
  return <mesh visible={false} position={[(box.x0 + box.x1) / 2, TOP / 2, (box.z0 + box.z1) / 2]}
    onPointerDown={event => { event.stopPropagation(); take(); }}
    onPointerOver={event => { event.stopPropagation(); over(true); }} onPointerOut={() => over(false)}>
    <boxGeometry args={[box.x1 - box.x0 + REACH, TOP + .04, box.z1 - box.z0 + REACH]} />
  </mesh>;
}

const square = (x: number, z: number, r = .14): Box => ({ x0: x - r, x1: x + r, z0: z - r, z1: z + r });

/** Lines along the walls and grips on the chosen one, while walls are edited. */
export function WallGrips({ room, walls, grab, overlay, onOver }: {
  room: PlannerRoom; walls: Walls; grab: (grip: Grip) => void; overlay: Scene; onOver: (on: boolean) => void;
}) {
  const [near, setNear] = useState("");
  const over = (id: string) => (on: boolean) => {
    setNear(now => on ? id : now === id ? "" : now);
    onOver(on);
  };
  const { selected, inner, ghost } = walls;
  const thick = walls.fixed ? .12 : OUTER;
  const outer = WALLS.map(wall => ({ wall, box: along(room, wall, 0, wallLength(room, wall), 0, thick), down: walls.state(wall) !== "up" }));
  const chosen = outer.find(o => o.wall === selected);
  const ends = inner ? (["from", "to"] as const).map(part =>
    ({ part, x: inner.along === "x" ? inner[part] : inner.at, z: inner.along === "x" ? inner.at : inner[part] })) : [];
  const ghostBox = ghost && along(room, ghost.wall, 0, wallLength(room, ghost.wall), ghost.out, ghost.out + thick);
  return <>
    {outer.map(({ wall, box }) => <Hold key={wall} box={box} take={() => grab({ outer: wall })} over={over(wall)} />)}
    {(room.walls ?? []).map((w: InnerWall) => <Hold key={w.id} box={wallRect(w)} take={() => grab({ inner: w, part: "body" })} over={over(w.id)} />)}
    {inner && ends.map(({ part, x, z }) => <Hold key={part} box={square(x, z)} take={() => grab({ inner, part })} over={over(inner.id)} />)}
    {createPortal(<>
      {outer.filter(o => o !== chosen).map(({ wall, box, down }) =>
        <Ink key={wall} points={middle(box, down ? .01 : TOP)} width={near === wall ? 3.2 : 2} dashed={down} />)}
      {(room.walls ?? []).filter(w => w !== inner).map(w =>
        <Ink key={w.id} points={middle(wallRect(w))} width={near === w.id ? 3.2 : 2} />)}
      {chosen && <Ink points={around(chosen.box, chosen.down ? .01 : TOP)} width={2.6} dashed={chosen.down} />}
      {chosen && !walls.fixed && <Dot x={(chosen.box.x0 + chosen.box.x1) / 2} z={(chosen.box.z0 + chosen.box.z1) / 2} />}
      {inner && <Ink points={around(wallRect(inner))} width={2.6} />}
      {ends.map(({ part, x, z }) => <Dot key={part} x={x} z={z} />)}
      {ghostBox && <Ink points={around(ghostBox)} width={2} dashed />}
    </>, overlay)}
  </>;
}
