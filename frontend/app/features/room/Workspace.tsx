import { Component, lazy, Suspense, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { aiUrl } from "../../services/ai";
import type { useArrange } from "../../state/useArrange";
import { useNavigation } from "./navigation";
import type { WallMode } from "./camera";
import type { Editor } from "../../state/useProject";
import type { Walls } from "../../state/useWalls";
import { allItems } from "../../services/projects";
import { Icon, IconButton } from "../../ui/Icon";
import { Painting } from "../../ui/Painting";
import { useTheme } from "../../ui/theme";
import { FloorPlan } from "./FloorPlan";
import { WallTools } from "./WallTools";
import { DecorTools } from "./DecorTools";
import { FloorTools } from "./FloorTools";
import { decorKinds } from "../../services/decor";
import type { Floor } from "../../services/floors";
import { ATTRIBUTION, LICENSE_URL, fetchModel, genericFor, useGenericModels } from "./generic";
import { defaultLight, type LightAngles } from "./windowLight";
import { useI18n } from "../../i18n";
import "./workspace.css";

const loadScene = () => import("./Scene");
const Scene = lazy(loadScene);
const promises3D = "WebGL2RenderingContext" in window;
// Most of the code is the 3D view: fetch it while the page around it is being built.
if (promises3D) void loadScene().catch(() => {});

/** A browser can promise WebGL 2 and still refuse it, for example with a blocked graphics driver. */
class Refusal extends Component<{ refused: () => void; children: ReactNode }, { refused: boolean }> {
  state = { refused: false };
  static getDerivedStateFromError() { return { refused: true }; }
  componentDidCatch() { this.props.refused(); }
  render() { return this.state.refused ? null : this.props.children; }
}

function LightControls({ angles, change }: { angles: LightAngles; change: (next: LightAngles) => void }) {
  const { t } = useI18n();
  return <div className="light-settings" role="group" aria-label={t("Window light")}>
      <div><strong>{t("Window light")}</strong><button onClick={() => change(defaultLight)}>{t("Reset")}</button></div>
      {(["direction", "elevation"] as const).map(key =>
        <label key={key}>
          {key === "direction" ? t("Direction") : t("Height")} <span aria-hidden="true">{angles[key]}°</span>
          <input type="range" min={key === "direction" ? -55 : 15} max={key === "direction" ? 55 : 80}
            value={angles[key]} aria-valuetext={t("{n} degrees", { n: angles[key] })}
            onChange={event => change({ ...angles, [key]: event.target.valueAsNumber })} />
        </label>)}
  </div>;
}

function useEditingKeys(editor: Editor, walls: Walls) {
  useEffect(() => {
    const { selected, decor } = editor;
    function handle(event: KeyboardEvent) {
      if (document.querySelector("dialog[open]") || event.altKey ||
          event.target instanceof HTMLTextAreaElement || event.target instanceof HTMLInputElement || event.target instanceof HTMLSelectElement) return;
      const key = event.key.toLowerCase(), step = event.shiftKey ? .25 : .05;
      if (event.ctrlKey || event.metaKey) {
        // The key's place on the keyboard, so that it works with a Russian layout too.
        const redo = event.code === "KeyY" || (event.code === "KeyZ" && event.shiftKey);
        if (event.code !== "KeyZ" && !redo) return;
        (redo ? editor.redo : editor.undo)?.();
        event.preventDefault();
        return;
      }
      if (walls.editing) {
        const moves: Record<string, [number, number]> = { arrowleft: [-step, 0], arrowright: [step, 0], arrowup: [0, -step], arrowdown: [0, step] };
        if (key in moves) walls.nudge(...moves[key]);
        else if (event.code === "KeyR") walls.turn();
        else if (key === "delete") walls.remove();
        else if (key === "escape") walls.selected ? walls.select(null) : walls.toggle(false);
        else return;
        event.preventDefault();
        return;
      }
      const piece = selected ?? decor;
      if (!piece) return;
      const move = (dx: number, dz: number) => selected ? editor.move(selected, piece.x + dx, piece.z + dz)
        : editor.moveDecor(decor!, piece.x + dx, piece.z + dz);
      switch (key) {
        case "arrowleft": move(-step, 0); break;
        case "arrowright": move(step, 0); break;
        case "arrowup": move(0, -step); break;
        case "arrowdown": move(0, step); break;
        case "r": editor.rotate(event.shiftKey ? -1 : 1); break;
        case "delete": editor.remove(); break;
        case "escape": editor.select(null); break;
        default: return;
      }
      event.preventDefault();
    }
    window.addEventListener("keydown", handle);
    return () => window.removeEventListener("keydown", handle);
  }, [editor, walls]);
}

export function Workspace({ editor, walls, setup, browse, arranging, expanded, expand }: {
  expanded: boolean; expand: () => void;
  editor: Editor; walls: Walls; setup?: () => void; browse?: () => void; arranging: ReturnType<typeof useArrange>;
}) {
  const { t, tn } = useI18n();
  const [supports3D, setSupports3D] = useState(promises3D);
  const [view, setView] = useState(supports3D ? "3D" : "2D");
  const [wallMode, setWallMode] = useState<WallMode>("cut");
  const [over, setOver] = useState(false);
  const [tray, setTray] = useState<"floor" | "decor" | "">("");
  const [trying, setTrying] = useState<Floor | null>(null);
  function open(next: typeof tray) {
    setTray(next);
    setTrying(null);
    if (next && walls.editing) walls.toggle(false);
  }
  useEffect(() => { if (walls.editing) open(""); }, [walls.editing]);
  const [isolate, setIsolate] = useState(false);
  const [labels, setLabels] = useState(true);
  const [options, setOptions] = useState(false);
  const optionsRef = useRef<HTMLDivElement>(null);
  const { light: angles, watercolor, detailed, ceiling = true, night: chosen } = editor.project.design!;
  const dark = useTheme() === "dark", night = chosen ?? dark;
  const { selected, project: { items, room, apartment } } = editor;
  const three = view === "3D";
  // Starting WebGL holds up the page, so the page is painted first.
  const [begun, setBegun] = useState(false);
  useEffect(() => {
    const frame = requestAnimationFrame(() => setTimeout(() => setBegun(true)));
    return () => cancelAnimationFrame(frame);
  }, []);
  const [drawn, setDrawn] = useState(false);
  const showScene = useCallback(() => setDrawn(true), []);
  useEffect(() => { if (!three) setDrawn(false); }, [three]);
  const nav = useNavigation(editor, three, isolate, walls);
  const { frame, camera, setCamera } = nav;
  const models = useGenericModels(detailed);
  useEffect(() => {
    // The view asks for these too, but only once it has started.
    if (three) for (const { item_id } of items) {
      const model = genericFor(editor.products[item_id], models.index, editor.project.style);
      if (model) void fetchModel(model);
    }
  }, [three, items.length, models.index]);
  useEditingKeys(editor, walls);
  useEffect(() => {
    if (!options) return;
    function outside(event: PointerEvent) {
      if (!optionsRef.current?.contains(event.target as Node)) setOptions(false);
    }
    function escape(e: KeyboardEvent) {
      if (e.key === "Escape") {
        e.stopPropagation();
        setOptions(false);
        optionsRef.current?.querySelector("button")?.focus();
      }
    }
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("keydown", escape);
    };
  }, [options]);
  useEffect(() => {
    if (!editor.message || editor.canUndoArrangement) return;
    const timer = setTimeout(() => editor.say(""), 4500);
    return () => clearTimeout(timer);
  }, [editor.message, editor.canUndoArrangement, editor.say]);
  const generic = selected ? genericFor(editor.products[selected.item_id], models.index, editor.project.style) : undefined;
  const credited = options && three && (!!room.decor?.length || allItems(editor.project).some(entry => genericFor(editor.products[entry.item_id], models.index)));
  const warning = editor.conflicts.size ? t("Marked pieces overlap each other or a wall, or block a door or window. Move them.")
    : editor.total > editor.project.budget ? t("The room is over budget.") : "";
  return (
    <section className="workspace" data-painted={three && watercolor} data-night={three && night} aria-label={t("Room editor")}>
      <div className="tools">
        {setup && <button className="tool-label glass" aria-label={t("Room settings")} title={t("Room settings")} onClick={setup}>
          <Icon name="plan" /><span>{t("Room settings")}</span>
        </button>}
        {supports3D && <div className="modes glass" data-view={view} role="group" aria-label={t("Room view")}>
          {["3D", "2D"].map(mode => <button key={mode} aria-pressed={mode === view} onClick={() => setView(mode)}>{mode}</button>)}
        </div>}
        <div ref={optionsRef} className="view-menu">
          <IconButton className="glass" icon="layers" label={t("View settings")} aria-expanded={options}
            onClick={() => setOptions(!options)} />
          {options && <div className="view-options glass" role="group" aria-label={t("View settings")}>
            <div className="panel-title"><h3>{t("View settings")}</h3>
              <IconButton icon="close" label={t("Close panel")} onClick={() => setOptions(false)} />
            </div>
            {three && <>
              <label>{t("Wall visibility")}
                <select value={wallMode} onChange={e => setWallMode(e.target.value as WallMode)}>
                  <option value="cut">{t("Cutaway")}</option><option value="low">{t("Low walls")}</option><option value="full">{t("Full walls")}</option>
                </select>
              </label>
              {models.available && <label>{t("Furniture models")}
                <select value={detailed ? "abo" : "simple"} onChange={e => editor.setDesign({ detailed: e.target.value === "abo" })}>
                  <option value="abo">ABO</option><option value="simple">{t("Simple")}</option>
                </select>
              </label>}
              <label>{t("Watercolor")}<input type="checkbox" checked={watercolor} onChange={() => editor.setDesign({ watercolor: !watercolor })} /></label>
              {night && <label>{t("Ceiling light")}<input type="checkbox" checked={ceiling} onChange={() => editor.setDesign({ ceiling: !ceiling })} /></label>}
              {!!room.windows?.length && <LightControls angles={angles} change={light => editor.setDesign({ light })} />}
            </>}
            {apartment && <>
              <label>{t("Room only")}<input type="checkbox" checked={isolate} onChange={() => setIsolate(!isolate)} /></label>
              {three && !isolate && <label>{t("Labels")}<input type="checkbox" checked={labels} onChange={() => setLabels(!labels)} /></label>}
            </>}
            <p>{three ? t("Drag to orbit. Shift-drag to pan.") : t("Drag the plan to pan.")} {t("Pinch or scroll to zoom. Use two fingers to pan.")}</p>
            {!supports3D && <p>{t("3D needs WebGL 2. Editing in 2D.")}</p>}
            {three && <p className="model-credit">
              {credited && <>
                {t("Pieces are drawn with generic models at their listed sizes. Decor is a sample at its own size.")}{" "}
                <a title={ATTRIBUTION} href={generic?.page ?? "https://amazon-berkeley-objects.s3.amazonaws.com/index.html"}
                  target="_blank" rel="noreferrer">ABO</a> © Amazon.com,{" "}
                <a href={LICENSE_URL} target="_blank" rel="noreferrer">CC BY 4.0</a>, {t("simplified and scaled")} · </>}
              <a href="/textures/credits.txt" target="_blank" rel="noreferrer">{t("Surfaces")}: Poly Haven, ambientCG · CC0</a>
            </p>}
          </div>}
        </div>
        <div className="history glass" role="group" aria-label={t("Undo and redo")}>
          <IconButton icon="undo" label={t("Undo (Ctrl+Z)")} disabled={!editor.undo} onClick={editor.undo} />
          <IconButton icon="redo" label={t("Redo (Ctrl+Shift+Z)")} disabled={!editor.redo} onClick={editor.redo} />
        </div>
        <button className="tool-label glass" aria-pressed={walls.editing} onClick={() => walls.toggle()} aria-label={t("Edit walls")} title={t("Edit walls")}>
          <Icon name="walls" size={19} /><span>{t("Walls")}</span>
        </button>
        <button className="tool-label glass" aria-pressed={tray === "floor"} onClick={() => open(tray === "floor" ? "" : "floor")} aria-label={t("Choose a floor")} title={t("Choose a floor")}>
          <Icon name="floor" size={20} /><span>{t("Floor")}</span>
        </button>
        {!!Object.keys(models.decor).length && <button className="tool-label glass" aria-pressed={tray === "decor"} onClick={() => open(tray === "decor" ? "" : "decor")}
          aria-label={t("Add decor")} title={t("Add decor")}>
          <Icon name="lamp" size={20} /><span>{t("Decor")}</span>
        </button>}
        {aiUrl && items.length > 0 && <button className="tool-label glass" onClick={() => arranging.arrange()} disabled={arranging.busy}
          aria-label={arranging.busy ? t("Arranging…") : t("Arrange")} title={t("Arrange all pieces automatically")}>
          <Icon name="arrange" size={18} /><span>{arranging.busy ? t("Arranging…") : t("Arrange")}</span>
        </button>}
        {browse && <button className="tool-label glass browse" onClick={browse} aria-label={t("Furniture")} title={t("Furniture")}>
          <Icon name="sofa" /><span>{t("Furniture")}</span>
        </button>}
      </div>
      <div className="stage">
        <div ref={nav.viewport} className="viewport" data-hand={nav.hand} data-over={walls.editing && over} {...nav.events}
          role="group" aria-label={t("{view} room, {w} by {l} metres", { view, w: room.width, l: room.length }) + ", " + tn(items.length, "{n} piece", "{n} pieces")}>
          {three ? <>
            <Refusal refused={() => { setSupports3D(false); setView("2D"); }}><Suspense fallback={null}>
              {begun && <Scene view={camera} mode={wallMode} isolate={isolate} labels={labels} frame={frame} pick={nav.pick} editor={editor} models={models.index} decor={models.decor}
                walls={walls} grab={nav.grab} onOver={setOver} trying={trying}
                detailed={detailed} onFail={models.fail} watercolor={watercolor} angles={angles} night={night} ceiling={ceiling} page={night || dark ? "dark" : "light"} onDrawn={showScene} />}
            </Suspense></Refusal>
            {!drawn && <Painting still label={t("Preparing 3D view…")} />}
          </> : <FloorPlan frame={frame} pick={nav.pick} grab={nav.grab} isolate={isolate} editor={editor} walls={walls} trying={trying} />}
        </div>
        <div className="feedback" role="status">
          {editor.storageError && <p className="warning">{editor.storageError}</p>}
          {(editor.message || editor.canUndoArrangement) && <p>{t(editor.message)}
            {editor.canUndoArrangement && <button className="undo" onClick={editor.undoArrangement}>{t("Undo")}</button>}</p>}
          {walls.editing && !editor.message && !warning && <p>{walls.inner ? t("Drag the wall to move it, or its ends to make it longer.")
            : walls.fixed ? t("Choose a wall, or add one. Outer walls follow the floor plan.") : t("Drag a wall to move it, or add one inside.")}</p>}
          {warning && <p className="warning">{warning}</p>}
        </div>
      </div>
      <div className="scene-footer">
        <div className="camera-controls glass" role="group" aria-label={t("Camera and walls")}>
          {three && <>
            <IconButton icon={night ? "sun" : "moon"} label={night ? t("Show the room by day") : t("Show the room at night")} onClick={() => editor.setDesign({ night: !night })} />
            <IconButton icon="rotate" className="reverse" label={t("Turn view left")} onClick={() =>
              setCamera(c => ({ ...c, azimuth: c.azimuth - Math.PI / 4 }))} />
            <IconButton icon="rotate" label={t("Turn view right")} onClick={() =>
              setCamera(c => ({ ...c, azimuth: c.azimuth + Math.PI / 4 }))} />
          </>}
          <IconButton icon="hand" label={t("Pan view")} aria-pressed={nav.hand} onClick={() => nav.setHand(!nav.hand)} />
          <IconButton icon="minus" label={t("Zoom out")} disabled={frame.zoom <= .45} onClick={() => nav.zoom(1 / 1.2)} />
          <IconButton icon="fit" label={t("Reset view")} onClick={() => { nav.reset(); setWallMode("cut"); setIsolate(false); setLabels(true); }} />
          <IconButton icon="plus" label={t("Zoom in")} disabled={frame.zoom >= 6} onClick={() => nav.zoom(1.2)} />
          <IconButton icon={expanded ? "shrink" : "expand"} label={expanded ? t("Show panels") : t("Expand room")} onClick={expand} />
        </div>
        {walls.editing && <WallTools editor={editor} walls={walls} />}
        {tray === "floor" && <FloorTools editor={editor} preview={setTrying} close={() => open("")} />}
        {tray === "decor" && <DecorTools editor={editor} decor={models.decor} close={() => open("")} />}
        {editor.decor && !walls.editing && <div className="selection glass">
          <p>{t(decorKinds[editor.decor.kind].label)}<small>{t("{w} × {d} × {h} cm", { w: Math.round(editor.decor.size[0] * 100), d: Math.round(editor.decor.size[2] * 100), h: Math.round(editor.decor.size[1] * 100) })} · {t("sample, not for sale")}</small></p>
          {!["picture", "mirror"].includes(editor.decor.kind) && <>
            <IconButton icon="rotate" className="reverse" label={t("Rotate left 90°")} onClick={() => editor.rotate(-1)} />
            <IconButton icon="rotate" label={t("Rotate 90° (R)")} onClick={() => editor.rotate()} />
          </>}
          <IconButton icon="remove" label={t("Remove (Delete)")} onClick={editor.remove} />
          <IconButton icon="close" label={t("Deselect")} onClick={() => editor.select(null)} />
        </div>}
        {items.length > 0 && !walls.editing && !tray && !editor.decor && <div className="selection glass">
          <select aria-label={t("Select furniture in the room")} value={selected?.uid ?? ""}
            onChange={event => { nav.setHand(false); editor.select(event.target.value || null); }}>
            <option value="">{t("In room ({n})", { n: items.length })}</option>
            {items.map((entry, i) => <option key={entry.uid} value={entry.uid}>
              {i + 1}. {t(editor.products[entry.item_id].name)}
            </option>)}
          </select>
          {selected && <>
            <IconButton icon="rotate" className="reverse" label={t("Rotate left 90°")} onClick={() => editor.rotate(-1)} />
            <IconButton icon="rotate" label={t("Rotate 90° (R)")} onClick={() => editor.rotate()} />
            <IconButton icon="remove" label={t("Remove furniture (Delete)")} onClick={editor.remove} />
            <IconButton icon="close" label={t("Deselect")} onClick={() => editor.select(null)} />
          </>}
        </div>}
      </div>
    </section>
  );
}
