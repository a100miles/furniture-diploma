import { lazy, Suspense, useEffect, useRef, useState, type ReactNode } from "react";
import { aiUrl } from "../../services/ai";
import type { useArrange } from "../../state/useArrange";
import { homeView, type WallMode } from "./camera";
import type { Editor } from "../../state/useProject";
import { allItems } from "../../services/projects";
import { Icon, IconButton } from "../../ui/Icon";
import { FloorPlan } from "./FloorPlan";
import { ATTRIBUTION, LICENSE_URL, genericFor, useGenericModels } from "./generic";
import { defaultLight, type LightAngles } from "./windowLight";
import { useI18n } from "../../i18n";
import "./workspace.css";

const Scene = lazy(() => import("./Scene"));
const supports3D = Boolean(document.createElement("canvas").getContext("webgl2"));
const watercolorKey = "aula.watercolor";

function LightControls({ angles, change }: { angles: LightAngles; change: (next: LightAngles) => void }) {
  const { t } = useI18n();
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
    <IconButton icon="sun" label={t("Window light")} aria-expanded={open} onClick={() => setOpen(!open)} />
    {open && <div className="light-settings" role="group" aria-label={t("Window light")}>
      <div><strong>{t("Window light")}</strong><button onClick={() => change(defaultLight)}>{t("Reset")}</button></div>
      {(["direction", "elevation"] as const).map(key =>
        <label key={key}>
          {key === "direction" ? t("Direction") : t("Height")} <span aria-hidden="true">{angles[key]}°</span>
          <input type="range" min={key === "direction" ? -55 : 15} max={key === "direction" ? 55 : 80}
            value={angles[key]} aria-valuetext={t("{n} degrees", { n: angles[key] })}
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
          event.target instanceof HTMLTextAreaElement || event.target instanceof HTMLInputElement || event.target instanceof HTMLSelectElement) return;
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

export function Workspace({ editor, showPanel, arranging }: { editor: Editor; showPanel: ReactNode; arranging: ReturnType<typeof useArrange> }) {
  const { t, tn } = useI18n();
  const [view, setView] = useState(supports3D ? "3D" : "2D");
  const [zoom, setZoom] = useState(1);
  const [camera, setCamera] = useState(homeView);
  const [walls, setWalls] = useState<WallMode>("cut");
  const [isolate, setIsolate] = useState(false);
  const [labels, setLabels] = useState(true);
  function resetView() {
    setCamera(homeView);
    setZoom(1);
    setWalls("cut");
    setIsolate(false);
    setLabels(true);
  }
  const [angles, setAngles] = useState(defaultLight);
  const [watercolor, setWatercolor] = useState(() => {
    try { return localStorage.getItem(watercolorKey) === "on"; } catch { return false; }
  });
  function toggleWatercolor() {
    setWatercolor(!watercolor);
    try { localStorage.setItem(watercolorKey, watercolor ? "off" : "on"); } catch { /* private mode */ }
  }
  const { selected, project: { items, room } } = editor;
  const models = useGenericModels();
  useEditingKeys(editor);
  const shown = view === "3D" ? models.index : {};
  const generic = selected ? genericFor(editor.products[selected.item_id], shown, editor.project.style) : undefined;
  const credited = view === "3D" && allItems(editor.project).some(entry => genericFor(editor.products[entry.item_id], shown));
  const warning = editor.conflicts.size ? t("Marked pieces overlap or block a door or window. Move them.")
    : editor.total > editor.project.budget ? t("The room is over budget.") : "";
  return (
    <section className="workspace" aria-label={t("Room editor")}>
      <div className="tools">
        {supports3D ? <div className="modes" role="group" aria-label={t("Room view")}>
          {["3D", "2D"].map(mode => <button key={mode} aria-pressed={mode === view} onClick={() => {
            setView(mode); setZoom(1);
          }}>{mode}</button>)}
        </div> : <p>{t("3D needs WebGL 2. Editing in 2D.")}</p>}
        {view === "3D" && models.available && <div className="modes" role="group" aria-label={t("Furniture models")}>
          {[["Simple", false], ["ABO", true]].map(([label, detailed]) => <button key={String(label)}
            aria-pressed={models.detailed === detailed} onClick={() => models.choose(detailed as boolean)}
            title={detailed ? t("Generic 3D models at each product's real size") : t("Simple shapes in the listed colour")}>
            {detailed ? label : t("Simple")}</button>)}
        </div>}
        {view === "3D" && <div className="scene-tools">
          <button className="paint-toggle" aria-pressed={watercolor} onClick={toggleWatercolor}
            title={t("Watercolor")} aria-label={t("Watercolor")}>
            <Icon name="brush" size={18} /> {t("Watercolor")}
          </button>
          {!!room.windows?.length && <LightControls angles={angles} change={setAngles} />}
        </div>}
        {aiUrl && items.length > 0 && <div className="arrange-tools">
          <button className="arrange" onClick={() => arranging.arrange()} disabled={arranging.busy}
            aria-label={arranging.busy ? t("Arranging…") : t("Arrange")} title={t("Arrange all pieces automatically")}>
            <Icon name="arrange" size={18} /><span>{arranging.busy ? t("Arranging…") : t("Arrange")}</span>
          </button>
        </div>}
        <div className="zoom">
          <IconButton icon="minus" label={t("Zoom out")} disabled={zoom <= .6}
            onClick={() => setZoom(n => Math.max(.6, n - .2))} />
          <IconButton icon="fit" label={t("Reset view")} onClick={resetView} />
          <IconButton icon="plus" label={t("Zoom in")} disabled={zoom >= 3}
            onClick={() => setZoom(n => Math.min(3, n + .2))} />
        </div>
        {showPanel}
      </div>
      <div className="stage">
        <div className="viewport" role="group" aria-label={t("{view} room, {w} by {l} metres", { view, w: room.width, l: room.length }) + ", " + tn(items.length, "{n} piece", "{n} pieces")}>
          {view === "3D" ? <Suspense fallback={<p className="loading" role="status">{t("Preparing 3D view…")}</p>}>
            <Scene view={camera} turn={setCamera} mode={walls} isolate={isolate} labels={labels} zoom={zoom} editor={editor} models={shown} onFail={models.fail}
              watercolor={watercolor} angles={angles} />
          </Suspense> : <FloorPlan zoom={zoom} editor={editor} />}
        </div>
        {view === "3D" && <div className="camera-controls" role="group" aria-label={t("Camera and walls")}>
          <IconButton icon="rotate" label={t("Turn view left")} onClick={() =>
            setCamera(c => ({ ...c, azimuth: c.azimuth - Math.PI / 4 }))} />
          <IconButton icon="rotate" label={t("Turn view right")} onClick={() =>
            setCamera(c => ({ ...c, azimuth: c.azimuth + Math.PI / 4 }))} />
          <select aria-label={t("Wall visibility")} value={walls} onChange={e => setWalls(e.target.value as WallMode)}>
            <option value="cut">{t("Cutaway")}</option><option value="low">{t("Low walls")}</option><option value="full">{t("Full walls")}</option>
          </select>
          {editor.project.apartment && <>
            <button aria-pressed={isolate} onClick={() => { setIsolate(!isolate); setZoom(1); }}>
              {isolate ? t("Show all rooms") : t("Room only")}
            </button>
            {!isolate && <button aria-pressed={labels} onClick={() => setLabels(!labels)}>{t("Labels")}</button>}
          </>}
        </div>}
        <div className="feedback" role="status">
          {(editor.message || editor.canUndoArrangement) && <p>{t(editor.message)}
            {editor.canUndoArrangement && <button className="undo" onClick={editor.undoArrangement}>{t("Undo")}</button>}</p>}
          {warning && <p className="warning">{warning}</p>}
        </div>
      </div>
      {view === "3D" && <p className="model-credit">
        {credited && <>
          {generic ? <span title={t("Model: {name}", { name: generic.name })}>
            <strong>{t("Generic model")}</strong> {t("at the listed size. The real product looks different.")}
          </span> : <span>{t("Some pieces use generic models at their listed sizes.")}</span>}{" "}
          <a title={ATTRIBUTION} href={generic?.page ?? "https://amazon-berkeley-objects.s3.amazonaws.com/index.html"}
            target="_blank" rel="noreferrer">ABO</a> © Amazon.com,{" "}
          <a href={LICENSE_URL} target="_blank" rel="noreferrer">CC BY 4.0</a>, {t("scaled")} · </>}
        <a href="/textures/credits.txt" target="_blank" rel="noreferrer">{t("Wood texture")} © Amazon · CC BY 4.0</a>
      </p>}
      <div className="selection">
        {Boolean(items.length) && <select aria-label={t("Select furniture in the room")} value={selected?.uid ?? ""}
          onChange={event => editor.select(event.target.value || null)}>
          <option value="">{t("In room ({n})", { n: items.length })}</option>
          {items.map((entry, i) => <option key={entry.uid} value={entry.uid}>
            {i + 1}. {t(editor.products[entry.item_id].name)}
          </option>)}
        </select>}
        {selected ? <>
          <span className="key-hint">{t("Drag or use arrow keys to move")}</span>
          <IconButton icon="rotate" label={t("Rotate 90° (R)")} onClick={editor.rotate} />
          <IconButton icon="remove" label={t("Remove furniture (Delete)")} onClick={editor.remove} />
        </> : <span>{items.length ? t("Select a piece to edit") : view === "3D" ?
          t("Drag to rotate and tilt") : t("Choose furniture to add to the plan")}</span>}
      </div>
    </section>
  );
}
