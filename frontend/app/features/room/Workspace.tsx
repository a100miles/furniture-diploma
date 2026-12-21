import { lazy, Suspense, useEffect, useRef, useState, type ReactNode } from "react";
import { aiUrl, ARRANGE_LIMIT, arrangeRoom, ServiceError } from "../../services/ai";
import type { Editor } from "../../state/useProject";
import { Icon, IconButton } from "../../ui/Icon";
import { FloorPlan } from "./FloorPlan";
import { ATTRIBUTION, LICENSE_URL, genericFor, useGenericModels } from "./generic";
import "./workspace.css";

const Scene = lazy(() => import("./Scene"));
const supports3D = Boolean(document.createElement("canvas").getContext("webgl2"));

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

/** Rearranges the whole room through the AI service's placement rules. No language model is used. */
function useArrange(editor: Editor) {
  const [busy, setBusy] = useState(false);
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);
  async function arrange() {
    const { items } = editor.project;
    if (items.length > ARRANGE_LIMIT) return editor.say(`Automatic arrangement handles up to ${ARRANGE_LIMIT} pieces.`);
    request.current?.abort();
    const controller = request.current = new AbortController();
    setBusy(true);
    try {
      const { placements, unplaced } = await arrangeRoom(editor.project, editor.products, controller.signal);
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
  const { selected, project: { items, room } } = editor;
  const models = useGenericModels();
  useEditingKeys(editor);
  const arranging = useArrange(editor);
  const shown = view === "3D" ? models.index : {};
  const generic = selected ? genericFor(editor.products[selected.item_id], shown) : undefined;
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
          {[["Simple", false], ["Detailed", true]].map(([label, detailed]) => <button key={String(label)}
            aria-pressed={models.detailed === detailed} onClick={() => models.choose(detailed as boolean)}
            title={detailed ? "Generic 3D models at each product's real size" : "Simple shapes in the listed colour"}>
            {label}</button>)}
        </div>}
        {aiUrl && items.length > 0 && <button className="arrange" onClick={arranging.arrange}
          disabled={arranging.busy}
          title="Place every piece again by the planner’s layout rules: walls, walkways, doors, windows and pairings such as sofa and coffee table. No language model is used.">
          <Icon name="arrange" size={18} /> {arranging.busy ? "Arranging…" : "Arrange"}</button>}
        <div className="zoom">
          <IconButton icon="minus" label="Zoom out" disabled={zoom <= .6}
            onClick={() => setZoom(n => Math.max(.6, n - .2))} />
          <IconButton icon="fit" label="Reset view" onClick={() => { setZoom(1); setReset(n => n + 1); }} />
          <IconButton icon="plus" label="Zoom in" disabled={zoom >= 2}
            onClick={() => setZoom(n => Math.min(2, n + .2))} />
        </div>
        {showPanel}
      </div>
      <div className="viewport" role="group" aria-label={`${view} room, ${room.width} by ${room.length} metres, ${items.length} pieces`}>
        {view === "3D" ? <Suspense fallback={<p className="loading" role="status">Preparing 3D view…</p>}>
          <Scene key={reset} zoom={zoom} editor={editor} models={shown} onFail={models.fail} />
        </Suspense> : <FloorPlan zoom={zoom} editor={editor} />}
      </div>
      {credited && <p className="model-credit">
        {generic ? <span title={`Model: ${generic.name}`}>
          <strong>Generic model</strong> at the listed size. The real product looks different.
        </span> : <span>Some pieces use generic models at their listed sizes.</span>}{" "}
        <a title={ATTRIBUTION} href={generic?.page ?? "https://amazon-berkeley-objects.s3.amazonaws.com/index.html"}
          target="_blank" rel="noreferrer">ABO</a> © Amazon.com,{" "}
        <a href={LICENSE_URL} target="_blank" rel="noreferrer">CC BY 4.0</a>, scaled
      </p>}
      <div className="feedback" role="status">
        {editor.message && <p>{editor.message}
          {editor.canUndoArrangement && <button className="undo" onClick={editor.undoArrangement}>Undo</button>}</p>}
        {warning && <p className="warning">{warning}</p>}
      </div>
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
