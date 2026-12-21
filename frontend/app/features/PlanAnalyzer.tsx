import { useEffect, useRef, useState, type PointerEvent } from "react";
import { footprint } from "../../src/lib/geometry";
import { kzt, label } from "../../src/lib/format";
import { STYLES, type Style, type Wall } from "../../src/lib/types";
import { aiUrl, furnishPlan, ServiceError } from "../services/ai";
import { products } from "../services/catalog";
import { readFloorPlan, type DetectedRoom, type Region } from "../services/floorPlan";
import { edgeSpan, openingProblem, WALLS, wallLength, type PlannerRoom } from "../services/openings";
import { validBudget, validDimension, type Project } from "../services/projects";
import type { Editor } from "../state/useProject";
import { Icon, IconButton } from "../ui/Icon";
import "./planAnalyzer.css";

type ImagePlan = Awaited<ReturnType<typeof readFloorPlan>>;
type Proposal = Awaited<ReturnType<typeof furnishPlan>>;
const round = (value: number) => Math.round(value * 100) / 100;

function MapPreview({ image, region, choose, room, proposal }: {
  image: ImagePlan; region?: Region; choose: (box: DetectedRoom) => void;
  room: PlannerRoom; proposal?: Proposal;
}) {
  const start = useRef<DOMPoint>();
  const [box, setBox] = useState<Region>();
  function point(event: PointerEvent<SVGSVGElement>) {
    const p = new DOMPoint(event.clientX, event.clientY).matrixTransform(event.currentTarget.getScreenCTM()!.inverse());
    p.x = Math.max(0, Math.min(image.width, p.x));
    p.y = Math.max(0, Math.min(image.height, p.y));
    return p;
  }
  function selection(event: PointerEvent<SVGSVGElement>) {
    const a = start.current!, b = point(event);
    return { x: Math.min(a.x, b.x), y: Math.min(a.y, b.y), width: Math.abs(b.x - a.x), height: Math.abs(b.y - a.y) };
  }
  const show = region && validDimension(room.width) && validDimension(room.length);
  return <svg viewBox={`0 0 ${image.width} ${image.height}`} aria-label="Detected rooms and chosen area"
    onPointerDown={event => {
      if (!event.isPrimary || proposal) return;
      start.current = point(event);
      event.currentTarget.setPointerCapture(event.pointerId);
    }}
    onPointerMove={event => { if (start.current && event.isPrimary) setBox(selection(event)); }}
    onPointerUp={event => {
      if (!start.current || !event.isPrimary) return;
      const a = start.current;
      const next = selection(event);
      const hit = image.rooms.find(b => a.x >= b.x && a.x <= b.x + b.width && a.y >= b.y && a.y <= b.y + b.height);
      if (next.width > 8 && next.height > 8) choose(next);
      else if (hit) choose(hit);
      start.current = undefined;
      setBox(undefined);
    }}
    onLostPointerCapture={() => { start.current = undefined; setBox(undefined); }}>
    <image href={image.preview} width={image.width} height={image.height} />
    {image.rooms.map((r, i) => <rect key={i} x={r.x} y={r.y} width={r.width} height={r.height} className="found" />)}
    {region && <rect x={region.x} y={region.y} width={region.width} height={region.height} className="chosen" />}
    {box && <rect {...box} className="chosen" />}
    {show && <g transform={`translate(${region.x} ${region.y}) scale(${region.width / room.width} ${region.height / room.length})`}>
      {[...room.doors, ...(room.windows ?? [])].map(o => {
        const [x1, y1, x2, y2] = edgeSpan(room, o);
        return <line key={o.wall} x1={x1} y1={y1} x2={x2} y2={y2} stroke={"sill" in o ? "#337ca2" : "#b64e2e"} />;
      })}
      {proposal?.plan.items.map((item, i) => {
        const p = products[item.item_id], r = footprint(p, item);
        return <g key={item.uid}>
          <rect x={r.x0} y={r.z0} width={r.x1 - r.x0} height={r.z1 - r.z0} fill={p.color} stroke="#31452d" />
          <text x={item.x} y={item.z} textAnchor="middle" dominantBaseline="central" fontSize={.25}>{i + 1}</text>
        </g>;
      })}
    </g>}
  </svg>;
}

export function PlanAnalyzer({ editor, close }: { editor: Editor; close: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [image, setImage] = useState<ImagePlan>();
  const [region, setRegion] = useState<DetectedRoom>();
  const [widthText, setWidth] = useState("");
  const [lengthText, setLength] = useState("");
  const [wall, setWall] = useState<Wall>("back");
  const [center, setCenter] = useState("");
  const [doorSize, setDoorSize] = useState("");
  const [windowWall, setWindowWall] = useState<Wall | "">("");
  const [instructions, setInstructions] = useState("");
  const [budgetText, setBudget] = useState(String(editor.project.budget));
  const [style, setStyle] = useState(editor.project.style);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [pending, setPending] = useState(false);
  const [proposal, setProposal] = useState<Proposal>();
  const request = useRef<AbortController>();
  useEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => { el.close(); request.current?.abort(); };
  }, []);

  function choose(box?: DetectedRoom) {
    request.current?.abort();
    setPending(false);
    setProposal(undefined);
    setRegion(box);
    setWall(box?.entrance?.wall ?? "back");
    setDoorSize("");
    setCenter("");
    setWindowWall("");
    setWidth("");
    setLength("");
    setError("");
  }

  async function load(file: File) {
    choose();
    setImage(undefined);
    setLoading(true);
    try {
      const found = await readFloorPlan(file);
      setImage(found);
      choose(found.rooms[0]);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn’t open this file.");
    } finally {
      setLoading(false);
    }
  }

  const width = Number(widthText);
  const length = lengthText ? Number(lengthText) : region ? round(width * region.height / region.width) : 0;
  const budget = Number(budgetText);
  const room: PlannerRoom = { width, length, height: editor.project.room.height, doors: [], windows: [] };
  const span = wallLength(room, wall);
  const gap = region?.entrance?.wall === wall ? region.entrance : undefined;
  const doorWidth = Number(doorSize || (gap && span ? round(Math.min(1.6, Math.max(.6, gap.span * span))) : .9));
  const offset = Number(center || round(Math.max(doorWidth / 2,
    Math.min(span - doorWidth / 2, (gap?.fraction ?? .5) * span))));
  const door = { wall, offset, width: doorWidth };
  if (span >= doorWidth && offset >= doorWidth / 2 && offset <= span - doorWidth / 2) room.doors.push(door);
  if (windowWall) {
    const side = wallLength(room, windowWall);
    room.windows = [{ wall: windowWall, offset: side / 2, width: Math.min(1.5, side), sill: .9, height: 1.4 }];
  }

  function draft(): Project | undefined {
    if (!region || !validDimension(width) || !validDimension(length) || !validBudget(budget)) {
      setError("Select a room, confirm dimensions of 1–50 m and enter a whole tenge budget.");
      return;
    }
    const issue = openingProblem(room, "door", door, []) || (room.windows?.[0] &&
      openingProblem(room, "window", room.windows[0], room.doors));
    if (issue || !room.doors.length) {
      setError(issue || "Move the door centre inside the wall.");
      return;
    }
    return { room, style, budget, items: [], listings: {} };
  }

  async function generate() {
    const project = draft();
    if (!project) return;
    const controller = request.current = new AbortController();
    setPending(true);
    setError("");
    try {
      const result = await furnishPlan(project, instructions.trim(), controller.signal);
      if (!controller.signal.aborted) setProposal(result);
    } catch (e) {
      if (!controller.signal.aborted) setError(e instanceof ServiceError ? e.message : "Couldn’t reach the AI service.");
    } finally {
      if (!controller.signal.aborted) setPending(false);
    }
  }

  function apply(plan?: Project) {
    if (!plan) return;
    if (editor.importPlan(plan)) close();
    else setError("The layout no longer fits. Review the measurements.");
  }

  return <dialog className="analyzer" ref={dialog} aria-labelledby="analyzer-title" onCancel={close}>
    <div className="analyzer-title">
      <h2 id="analyzer-title">Floor plan analyzer</h2>
      <IconButton icon="close" label="Close analyzer" onClick={close} />
    </div>
    <div className={image ? "plan-review" : "plan-start"}>
      <div className="plan-source">
        {!image && <p>Upload a straight-on plan with dark walls on a light background. The image stays in this browser.</p>}
        <label className="plan-file">Choose floor plan
          <input type="file" accept="image/png,image/jpeg,image/webp" disabled={loading || pending}
            onChange={event => {
              const file = event.target.files?.[0];
              if (file) load(file);
              event.target.value = "";
            }} />
        </label>
        {loading && <p role="status">Finding rooms…</p>}
        {image && <>
          <MapPreview image={image} region={region} choose={choose} room={room} proposal={proposal} />
          {!proposal && <p>{image.rooms.length ? "Select a highlighted room or draw a rectangle inside its walls."
            : "Draw a rectangle inside the walls of one room."}</p>}
          {region && <p>Door in red · Window in blue · Top is the back wall</p>}
        </>}
      </div>
      {image && region && <div className="plan-details">
        {proposal ? <>
          <h3>Suggested layout</h3>
          <p>{width} × {length} m · {proposal.plan.style && label(proposal.plan.style) + " · "}Demo catalogue</p>
          <ol>{proposal.plan.items.map(i => <li key={i.uid}>{products[i.item_id].name} · {kzt(products[i.item_id].price)}</li>)}</ol>
          <strong>Total {kzt(proposal.total)}</strong>
          {proposal.warnings.map((message, i) => <p key={i}>{message}</p>)}
          <p>Applying this layout replaces the room and furniture. You can undo it before your next edit.</p>
          <div className="plan-actions">
            <button onClick={() => setProposal(undefined)}>Edit preferences</button>
            <button className="primary" onClick={() => apply(proposal.plan)}>Apply layout</button>
          </div>
        </> : <form onSubmit={event => { event.preventDefault(); generate(); }}>
          <fieldset disabled={pending}>
            <h3>Confirm one room</h3>
            {image.rooms.length > 0 && <label>Room
              <select value={image.rooms.indexOf(region)} onChange={event => choose(image.rooms[Number(event.target.value)])}>
                {!image.rooms.includes(region) && <option value="-1">Drawn area</option>}
                {image.rooms.map((_, i) => <option key={i} value={i}>Room {i + 1}</option>)}
              </select>
            </label>}
            <p>Enter the real width to scale the drawing. Check the estimated length.</p>
            <div className="plan-fields">
              <label>Width (m)<input type="number" required min="1" max="50" step="any" value={widthText}
                onChange={e => { setWidth(e.target.value); setLength(""); }} /></label>
              <label>Length (m)<input type="number" min="1" max="50" step="any" value={lengthText}
                placeholder={length ? String(length) : "Estimated"} onChange={e => setLength(e.target.value)} /></label>
            </div>
            <p>{gap ? "Check the suggested doorway." : "Set the entrance on the drawing."} Measure from the left or top.</p>
            <div className="plan-fields">
              <label>Door wall<select value={wall} onChange={e => { setWall(e.target.value as Wall); setCenter(""); }}>
                {WALLS.map(w => <option key={w} value={w}>{label(w)}</option>)}</select></label>
              <label>Window wall<select value={windowWall} onChange={e => setWindowWall(e.target.value as Wall | "")}>
                <option value="">None</option>
                {WALLS.map(w => <option key={w} value={w}>{label(w)}</option>)}</select></label>
              <label>Door centre (m)<input type="number" min="0" step="any" placeholder={span ? String(offset) : "Centre"}
                value={center} onChange={e => setCenter(e.target.value)} /></label>
              <label>Door width (m)<input type="number" min=".6" max="1.6" step="any" placeholder={String(doorWidth)}
                value={doorSize} onChange={e => setDoorSize(e.target.value)} /></label>
              <label>Style<select value={style} onChange={e => setStyle(e.target.value as Style | "")}>
                <option value="">Any style</option>
                {STYLES.map(s => <option key={s} value={s}>{label(s)}</option>)}</select></label>
              <label>Budget (₸)<input type="number" required min="1" step="1" value={budgetText}
                onChange={e => setBudget(e.target.value)} /></label>
            </div>
            {aiUrl && <>
              <label>Furniture and layout preferences
                <textarea value={instructions} maxLength={1000} required onChange={e => setInstructions(e.target.value)}
                  placeholder="A Scandinavian living room with a sofa on the right and space to read near the window." />
              </label>
              <p>Qwen suggests a layout using demo furniture and sample prices.</p>
            </>}
            <div className="plan-actions">
              <button type="button" onClick={() => apply(draft())}>Use empty room</button>
              {aiUrl && <button className="primary" disabled={!instructions.trim()}>{pending ? "Planning…" : "Preview layout"}</button>}
            </div>
            {!!editor.project.items.length && <p>Using the empty room replaces current furniture. Undo is available.</p>}
          </fieldset>
        </form>}
      </div>}
    </div>
    {error && <p role="alert" className="warning">{error}</p>}
  </dialog>;
}
