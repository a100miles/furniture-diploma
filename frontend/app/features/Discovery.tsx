import { useState } from "react";
import { kzt, label } from "../../src/lib/format";
import { Icon, IconButton } from "../ui/Icon";
import type { Product } from "../services/catalog";
import type { Mode } from "../state/useDiscovery";

type SearchProps = {
  request: (query: string) => void;
  query: string;
  compact: boolean;
  /** Present when the AI service is configured: the source in use, and how to switch. */
  modes?: { mode: Mode; store: string; choose: (mode: Mode) => void };
};

const modeNames: Record<Mode, string> = { ai: "AI search", catalog: "Catalogue", demo: "Demo" };

export function Search({ request, query, compact, modes }: SearchProps) {
  const [input, setInput] = useState(query);
  const mode = modes?.mode ?? "demo";
  const placeholder = {
    ai: compact ? "Describe a sofa, table or bed..." : "Describe the furniture you need, in English or Russian...",
    catalog: compact ? "Search the catalogue..." : `Search ${modes?.store ?? "the"} catalogue: beige sofa, oak desk...`,
    demo: compact ? "Find a modern sofa..." : "Find furniture that fits a modern living room...",
  }[mode];
  const about = !modes ? "Sample keyword search · AI isn’t connected" : {
    ai: "AI search · Qwen with catalogue retrieval",
    catalog: `${modes.store} catalogue · search without the language model`,
    demo: "Demo catalogue · keyword search",
  }[mode];
  return (
    <div className="discovery">
      <form role="search" onSubmit={e => { e.preventDefault(); request(input.trim()); }}>
        <Icon name="search" />
        <input type="search" aria-label="Find furniture" value={input} onChange={e => setInput(e.target.value)}
          placeholder={placeholder} />
        <button className="primary" aria-label="Find furniture" type="submit"><Icon name="up" /></button>
      </form>
      <p>
        {about}
        {modes && (Object.keys(modeNames) as Mode[]).filter(m => m !== mode).map(m =>
          <button key={m} className="mode-switch" onClick={() => modes.choose(m)}>{modeNames[m]}</button>)}
      </p>
    </div>
  );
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
  return [item.width, item.depth, item.height].map(n => Math.round(n * 100)).join(" × ") + " cm";
}

export function Discovery({ results, query, clear, add, close }: PanelProps) {
  const [active, setActive] = useState<Product | null>(null);
  if (active && results.includes(active)) {
    return (
      <div className="details">
        <div className="panel-title">
          <button onClick={() => setActive(null)} className="back"><Icon name="back" size={18} /> All results</button>
          {close && <IconButton icon="panel" label="Collapse recommendations" onClick={close} />}
        </div>
        <Preview item={active} />
        <h2>{active.name}</h2>
        <p>{kzt(active.price)}</p>
        <dl>
          <dt>Width × depth × height</dt><dd>{measurements(active)}</dd>
          <dt>Finish</dt><dd>{active.finish}</dd>
          <dt>Style</dt><dd>{active.styles.map(label).join(", ")}</dd>
        </dl>
        <button className="primary" onClick={() => add(active)}><Icon name="plus" size={18} /> Add to room</button>
        <p className="note">Sample product and price. The 3D model illustrates the size and style.</p>
      </div>
    );
  }
  return (
    <div className="results">
      <div className="results-head">
        {close && <div className="panel-title">
          <h2>Recommendations</h2>
          <IconButton icon="panel" label="Collapse recommendations" onClick={close} />
        </div>}
        <p role="status">Sample catalog · {results.length} {results.length === 1 ? "match" : "matches"}</p>
        {query && <div className="applied-query"><span>“{query}”</span>
          <IconButton icon="close" label="Clear search" onClick={clear} /></div>}
      </div>
      <div className="catalog">
        {results.length ? results.map(item => (
          <div className="product" key={item.id}>
            <button className="product-info" onClick={() => setActive(item)}>
              <Preview item={item} />
              <span>
                <span className="product-name">{item.name}</span>
                <span className="measurements">{measurements(item)}</span>
                <span>{kzt(item.price)}</span>
              </span>
            </button>
            <IconButton icon="plus" label={`Add ${item.name} to room`} onClick={() => add(item)} />
          </div>
        )) : (
          <div className="no-results">
            <h3>No matching furniture</h3>
            <p>Try a different style, budget or category. Only pieces that fit the room are shown.</p>
            {query && <button className="back" onClick={clear}>Clear search</button>}
          </div>
        )}
      </div>
    </div>
  );
}
