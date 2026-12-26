import { Html } from "@react-three/drei/web/Html";
import { useMemo } from "react";
import { focusable, SILL, type FlatRoom } from "../../services/apartment";
import { apertureFrame, skirting, structure } from "../../services/structure";
import { DOOR_HEIGHT } from "../../services/openings";
import type { Editor } from "../../state/useProject";
import { Furniture } from "./Furniture";
import { Flooring, Plaster } from "./Finishes";
import { DoorModel } from "./Door";
import { FloorMark, WindowModel } from "./Shell";
import { wallHeight, type WallMode } from "./camera";
import type { GenericIndex } from "./generic";
import { useI18n } from "../../i18n";

type ApartmentEditor = Pick<Editor, "products" | "focusRoom"> & {
  project: Pick<Editor["project"], "apartment" | "room" | "style">;
};

/** Keep all architecture in apartment coordinates. Changing rooms only moves
 * the editing origin, never cuts a hole in the surrounding walls. */
export function Apartment({ editor, models, onFail, angle, mode, labels }: {
  editor: ApartmentEditor; models: GenericIndex; onFail: (asset: string) => void;
  angle: number; mode: WallMode; labels: boolean;
}) {
  const { apartment, room } = editor.project;
  const plan = apartment!.plan;
  const focus = plan.rooms.find(r => r.id === apartment!.focus)!;
  const { height } = room;
  const { walls, openings } = useMemo(() => structure(apartment!, room), [apartment, room]);

  const trim = useMemo(() => skirting(walls, openings, plan.rooms), [walls, openings, plan.rooms]);

  return <group position={[-focus.x, 0, -focus.z]}>
    <mesh position={[plan.width / 2, -.071, plan.length / 2]}>
      <boxGeometry args={[plan.width, .14, plan.length]} />
      <meshStandardMaterial color="#b6a58f" />
    </mesh>
    <Flooring width={plan.width} length={plan.length} />
    {plan.rooms.filter(r => /bath|kitchen|laundry|wc|кух|ванн|санузел/i.test(r.name)).map(room =>
      <mesh key={room.id} position={[room.x + room.width / 2, .002, room.z + room.length / 2]} rotation-x={-Math.PI / 2}
        receiveShadow raycast={() => {}}>
        <planeGeometry args={[room.width, room.length]} />
        <meshStandardMaterial color="#e3e2db" roughness={.9} />
      </mesh>)}
    <mesh position={[focus.x + room.width / 2, .003, focus.z + room.length / 2]} rotation-x={-Math.PI / 2}>
      <planeGeometry args={[room.width, room.length]} />
      <meshBasicMaterial color="#fff3c9" transparent opacity={.14} depthWrite={false} />
    </mesh>
    {plan.rooms.filter(r => r.id !== focus.id).map(r =>
      <OtherRoom key={r.id} room={r} editor={editor} models={models} onFail={onFail} labels={labels} />)}
    {walls.map((box, i) => {
      const top = wallHeight(box, focus, height, angle, mode);
      return <Plaster key={i} cut={top < height}
        at={[(box.x0 + box.x1) / 2, top / 2, (box.z0 + box.z1) / 2]}
        size={[box.x1 - box.x0, top, box.z1 - box.z0]} />;
    })}
    {trim.map((b, i) => <mesh key={i} receiveShadow
      position={[(b.x0 + b.x1) / 2, .052, (b.z0 + b.z1) / 2]}>
      <boxGeometry args={[b.x1 - b.x0, .104, b.z1 - b.z0]} />
      <meshStandardMaterial color="#f5f2e9" roughness={.85} />
    </mesh>)}
    {openings.map((o, i) => {
      const top = wallHeight(o, focus, height, angle, mode);
      const { width, depth, rotation, x, z, side } = apertureFrame(o, focus);
      const door = o.kind === "door";
      const sill = Math.min(o.sill ?? SILL, height - .35);
      const lintel = Math.min(height - .05, door ? DOOR_HEIGHT : sill + (o.height ?? 1.5));
      const edge = { back: z - focus.z, front: z - focus.z - room.length,
        left: x - focus.x, right: x - focus.x - room.width }[side];
      const near = Math.abs(edge) < .16 && room.doors.some(d => d.wall === side &&
        Math.abs((side === "back" || side === "front" ? x - focus.x : z - focus.z) - d.offset) < .15);
      return <group key={i} position={[x, 0, z]} rotation-y={rotation}>
        {!door && sill > 0 && <Plaster cut={top < height} at={[0, Math.min(sill, top) / 2, -depth / 2]}
          size={[width, Math.min(sill, top), depth]} />}
        {top > lintel && <Plaster at={[0, (top + lintel) / 2, -depth / 2]} size={[width, top - lintel, depth]} />}
        {top < height ? <group position-y={door ? .003 : top}>
          <FloorMark kind={o.kind} width={width} />
        </group> : door ? <DoorModel width={width} depth={depth} ceiling={height} angle={near ? undefined : 0} />
          : <WindowModel wall={side} offset={0} width={width} depth={depth} sill={sill} height={lintel - sill} />}
      </group>;
    })}
  </group>;
}

function OtherRoom({ room, editor, models, onFail, labels }: {
  labels: boolean; room: FlatRoom; editor: ApartmentEditor; models: GenericIndex; onFail: (asset: string) => void;
}) {
  const { t: tr } = useI18n();
  const items = editor.project.apartment!.visited[room.id]?.items ?? [];
  return <group>
    {items.map(item => <group key={item.uid} position={[room.x + item.x, 0, room.z + item.z]}
      rotation-y={-item.rotation * Math.PI / 180}>
      <Furniture product={editor.products[item.item_id]} models={models} style={editor.project.style} onFail={onFail} />
    </group>)}
    {labels && <Html position={[room.x + room.width / 2, .05, room.z + room.length / 2]} center zIndexRange={[5, 0]}>
      <button className="flat-label" disabled={!focusable(room)}
        title={focusable(room) ? tr("Furnish: {room}", { room: tr(room.name).toLowerCase() }) : tr("Too small to furnish")}
        onClick={() => editor.focusRoom(room.id)}>
        {tr(room.name)}<small>{tr("{w} × {l} m", { w: room.width, l: room.length })}</small>
      </button>
    </Html>}
  </group>;
}
