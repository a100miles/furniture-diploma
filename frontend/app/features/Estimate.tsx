import { useEffect, useRef, useState } from "react";
import { kzt } from "../../src/lib/format";
import { defaultRates, estimate, sources, validRates, type Rates } from "../services/estimate";
import { stores } from "../services/listing";
import type { Editor } from "../state/useProject";
import { Icon, IconButton } from "../ui/Icon";
import { useI18n } from "../i18n";
import "./estimate.css";

export function Estimate({ editor }: { editor: Editor }) {
  const { t, locale } = useI18n();
  const dialog = useRef<HTMLDialogElement>(null);
  const [all, setAll] = useState(false);
  const [draft, setDraft] = useState<Rates>(defaultRates);
  const [open, setOpen] = useState(false);
  function close() { dialog.current?.close(); }
  function show() {
    setDraft(editor.project.rates ?? defaultRates);
    setAll(Boolean(editor.project.apartment));
    setOpen(true);
  }
  useEffect(() => {
    if (open) dialog.current?.showModal();
  }, [open]);
  const button = <button className="estimate-open" onClick={show} title={t("Renovation estimate")} aria-label={t("Renovation estimate")}>
    <Icon name="quote" size={22} />
  </button>;
  if (!open) return <>{button}</>;
  const valid = validRates(draft);
  const amount = estimate(editor.project, editor.products, all, valid ? draft : defaultRates);
  const money = (n: number) => valid ? kzt(n) : "—";
  const area = (n: number) => n.toLocaleString(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  const section = (name: string, rows: typeof amount.labour, total: number) => (
    <section>
      <h3>{name}<span>{money(total)}</span></h3>
      {rows.map(row => <div className="estimate-line" key={row.key}>
        <div>{t(row.title, row.vars)}<small>{row.qty.toLocaleString(locale)} {t(row.unit)} ·{" "}
          <a href={sources[row.source].url} target="_blank" rel="noreferrer">{sources[row.source].name}&nbsp;<Icon name="external" size={13} /></a>
          {draft[row.key] !== defaultRates[row.key] && " · " + t("edited")}</small></div>
        <label><input aria-label={t("{line}: rate in tenge", { line: t(row.title, row.vars) })} value={Number.isNaN(draft[row.key]) ? "" : draft[row.key]}
          type="number" step="1" min="0" max="10000000" inputMode="numeric"
          onChange={e => setDraft({ ...draft, [row.key]: e.target.valueAsNumber })} /> ₸</label>
        <span>{money(row.cost)}</span>
      </div>)}
    </section>
  );
  return <>
    {button}
    <dialog ref={dialog} className="estimate" aria-labelledby="estimate-title" onClose={() => setOpen(false)}>
      <div className="panel-title">
        <h2 id="estimate-title">{t("Renovation estimate")}</h2>
        <IconButton icon="close" label={t("Close estimate")} onClick={close} />
      </div>
      {editor.project.apartment && <div className="estimate-scope modes">
        <button aria-pressed={!all} onClick={() => setAll(false)}>{t("Current room")}</button>
        <button aria-pressed={all} onClick={() => setAll(true)}>{t("All rooms")}</button>
      </div>}
      <div className="estimate-summary">
        <span>{t("Estimated finishes · Astana")}</span>
        <strong>{money(amount.renovation)}</strong>
        <span>{t("{floor} m² of floor · {walls} m² of walls", { floor: area(amount.floor), walls: area(amount.walls) })}</span>
      </div>
      <p className="note">{t("Edit unit prices in tenge. A zero rate excludes the cost of that line.")}</p>
      {section(t("Labour"), amount.labour, amount.labourTotal)}
      {section(t("Materials"), amount.materials, amount.materialsTotal)}
      <details className="estimate-items">
        <summary>{t("Furniture")} <span>{kzt(amount.furnishing)}</span></summary>
        {amount.furniture.length === 0 && <p className="note">{t("No pieces placed in this area.")}</p>}
        {amount.furniture.map(({ product, quantity, cost }) => <div key={product.id}>
          <span>{quantity} × {product.name}<small>{product.listing
            ? <a href={product.listing.url} target="_blank" rel="noreferrer">
              {stores[product.listing.source]} · {product.listing.collected_at.slice(0, 10)}&nbsp;<Icon name="external" size={13} /></a>
            : t("Demo price")}</small></span>
          <span>{kzt(cost)}</span>
        </div>)}
      </details>
      <h3 className="estimate-total">{t("Including furniture")} <span>{money(amount.total)}</span></h3>
      <p className="note">{t("Based on prices viewed 22 Dec 2026. Labour starts at the listed rates for prepared surfaces. Confirm prices and measurements with a contractor.")}</p>
      {amount.floor - amount.dryFloor > .01 && <p className="note">{t("{area} m² of tile, stone or carpet is not priced: we have no checked price for it yet.", { area: area(amount.floor - amount.dryFloor) })}</p>}
      {editor.project.room.walls?.length ? <p className="note">{t("Interior walls are painted on both sides here. Building them is not included.")}</p> : null}
      <details className="assumptions">
        <summary>{t("How quantities are calculated")}</summary>
        <p>{t("Wall area excludes doors, windows and open edges. Paint covers walls and ceilings in two coats at 140 g/m² per coat. Laminate includes 10% extra, rounded to full 2.131 m² packs.")}</p>
        <p>{t("Laminate is counted for wood floors only. Rooms labelled as bathrooms, toilets or laundry skip skirting. Imported plans use detected room rectangles and may miss alcoves. Preparation, wet-area finishes, skirting materials, underlay, delivery, plumbing and electrical work are excluded.")}</p>
      </details>
      {!valid && <p className="warning" role="alert">{t("Enter whole rates from 0 to 10 000 000 ₸.")}</p>}
      <div className="estimate-footer">
        <button className="back" onClick={() => setDraft(defaultRates)}>{t("Reset prices")}</button>
        <button className="primary" disabled={!valid} onClick={() => { editor.setRates(draft); close(); }}>
          {t("Apply prices")}
        </button>
      </div>
    </dialog>
  </>;
}
