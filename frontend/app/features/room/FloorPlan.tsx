import { useRef } from "react";
import { footprintSize } from "../../../src/lib/geometry";
import { doorSwing, edgeSpan, type PlannerRoom } from "../../services/openings";
import type { Editor } from "../../state/useProject";

/** Doors and windows on the plan: a gap with the door's swing, or a window in the wall line. */
function Openings({ room }: { room: PlannerRoom }) {
  return (
    <svg className="openings" viewBox={`0 0 ${room.width} ${room.length}`} aria-hidden="true">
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

export function FloorPlan({ editor, zoom }: { editor: Editor; zoom: number }) {
  const { room, items } = editor.project;
  const offset = useRef<{ x: number; y: number } | null>(null);
  return (
    <div className="plan-canvas" onClick={event => {
      if (event.currentTarget === event.target) editor.select(null);
    }}>
      <div className="floor" style={{ aspectRatio: room.width / room.length,
        width: `min(84cqw, ${80 * room.width / room.length}cqh)`, transform: `scale(${zoom})` }}
        onClick={event => { if (event.currentTarget === event.target) editor.select(null); }}>
        <span className="width-label">{room.width} m</span>
        <span className="length-label">{room.length} m</span>
        <Openings room={room} />
        {items.map((item, i) => {
          const product = editor.products[item.item_id];
          const [width, depth] = footprintSize(product, item.rotation);
          return <button key={item.uid} className="footprint"
            aria-label={`Select ${product.name} ${i + 1}`} aria-pressed={editor.selected?.uid === item.uid}
            data-conflict={editor.conflicts.has(i)}
            style={{
              width: `${width / room.width * 100}%`, height: `${depth / room.length * 100}%`,
              left: `${item.x / room.width * 100}%`, top: `${item.z / room.length * 100}%`,
              backgroundColor: product.color,
            }}
            onClick={() => editor.select(item.uid)}
            onPointerDown={event => {
              editor.select(item.uid);
              event.currentTarget.setPointerCapture(event.pointerId);
              const r = event.currentTarget.getBoundingClientRect();
              offset.current = { x: event.clientX - r.left - r.width / 2, y: event.clientY - r.top - r.height / 2 };
            }}
            onPointerMove={event => {
              if (!offset.current || !event.currentTarget.hasPointerCapture(event.pointerId)) return;
              const r = event.currentTarget.parentElement!.getBoundingClientRect();
              editor.move(item, room.width * (event.clientX - r.left - offset.current.x) / r.width,
                room.length * (event.clientY - r.top - offset.current.y) / r.height);
            }}
            onLostPointerCapture={() => { offset.current = null; }}>
            <span>{i + 1}</span>
            <i data-angle={item.rotation} />
          </button>;
        })}
      </div>
    </div>
  );
}
