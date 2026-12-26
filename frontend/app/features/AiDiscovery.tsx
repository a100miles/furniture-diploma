import { useState } from "react";
import { kzt } from "../../src/lib/format";
import type { Offer, Reference, Results } from "../services/ai";
import type { Product } from "../services/catalog";
import { stores } from "../services/listing";
import type { DiscoveryState } from "../state/useDiscovery";
import type { Editor } from "../state/useProject";
import { Icon, IconButton } from "../ui/Icon";
import { tr, useI18n } from "../i18n";

type Props = {
  discovery: DiscoveryState;
  editor: Editor;
  add: (offer: Offer) => void;
  addSet: (offers: Offer[]) => void;
  close?: () => void;
};

const provenance: Record<string, string> = {
  "project-guidance": "project design guidance",
  "aggregated-procedural": "ProcTHOR room counts, procedurally generated",
  "human-wizard-of-oz": "SIMMC dialogue, human-collected",
  "simulated-human-paraphrased": "SIMMC 2.0 dialogue, simulated and paraphrased",
};

export function measurements(item: Product) {
  return [item.width, item.depth, item.height].map(n => Math.round(n * 100)).join(" × ") + " " + tr("cm");
}

export function Photo({ item, large = false }: { item: Product; large?: boolean }) {
  const [failed, setFailed] = useState(false);
  const src = item.listing?.image_url;
  if (!src || failed) {
    return <div className="preview no-photo" style={{ background: item.color }}><span>{tr(item.category)}</span></div>;
  }
  return <img className="preview" src={src} width={large ? 320 : 160} height={large ? 240 : 120} alt=""
    loading="lazy" referrerPolicy="no-referrer" onError={() => setFailed(true)} />;
}

function Sources({ references }: { references: Reference[] }) {
  const { t } = useI18n();
  if (!references.length) return null;
  return (
    <details className="sources">
      <summary>{t("Retrieved knowledge ({n})", { n: references.length })}</summary>
      <ul>
        {references.map(ref => <li key={`${ref.source}:${ref.source_id}`}>
          <span>{provenance[ref.kind ?? ""] ? t(provenance[ref.kind ?? ""]) : ref.source}</span>
          {ref.snippet && <q>{ref.snippet}</q>}
        </li>)}
      </ul>
      <p className="note">{t("Examples guide wording and arrangement only. Fit and price come from the checks above.")}</p>
    </details>
  );
}

function Notices({ results }: { results: Results }) {
  const { t } = useI18n();
  return <>
    {results.advice && <p className="advice"><strong>{t("Design tip")}</strong> {results.advice}
      <span>{t("Based on retrieved examples, not a verified rule.")}</span></p>}
    {results.warnings.length > 0 && <ul className="notices">
      {results.warnings.map(w => <li key={w}>{t(w)}</li>)}
    </ul>}
  </>;
}

function Details({ offer, back, add, close, left }: {
  offer: Offer; back: () => void; add: () => void; close?: () => void; left: number;
}) {
  const { t } = useI18n();
  const listing = offer.item.listing!;
  const store = stores[listing.source];
  return (
    <div className="details">
      <div className="panel-title">
        <button onClick={back} className="back"><Icon name="back" size={18} /> {t("All results")}</button>
        {close && <IconButton icon="panel" label={t("Collapse recommendations")} onClick={close} />}
      </div>
      <Photo item={offer.item} large />
      <h2>{offer.item.name}</h2>
      <p>{kzt(offer.item.price)}{offer.item.price > left && <span className="warning"> · {t("over the remaining budget")}</span>}</p>
      <h3 className="why">{t("Why it’s suggested")}</h3>
      <ul className="reasons">{offer.reasons.map(r => <li key={r}>{r}</li>)}</ul>
      <dl>
        <dt>{t("Width × depth × height")}</dt><dd>{measurements(offer.item)}</dd>
        <dt>{t("Colour · material")}</dt><dd>{t(offer.item.finish)}</dd>
        {listing.subcategory && <><dt>{t("Type")}</dt><dd>{listing.subcategory}</dd></>}
        <dt>{t("Availability")}</dt>
        <dd>{listing.available === null ? t("Not listed") : listing.available ? t("Listed as available") : t("Unavailable")}</dd>
        <dt>{t("Listing")}</dt><dd>{store} · {listing.external_id} · {t("price collected {date}", { date: listing.collected_at.slice(0, 10) })}</dd>
        {offer.placement.relationships.length > 0 && <><dt>{t("Suggested position")}</dt>
          <dd>{offer.placement.relationships.join("; ")}</dd></>}
      </dl>
      <button className="primary" onClick={add}><Icon name="plus" size={18} /> {t("Add to room")}</button>
      <a className="store-link" href={listing.url} target="_blank" rel="noopener noreferrer">{t("View on {store}", { store })}&nbsp;<Icon name="external" size={13} /></a>
      <p className="note">{t("Real listing from the {store} snapshot. Confirm price and availability with the seller. The generic 3D model uses the listed dimensions.", { store })}</p>
    </div>
  );
}

export function AiDiscovery({ discovery, editor, add, addSet, close }: Props) {
  const { t, tn } = useI18n();
  const [active, setActive] = useState<Offer | null>(null);
  const { results, loading, error, query, info } = discovery;
  const left = editor.project.budget - editor.total;
  const store = stores[results?.source ?? discovery.source ?? "mebel_kz"];
  const offers = results?.offers ?? [];

  if (active && offers.includes(active)) {
    return <Details offer={active} back={() => setActive(null)} close={close} left={left}
      add={() => add(active)} />;
  }

  const count = offers.length;
  const ready = info?.model_available && discovery.source && info.counts[discovery.source];
  const status = loading ? t("Searching…") : results ? tn(count, "{n} match", "{n} matches")
    : ready ? t("Ready") : info ? t("Search unavailable") : t("Checking service…");
  let body;
  if (loading) {
    body = <div className="ai-state" aria-live="polite">
      <span className="spinner" aria-hidden="true" />
      <h3>{t("Finding furniture")}</h3>
      <p>{t("Qwen reads your request, then the catalogue, room size and budget are checked.")}</p>
      <button className="back" onClick={discovery.cancel}>{t("Cancel")}</button>
    </div>;
  } else if (error) {
    body = <div className="ai-state" role="alert">
      <h3>{t("Couldn’t get recommendations")}</h3>
      <p>{t(error)}</p>
      <div className="ai-actions">
        {query && <button className="primary" onClick={discovery.retry}>{t("Try again")}</button>}
        <button className="back" onClick={() => discovery.choose("demo")}>{t("Use the demo catalogue")}</button>
      </div>
    </div>;
  } else if (!results) {
    const blocked = info && !ready;
    body = <div className="ai-state">
      <h3>{t("Describe what you need")}</h3>
      <p>{t("For example, “a beige sofa and a coffee table under 300 000 tenge”. English and Russian work. Kazakh is experimental.")}</p>
      <p>{t("Only pieces that fit the room and remaining budget are suggested.")}</p>
      {blocked && <><p className="warning" role="status">
        {info.index_error ?? (!info.model_available ? t("The {model} model isn’t running. Start the local Qwen server.", { model: info.model })
          : t("No {store} catalogue is indexed yet. Import an authorized snapshot.", { store }))}
      </p>
      <button className="back" onClick={() => discovery.choose(info.counts[discovery.source!] ? "catalog" : "demo")}>
        {info.counts[discovery.source!] ? t("Browse this store without Qwen") : t("Use the demo catalogue")}
      </button></>}
    </div>;
  } else if (results.status === "clarify") {
    body = <div className="ai-state question">
      <h3>{t("One more detail")}</h3>
      <p>{results.question}</p>
      <p className="note">{t("Answer in the search box. Your earlier request is kept as context.")}</p>
      <Notices results={results} />
    </div>;
  } else if (results.status === "empty") {
    body = <div className="ai-state">
      <h3>{t("No catalogue product fits")}</h3>
      <p>{t("Nothing in the {store} snapshot fits this room and the remaining {sum}. Try a larger budget, another furniture type or fewer pieces.", { store, sum: kzt(results.remaining) })}</p>
      <Notices results={results} />
      <Sources references={results.references} />
    </div>;
  } else {
    const set = results.status === "validated_set";
    const total = offers.reduce((sum, o) => sum + o.item.price, 0);
    body = <>
      <div className={set ? "fit-summary set" : "fit-summary"}>
        {set ? <>
          <p><strong>{t("Checked together")}</strong> · {tn(count, "{n} piece", "{n} pieces")} · {kzt(total)}</p>
          <p>{t("No overlaps, inside the walls, clear of doors and within the budget.")}</p>
          <button className="primary" disabled={!discovery.fresh} onClick={() => addSet(offers)}>
            <Icon name="plus" size={18} /> {t("Add set to room")}</button>
          {!discovery.fresh && <p className="note">{t("The room changed. Search again to place the set together.")}</p>}
        </> : <>
          <p><strong>{t("Each piece fits on its own")}</strong></p>
          <p>{t("They weren’t checked as a set. Add one, then search again for the next.")}</p>
        </>}
      </div>
      <Notices results={results} />
      {offers.map((offer, i) => (
        // A set may hold the same product twice.
        <div className="product" key={`${offer.item.id}:${i}`}>
          <button className="product-info" onClick={() => setActive(offer)}>
            <Photo item={offer.item} />
            <span>
              <span className="product-name">{offer.item.name}</span>
              <span className="measurements">{measurements(offer.item)}</span>
              <span>{kzt(offer.item.price)}</span>
              {offer.reasons[0] && <span className="reason">{offer.reasons[0]}</span>}
            </span>
          </button>
          <IconButton icon="plus" label={t("Add {name} to room", { name: offer.item.name })} onClick={() => add(offer)} />
        </div>
      ))}
      <Sources references={results.references} />
    </>;
  }

  return (
    <div className="results">
      <div className="results-head">
        {close && <div className="panel-title">
          <h2>{t("Recommendations")}</h2>
          <IconButton icon="panel" label={t("Collapse recommendations")} onClick={close} />
        </div>}
        <p role="status">aula AI · {store} · {status}</p>
        {query && <div className="applied-query"><span>“{query}”</span>
          <IconButton icon="close" label={t("Clear search")} onClick={discovery.clear} /></div>}
      </div>
      <div className="catalog" aria-busy={loading}>{body}</div>
    </div>
  );
}
