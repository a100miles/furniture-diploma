import { lazy, Suspense, useEffect, useState, type ReactNode } from "react";
import { products } from "../../services/catalog";
import type { Editor } from "../../state/useProject";
import { IconButton } from "../../ui/Icon";
import { FloorPlan } from "./FloorPlan";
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

export function Workspace({ editor, showPanel }: { editor: Editor; showPanel: ReactNode }) {
  const [view, setView] = useState(supports3D ? "3D" : "2D");
  const [zoom, setZoom] = useState(1);
  const [reset, setReset] = useState(0);
  const { selected, project: { items, room } } = editor;
  useEditingKeys(editor);
  const warning = editor.conflicts.size ? "Pieces overlap. Move them apart."
    : editor.total > editor.project.budget ? "The room is over budget." : "";
  return (
    <section className="workspace" aria-label="Room editor">
      <div className="tools">
        {supports3D ? <div className="modes" role="group" aria-label="Room view">
          {["3D", "2D"].map(mode => <button key={mode} aria-pressed={mode === view} onClick={() => {
            setView(mode); setZoom(1);
          }}>{mode}</button>)}
        </div> : <p>3D needs WebGL 2. Editing in 2D.</p>}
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
          <Scene key={reset} zoom={zoom} editor={editor} />
        </Suspense> : <FloorPlan zoom={zoom} editor={editor} />}
      </div>
      <div className="feedback" role="status">
        {editor.message && <p>{editor.message}</p>}
        {warning && <p className="warning">{warning}</p>}
      </div>
      <div className="selection">
        {Boolean(items.length) && <select aria-label="Select furniture in the room" value={selected?.uid ?? ""}
          onChange={event => editor.select(event.target.value || null)}>
          <option value="">In room ({items.length})</option>
          {items.map((entry, i) => <option key={entry.uid} value={entry.uid}>
            {i + 1}. {products[entry.item_id].name}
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
