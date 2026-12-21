import { useEffect, useRef, useState, type PointerEvent } from "react";
import { footprint } from "../../src/lib/geometry";
import { kzt, label } from "../../src/lib/format";
import { STYLES, type Style, type Wall } from "../../src/lib/types";
import { aiUrl, furnishPlan, recognizeFloorPlan, recreateApartment, ServiceError, type Reconstruction,
  type Recognition } from "../services/ai";
import { focusable, rescaled } from "../services/apartment";
import { products } from "../services/catalog";
import { readFloorPlan, type DetectedRoom, type Region } from "../services/floorPlan";
import { edgeSpan, LIMITS, openingProblem, WALLS, wallLength, type PlannerRoom, type Window } from "../services/openings";
import { validBudget, validDimension, type Project } from "../services/projects";
import type { Editor } from "../state/useProject";
import { Icon, IconButton } from "../ui/Icon";
import "./planAnalyzer.css";

type ImagePlan = Awaited<ReturnType<typeof readFloorPlan>>;
type Proposal = Awaited<ReturnType<typeof furnishPlan>>;
const round = (value: number) => Math.round(value * 100) / 100;
const clamp = (value: number, low: number, high: number) => Math.min(high, Math.max(low, value));

/** Brief for /v1/plan when the user leaves preferences empty. */
function brief(type?: DetectedRoom["type"]) {
  switch (type) {
    case "living": return "Furnish this living room for everyday use.";
    case "bedroom": return "Furnish this bedroom.";
    case "hall": return "Add storage to this hallway.";
    default: return "Furnish this room with a small complementary set.";
  }
}

/** Detected openings other than the main door, as planner doors and windows that pass its checks. */
function detected(room: PlannerRoom, region: DetectedRoom) {
  const doors = (region.openings ?? []).filter(o => o.kind === "door").slice(1);
  const windows = (region.openings ?? []).filter(o => o.kind === "window");
  let skipped = 0;
  for (const o of doors) {
    const side = wallLength(room, o.wall);
    const width = round(clamp(o.span * side, LIMITS.door.min, Math.min(LIMITS.door.max, side)));
    const door = { wall: o.wall, width, offset: round(clamp(o.centre * side, width / 2, side - width / 2)) };
    if (room.doors.length < LIMITS.door.count && !openingProblem(room, "door", door, room.doors)) room.doors.push(door);
    else skipped++;
  }
  for (const o of windows) {
    const side = wallLength(room, o.wall);
    const width = round(clamp(o.span * side, LIMITS.window.min, Math.min(LIMITS.window.max, side)));
    const height = round(Math.min(1.4, room.height - 1));
    const window: Window = { wall: o.wall, width, sill: .9, height,
      offset: round(clamp(o.centre * side, width / 2, side - width / 2)) };
    const windows = room.windows ?? [];
    if (windows.length < LIMITS.window.count && !openingProblem(room, "window", window, [...room.doors, ...windows])) {
      room.windows = [...windows, window];
    } else skipped++;
  }
  return skipped;
}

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
      {[...room.doors, ...(room.windows ?? [])].map((o, i) => {
        const [x1, y1, x2, y2] = edgeSpan(room, o);
        return <line key={i} x1={x1} y1={y1} x2={x2} y2={y2} stroke={"sill" in o ? "#337ca2" : "#b64e2e"} />;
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

/** The recreated walls, openings and rooms drawn over the uploaded plan, to compare at a glance. */
function ApartmentPreview({ image, result, start, choose }: {
  image: ImagePlan; result: Reconstruction; start: string; choose: (id: string) => void;
}) {
  const { flat, image: at } = result;
  return <svg viewBox={`0 0 ${image.width} ${image.height}`} aria-label="Recreated apartment over the plan">
    <image href={image.preview} width={image.width} height={image.height} opacity={.55} />
    {at && <g transform={`translate(${at.x} ${at.y}) scale(${1 / at.metresPerPixel})`}>
      {flat.walls.map((w, i) => <rect key={i} x={w.x0} y={w.z0} width={w.x1 - w.x0} height={w.z1 - w.z0} className="flat-wall" />)}
      {flat.openings.map((o, i) => <rect key={`o${i}`} x={o.x0} y={o.z0} width={o.x1 - o.x0} height={o.z1 - o.z0}
        className={o.kind === "door" ? "opening-door" : "opening-window"} />)}
      {flat.rooms.map(r => <g key={r.id} onClick={() => focusable(r) && choose(r.id)}>
        <rect x={r.x} y={r.z} width={r.width} height={r.length} className={r.id === start ? "chosen" : "found"} />
        <text x={r.x + r.width / 2} y={r.z + r.length / 2} className="flat-caption">{r.name}</text>
        <text x={r.x + r.width / 2} y={r.z + r.length / 2 + .35} className="flat-caption small">{r.width} × {r.length} m</text>
      </g>)}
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
  const [recognition, setRecognition] = useState<Recognition>();
  const [recognizing, setRecognizing] = useState(false);
  const [notice, setNotice] = useState("");
  const [useDetected, setUseDetected] = useState(true);
  const [mode, setMode] = useState<"apartment" | "room">(aiUrl ? "apartment" : "room");
  const [apartment, setApartment] = useState<Reconstruction>();
  const [building, setBuilding] = useState(false);
  const [flatWidth, setFlatWidth] = useState("");
  const [start, setStart] = useState("");
  const request = useRef<AbortController>();
  const upload = useRef<AbortController>();
  useEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => { el.close(); request.current?.abort(); upload.current?.abort(); };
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
    setWidth(box?.widthM ? String(box.widthM) : "");
    setLength(box?.lengthM ? String(box.lengthM) : "");
    setUseDetected(true);
    setError("");
  }

  async function load(file: File) {
    upload.current?.abort();
    const controller = upload.current = new AbortController();
    choose();
    setImage(undefined);
    setRecognition(undefined);
    setApartment(undefined);
    setNotice("");
    setLoading(true);
    let found: ImagePlan;
    try {
      found = await readFloorPlan(file);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn’t open this file.");
      setLoading(false);
      return;
    }
    setLoading(false);
    if (controller.signal.aborted) return;
    setImage(found);
    choose(found.rooms[0]);
    if (!aiUrl) return;
    if (mode === "apartment") await rebuild(found, controller);
    else await recognize(found, controller);
  }

  /** The whole apartment, read from the plan's walls and printed sizes. */
  async function rebuild(found: ImagePlan, controller: AbortController) {
    setBuilding(true);
    setError("");
    try {
      const result = await recreateApartment(found.preview, controller.signal);
      if (controller.signal.aborted) return;
      setApartment(result);
      setFlatWidth(String(result.flat.width));
      const rooms = result.flat.rooms.filter(focusable);
      setStart(rooms.length ? rooms.reduce((a, b) => b.width * b.length > a.width * a.length ? b : a).id : "");
    } catch (e) {
      if (!controller.signal.aborted) {
        setError(e instanceof ServiceError ? e.message : "Couldn’t reach the AI service.");
      }
    } finally {
      if (!controller.signal.aborted) setBuilding(false);
    }
  }

  async function recognize(found: ImagePlan, controller: AbortController) {
    // The CNN replaces the basic detection when it answers. Until then, or if it fails, the basic rooms stay.
    setRecognizing(true);
    try {
      const result = await recognizeFloorPlan(found.preview, found.width, found.height, controller.signal);
      if (controller.signal.aborted) return;
      if (result.rooms.length) {
        const next = { ...found, rooms: result.rooms };
        setImage(next);
        choose(next.rooms[0]);
      }
      setRecognition(result);
    } catch (e) {
      if (!controller.signal.aborted) {
        setNotice(`${e instanceof ServiceError ? e.message : "Couldn’t reach the AI service."} Using basic detection.`);
      }
    } finally {
      if (!controller.signal.aborted) setRecognizing(false);
    }
  }

  function switchTo(next: "apartment" | "room") {
    setMode(next);
    setError("");
    const controller = upload.current;
    if (!image || !aiUrl || !controller || controller.signal.aborted || building || recognizing) return;
    if (next === "apartment" && !apartment) rebuild(image, controller);
    if (next === "room" && !recognition) recognize(image, controller);
  }

  const flat = apartment?.flat;
  const factor = flat ? Number(flatWidth) / flat.width : 1;
  const validScale = Number.isFinite(factor) && factor > 0 && flat !== undefined &&
    flat.width * factor >= 2 && flat.width * factor <= 200;

  function openApartment() {
    if (!flat || !validScale || !start) {
      setError("Enter the apartment’s overall width in metres and choose a room.");
      return;
    }
    if (editor.importApartment(Math.abs(factor - 1) < 1e-6 ? flat : rescaled(flat, factor), start)) close();
    else setError("This room can’t be opened in the planner.");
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
  const skipped = region?.openings && useDetected && room.doors.length && validDimension(width) && validDimension(length)
    ? detected(room, region) : 0;
  if (windowWall) {
    const side = wallLength(room, windowWall);
    room.windows = [...room.windows ?? [],
      { wall: windowWall, offset: side / 2, width: Math.min(1.5, side), sill: .9, height: 1.4 }];
  }
  const extra = region?.openings ? region.openings.length - 1 : 0;

  function draft(): Project | undefined {
    if (!region || !validDimension(width) || !validDimension(length) || !validBudget(budget)) {
      setError("Select a room, confirm dimensions of 1–50 m and enter a whole tenge budget.");
      return;
    }
    const added = room.windows?.[room.windows.length - 1];
    const issue = openingProblem(room, "door", door, []) || (windowWall && added &&
      openingProblem(room, "window", added, [...room.doors, ...(room.windows ?? []).slice(0, -1)]));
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
      const result = await furnishPlan(project, instructions.trim() || brief(region?.type), controller.signal);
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
    {aiUrl && <div className="analyzer-modes" role="group" aria-label="What to recreate">
      <button aria-pressed={mode === "apartment"} onClick={() => switchTo("apartment")}>Whole apartment</button>
      <button aria-pressed={mode === "room"} onClick={() => switchTo("room")}>One room</button>
    </div>}
    {mode === "apartment" ? <div className={image ? "plan-review" : "plan-start"}>
      <div className="plan-source">
        {!image && <p>Upload a straight-on plan with printed room sizes. The walls, doors, windows and rooms are
          recreated 1:1 from the drawing. A downscaled copy is sent to the aula AI service and is not stored.</p>}
        <label className="plan-file">Choose floor plan
          <input type="file" accept="image/png,image/jpeg,image/webp" disabled={loading || building}
            onChange={event => {
              const file = event.target.files?.[0];
              if (file) load(file);
              event.target.value = "";
            }} />
        </label>
        {loading && <p role="status">Opening the plan…</p>}
        {building && <p role="status">Reading walls and printed sizes…</p>}
        {image && apartment && <>
          <ApartmentPreview image={image} result={apartment} start={start} choose={setStart} />
          <p>Walls in grey · Doors in red · Windows in blue · Select a room to start with</p>
        </>}
        {image && !apartment && !building && !loading && <img src={image.preview} alt="Uploaded floor plan" />}
      </div>
      {image && flat && <div className="plan-details">
        <h3>Recreated apartment</h3>
        <p>{round(flat.width * (validScale ? factor : 1))} × {round(flat.length * (validScale ? factor : 1))} m ·{" "}
          {flat.rooms.length} room{flat.rooms.length === 1 ? "" : "s"} · {apartment.model}</p>
        <p>{apartment.scale.basis}</p>
        <ul className="flat-rooms">{flat.rooms.map(r => <li key={r.id}>
          <strong>{r.name}</strong> {round(r.width * factor)} × {round(r.length * factor)} m
          {r.printed ? " · printed" : " · from the drawing"}
          {r.doors.length > 0 && ` · ${r.doors.length} door${r.doors.length === 1 ? "" : "s"}`}
          {r.windows.length > 0 && ` · ${r.windows.length} window${r.windows.length === 1 ? "" : "s"}`}
          {r.note && <small>{r.note}</small>}
        </li>)}</ul>
        <form onSubmit={event => { event.preventDefault(); openApartment(); }}>
          <div className="plan-fields">
            <label>Overall width (m)<input type="number" required min="2" max="200" step="any" value={flatWidth}
              onChange={e => setFlatWidth(e.target.value)} /></label>
            <label>Start with<select value={start} onChange={e => setStart(e.target.value)}>
              {flat.rooms.filter(focusable).map(r => <option key={r.id} value={r.id}>{r.name}</option>)}
            </select></label>
          </div>
          <p>Correct the overall width with a tape measure if it differs: every wall and room scales with it.</p>
          {!!editor.project.items.length && <p>Opening the apartment replaces the current room and furniture.
            Undo is available.</p>}
          <div className="plan-actions">
            <button className="primary" disabled={!flat.rooms.some(focusable)}>Open in planner</button>
          </div>
        </form>
      </div>}
    </div> : <div className={image ? "plan-review" : "plan-start"}>
      <div className="plan-source">
        {!image && <p>Upload a straight-on plan with dark walls on a light background. {aiUrl
          ? "A downscaled copy is sent to the aula AI service for room recognition and is not stored."
          : "The image stays in this browser."}</p>}
        <label className="plan-file">Choose floor plan
          <input type="file" accept="image/png,image/jpeg,image/webp" disabled={loading || pending}
            onChange={event => {
              const file = event.target.files?.[0];
              if (file) load(file);
              event.target.value = "";
            }} />
        </label>
        {loading && <p role="status">Finding rooms…</p>}
        {recognizing && <p role="status">Recognising rooms, doors and windows with the CNN…</p>}
        {notice && <p role="status">{notice}</p>}
        {recognition && <p>Rooms recognised by {recognition.model}.</p>}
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
                {image.rooms.map((r, i) => <option key={i} value={i}>
                  Room {i + 1}{r.type && r.type !== "room" ? ` · ${label(r.type)}` : ""}
                  {r.widthM && r.lengthM ? ` · ${r.printed ? "" : "≈"}${r.widthM} × ${r.lengthM} m` : ""}</option>)}
              </select>
            </label>}
            <p>{region.printed ? "Size printed on the plan inside this room. Check it against the drawing."
              : region.widthM && recognition
              ? `Estimated size. ${recognition.scale.basis} Correct it with a measured width.`
              : "Enter the real width to scale the drawing. Check the estimated length."}</p>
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
              {extra > 0 && <label className="plan-check"><input type="checkbox" checked={useDetected}
                onChange={e => setUseDetected(e.target.checked)} />
                Add {extra} other detected opening{extra === 1 ? "" : "s"}{skipped ? ` (${skipped} didn’t fit)` : ""}</label>}
              <label>Style<select value={style} onChange={e => setStyle(e.target.value as Style | "")}>
                <option value="">Any style</option>
                {STYLES.map(s => <option key={s} value={s}>{label(s)}</option>)}</select></label>
              <label>Budget (₸)<input type="number" required min="1" step="1" value={budgetText}
                onChange={e => setBudget(e.target.value)} /></label>
            </div>
            {aiUrl && <>
              <label>Furniture and layout preferences
                <textarea value={instructions} maxLength={1000} onChange={e => setInstructions(e.target.value)}
                  placeholder="A Scandinavian living room with a sofa on the right and space to read near the window." />
              </label>
              <p>Qwen suggests a layout using demo furniture and sample prices.{!instructions.trim() &&
                ` Left empty, it uses “${brief(region.type)}”`}</p>
            </>}
            <div className="plan-actions">
              <button type="button" onClick={() => apply(draft())}>Use empty room</button>
              {aiUrl && <button className="primary">{pending ? "Planning…" : "Preview layout"}</button>}
            </div>
            {!!editor.project.items.length && <p>Using the empty room replaces current furniture. Undo is available.</p>}
          </fieldset>
        </form>}
      </div>}
    </div>}
    {mode === "apartment" && apartment && apartment.warnings.length > 0 && <ul className="plan-notes">
      {apartment.warnings.map((w, i) => <li key={i}>{w}</li>)}</ul>}
    {mode === "room" && recognition && region && !proposal && recognition.warnings.length > 0 && <ul className="plan-notes">
      {recognition.warnings.map((w, i) => <li key={i}>{w}</li>)}</ul>}
    {error && <p role="alert" className="warning">{error}</p>}
  </dialog>;
}
