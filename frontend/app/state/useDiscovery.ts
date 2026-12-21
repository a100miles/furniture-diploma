import { useEffect, useRef, useState } from "react";
import { aiUrl, health, recommend, ServiceError, type Health, type Results } from "../services/ai";
import type { Category } from "../services/catalog";
import type { Editor } from "./useProject";

const unreachable = "Couldn’t reach the AI service. Check that it is running, or switch to the demo catalogue.";

/**
 * AI recommendations for the planner. Only the newest request may update state: an older
 * response is aborted and ignored. Changing the room, budget, style or category clears results;
 * adding or moving pieces keeps them but marks set placements as needing a fresh check.
 */
export function useDiscovery(editor: Editor, category: Category | "") {
  const configured = Boolean(aiUrl);
  const [online, setOnline] = useState(configured);
  const [query, setQuery] = useState("");
  const [info, setInfo] = useState<Health>();
  const [results, setResults] = useState<Results>();
  const [basis, setBasis] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [checks, setChecks] = useState(0);
  const active = useRef<AbortController>();
  const followUp = useRef<string>();
  const { project, products } = editor;
  const { room, budget, style, items } = project;
  const context = JSON.stringify([room, budget, style, category]);
  const layout = JSON.stringify(items.map(i => [i.uid, i.x, i.z, i.rotation]));

  useEffect(() => {
    if (!online) return;
    const controller = new AbortController();
    setInfo(undefined);
    health(controller.signal).then(value => {
      if (!controller.signal.aborted) setInfo(value);
    }).catch(() => {
      if (!controller.signal.aborted) setInfo(undefined);
    });
    return () => controller.abort();
  }, [online, checks]);

  useEffect(() => {
    active.current?.abort();
    setResults(undefined);
    setError("");
    setLoading(false);
  }, [context, online]);

  useEffect(() => () => active.current?.abort(), []);

  async function search(text: string, previous?: string) {
    active.current?.abort();
    followUp.current = previous;
    setQuery(text);
    setError("");
    setResults(undefined);
    setLoading(false);
    if (!online || !text) return;

    const controller = new AbortController();
    active.current = controller;
    setLoading(true);
    try {
      const next = await recommend(text, category, project, products, controller.signal, previous);
      if (controller.signal.aborted) return;
      setResults(next);
      setBasis(layout);
    } catch (err) {
      if (controller.signal.aborted) return;
      setError(err instanceof ServiceError ? err.message : unreachable);
      setChecks(n => n + 1);
    } finally {
      if (active.current === controller) setLoading(false);
    }
  }

  return {
    configured, online, info, results, loading, error, query,
    /** False once pieces were added, moved or removed after the response arrived. */
    fresh: basis === layout,
    /** A reply to a clarifying question carries the original request as context. */
    search: (text: string) => search(text, results?.status === "clarify" ? query : undefined),
    retry: () => search(query, followUp.current),
    cancel: () => {
      active.current?.abort();
      setLoading(false);
    },
    clear: () => search(""),
    toggle: () => {
      active.current?.abort();
      setQuery("");
      setResults(undefined);
      setError("");
      setLoading(false);
      setOnline(!online);
    },
  };
}

export type DiscoveryState = ReturnType<typeof useDiscovery>;
