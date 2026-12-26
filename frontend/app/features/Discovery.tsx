import { useEffect, useRef, useState } from "react";
import { kzt, label } from "../../src/lib/format";
import { Icon, IconButton } from "../ui/Icon";
import type { Product } from "../services/catalog";
import type { DiscoveryState, Mode } from "../state/useDiscovery";
import { stores, type Store } from "../services/listing";
import type { useArrange } from "../state/useArrange";
import { tr, useI18n } from "../i18n";

type SearchProps = {
  request: (query: string, refine?: boolean) => void;
  query: string;
  compact: boolean;
  ai: DiscoveryState;
  count: number;
  arranging: ReturnType<typeof useArrange>;
};

export function Search({ request, query, compact, ai, count, arranging }: SearchProps) {
  const { t, tn } = useI18n();
  const [task, setTask] = useState<"search" | "arrange">("search");
  const [input, setInput] = useState(query);
  const [instructions, setInstructions] = useState("");
  const [refine, setRefine] = useState(false);
  const field = useRef<HTMLTextAreaElement>(null);
  const arrangingNow = task === "arrange";
  const needsPieces = arrangingNow && !count;
  const mode = ai.mode;
  const busy = arrangingNow && count ? arranging.busy : mode === "ai" && ai.loading;
  const value = arrangingNow ? instructions : input;
  const sources = ai.indexed;
  const followUp = ai.results?.status === "clarify" || refine;
  const placeholder = arrangingNow
    ? needsPieces ? t("A sofa by the left wall and a table in front") : t("Put the desk by the window and keep the centre clear")
    : mode === "ai" ? followUp ? t("Reply to the assistant…") : t("A beige sofa and a table under 300 000 ₸")
    : mode === "demo" ? t("Find a modern sofa…") : compact ? t("Find furniture…") : t("Search by name, colour or furniture type");
  const action = arrangingNow ? needsPieces ? t("Suggest furniture and layout") : t("Arrange furniture") : t("Find furniture");

  useEffect(() => {
    setInput(ai.results?.status === "clarify" ? "" : query);
    setRefine(false);
  }, [mode, query, ai.results]);

  useEffect(() => {
    if (needsPieces && mode !== "ai") ai.choose("ai");
  }, [needsPieces, mode]);

  function choose(next: typeof task) {
    setTask(next);
    field.current?.focus();
  }

  function submit() {
    const text = value.trim();
    if (busy || (!text && (needsPieces || (!arrangingNow && mode === "ai")))) return;
    if (arrangingNow && count) {
      arranging.arrange(text);
      return;
    }
    if (needsPieces) setTask("search");
    request(text, !arrangingNow && refine);
  }

  return <div className="discovery">
    {ai.configured && <div className="assistant-actions">
      <div className="assistant-tabs" role="group" aria-label={t("Assistant task")}>
        <button aria-pressed={!arrangingNow} onClick={() => choose("search")}><Icon name="search" size={16} />{t("Find furniture")}</button>
        <button aria-pressed={arrangingNow} onClick={() => choose("arrange")}><Icon name="arrange" size={16} />{t("Arrange room")}</button>
      </div>
      {(!arrangingNow || needsPieces) && <div className="search-options">
        {!arrangingNow && <select aria-label={t("Search method")} value={mode} onChange={e => ai.choose(e.target.value as Mode)}>
          <option value="catalog">{t("Catalogue")}</option><option value="ai">{t("AI search")}</option><option value="demo">{t("Demo")}</option>
        </select>}
        {mode !== "demo" && sources.length > 0 && <select aria-label={t("Furniture store")} value={ai.source}
          onChange={e => ai.setStore(e.target.value as Store)}>
          {sources.map(k => <option key={k} value={k}>{stores[k]}</option>)}
        </select>}
      </div>}
    </div>}
    <form role="search" onSubmit={e => { e.preventDefault(); submit(); }}>
      <textarea ref={field} rows={1} enterKeyHint="send" onKeyDown={e => {
        if (e.key !== "Enter" || e.shiftKey || e.nativeEvent.isComposing) return;
        e.preventDefault();
        e.currentTarget.form?.requestSubmit();
      }} aria-label={arrangingNow ? t("Arrangement preferences") : t("Find furniture")}
        maxLength={!arrangingNow && mode === "catalog" ? 500 : 1000} value={value}
        onChange={e => (arrangingNow ? setInstructions : setInput)(e.target.value)} placeholder={placeholder} />
      <button className="primary" aria-label={action} title={action} type="submit"
        disabled={busy || (!value.trim() && (needsPieces || (!arrangingNow && mode === "ai")))}>
        {busy ? <span className="spinner" /> : <Icon name="up" />}
      </button>
    </form>
    {arrangingNow ? <p>{needsPieces ? t("Review suggestions before adding them to this empty room.")
      : arranging.busy ? <>{t("Checking clearances…")} <button className="back" onClick={arranging.cancel}>{t("Cancel")}</button></>
      : <>{tn(count, "Moving {n} piece", "Moving {n} pieces")} ·{" "}
        <button className="back" onClick={() => arranging.arrange()}>{t("Arrange automatically")}</button></>}</p>
      : mode === "demo" ? <p>{t("Sample products and prices")}</p>
      : mode === "ai" && ai.results && <p>{followUp ? t("Using your previous request") :
        <button className="back" onClick={() => { setInput(""); setRefine(true); field.current?.focus(); }}>{t("Refine this search")}</button>}</p>}
  </div>;
}

type PanelProps = {
  results: Product[];
  query: string;
  clear: () => void;
  add: (item: Product) => void;
  close?: () => void;
};

function Preview({ item }: { item: Product }) {
  return <img className="preview" src={`/furniture/${item.id}.webp`} width="160" height="120" alt="" />;
}

function measurements(item: Product) {
  return [item.width, item.depth, item.height].map(n => Math.round(n * 100)).join(" × ") + " " + tr("cm");
}

export function Discovery({ results, query, clear, add, close }: PanelProps) {
  const { t, tn } = useI18n();
  const [active, setActive] = useState<Product | null>(null);
  if (active && results.includes(active)) {
    return (
      <div className="details">
        <div className="panel-title">
          <button onClick={() => setActive(null)} className="back"><Icon name="back" size={18} /> {t("All results")}</button>
          {close && <IconButton icon="panel" label={t("Collapse recommendations")} onClick={close} />}
        </div>
        <Preview item={active} />
        <h2>{t(active.name)}</h2>
        <p>{kzt(active.price)}</p>
        <dl>
          <dt>{t("Width × depth × height")}</dt><dd>{measurements(active)}</dd>
          <dt>{t("Finish")}</dt><dd>{t(active.finish)}</dd>
          <dt>{t("Style")}</dt><dd>{active.styles.map(s => t(label(s))).join(", ")}</dd>
        </dl>
        <button className="primary" onClick={() => add(active)}><Icon name="plus" size={18} /> {t("Add to room")}</button>
        <p className="note">{t("Sample product and price. The 3D model illustrates the size and style.")}</p>
      </div>
    );
  }
  return (
    <div className="results">
      <div className="results-head">
        {close && <div className="panel-title">
          <h2>{t("Recommendations")}</h2>
          <IconButton icon="panel" label={t("Collapse recommendations")} onClick={close} />
        </div>}
        <p role="status">{t("Sample catalogue")} · {tn(results.length, "{n} match", "{n} matches")}</p>
        {query && <div className="applied-query"><span>“{query}”</span>
          <IconButton icon="close" label={t("Clear search")} onClick={clear} /></div>}
      </div>
      <div className="catalog">
        {results.length ? results.map(item => (
          <div className="product" key={item.id}>
            <button className="product-info" onClick={() => setActive(item)}>
              <Preview item={item} />
              <span>
                <span className="product-name">{t(item.name)}</span>
                <span className="measurements">{measurements(item)}</span>
                <span>{kzt(item.price)}</span>
              </span>
            </button>
            <IconButton icon="plus" label={t("Add {name} to room", { name: t(item.name) })} onClick={() => add(item)} />
          </div>
        )) : (
          <div className="no-results">
            <h3>{t("No matching furniture")}</h3>
            <p>{t("Try a different style, budget or category. Only pieces that fit the room are shown.")}</p>
            {query && <button className="back" onClick={clear}>{t("Clear search")}</button>}
          </div>
        )}
      </div>
    </div>
  );
}
