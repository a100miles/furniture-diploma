import { useState } from "react";
import { kzt } from "../../src/lib/format";
import type { Product } from "../services/catalog";
import { stores, type Store } from "../services/listing";
import type { CatalogState } from "../state/useCatalog";
import { Icon, IconButton } from "../ui/Icon";
import { measurements, Photo } from "./AiDiscovery";
import { useI18n } from "../i18n";

type Props = {
  catalog: CatalogState;
  source?: Store;
  left: number;
  add: (item: Product) => void;
  close?: () => void;
  demo: () => void;
};

function Details({ item, back, add, close, left }: {
  item: Product; back: () => void; add: () => void; close?: () => void; left: number;
}) {
  const { t } = useI18n();
  const listing = item.listing!;
  const store = stores[listing.source];
  return (
    <div className="details">
      <div className="panel-title">
        <button onClick={back} className="back"><Icon name="back" size={18} /> {t("All results")}</button>
        {close && <IconButton icon="panel" label={t("Collapse recommendations")} onClick={close} />}
      </div>
      <Photo item={item} large />
      <h2>{item.name}</h2>
      <p>{kzt(item.price)}{item.price > left && <span className="warning"> · {t("over the remaining budget")}</span>}</p>
      <dl>
        <dt>{t("Width × depth × height")}</dt><dd>{measurements(item)}</dd>
        <dt>{t("Colour · material")}</dt><dd>{t(item.finish)}</dd>
        {listing.subcategory && <><dt>{t("Type")}</dt><dd>{listing.subcategory}</dd></>}
        <dt>{t("Availability")}</dt>
        <dd>{listing.available === null ? t("Not listed") : listing.available ? t("Listed as available") : t("Unavailable")}</dd>
        <dt>{t("Listing")}</dt><dd>{store} · {listing.external_id} · {t("price collected {date}", { date: listing.collected_at.slice(0, 10) })}</dd>
      </dl>
      <button className="primary" onClick={add}><Icon name="plus" size={18} /> {t("Add to room")}</button>
      <a className="store-link" href={listing.url} target="_blank" rel="noopener noreferrer">{t("View on {store}", { store })}&nbsp;<Icon name="external" size={13} /></a>
      <p className="note">{t("Real listing from the {store} snapshot. Confirm price and availability with the seller. Add it to the first free spot, then drag it or choose Arrange.", { store })}</p>
    </div>
  );
}

/** Browse real marketplace products without the language model. */
export function CatalogDiscovery({ catalog, source, left, add, close, demo }: Props) {
  const { t, tn } = useI18n();
  const [active, setActive] = useState<Product | null>(null);
  const { items, loading, error, query, hidden } = catalog;
  // Named only once known: from the service's health, else from the products themselves.
  const known = source ?? items?.[0]?.listing?.source;
  const store = known ? stores[known] : t("Marketplace");

  if (active && items?.includes(active)) {
    return <Details item={active} back={() => setActive(null)} close={close} left={left} add={() => add(active)} />;
  }

  const count = items?.length ?? 0;
  let body;
  if (loading) {
    body = <div className="ai-state" aria-live="polite"><span className="spinner" aria-hidden="true" />
      <h3>{t("Searching the catalogue")}</h3></div>;
  } else if (error) {
    body = <div className="ai-state" role="alert">
      <h3>{t("Couldn’t load the catalogue")}</h3>
      <p>{t(error)}</p>
      <div className="ai-actions">
        <button className="primary" onClick={catalog.retry}>{t("Try again")}</button>
        <button className="back" onClick={demo}>{t("Use the demo catalogue")}</button>
      </div>
    </div>;
  } else if (items && !count) {
    body = <div className="ai-state">
      <h3>{t("Nothing found")}</h3>
      <p>{hidden ? t("No {store} product in the snapshot matches within the budget and fits this room. Try other words or a larger budget.", { store })
        : t("No {store} product in the snapshot matches within the budget. Try other words or a larger budget.", { store })}</p>
    </div>;
  } else {
    body = <>
      {items?.map(item => (
        <div className="product" key={item.id}>
          <button className="product-info" onClick={() => setActive(item)}>
            <Photo item={item} />
            <span>
              <span className="product-name">{item.name}</span>
              <span className="measurements">{measurements(item)}</span>
              <span>{kzt(item.price)}{item.price > left && <span className="warning"> · {t("over the remaining budget")}</span>}</span>
            </span>
          </button>
          <IconButton icon="plus" label={t("Add {name} to room", { name: item.name })} onClick={() => add(item)} />
        </div>
      ))}
      {hidden > 0 && <p className="note">{tn(hidden, "{n} more match doesn’t fit this room.", "{n} more matches don’t fit this room.")}</p>}
    </>;
  }

  return (
    <div className="results">
      <div className="results-head">
        {close && <div className="panel-title">
          <h2>{t("Catalogue")}</h2>
          <IconButton icon="panel" label={t("Collapse recommendations")} onClick={close} />
        </div>}
        <p role="status">{store} · {items?.[0]?.listing && items[0].listing.collected_at.slice(0, 10) + " · "}{loading ? t("Searching…") : items ? tn(count, "{n} product", "{n} products") : t("Ready")}</p>
        {query && <div className="applied-query"><span>“{query}”</span>
          <IconButton icon="close" label={t("Clear search")} onClick={() => catalog.search("")} /></div>}
      </div>
      <div className="catalog" aria-busy={loading}>{body}</div>
    </div>
  );
}
