import { useEffect, useRef, useState } from "react";
import { footprintSize } from "../../src/lib/geometry";
import { kzt } from "../../src/lib/format";
import { useI18n } from "../i18n";
import { localProjects, SaveError, type SavedProject } from "../services/projectStore";
import { catalogFor, type Project } from "../services/projects";
import { edgeSpan } from "../services/openings";
import type { Editor } from "../state/useProject";
import { Icon, IconButton } from "../ui/Icon";
import "./projects.css";

type Action = { kind: "new" | "save" | "recover" } |
  { kind: "rename" | "duplicate" | "delete"; file: SavedProject };

function PlanPreview({ project }: { project: Project }) {
  const { apartment, room, items } = project;
  const products = catalogFor(project);
  const { width, length } = apartment?.plan ?? room;
  const rooms = apartment ? apartment.plan.rooms.map(r => ({
    ...r, items: (r.id === apartment.focus ? items : apartment.visited[r.id]?.items) ?? [],
  })) : [{ ...room, x: 0, z: 0, id: "room", items }];
  return <svg className="plan-thumbnail" viewBox={`0 0 ${width} ${length}`} aria-hidden="true">
    {rooms.map(r => <g key={r.id} transform={`translate(${r.x} ${r.z})`}>
      <rect width={r.width} height={r.length} fill="var(--sheet)" stroke="currentColor" strokeWidth="1.8" vectorEffect="non-scaling-stroke" />
      {r.items.map(item => {
        const [w, d] = footprintSize(products[item.item_id], item.rotation);
        return <rect key={item.uid} x={item.x - w / 2} y={item.z - d / 2} width={w} height={d} rx=".06" fill="var(--accent-soft)" />;
      })}
    </g>)}
    {!apartment && [...room.doors, ...(room.windows ?? [])].map((o, i) => {
      const [x1, y1, x2, y2] = edgeSpan(room, o);
      return <line key={i} {...{ x1, y1, x2, y2 }} stroke={i < room.doors.length ? "var(--sheet)" : "#7badc9"}
        vectorEffect="non-scaling-stroke" strokeWidth="3" />;
    })}
  </svg>;
}

export function ProjectControls({ editor, switchTo, initiallyOpen }: {
  editor: Editor; switchTo: (file: SavedProject | null) => void; initiallyOpen: boolean;
}) {
  const { t, tn, locale } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const [book, setBook] = useState<{ entries: SavedProject[]; damaged: number }>({ entries: [], damaged: 0 });
  const [visible, setVisible] = useState(false);
  const [action, setAction] = useState<Action | null>(null);
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const display = (file?: SavedProject | null) => file?.name || t("Untitled project");
  const active = editor.entry;
  const heading = !action ? t("My projects") : action.kind === "new" ? t("New project") :
    action.kind === "rename" ? t("Rename project") : action.kind === "duplicate" ? t("Duplicate project") :
    action.kind === "delete" ? t("Delete project") : action.kind === "recover" ? t("Save a copy") : t("Save project");

  function attempt(run: () => void) {
    setError("");
    try { run(); } catch (e) {
      setError(e instanceof SaveError ? e.message :
        t("Couldn’t update projects. Check browser storage and reopen the list."));
    }
  }
  function show(next: Action | null = null) {
    setError("");
    setAction(next);
    setVisible(true);
    setName(next && "file" in next ? (next.kind === "duplicate" ? t("{name} copy", { name: display(next.file) }) : display(next.file))
      : next?.kind === "save" ? active?.name ?? "" : "");
    if (!next) attempt(() => {
      editor.persist();
      setBook(localProjects().list());
    });
  }
  useEffect(() => {
    if (initiallyOpen) {
      show();
      history.replaceState(null, "", location.pathname);
    }
  }, []);
  useEffect(() => {
    if (visible && !dialog.current?.open) dialog.current?.showModal();
    if (action) dialog.current?.querySelector("input")?.select();
    else if (dialog.current?.open) dialog.current.querySelector("button")?.focus();
  }, [action, visible]);

  function apply() {
    if (!action || (action.kind !== "delete" && !name.trim())) return;
    attempt(() => {
      const store = localProjects();
      switch (action.kind) {
        case "save":
          editor.persist(name);
          dialog.current?.close();
          editor.say(t("Project saved in this browser."));
          return;
        case "recover": return switchTo(store.save(editor.project, name));
        case "new": return switchTo(store.create(name));
        case "duplicate": store.duplicate(action.file, name); break;
        case "rename": {
          const updated = store.rename(action.file, name);
          if (active?.id === updated.id) {
            if (active.updated !== action.file.updated) return switchTo(store.open(updated));
            editor.renamed(updated);
          }
          break;
        }
        case "delete":
          store.remove(action.file);
          if (active?.id === action.file.id) return switchTo(null);
      }
      show();
    });
  }
  function save() {
    if (editor.storageError) return show({ kind: "recover" });
    if (!active?.name) return show({ kind: "save" });
    try {
      editor.persist(active.name);
      editor.say(t("Project saved in this browser."));
    } catch { show({ kind: "recover" }); }
  }
  const saved = active?.name && editor.isSaved;
  return <>
    <h1><button className="file-picker" onClick={() => show()} aria-label={t("My projects")} title={t("My projects")}>
      <Icon name="folder" size={23} /><span>{display(active)}</span><Icon name="down" size={15} />
    </button></h1>
    <button className="primary save-project" onClick={save} aria-label={saved ? t("Saved") : t("Save project")} title={saved ? t("Saved") : t("Save project")}>
      <Icon name={saved ? "check" : "save"} size={18} />
    </button>
    {visible && <dialog className="project-library" ref={dialog} onClose={() => setVisible(false)} aria-labelledby="projects-heading"
      onClick={e => { if (e.target === e.currentTarget) dialog.current?.close(); }}>
      <div className="project-content">
        <div className="panel-title">
          <h2 id="projects-heading">{heading}</h2>
          <IconButton icon="close" label={t("Close panel")} onClick={() => dialog.current?.close()} />
        </div>
        {error && <p role="alert" className="warning">{error}</p>}
        {action ? <form onSubmit={e => { e.preventDefault(); apply(); }}>
          {action.kind === "delete" ? <p>{t("Delete “{name}” from this browser? This can’t be undone.", { name: display(action.file) })}</p> :
            <label>{t("Project name")}<input required maxLength={80} placeholder={t("Untitled project")} value={name}
              onChange={e => setName(e.target.value)} /></label>}
          <div className="file-actions">
            <button type="button" className="back" onClick={() => action.kind === "save" || action.kind === "recover" ? dialog.current?.close() : show()}>{t("Cancel")}</button>
            <button className="primary" data-danger={action.kind === "delete"} disabled={action.kind !== "delete" && !name.trim()}>{heading}</button>
          </div>
        </form> : <>
          <div className="library-actions">
            <p className="note">{t("Saved automatically in this browser.")}</p>
            <button className="primary" disabled={!!error} onClick={() => show({ kind: "new" })}><Icon name="plus" size={18} />{t("New project")}</button>
          </div>
          {!!book.damaged && <p className="warning">{t("Some projects couldn’t be read. Their data is unchanged.")}</p>}
          {!error && !book.entries.length && <p className="empty-projects">{t("No saved projects yet.")}</p>}
          <div className="file-list">
            {!error && book.entries.map(file => {
              const { apartment, room, budget } = file.project;
              const current = active?.id === file.id && active.updated === file.updated;
              return <article key={file.id} aria-current={current} aria-label={display(file)}>
                <button className="open-project" onClick={() => attempt(() => {
                  if (!current) switchTo(localProjects().open(file));
                  else dialog.current?.close();
                })}>
                  <PlanPreview project={file.project} />
                  <span className="file-info">
                    <strong>{display(file)}</strong>
                    <span>{apartment ? tn(apartment.plan.rooms.length, "{n} room", "{n} rooms") :
                      t("{w} × {l} m", { w: room.width, l: room.length })} · {kzt(budget)}</span>
                    <small>{current ? t("Current project") : file.updated ? new Date(file.updated).toLocaleString(locale,
                      { dateStyle: "medium", timeStyle: "short" }) : t("Saved in this browser")}</small>
                  </span>
                </button>
                <div className="file-actions">
                  <IconButton icon="write" label={t("Rename project")} onClick={() => show({ kind: "rename", file })} />
                  <IconButton icon="copy" label={t("Duplicate project")} onClick={() => show({ kind: "duplicate", file })} />
                  <IconButton icon="remove" label={t("Delete project")} onClick={() => show({ kind: "delete", file })} />
                </div>
              </article>;
            })}
          </div>
        </>}
      </div>
    </dialog>}
  </>;
}
