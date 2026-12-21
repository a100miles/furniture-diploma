import { lazy, Suspense, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { aiUrl, ARRANGE_LIMIT, arrangeRoom, ServiceError } from "../../services/ai";
import type { Editor } from "../../state/useProject";
import { Icon, IconButton } from "../../ui/Icon";
import { FloorPlan } from "./FloorPlan";
import { ATTRIBUTION, LICENSE_URL, genericFor, useGenericModels } from "./generic";
import { defaultLight, type LightAngles } from "./windowLight";
import "./workspace.css";

const Scene = lazy(() => import("./Scene"));
const supports3D = Boolean(document.createElement("canvas").getContext("webgl2"));
const watercolorKey = "aula.watercolor";

function LightControls({ angles, change }: { angles: LightAngles; change: (next: LightAngles) => void }) {
  const [open, setOpen] = useState(false);
  const container = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    function outside(event: PointerEvent) {
      if (!container.current?.contains(event.target as Node)) setOpen(false);
    }
    document.addEventListener("pointerdown", outside);
    return () => document.removeEventListener("pointerdown", outside);
  }, [open]);
  return <div className="daylight" ref={container}
    onBlur={event => { if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false); }}
    onKeyDown={event => {
      if (event.key === "Escape") {
        event.stopPropagation();
        setOpen(false);
        container.current?.querySelector("button")?.focus();
      }
    }}>
    <IconButton icon="sun" label="Window light" aria-expanded={open} onClick={() => setOpen(!open)} />
    {open && <div className="light-settings" role="group" aria-label="Window light">
      <div><strong>Window light</strong><button onClick={() => change(defaultLight)}>Reset</button></div>
      {(["direction", "elevation"] as const).map(key =>
        <label key={key}>
          {key === "direction" ? "Direction" : "Height"} <span aria-hidden="true">{angles[key]}°</span>
          <input type="range" min={key === "direction" ? -55 : 15} max={key === "direction" ? 55 : 80}
            value={angles[key]} aria-valuetext={`${angles[key]} degrees`}
            onChange={event => change({ ...angles, [key]: event.target.valueAsNumber })} />
        </label>)}
    </div>}
  </div>;
}

function useEditingKeys(editor: Editor) {
  useEffect(() => {
    const selected = editor.selected;
    if (!selected) return;
    function handle(event: KeyboardEvent) {
      if (!selected || document.querySelector("dialog[open]") ||
          event.ctrlKey || event.metaKey || event.altKey ||
          event.target instanceof HTMLInputElement || event.target instanceof HTMLSelectElement) return;
      const step = event.shiftKey ? .25 : .05;
      const { x, z } = selected;
      switch (event.key.toLowerCase()) {
        case "arrowleft": editor.move(selected, x - step, z); break;
        case "arrowright": editor.move(selected, x + step, z); break;
        case "arrowup": editor.move(selected, x, z - step); break;
        case "arrowdown": editor.move(selected, x, z + step); break;
        case "r": editor.rotate(); break;
        case "delete": editor.remove(); break;
        case "escape": editor.select(null); break;
        default: return;
      }
      event.preventDefault();
    }
    window.addEventListener("keydown", handle);
    return () => window.removeEventListener("keydown", handle);
  }, [editor]);
}

/** A pending result belongs to one exact room, product list and set of placements. */
function useArrange(editor: Editor) {
  const [busy, setBusy] = useState(false);
  const request = useRef<AbortController | null>(null);
  useLayoutEffect(() => {
    setBusy(false);
    return () => request.current?.abort();
  }, [editor.project]);
  async function arrange(instructions = "") {
    const { items } = editor.project;
    if (items.length > ARRANGE_LIMIT) return editor.say(`Automatic arrangement handles up to ${ARRANGE_LIMIT} pieces.`);
    request.current?.abort();
    const controller = request.current = new AbortController();
    setBusy(true);
    try {
      const { placements, unplaced } = await arrangeRoom(editor.project, editor.products, controller.signal, instructions);
      if (!controller.signal.aborted) editor.applyArrangement(placements, unplaced);
    } catch (error) {
      if (!controller.signal.aborted) {
        editor.say(error instanceof ServiceError ? error.message : "The AI service can’t be reached. Try again.");
      }
    } finally {
      if (request.current === controller) setBusy(false);
    }
  }
  return { busy, arrange };
}

export function Workspace({ editor, showPanel }: { editor: Editor; showPanel: ReactNode }) {
  const [view, setView] = useState(supports3D ? "3D" : "2D");
  const [zoom, setZoom] = useState(1);
  const [reset, setReset] = useState(0);
  const [angles, setAngles] = useState(defaultLight);
  const [watercolor, setWatercolor] = useState(() => {
    try { return localStorage.getItem(watercolorKey) !== "off"; } catch { return true; }
  });
  function toggleWatercolor() {
    setWatercolor(!watercolor);
    try { localStorage.setItem(watercolorKey, watercolor ? "off" : "on"); } catch { /* private mode */ }
  }
  const { selected, project: { items, room } } = editor;
  const models = useGenericModels();
  useEditingKeys(editor);
  const arranging = useArrange(editor);
  const prompt = useRef<HTMLDialogElement>(null);
  const [instructions, setInstructions] = useState("");
  const shown = view === "3D" ? models.index : {};
  const generic = selected ? genericFor(editor.products[selected.item_id], shown, editor.project.style) : undefined;
  const credited = view === "3D" && items.some(entry => genericFor(editor.products[entry.item_id], shown));
  const warning = editor.conflicts.size ? "Marked pieces overlap or block a door or window. Move them."
    : editor.total > editor.project.budget ? "The room is over budget." : "";
  return (
    <section className="workspace" aria-label="Room editor">
      <div className="tools">
        {supports3D ? <div className="modes" role="group" aria-label="Room view">
          {["3D", "2D"].map(mode => <button key={mode} aria-pressed={mode === view} onClick={() => {
            setView(mode); setZoom(1);
          }}>{mode}</button>)}
        </div> : <p>3D needs WebGL 2. Editing in 2D.</p>}
        {view === "3D" && models.available && <div className="modes" role="group" aria-label="Furniture models">
          {[["Simple", false], ["ABO", true]].map(([label, detailed]) => <button key={String(label)}
            aria-pressed={models.detailed === detailed} onClick={() => models.choose(detailed as boolean)}
            title={detailed ? "Generic 3D models at each product's real size" : "Simple shapes in the listed colour"}>
            {label}</button>)}
        </div>}
        {view === "3D" && <div className="scene-tools">
          <button className="paint-toggle" aria-pressed={watercolor} onClick={toggleWatercolor}
            title="Watercolor" aria-label="Watercolor">
            <Icon name="brush" size={18} /> Watercolor
          </button>
          {!!room.windows?.length && <LightControls angles={angles} change={setAngles} />}
        </div>}
        {aiUrl && items.length > 0 && <div className="arrange-tools">
          <button className="arrange" onClick={() => arranging.arrange()} disabled={arranging.busy}
            aria-label={arranging.busy ? "Arranging…" : "Arrange"} title="Arrange all pieces automatically">
            <Icon name="arrange" size={18} /><span>{arranging.busy ? "Arranging…" : "Arrange"}</span>
          </button>
          <IconButton icon="write" label="Arrange with instructions" disabled={arranging.busy}
            onClick={() => prompt.current?.showModal()} />
          <dialog ref={prompt} className="layout-prompt" aria-labelledby="arrange-title">
            <form onSubmit={event => {
              event.preventDefault();
              prompt.current?.close();
              arranging.arrange(instructions);
            }}>
              <div className="panel-title">
                <h2 id="arrange-title">Arrange with instructions</h2>
                <IconButton icon="close" label="Close instructions" onClick={() => prompt.current?.close()} />
              </div>
              <label>Where should your furniture go?
                <textarea required maxLength={1000} value={instructions} onChange={e => setInstructions(e.target.value)}
                  placeholder="Put the sofa along the back wall and the desk near the window." />
              </label>
              <p className="note">Qwen interprets your preferences. The planner prioritizes fit and clear openings.</p>
              <button className="primary" disabled={!instructions.trim()}>Arrange room</button>
            </form>
          </dialog>
        </div>}
        <div className="zoom">
          <IconButton icon="minus" label="Zoom out" disabled={zoom <= .6}
            onClick={() => setZoom(n => Math.max(.6, n - .2))} />
          <IconButton icon="fit" label="Reset view" onClick={() => { setZoom(1); setReset(n => n + 1); }} />
          <IconButton icon="plus" label="Zoom in" disabled={zoom >= 2}
            onClick={() => setZoom(n => Math.min(2, n + .2))} />
        </div>
        {showPanel}
      </div>
      <div className="stage">
        <div className="viewport" role="group" aria-label={`${view} room, ${room.width} by ${room.length} metres, ${items.length} pieces`}>
          {view === "3D" ? <Suspense fallback={<p className="loading" role="status">Preparing 3D view…</p>}>
            <Scene key={reset} zoom={zoom} editor={editor} models={shown} onFail={models.fail}
              watercolor={watercolor} angles={angles} />
          </Suspense> : <FloorPlan zoom={zoom} editor={editor} />}
        </div>
        <div className="feedback" role="status">
          {editor.message && <p>{editor.message}
            {editor.canUndoArrangement && <button className="undo" onClick={editor.undoArrangement}>Undo</button>}</p>}
          {warning && <p className="warning">{warning}</p>}
        </div>
      </div>
      {credited && <p className="model-credit">
        {generic ? <span title={`Model: ${generic.name}`}>
          <strong>Generic model</strong> at the listed size. The real product looks different.
        </span> : <span>Some pieces use generic models at their listed sizes.</span>}{" "}
        <a title={ATTRIBUTION} href={generic?.page ?? "https://amazon-berkeley-objects.s3.amazonaws.com/index.html"}
          target="_blank" rel="noreferrer">ABO</a> © Amazon.com,{" "}
        <a href={LICENSE_URL} target="_blank" rel="noreferrer">CC BY 4.0</a>, scaled
      </p>}
      <div className="selection">
        {Boolean(items.length) && <select aria-label="Select furniture in the room" value={selected?.uid ?? ""}
          onChange={event => editor.select(event.target.value || null)}>
          <option value="">In room ({items.length})</option>
          {items.map((entry, i) => <option key={entry.uid} value={entry.uid}>
            {i + 1}. {editor.products[entry.item_id].name}
          </option>)}
        </select>}
        {selected ? <>
          <span className="key-hint">Drag or use arrow keys to move</span>
          <IconButton icon="rotate" label="Rotate 90° (R)" onClick={editor.rotate} />
          <IconButton icon="remove" label="Remove furniture (Delete)" onClick={editor.remove} />
        </> : <span>{items.length ? "Select a piece to edit" : view === "3D" ?
          "Drag the room to turn it" : "Choose furniture to add to the plan"}</span>}
      </div>
    </section>
  );
}
