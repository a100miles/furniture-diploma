import { useState } from "react";
import { STYLES, type Style } from "../../src/lib/types";
import { kzt, label } from "../../src/lib/format";
import { focusable } from "../services/apartment";
import { categories, type Category } from "../services/catalog";
import { validBudget, validDimension } from "../services/projects";
import type { Editor } from "../state/useProject";
import { Icon } from "../ui/Icon";
import { Openings } from "./Openings";

type NumberFieldProps = {
  name: string;
  value: number;
  onCommit: (value: number) => void;
  money?: boolean;
  disabled?: boolean;
};

function NumberField({ name, value, onCommit, money = false, disabled = false }: NumberFieldProps) {
  const [draft, setDraft] = useState<string | null>(null);
  const [error, setError] = useState(false);
  function commit() {
    if (draft === null) return;
    const n = Number(draft.replace(",", "."));
    const valid = money ? validBudget(n) : validDimension(n);
    if (valid && n !== value) onCommit(n);
    setError(!valid);
    setDraft(null);
  }
  return (
    <label className="numeric">
      {name}
      <span className="field">
        <input inputMode={money ? "numeric" : "decimal"} aria-label={name} disabled={disabled}
          value={draft ?? (money ? value.toLocaleString("ru-RU") : value)}
          onFocus={event => event.target.select()}
          onChange={event => { setDraft(event.target.value.replace(/\s/g, "")); setError(false); }}
          onBlur={commit}
          onKeyDown={event => {
            if (event.key === "Enter") event.currentTarget.blur();
            if (event.key === "Escape") { setDraft(null); setError(false); }
          }} />
        {money ? "₸" : "m"}
      </span>
      {error && <span role="alert">{money ? "Use a positive whole number." : "Use 1–50 m."}</span>}
    </label>
  );
}

export function Settings({ editor, category, filter, analyze }: {
  editor: Editor; category: Category | ""; filter: (category: Category | "") => void; analyze: () => void;
}) {
  const { room, style, budget, apartment } = editor.project;
  const left = budget - editor.total;
  return (
    <div className="settings">
      {apartment && <section className="apartment-rooms">
        <h2>Apartment</h2>
        <p>{apartment.plan.width} × {apartment.plan.length} m · {apartment.plan.rooms.length} rooms</p>
        <label>Room to furnish
          <select value={apartment.focus} onChange={e => editor.focusRoom(e.target.value)}>
            {apartment.plan.rooms.map(r => <option key={r.id} value={r.id} disabled={!focusable(r)}>
              {r.name} · {r.width} × {r.length} m{apartment.visited[r.id]?.items.length
                ? ` · ${apartment.visited[r.id].items.length} piece${apartment.visited[r.id].items.length === 1 ? "" : "s"}`
                : ""}</option>)}
          </select>
        </label>
      </section>}
      <section>
        <h2>Room dimensions</h2>
        <div className="dimensions">
          {(["width", "length", "height"] as const).map(key =>
            <NumberField key={key} name={label(key)} value={room[key]} disabled={!!apartment && key !== "height"}
              onCommit={n => editor.resize({ ...room, [key]: n })} />)}
        </div>
        {apartment && <p className="dimension-note">Width and length follow the walls of the floor plan.</p>}
        {editor.resizeError && <p className="dimension-error" role="alert">{editor.resizeError}</p>}
        <button className="analyze-plan" onClick={analyze}><Icon name="plan" size={18} />Floor plan analyzer</button>
      </section>
      <Openings editor={editor} />
      <section>
        <h2>Furniture</h2>
        <div className="categories" role="group" aria-label="Furniture categories">
          {(["", ...categories] as const).map(c =>
            <button key={c} aria-pressed={category === c} onClick={() => filter(c)}>
              {c || "All furniture"}
              {category === c && <Icon name="check" size={17} />}
            </button>)}
        </div>
      </section>
      <section className="preferences">
        <h2>Preferences</h2>
        <label>Style
          <select value={style} onChange={e => editor.setStyle(e.target.value as Style | "")}>
            <option value="">All styles</option>
            {STYLES.map(s => <option key={s} value={s}>{label(s)}</option>)}
          </select>
        </label>
        <NumberField name="Budget" money value={budget} onCommit={editor.setBudget} />
        <div className="budget" data-over={left < 0}>
          <progress value={Math.min(editor.total, budget)} max={budget} aria-label="Budget spent" />
          <p>{kzt(editor.total)} spent</p><p>{kzt(Math.abs(left))} {left < 0 ? "over" : "left"}</p>
        </div>
      </section>
    </div>
  );
}
