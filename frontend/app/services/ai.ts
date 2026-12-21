import type { Placement } from "../../src/lib/types";
import type { Category, Product } from "./catalog";
import { listingProduct, serviceCategory, type Listing, type Store } from "./listing";
import type { Project } from "./projects";

/** Base URL of the Python AI service. Unset means the planner runs on the demo catalogue only. */
export const aiUrl: string | undefined = import.meta.env.VITE_AI_URL?.replace(/\/$/, "") || undefined;

export type Status = "clarify" | "empty" | "individual" | "validated_set";

export interface Reference {
  source: string;
  source_id: string;
  collection: "design" | "spatial" | "dialogue" | "catalog";
  kind: string | null;
  snippet: string | null;
}

export interface Offer {
  item: Product;
  reasons: string[];
  /** Validated by the service against the room as it was when the request was sent. */
  placement: Placement & { relationships: string[] };
}

export interface Results {
  source: Store;
  status: Status;
  language: "en" | "ru" | "kk";
  question: string | null;
  advice: string | null;
  warnings: string[];
  references: Reference[];
  offers: Offer[];
  budget: number;
  remaining: number;
}

export interface Health {
  ready: boolean;
  source: Store;
  model: string;
  model_available: boolean;
  counts: Record<string, number>;
  index_error: string | null;
}

/** An error message safe to show. Network and parsing failures get a generic message. */
export class ServiceError extends Error {}

async function call<T>(path: string, signal: AbortSignal, body?: object): Promise<T> {
  if (!aiUrl) throw new ServiceError("The AI service isn’t configured. Set VITE_AI_URL.");
  const response = await fetch(`${aiUrl}/v1/${path}`, {
    signal,
    ...(body && { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }),
  });
  let data: { detail?: unknown };
  try {
    data = await response.json();
  } catch {
    throw new ServiceError(`The AI service returned an unreadable response (${response.status}).`);
  }
  if (!response.ok) {
    throw new ServiceError(typeof data.detail === "string" ? data.detail
      : response.status === 422 ? "Check your request and room settings." : "The AI service failed. Try again.");
  }
  return data as T;
}

export function health(signal: AbortSignal) {
  return call<Health>("health", signal);
}

/** The room as the service sees it: every placed piece with real dimensions and price. */
export function describeRoom(project: Project, products: Record<string, Product>) {
  return project.items.map(({ item_id, x, z, rotation }) => {
    const item = products[item_id];
    return { item_id, x, z, rotation, width: item.width, depth: item.depth, height: item.height,
      price_kzt: item.price, category: serviceCategory(item) };
  });
}

type Raw = {
  source: Store; status: Status; question: string | null; advice: string | null; warnings: string[];
  references: Reference[]; budget_kzt: number; remaining_kzt: number; intent: { language: Results["language"] };
  results: { product: Listing; reasons: string[]; placement: Offer["placement"] }[];
};

export function readResults(data: Raw): Results {
  if (!["clarify", "empty", "individual", "validated_set"].includes(data.status) || !Array.isArray(data.results)) {
    throw new ServiceError("The AI service returned an unexpected response.");
  }
  const offers = data.results.map(result => {
    const item = listingProduct(result.product);
    const { placement } = result;
    if (placement.item_id !== item.id || ![placement.x, placement.z].every(Number.isFinite)) {
      throw new ServiceError("The AI service returned an unexpected placement.");
    }
    return { item, reasons: result.reasons, placement };
  });
  return { offers, status: data.status, source: data.source, language: data.intent.language,
    question: data.question, advice: data.advice, references: data.references, warnings: data.warnings,
    budget: data.budget_kzt, remaining: data.remaining_kzt };
}

export async function recommend(query: string, category: Category | "", project: Project,
  products: Record<string, Product>, signal: AbortSignal, previous?: string): Promise<Results> {
  const data = await call<Raw>("recommendations", signal, {
    query, previous_query: previous ?? null, existing: describeRoom(project, products),
    room: { ...project.room, windows: [] }, budget: project.budget,
    style: project.style || null, category: category || null,
  });
  try {
    return readResults(data);
  } catch (error) {
    throw error instanceof ServiceError ? error : new ServiceError("The AI service returned an invalid product.");
  }
}
