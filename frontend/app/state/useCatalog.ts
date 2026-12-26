import type { Store } from "../services/listing";
import { tr } from "../i18n";
import { useEffect, useState } from "react";
import { browseCatalog, ServiceError } from "../services/ai";
import type { Category, Product } from "../services/catalog";
import type { Project } from "../services/projects";

/** Whether some orientation of the piece fits the empty room. */
export function fitsRoom(item: Product, room: Project["room"]) {
  return item.height <= room.height && [[item.width, item.depth], [item.depth, item.width]]
    .some(([w, d]) => w <= room.width && d <= room.length);
}

/**
 * The real marketplace catalogue without the language model: semantic search over the
 * indexed snapshot, limited to the budget. Pieces that cannot fit the room are counted, not shown.
 */
export function useCatalog(project: Project, category: Category | "", enabled: boolean, source?: Store) {
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<Product[]>();
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const { room, budget } = project;

  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    setLoading(true);
    setError("");
    setFound(undefined);
    browseCatalog(query, category, budget, controller.signal, source).then(items => {
      if (!controller.signal.aborted) setFound(items);
    }).catch(err => {
      if (!controller.signal.aborted) {
        setError(err instanceof ServiceError ? err.message
          : tr("Couldn’t reach the AI service. Check that it is running, or switch to the demo catalogue."));
      }
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false);
    });
    return () => controller.abort();
  }, [enabled, query, category, budget, attempt, source]);

  const items = found?.filter(item => fitsRoom(item, room));
  return { query, search: setQuery, items, hidden: (found?.length ?? 0) - (items?.length ?? 0), error, loading,
    retry: () => setAttempt(n => n + 1) };
}

export type CatalogState = ReturnType<typeof useCatalog>;
