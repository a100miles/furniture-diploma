import { Html } from "@react-three/drei/web/Html";
import { useMemo } from "react";
import { DoubleSide } from "three";
import { focusable, SILL, subtract, type Box, type FlatRoom } from "../../services/apartment";
import { DOOR_HEIGHT } from "../../services/openings";
import type { Editor } from "../../state/useProject";
import { Furniture } from "./Furniture";
import type { GenericIndex } from "./generic";

const WALL = "#ece6da";
const CUT = "#8f8d80";
/** Height of walls cut away so they don't hide the focused room: a plan-like outline. */
const LOW = .3;
/** Around the focused room the planner's own walls are drawn, so the apartment's are cut out. */
const MARGIN = .3;
const LINTEL = 2.1;

function floorColor(name: string) {
  if (/bath|wc|toilet|shower|laundry|ванн|туалет|сан/i.test(name)) return "#e4e6e3";
  if (/kitchen|кухн|ас үй/i.test(name)) return "#ece8df";
  return "#dcc8ae";
}

function Slab({ box, y0, y1, color }: { box: Box; y0: number; y1: number; color: string }) {
  const { x0, z0, x1, z1 } = box;
  return <mesh position={[(x0 + x1) / 2, (y0 + y1) / 2, (z0 + z1) / 2]} receiveShadow raycast={() => {}}>
    <boxGeometry args={[x1 - x0, y1 - y0, z1 - z0]} />
    <meshStandardMaterial color={color} roughness={.9} />
  </mesh>;
}

/**
 * The rest of the apartment around the focused room, in apartment metres moved so that the
 * focused room's corner is the planner's origin. Walls behind and left of the room stand full
 * height; the others are cut low so the camera sees in. Other rooms show their floors, their
 * furniture and a label that opens them.
 */
export function Apartment({ editor, models, onFail }: {
  editor: Editor; models: GenericIndex; onFail: (asset: string) => void;
}) {
  const { apartment, room, style } = editor.project;
  const plan = apartment!.plan;
  const focus = plan.rooms.find(r => r.id === apartment!.focus)!;
  const height = room.height;
  const { walls, openings } = useMemo(() => {
    const cut = { x0: focus.x - MARGIN, z0: focus.z - MARGIN,
      x1: focus.x + room.width + MARGIN, z1: focus.z + room.length + MARGIN };
    const tall = (b: Box) => b.z1 <= focus.z + .05 || b.x1 <= focus.x + .05;
    return {
      walls: plan.walls.flatMap(b => subtract(b, cut)).map(b => ({ box: b, top: tall(b) ? height : LOW })),
      openings: plan.openings.flatMap(o => subtract(o, cut).map(b => ({ box: b, kind: o.kind, top: tall(b) ? height : LOW }))),
    };
  }, [plan, focus, room.width, room.length, height]);
  const others = plan.rooms.filter(r => r.id !== focus.id);

  return <group position={[-focus.x, 0, -focus.z]}>
    <Slab box={{ x0: -.06, z0: -.06, x1: plan.width + .06, z1: plan.length + .06 }} y0={-.145} y1={-.015} color="#c6b49d" />
    <Slab box={{ x0: 0, z0: 0, x1: plan.width, z1: plan.length }} y0={-.015} y1={-.004} color="#e9e1d3" />
    {others.map(r => <OtherRoom key={r.id} room={r} editor={editor} models={models} onFail={onFail} />)}
    {walls.map(({ box, top }, i) => <Slab key={i} box={box} y0={0} y1={top} color={top < height ? CUT : WALL} />)}
    {openings.map(({ box, kind, top }, i) => {
      const sill = kind === "window" ? Math.min(SILL, top) : 0;
      return <group key={i}>
        {sill > 0 && <Slab box={box} y0={0} y1={sill} color={top < height ? CUT : WALL} />}
        {top > (kind === "window" ? LINTEL : DOOR_HEIGHT) &&
          <Slab box={box} y0={kind === "window" ? LINTEL : DOOR_HEIGHT} y1={top} color={WALL} />}
        {kind === "window" && top >= LINTEL && <mesh position={[(box.x0 + box.x1) / 2, (SILL + LINTEL) / 2,
          (box.z0 + box.z1) / 2]} raycast={() => {}}>
          <boxGeometry args={[Math.max(.01, (box.x1 - box.x0) * .3), LINTEL - SILL, Math.max(.01, (box.z1 - box.z0) * .3)]} />
          <meshStandardMaterial color="#cfe2ea" transparent opacity={.35} depthWrite={false} side={DoubleSide} />
        </mesh>}
        {kind === "window" && top < LINTEL && <Slab box={box} y0={top} y1={top + .01} color="#5690ad" />}
      </group>;
    })}
  </group>;
}

function OtherRoom({ room, editor, models, onFail }: {
  room: FlatRoom; editor: Editor; models: GenericIndex; onFail: (asset: string) => void;
}) {
  const items = editor.project.apartment!.visited[room.id]?.items ?? [];
  return <group>
    <mesh position={[room.x + room.width / 2, .002, room.z + room.length / 2]} rotation-x={-Math.PI / 2}
      receiveShadow raycast={() => {}}>
      <planeGeometry args={[room.width, room.length]} />
      <meshStandardMaterial color={floorColor(room.name)} roughness={.9} />
    </mesh>
    {items.map(item => <group key={item.uid} position={[room.x + item.x, 0, room.z + item.z]}
      rotation-y={-item.rotation * Math.PI / 180}>
      <Furniture product={editor.products[item.item_id]} models={models} style={editor.project.style} onFail={onFail} />
    </group>)}
    <Html position={[room.x + room.width / 2, .05, room.z + room.length / 2]} center zIndexRange={[5, 0]}>
      <button className="flat-label" disabled={!focusable(room)}
        title={focusable(room) ? `Furnish the ${room.name.toLowerCase()}` : "Too small to furnish"}
        onClick={() => editor.focusRoom(room.id)}>
        {room.name}<small>{room.width} × {room.length} m</small>
      </button>
    </Html>
  </group>;
}
