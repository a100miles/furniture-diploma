import { useState } from "react";
import { STYLES, type Style } from "../../src/lib/types";
import { kzt, label } from "../../src/lib/format";
import { cm, focusable } from "../services/apartment";
import { categories, type Category } from "../services/catalog";
import { validBudget, validDimension } from "../services/projects";
import type { Editor } from "../state/useProject";
import { Icon, IconButton } from "../ui/Icon";
import { useI18n } from "../i18n";
import type { Walls } from "../state/useWalls";
import { InnerWalls } from "./InnerWalls";
import { Openings } from "./Openings";

type NumberFieldProps = {
  name: string;
  value: number;
  onCommit: (value: number) => void;
  money?: boolean;
  disabled?: boolean;
};

function NumberField({ name, value, onCommit, money = false, disabled = false }: NumberFieldProps) {
  const { t, locale } = useI18n();
  const [draft, setDraft] = useState<string | null>(null);
  const [error, setError] = useState(false);
  function commit() {
    if (draft === null) return;
    const n = Number(draft.replace(",", ".").replace(/[\s\u00a0\u202f]/g, ""));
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
          value={draft ?? (money ? value.toLocaleString(locale) : value)}
          onFocus={event => event.target.select()}
          onChange={event => { setDraft(event.target.value.replace(/\s/g, "")); setError(false); }}
          onBlur={commit}
          onKeyDown={event => {
            if (event.key === "Enter") event.currentTarget.blur();
            if (event.key === "Escape") { setDraft(null); setError(false); }
          }} />
        {money ? "₸" : t("m")}
      </span>
      {error && <span role="alert">{money ? t("Use a positive whole number.") : t("Use 1–50 m.")}</span>}
    </label>
  );
}

export function Settings({ editor, walls, category, filter, analyze, close }: {
  editor: Editor; walls: Walls; category: Category | ""; filter: (category: Category | "") => void; analyze: () => void; close?: () => void;
}) {
  const { t, tn } = useI18n();
  const { room, style, budget, apartment } = editor.project;
  const left = budget - editor.total;
  return (
    <div className="settings">
      {close && <IconButton className="settings-close" icon="panel" label={t("Hide room settings")} onClick={close} />}
      {apartment && <section className="apartment-rooms">
        <h2>{t("Apartment")}</h2>
        <p>{t("{w} × {l} m", { w: cm(apartment.plan.width), l: cm(apartment.plan.length) })} · {tn(apartment.plan.rooms.length, "{n} room", "{n} rooms")}</p>
        <label>{t("Room to furnish")}
          <select value={apartment.focus} onChange={e => editor.focusRoom(e.target.value)}>
            {apartment.plan.rooms.map(r => <option key={r.id} value={r.id} disabled={!focusable(r)}>
              {t(r.name)} · {t("{w} × {l} m", { w: cm(r.width), l: cm(r.length) })}{apartment.visited[r.id]?.items.length
                ? " · " + tn(apartment.visited[r.id].items.length, "{n} piece", "{n} pieces")
                : ""}</option>)}
          </select>
        </label>
      </section>}
      <section>
        <h2>{t("Room dimensions")}</h2>
        <div className="dimensions">
          {(["width", "length", "height"] as const).map(key =>
            <NumberField key={key} name={t(label(key))} value={cm(room[key])} disabled={!!apartment && key !== "height"}
              onCommit={n => editor.resize({ ...room, [key]: n })} />)}
        </div>
        {apartment && <p className="dimension-note">{t("Width and length follow the walls of the floor plan.")}</p>}
        {editor.resizeError && <p className="dimension-error" role="alert">{t(editor.resizeError)}</p>}
        <button className="analyze-plan" onClick={analyze}><Icon name="plan" size={18} />{t("Floor plan analyzer")}</button>
      </section>
      <section className="preferences">
        <h2>{t("Preferences")}</h2>
        <label>{t("Style")}
          <select value={style} onChange={e => editor.setStyle(e.target.value as Style | "")}>
            <option value="">{t("All styles")}</option>
            {STYLES.map(s => <option key={s} value={s}>{t(label(s))}</option>)}
          </select>
        </label>
        <NumberField name={t("Budget")} money value={budget} onCommit={editor.setBudget} />
        <div className="budget" data-over={left < 0}>
          <progress value={Math.min(editor.total, budget)} max={budget} aria-label={t("Budget spent")} />
          <p>{t("{sum} spent", { sum: kzt(editor.total) })}</p><p>{left < 0 ? t("{sum} over", { sum: kzt(-left) }) : t("{sum} left", { sum: kzt(left) })}</p>
        </div>
      </section>
      <Openings editor={editor} />
      <InnerWalls editor={editor} walls={walls} />
      <section>
        <h2>{t("Furniture")}</h2>
        <div className="categories" role="group" aria-label={t("Furniture categories")}>
          {(["", ...categories] as const).map(c =>
            <button key={c} aria-pressed={category === c} onClick={() => filter(c)}>
              {c ? t(label(c)) : t("All furniture")}
              {category === c && <Icon name="check" size={17} />}
            </button>)}
        </div>
      </section>
    </div>
  );
}
