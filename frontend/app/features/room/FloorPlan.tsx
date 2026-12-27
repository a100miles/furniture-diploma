import type { PlacedItem } from "../../../src/lib/types";
import type { Frame } from "./navigation";
import { useMemo } from "react";
import { footprintSize } from "../../../src/lib/geometry";
import { structure } from "../../services/structure";
import { cm, focusable, type ApartmentState, type Box, type FlatRoom } from "../../services/apartment";
import { doorSwing, edgeSpan, wallLength, WALLS, type PlannerRoom } from "../../services/openings";
import { decorKinds, decorRect, type Decor } from "../../services/decor";
import { floorOf, floors, type Floor } from "../../services/floors";
import { THICKNESS, wallRect, wallSolids } from "../../services/walls";
import type { Editor } from "../../state/useProject";
import type { Grip, Walls } from "../../state/useWalls";
import { useI18n } from "../../i18n";
import { along, OUTER } from "./building";

const at = (b: Box, grow = 0) => ({ x: b.x0 - grow, y: b.z0 - grow, width: b.x1 - b.x0 + 2 * grow, height: b.z1 - b.z0 + 2 * grow });

/** Interior walls, with their doors drawn open to the side the 3D view opens them to. */
function InnerWalls({ room }: { room: PlannerRoom }) {
  return <>{(room.walls ?? []).map(w => <g key={w.id} className="inner-wall">
    {wallSolids(w).map((b, i) => <rect key={i} {...at(b)} />)}
    {w.doors.map((d, i) => {
      const face = w.at + THICKNESS / 2, h = d.width / 2;
      const p = w.along === "x"
        ? `M${d.offset - h} ${face}V${face + d.width}|A${d.width} ${d.width} 0 0 0 ${d.offset + h} ${face}`
        : `M${face} ${d.offset + h}H${face + d.width}|A${d.width} ${d.width} 0 0 0 ${face} ${d.offset - h}`;
      const [leaf, swing] = p.split("|");
      const tip = w.along === "x" ? `M${d.offset - h} ${face + d.width}` : `M${face + d.width} ${d.offset + h}`;
      return <g key={`d${i}`}><path d={leaf} className="leaf" /><path d={tip + swing} className="swing" /></g>;
    })}
  </g>)}</>;
}

/** What can be taken hold of while walls are edited: a wide strip over each wall, and the ends of the chosen one. */
function WallGrips({ room, walls, grab }: { room: PlannerRoom; walls: Walls; grab: (grip: Grip) => void }) {
  const { selected, inner, ghost } = walls;
  const thick = walls.fixed ? .12 : OUTER;
  const side = (wall: typeof WALLS[number], out = 0) => along(room, wall, 0, wallLength(room, wall), out, out + thick);
  return <svg className="wall-grips" viewBox={`0 0 ${room.width} ${room.length}`} aria-hidden="true">
    {WALLS.map(wall => <g key={wall} data-selected={selected === wall} data-down={walls.state(wall) !== "up"} onPointerDown={() => grab({ outer: wall })}>
      <rect {...at(side(wall), .06)} className="reach" /><rect {...at(side(wall))} className="shape" />
    </g>)}
    {(room.walls ?? []).map(w => <g key={w.id} data-selected={w === inner} onPointerDown={() => grab({ inner: w, part: "body" })}>
      <rect {...at(wallRect(w), .1)} className="reach" /><rect {...at(wallRect(w))} className="shape" />
    </g>)}
    {inner && (["from", "to"] as const).map(part => {
      const [x, z] = inner.along === "x" ? [inner[part], inner.at] : [inner.at, inner[part]];
      return <g key={part} className="end" onPointerDown={() => grab({ inner, part })}>
        <circle cx={x} cy={z} r={.18} className="reach" />
        <path d={`M${x} ${z}h.001`} className="rim" /><path d={`M${x} ${z}h.001`} className="dot" />
      </g>;
    })}
    {ghost && <rect {...at(side(ghost.wall, ghost.out))} className="ghost" />}
  </svg>;
}

/** Doors and windows on the plan: a gap with the door's swing, or a window in the wall line. */
function Openings({ room }: { room: PlannerRoom }) {
  return (
    <svg className="openings" viewBox={`0 0 ${room.width} ${room.length}`} aria-hidden="true">
      <InnerWalls room={room} />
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
  const size = (r: FlatRoom) => t("{w} × {l} m", { w: cm(r.width), l: cm(r.length) });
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
      {focusable(r) && <text x={r.x + r.width / 2} y={r.z + r.length / 2 + .32} className="flat-size"
        style={{ fontSize: Math.min(.2, 1.6 * r.width / size(r).length) }}>{size(r)}</text>}
    </g>)}
    {walls.map((w, i) => <rect key={i} x={w.x0} y={w.z0} width={w.x1 - w.x0} height={w.z1 - w.z0} className="flat-wall" />)}
    {openings.map((o, i) => <rect key={`o${i}`} x={o.x0} y={o.z0} width={o.x1 - o.x0} height={o.z1 - o.z0}
      className={`flat-${o.kind}`} />)}
    {plan.rooms.filter(r => r.id !== focus && apartment.visited[r.id]?.room.walls?.length).map(r =>
      <g key={`w${r.id}`} className="openings" transform={`translate(${r.x} ${r.z})`}><InnerWalls room={apartment.visited[r.id].room} /></g>)}
  </svg>;
}

/** The covering at its real scale, turned like in the 3D view and pale enough to draw on. */
function Covering({ room, floor, long }: { room: PlannerRoom; floor: Floor; long: "u" | "v" }) {
  const { size: [w, l], grain } = floors[floor];
  const turned = grain !== "" && grain !== long;
  return <svg className="covering" viewBox={`0 0 ${room.width} ${room.length}`} aria-hidden="true">
    <pattern id="covering" width={w} height={l} patternUnits="userSpaceOnUse" patternTransform={turned ? "rotate(90)" : undefined}>
      <image href={`${import.meta.env.BASE_URL}textures/${floor}.webp`} width={w * 1.002} height={l * 1.002} preserveAspectRatio="none" />
    </pattern>
    <rect width={room.width} height={room.length} fill="url(#covering)" />
  </svg>;
}

/** Decor as plans draw it, in its own directions with its front at the bottom. */
function Symbol({ kind, w, d }: { kind: Decor["kind"]; w: number; d: number }) {
  const r = Math.min(w, d) / 2;
  switch (kind) {
    case "rug": return <><rect x={-w / 2} y={-d / 2} width={w} height={d} /><rect x={-w / 2 + .09} y={-d / 2 + .09} width={w - .18} height={d - .18} className="thin" /></>;
    case "floor_lamp": case "table_lamp": case "pendant":
      return <><circle r={Math.max(r, .12)} strokeDasharray={kind === "pendant" ? ".05 .04" : undefined} /><path d={`M${-r * .7} ${-r * .7}L${r * .7} ${r * .7}M${r * .7} ${-r * .7}L${-r * .7} ${r * .7}`} className="thin" /></>;
    case "plant": return <><circle r={r} />{[0, 1, 2, 3, 4, 5].map(i => <path key={i} d={`M0 0Q${r * .5} ${-r * .35} ${r * .92} 0Q${r * .5} ${r * .35} 0 0`} transform={`rotate(${i * 60})`} className="thin" />)}</>;
    case "vase": return <><circle r={Math.max(r, .07)} /><circle r={Math.max(r, .07) * .5} className="thin" /></>;
    case "ottoman": return <circle r={r} />;
    case "dining_table": return Math.abs(w - d) < .02 ? <circle r={r} /> : <rect x={-w / 2} y={-d / 2} width={w} height={d} rx={.04} />;
    case "dining_chair": return <><rect x={-w / 2} y={-d / 2} width={w} height={d} rx={.08} /><path d={`M${-w / 2 + .05} ${-d / 2 + .09}H${w / 2 - .05}`} className="thin" /></>;
    default: return <rect x={-w / 2} y={-Math.max(d, .06) / 2} width={w} height={Math.max(d, .06)} />;
  }
}

/** Lamps, plants and other samples. Rugs lie under the furniture, the rest is drawn above it. */
function DecorPlan({ editor, under, pick }: { editor: Editor; under: boolean; pick: (item: Decor) => boolean }) {
  const { t } = useI18n();
  const { room } = editor.project;
  return <>{(room.decor ?? []).filter(d => (d.kind === "rug") === under).map(d => {
    const { x0, x1, z0, z1 } = decorRect(d), [w, , l] = d.size;
    // Small things are easier to take hold of with some room around them.
    const pad = Math.max(0, .16 - Math.min(x1 - x0, z1 - z0) / 2);
    const box = { x: x0 - pad, z: z0 - pad, w: x1 - x0 + 2 * pad, l: z1 - z0 + 2 * pad };
    return <button key={d.id} className="decor" data-kind={d.kind} aria-label={t("Select: {name}", { name: t(decorKinds[d.kind].label).toLowerCase() })}
      aria-pressed={editor.decor?.id === d.id} onClick={() => editor.select(d.id)} onPointerDown={() => pick(d)}
      style={{ left: `${box.x / room.width * 100}%`, top: `${box.z / room.length * 100}%`, width: `${box.w / room.width * 100}%`, height: `${box.l / room.length * 100}%` }}>
      <svg viewBox={`${-box.w / 2} ${-box.l / 2} ${box.w} ${box.l}`} aria-hidden="true"><g transform={`rotate(${d.rotation})`}><Symbol kind={d.kind} w={w} d={l} /></g></svg>
    </button>;
  })}</>;
}

export function FloorPlan({ editor, trying, walls, frame, pick, grab, isolate }: {
  editor: Editor; trying: Floor | null; walls: Walls; frame: Frame; pick: (item: PlacedItem | Decor) => boolean; grab: (grip: Grip) => void; isolate: boolean;
}) {
  const { t } = useI18n();
  const { room, items } = editor.project;
  const apartment = isolate ? undefined : editor.project.apartment;
  const transform = `translate(${frame.x}px, ${frame.y}px) scale(${frame.zoom})`;
  const plan = apartment?.plan;
  const target = plan?.rooms.find(r => r.id === apartment!.focus);
  const own = editor.project.apartment?.plan.rooms.find(r => r.id === editor.project.apartment?.focus)?.name;
  const rim = walls.editing && !walls.fixed ? OUTER : 0;
  const floor = (
      <div className="floor" data-walls={walls.editing} style={plan && target ? {
        position: "absolute", left: `${target.x / plan.width * 100}%`, top: `${target.z / plan.length * 100}%`,
        width: `${room.width / plan.width * 100}%`, height: `${room.length / plan.length * 100}%`,
      } : { aspectRatio: room.width / room.length,
        width: `min(84cqw, ${80 * room.width / room.length}cqh)`, transform }}
        onClick={event => { if (event.currentTarget === event.target) editor.select(null); }}>
        {!plan && <>
          <span className="width-label" style={{ marginTop: `${rim / room.width * 100}%` }}>{room.width} {t("m")}</span>
          <span className="length-label" style={{ marginLeft: `${-rim / room.width * 100}%` }}>{room.length} {t("m")}</span>
        </>}
        <Covering room={room} floor={trying ?? floorOf(room, own)} long={(plan ?? room).width >= (plan ?? room).length ? "u" : "v"} />
        <DecorPlan editor={editor} under pick={pick} />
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
        <DecorPlan editor={editor} under={false} pick={pick} />
        {walls.editing && <WallGrips room={room} walls={walls} grab={grab} />}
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
