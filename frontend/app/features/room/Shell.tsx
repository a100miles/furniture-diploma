import { useEffect, useMemo } from "react";
import { Color, DoubleSide, Float32BufferAttribute, PlaneGeometry } from "three";
import type { Door } from "../../../src/lib/types";
import { DOOR_HEIGHT, wallLength, wallPieces, type PlannerRoom, type Window } from "../../services/openings";
import { contactShadow, oakFloor, treeline } from "./textures";
import { casement, frame, type Point } from "./windowLight";

const THICK = .12;
const WALL = { back: "#d9e5e8", left: "#f5edda" };
const TRIM = "#fbfaf4";
const FRAME = "#adc0ba";
const LEAF = "#cfab7f";

function Block({ at, size, color, shadow = false }: { at: Point; size: Point; color: string; shadow?: boolean }) {
  return (
    <mesh position={at} receiveShadow castShadow={shadow}>
      <boxGeometry args={size} />
      <meshStandardMaterial color={color} roughness={.85} />
    </mesh>
  );
}

/** Soft light seen through a doorway. */
function Backdrop({ width, height, top, bottom }: { width: number; height: number; top: string; bottom: string }) {
  const geometry = useMemo(() => {
    const plane = new PlaneGeometry(width, height);
    const [a, b] = [new Color(top), new Color(bottom)];
    // PlaneGeometry lists the two top corners first.
    plane.setAttribute("color", new Float32BufferAttribute([a, a, b, b].flatMap(c => [c.r, c.g, c.b]), 3));
    return plane;
  }, [width, height, top, bottom]);
  useEffect(() => () => geometry.dispose(), [geometry]);
  return <mesh geometry={geometry} position={[0, height / 2, -THICK - .02]} raycast={() => {}}>
    <meshBasicMaterial vertexColors toneMapped={false} />
  </mesh>;
}

function Glass({ width, height }: { width: number; height: number }) {
  return (
    <mesh>
      <boxGeometry args={[width, height, .008]} />
      <meshStandardMaterial color="#cfe2ea" transparent opacity={.1} roughness={.05} metalness={.3}
        depthWrite={false} side={DoubleSide} />
    </mesh>
  );
}

/**
 * A casement window set into the wall: outer frame, one or two opening sashes with handles,
 * a fixed top light on tall windows, glass, and a sill board on the inside.
 */
function WindowModel(window: Window) {
  const { width: span, sill, height } = window;
  const sky = useMemo(treeline, []);
  useEffect(() => () => sky.dispose(), [sky]);
  const z = -THICK / 2;
  const { bar, sash, mullion, inner, leaf, light, transom, h, centres } = casement(window);
  return (
    <group position={[0, sill, 0]}>
      <mesh position={[0, height / 2, -THICK]} raycast={() => {}}>
        <planeGeometry args={[span, height]} />
        <meshBasicMaterial map={sky} toneMapped={false} />
      </mesh>
      <Block at={[-(span - bar) / 2, height / 2, z]} size={[bar, height, .08]} color={FRAME} />
      <Block at={[(span - bar) / 2, height / 2, z]} size={[bar, height, .08]} color={FRAME} />
      <Block at={[0, bar / 2, z]} size={[span, bar, .08]} color={FRAME} />
      <Block at={[0, height - bar / 2, z]} size={[span, bar, .08]} color={FRAME} />
      {light > 0 && <>
        <Block at={[0, transom + bar / 2, z]} size={[inner, bar, .08]} color={FRAME} />
        <group position={[0, transom + bar + light / 2, z]}><Glass width={inner} height={light} /></group>
      </>}
      {centres.length === 2 && <Block at={[0, bar + h / 2, z]} size={[mullion, h, .07]} color={FRAME} />}
      {centres.map((x, i) => {
        return <group key={i} position={[x, bar + h / 2, z + .012]}>
          <Block at={[-(leaf - sash) / 2, 0, 0]} size={[sash, h, .06]} color={FRAME} />
          <Block at={[(leaf - sash) / 2, 0, 0]} size={[sash, h, .06]} color={FRAME} />
          <Block at={[0, -(h - sash) / 2, 0]} size={[leaf, sash, .06]} color={FRAME} />
          <Block at={[0, (h - sash) / 2, 0]} size={[leaf, sash, .06]} color={FRAME} />
          <Glass width={leaf - 2 * sash} height={h - 2 * sash} />
          {/* Handle on the meeting side. */}
          <Block at={[(i === 0 ? 1 : -1) * (leaf / 2 - sash / 2), .05, .045]} size={[.025, .12, .02]} color="#675744" />
        </group>;
      })}
      <Block at={[0, -.024, .012]} size={[span + .12, .048, THICK + .14]} color={LEAF} />
    </group>
  );
}

/** A door opening with architrave and a leaf standing open into the room. */
function DoorModel({ width: span }: Door) {
  const leaf = span - .04;
  return (
    <group>
      <Backdrop width={span + .2} height={DOOR_HEIGHT + .1} top="#929f98" bottom="#f7e8cc" />
      <Block at={[-(span + .07) / 2, DOOR_HEIGHT / 2, .01]} size={[.07, DOOR_HEIGHT, .02]} color={TRIM} />
      <Block at={[(span + .07) / 2, DOOR_HEIGHT / 2, .01]} size={[.07, DOOR_HEIGHT, .02]} color={TRIM} />
      <Block at={[0, DOOR_HEIGHT + .035, .01]} size={[span + .21, .07, .02]} color={TRIM} />
      <group position={[-span / 2 + .02, 0, .02]} rotation-y={-70 * Math.PI / 180}>
        <Block at={[leaf / 2, (DOOR_HEIGHT - .01) / 2, .02]} size={[leaf, DOOR_HEIGHT - .01, .04]} color={LEAF} shadow />
        {[[.48, .7], [1.45, .96]].map(([y, height]) =>
          <Block key={y} at={[leaf / 2, y, .02]} size={[leaf - .2, height, .06]} color="#d9b88f" />)}
        <Block at={[leaf - .105, 1, .02]} size={[.14, .03, .14]} color="#78542f" />
      </group>
    </group>
  );
}

/** Openings in the walls the camera cannot see are drawn on the floor. */
function FloorMark({ kind, width: span }: { kind: "door" | "window"; width: number }) {
  return kind === "window" ? (
    <group>
      <Block at={[0, .012, .03]} size={[span, .024, .075]} color="#5690ad" />
    </group>
  ) : (
    <group position={[0, .006, 0]}>
      {Array.from({ length: 10 }, (_, i) =>
        <mesh key={i} rotation-x={-Math.PI / 2} position={[-span / 2, 0, 0]} raycast={() => {}}>
          <ringGeometry args={[span - .034, span, 4, 1, -Math.PI / 2 + i * Math.PI / 20, .095]} />
          <meshBasicMaterial color="#605f51" side={DoubleSide} toneMapped={false} />
        </mesh>)}
      <Block at={[-span / 2 + .02, .01, span / 2]} size={[.045, .02, span]} color="#656352" />
    </group>
  );
}

function WallWithOpenings({ room, wall }: { room: PlannerRoom; wall: "back" | "left" }) {
  const { width: w, length: d, height: h } = room;
  const f = frame(wall, w, d);
  const length = wallLength(room, wall);
  const doors = room.doors.filter(o => o.wall === wall);
  const windows = (room.windows ?? []).filter(o => o.wall === wall);
  const open = (room.open ?? []).filter(o => o.wall === wall);
  const holes: [number, number, number, number][] = [
    ...open.map(o => [f.along(o.offset) - o.width / 2, f.along(o.offset) + o.width / 2, 0, h] as [number, number, number, number]),
    ...doors.map(o => [f.along(o.offset) - o.width / 2, f.along(o.offset) + o.width / 2, 0, DOOR_HEIGHT] as [number, number, number, number]),
    ...windows.map(o => [f.along(o.offset) - o.width / 2, f.along(o.offset) + o.width / 2, o.sill, o.sill + o.height] as [number, number, number, number]),
  ];
  const pieces = wallPieces(length, h, holes);
  const skirting = wallPieces(length, .104, holes.filter(hole => hole[2] === 0));
  return (
    <group position={f.position} rotation-y={f.rotation}>
      {pieces.map(([a, b, y0, y1]) =>
        <Block key={`${a}-${y0}`} at={[(a + b) / 2, (y0 + y1) / 2, -THICK / 2]} size={[b - a, y1 - y0, THICK]} color={WALL[wall]} />)}
      {skirting.map(([a, b]) => <Block key={`s${a}`} at={[(a + b) / 2, .052, .018]} size={[b - a, .104, .036]} color={TRIM} />)}
      {doors.map((o, i) => <group key={`d${i}`} position={[f.along(o.offset), 0, 0]}><DoorModel {...o} /></group>)}
      {windows.map((o, i) => <group key={`w${i}`} position={[f.along(o.offset), 0, 0]}><WindowModel {...o} /></group>)}
    </group>
  );
}

export function Shell({ room }: { room: PlannerRoom }) {
  const { width: w, length: d, height: h } = room;
  const flooring = useMemo(() => oakFloor(w, d), [w, d]);
  const shadow = useMemo(contactShadow, []);
  useEffect(() => () => flooring.dispose(), [flooring]);
  useEffect(() => () => shadow.dispose(), [shadow]);
  const hidden = (["front", "right"] as const).flatMap(wall => {
    const f = frame(wall, w, d);
    return [...room.doors.filter(o => o.wall === wall).map(o => ({ kind: "door" as const, o, f })),
      ...(room.windows ?? []).filter(o => o.wall === wall).map(o => ({ kind: "window" as const, o, f }))];
  });

  return (
    <group>
      <mesh position={[w / 2, -.15, d / 2]} rotation-x={-Math.PI / 2} raycast={() => {}}>
        <planeGeometry args={[w * 1.36, d * 1.36]} />
        <meshBasicMaterial transparent map={shadow} depthWrite={false} />
      </mesh>
      <Block at={[(w - .12) / 2, -.07, (d - .12) / 2]} size={[w + .12, .13, d + .12]} color="#c6b49d" />
      <mesh position={[w / 2, 0, d / 2]} rotation-x={-Math.PI / 2} receiveShadow>
        <planeGeometry args={[w, d]} />
        <meshStandardMaterial map={flooring} />
      </mesh>
      {/* Corner post where the two visible walls meet. */}
      <Block at={[-THICK / 2, h / 2, -THICK / 2]} size={[THICK, h, THICK]} color={WALL.back} />
      <WallWithOpenings room={room} wall="back" />
      <WallWithOpenings room={room} wall="left" />
      {hidden.map(({ kind, o, f }, i) => (
        <group key={i} position={f.position} rotation-y={f.rotation}>
          <group position={[f.along(o.offset), 0, 0]}><FloorMark kind={kind} width={o.width} /></group>
        </group>
      ))}
    </group>
  );
}
