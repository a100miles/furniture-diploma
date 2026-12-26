import type { PlacedItem } from "../../../src/lib/types";
import type { Frame } from "./navigation";
import { useMemo } from "react";
import { footprintSize } from "../../../src/lib/geometry";
import { structure } from "../../services/structure";
import { focusable, type ApartmentState } from "../../services/apartment";
import { doorSwing, edgeSpan, type PlannerRoom } from "../../services/openings";
import type { Editor } from "../../state/useProject";
import { useI18n } from "../../i18n";

/** Doors and windows on the plan: a gap with the door's swing, or a window in the wall line. */
function Openings({ room }: { room: PlannerRoom }) {
  return (
    <svg className="openings" viewBox={`0 0 ${room.width} ${room.length}`} aria-hidden="true">
      {(room.open ?? []).map((o, i) => {
        const [x0, z0, x1, z1] = edgeSpan(room, o);
        return <line key={`p${i}`} x1={x0} y1={z0} x2={x1} y2={z1} className="gap" />;
      })}
      {(room.windows ?? []).map((w, i) => {
        const [x0, z0, x1, z1] = edgeSpan(room, w);
        return <g key={`w${i}`} className="window">
          <line x1={x0} y1={z0} x2={x1} y2={z1} className="gap" />
          <line x1={x0} y1={z0} x2={x1} y2={z1} className="pane" />
        </g>;
      })}
      {room.doors.map((d, i) => {
        const [x0, z0, x1, z1] = edgeSpan(room, d);
        const { hinge: [hx, hz], leaf: [lx, lz], jamb: [jx, jz] } = doorSwing(room, d);
        const sweep = (lx - hx) * (jz - hz) - (lz - hz) * (jx - hx) > 0 ? 1 : 0;
        return <g key={`d${i}`} className="door">
          <line x1={x0} y1={z0} x2={x1} y2={z1} className="gap" />
          <path d={`M${hx} ${hz}L${lx} ${lz}`} className="leaf" />
          <path d={`M${lx} ${lz}A${d.width} ${d.width} 0 0 ${sweep} ${jx} ${jz}`} className="swing" />
        </g>;
      })}
    </svg>
  );
}

/** The whole apartment drawn to scale: walls, doors and windows, and the other rooms to open. */
function Flat({ apartment, editor }: { apartment: ApartmentState; editor: Editor }) {
  const { t } = useI18n();
  const { plan, focus } = apartment;
  const { walls, openings } = useMemo(() => structure(apartment, editor.project.room), [apartment, editor.project.room]);
  return <svg className="flat-plan" viewBox={`0 0 ${plan.width} ${plan.length}`}>
    {plan.rooms.filter(r => r.id !== focus).map(r => <g key={r.id} style={{ fontSize: Math.min(.26, 1.5 * r.width / t(r.name).length) }}>
      <rect x={r.x} y={r.z} width={r.width} height={r.length} className="flat-room" />
      {focusable(r) ? <a role="button" tabIndex={0} aria-label={t("Furnish: {room}", { room: t(r.name).toLowerCase() })}
        onClick={() => editor.focusRoom(r.id)}
        onKeyDown={event => { if (event.key === "Enter" || event.key === " ") editor.focusRoom(r.id); }}>
        <rect x={r.x} y={r.z} width={r.width} height={r.length} className="flat-target" />
        <text x={r.x + r.width / 2} y={r.z + r.length / 2} className="flat-name">{t(r.name)}</text>
      </a> : <text x={r.x + r.width / 2} y={r.z + r.length / 2} className="flat-name">{t(r.name)}</text>}
      {focusable(r) && <text x={r.x + r.width / 2} y={r.z + r.length / 2 + .32} className="flat-size">{t("{w} × {l} m", { w: r.width, l: r.length })}</text>}
    </g>)}
    {walls.map((w, i) => <rect key={i} x={w.x0} y={w.z0} width={w.x1 - w.x0} height={w.z1 - w.z0} className="flat-wall" />)}
    {openings.map((o, i) => <rect key={`o${i}`} x={o.x0} y={o.z0} width={o.x1 - o.x0} height={o.z1 - o.z0}
      className={`flat-${o.kind}`} />)}
  </svg>;
}

export function FloorPlan({ editor, frame, pick, isolate }: { editor: Editor; frame: Frame; pick: (item: PlacedItem) => void; isolate: boolean }) {
  const { t } = useI18n();
  const { room, items } = editor.project;
  const apartment = isolate ? undefined : editor.project.apartment;
  const transform = `translate(${frame.x}px, ${frame.y}px) scale(${frame.zoom})`;
  const plan = apartment?.plan;
  const at = plan?.rooms.find(r => r.id === apartment!.focus);
  const floor = (
      <div className="floor" style={plan && at ? {
        position: "absolute", left: `${at.x / plan.width * 100}%`, top: `${at.z / plan.length * 100}%`,
        width: `${room.width / plan.width * 100}%`, height: `${room.length / plan.length * 100}%`,
      } : { aspectRatio: room.width / room.length,
        width: `min(84cqw, ${80 * room.width / room.length}cqh)`, transform }}
        onClick={event => { if (event.currentTarget === event.target) editor.select(null); }}>
        {!plan && <>
          <span className="width-label">{room.width} {t("m")}</span>
          <span className="length-label">{room.length} {t("m")}</span>
        </>}
        <Openings room={room} />
        {items.map((item, i) => {
          const product = editor.products[item.item_id];
          const [width, depth] = footprintSize(product, item.rotation);
          return <button key={item.uid} className="footprint"
            aria-label={t("Select {name} {n}", { name: product.name, n: i + 1 })} aria-pressed={editor.selected?.uid === item.uid}
            data-conflict={editor.conflicts.has(i)}
            style={{
              width: `${width / room.width * 100}%`, height: `${depth / room.length * 100}%`,
              left: `${item.x / room.width * 100}%`, top: `${item.z / room.length * 100}%`,
              backgroundColor: product.color,
            }}
            onClick={() => editor.select(item.uid)}
            onPointerDown={() => pick(item)}>
            <span>{i + 1}</span>
            <i data-angle={item.rotation} />
          </button>;
        })}
      </div>);
  return (
    <div className="plan-canvas" onClick={event => {
      if (event.currentTarget === event.target) editor.select(null);
    }}>
      {plan ? <div className="flat" style={{ aspectRatio: plan.width / plan.length,
        width: `min(84cqw, ${80 * plan.width / plan.length}cqh)`, transform }}
        onClick={event => { if (event.currentTarget === event.target) editor.select(null); }}>
        <Flat apartment={apartment} editor={editor} />
        {floor}
      </div> : floor}
    </div>
  );
}
