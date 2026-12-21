import { useState } from "react";
import { kzt } from "../../src/lib/format";
import type { Product } from "../services/catalog";
import { stores, type Store } from "../services/listing";
import type { CatalogState } from "../state/useCatalog";
import { Icon, IconButton } from "../ui/Icon";
import { measurements, Photo } from "./AiDiscovery";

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
  const listing = item.listing!;
  const store = stores[listing.source];
  return (
    <div className="details">
      <div className="panel-title">
        <button onClick={back} className="back"><Icon name="back" size={18} /> All results</button>
        {close && <IconButton icon="panel" label="Collapse recommendations" onClick={close} />}
      </div>
      <Photo item={item} large />
      <h2>{item.name}</h2>
      <p>{kzt(item.price)}{item.price > left && <span className="warning"> · over the remaining budget</span>}</p>
      <dl>
        <dt>Width × depth × height</dt><dd>{measurements(item)}</dd>
        <dt>Colour · material</dt><dd>{item.finish}</dd>
        {listing.subcategory && <><dt>Type</dt><dd>{listing.subcategory}</dd></>}
        <dt>Availability</dt>
        <dd>{listing.available === null ? "Not listed" : listing.available ? "Listed as available" : "Unavailable"}</dd>
        <dt>Listing</dt><dd>{store} · {listing.external_id} · price collected {new Date(listing.collected_at).toLocaleDateString("en-GB")}</dd>
      </dl>
      <button className="primary" onClick={add}><Icon name="plus" size={18} /> Add to room</button>
      <a className="store-link" href={listing.url} target="_blank" rel="noopener noreferrer">View on {store} ↗</a>
      <p className="note">Real listing from the {store} snapshot. Confirm price and availability with the seller.
        It goes to the first free spot; move it or use Arrange.</p>
    </div>
  );
}

/** Browse real marketplace products without the language model. */
export function CatalogDiscovery({ catalog, source, left, add, close, demo }: Props) {
  const [active, setActive] = useState<Product | null>(null);
  const { items, loading, error, query, hidden } = catalog;
  // Named only once known: from the service's health, else from the products themselves.
  const known = source ?? items?.[0]?.listing?.source;
  const store = known ? stores[known] : "Marketplace";

  if (active && items?.includes(active)) {
    return <Details item={active} back={() => setActive(null)} close={close} left={left} add={() => add(active)} />;
  }

  const count = items?.length ?? 0;
  let body;
  if (loading) {
    body = <div className="ai-state" aria-live="polite"><span className="spinner" aria-hidden="true" />
      <h3>Searching the catalogue</h3></div>;
  } else if (error) {
    body = <div className="ai-state" role="alert">
      <h3>Couldn’t load the catalogue</h3>
      <p>{error}</p>
      <div className="ai-actions">
        <button className="primary" onClick={catalog.retry}>Try again</button>
        <button className="back" onClick={demo}>Use the demo catalogue</button>
      </div>
    </div>;
  } else if (items && !count) {
    body = <div className="ai-state">
      <h3>Nothing found</h3>
      <p>No {store} product in the snapshot matches within the budget{hidden ? " and fits this room" : ""}.
        Try other words or a larger budget.</p>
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
              <span>{kzt(item.price)}{item.price > left && <span className="warning"> · over remaining budget</span>}</span>
            </span>
          </button>
          <IconButton icon="plus" label={`Add ${item.name} to room`} onClick={() => add(item)} />
        </div>
      ))}
      {hidden > 0 && <p className="note">{hidden} more {hidden === 1 ? "match doesn’t" : "matches don’t"} fit this room.</p>}
    </>;
  }

  return (
    <div className="results">
      <div className="results-head">
        {close && <div className="panel-title">
          <h2>Catalogue</h2>
          <IconButton icon="panel" label="Collapse recommendations" onClick={close} />
        </div>}
        <p role="status">{store} · no AI · {loading ? "Searching…" : items ? `${count} ${count === 1 ? "product" : "products"}` : "Ready"}</p>
        {query && <div className="applied-query"><span>“{query}”</span>
          <IconButton icon="close" label="Clear search" onClick={() => catalog.search("")} /></div>}
      </div>
      <div className="catalog" aria-busy={loading}>{body}</div>
    </div>
  );
}
