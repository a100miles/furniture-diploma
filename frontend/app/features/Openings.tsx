import { useState } from "react";
import type { Door, Wall } from "../../src/lib/types";
import { label } from "../../src/lib/format";
import { freeOpening, WALLS, type Window } from "../services/openings";
import type { Editor } from "../state/useProject";
import { Icon, IconButton } from "../ui/Icon";
import { useI18n } from "../i18n";

/** A metre value that is applied when the field loses focus. */
export function Metres({ name, owner, value, commit }: {
  name: string; owner: string; value: number; commit: (n: number) => void;
}) {
  const { t } = useI18n();
  const [draft, setDraft] = useState<string | null>(null);
  return (
    <label className="numeric">
      {name}
      <span className="field">
        <input inputMode="decimal" aria-label={`${owner}: ${name.toLowerCase()}`} value={draft ?? value}
          onFocus={event => event.target.select()}
          onChange={event => setDraft(event.target.value)}
          onBlur={() => {
            if (draft === null) return;
            const n = Number(draft.replace(",", "."));
            setDraft(null);
            if (draft.trim() && n !== value) commit(n);
          }}
          onKeyDown={event => {
            if (event.key === "Enter") event.currentTarget.blur();
            if (event.key === "Escape") setDraft(null);
          }} />
        {t("m")}
      </span>
    </label>
  );
}

type Opening = { kind: "door"; o: Door; index: number } | { kind: "window"; o: Window; index: number };

/** Doors and windows: which wall, where along it (centre, from the wall's start) and how big. */
export function Openings({ editor }: { editor: Editor }) {
  const { t } = useI18n();
  const { room } = editor.project;
  const windows = room.windows ?? [];
  const [error, setError] = useState("");
  const list: Opening[] = [...room.doors.map((o, index) => ({ kind: "door" as const, o, index })),
    ...windows.map((o, index) => ({ kind: "window" as const, o, index }))];

  function apply(doors: Door[], next: Window[]) {
    setError(t(editor.setOpenings(doors, next)));
  }
  function change(item: Opening, changes: Partial<Window>) {
    if (item.kind === "door") {
      apply(room.doors.map((d, i) => i === item.index ? { ...d, ...changes } as Door : d), windows);
    } else {
      apply(room.doors, windows.map((w, i) => i === item.index ? { ...w, ...changes } : w));
    }
  }
  function remove(item: Opening) {
    apply(item.kind === "door" ? room.doors.filter((_, i) => i !== item.index) : room.doors,
      item.kind === "window" ? windows.filter((_, i) => i !== item.index) : windows);
  }
  function add(kind: "door" | "window") {
    const o = freeOpening(room, kind);
    if (!o) return setError(kind === "door" ? t("There is no free wall space for another door.")
      : t("There is no free wall space for another window."));
    if (kind === "door") apply([...room.doors, o], windows);
    else apply(room.doors, [...windows, o as Window]);
  }

  const doorsFull = room.doors.length >= 4, windowsFull = windows.length >= 6;
  return (
    <section className="openings-editor">
      <h2>{t("Doors and windows")}</h2>
      {list.length === 0 && <p className="hint">{t("No doors or windows yet.")}</p>}
      <ul>
        {list.map(item => {
          const name = item.kind === "door" ? t("Door {n}", { n: item.index + 1 }) : t("Window {n}", { n: item.index + 1 });
          return <li key={`${item.kind}${item.index}`} aria-label={name}>
            <div className="opening-head">
              <strong>{name}</strong>
              <select value={item.o.wall} aria-label={t("{name}: wall", { name })}
                onChange={e => change(item, { wall: e.target.value as Wall })}>
                {WALLS.map(w => <option key={w} value={w}>{t(label(w))}</option>)}
              </select>
              <IconButton icon="remove" label={t("Remove {name}", { name: name.toLowerCase() })} onClick={() => remove(item)} />
            </div>
            <div className="opening-size">
              <Metres name={t("Centre")} owner={name} value={item.o.offset} commit={offset => change(item, { offset })} />
              <Metres name={t("Width")} owner={name} value={item.o.width} commit={width => change(item, { width })} />
              {item.kind === "window" && <>
                <Metres name={t("Sill")} owner={name} value={item.o.sill} commit={sill => change(item, { sill })} />
                <Metres name={t("Height")} owner={name} value={item.o.height} commit={height => change(item, { height })} />
              </>}
            </div>
          </li>;
        })}
      </ul>
      {error && <p className="dimension-error" role="alert">{error}</p>}
      <div className="opening-actions">
        <button onClick={() => add("door")} disabled={doorsFull}><Icon name="plus" size={17} /> {t("Door")}</button>
        <button onClick={() => add("window")} disabled={windowsFull}><Icon name="plus" size={17} /> {t("Window")}</button>
      </div>
      <details className="hint"><summary>{t("How to measure")}</summary><p>{t("Centre is the distance from the left wall, or from the back wall for side walls. Door swings stay clear, and only pieces lower than the sill can stand in front of a window.")}</p></details>
    </section>
  );
}
