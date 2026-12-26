import { STYLES, type Placement, type Style } from "../../src/lib/types";
import { tr } from "../i18n";
import { products as demo, samples, type Category, type Product } from "./catalog";
import { fitsAt } from "../state/edit";
import { listingCategories, listingProduct, serviceCategory, type Listing, type Store } from "./listing";
import { ROOM_TYPES, type DetectedRoom, type PlanOpening } from "./floorPlan";
import { validFlat, type Flat } from "./apartment";
import { serviceRoom, WALLS } from "./openings";
import type { Project } from "./projects";

/** Vite proxies the local Python service in development. Static deployments opt in explicitly. */
const configured = import.meta.env.VITE_AI_URL?.replace(/\/$/, "");
export const aiUrl: string | undefined = configured === "off" ? undefined
  : configured || (import.meta.env.DEV && !import.meta.env.TEST ? "/aula-api" : undefined);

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
  if (!aiUrl) throw new ServiceError(tr("The AI service isn’t configured. Set VITE_AI_URL."));
  const response = await fetch(`${aiUrl}/v1/${path}`, {
    signal,
    ...(body && { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }),
  });
  let data: { detail?: unknown };
  try {
    data = await response.json();
  } catch {
    throw new ServiceError(tr("The AI service returned an unreadable response ({status}).", { status: response.status }));
  }
  if (!response.ok) {
    throw new ServiceError(typeof data.detail === "string" ? data.detail
      : response.status === 422 ? tr("Check your request and room settings.") : tr("The AI service failed. Try again."));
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
    throw new ServiceError(tr("The AI service returned an unexpected response."));
  }
  const offers = data.results.map(result => {
    const item = listingProduct(result.product);
    const { placement } = result;
    if (placement.item_id !== item.id || ![placement.x, placement.z].every(Number.isFinite)) {
      throw new ServiceError(tr("The AI service returned an unexpected placement."));
    }
    return { item, reasons: result.reasons, placement };
  });
  return { offers, status: data.status, source: data.source, language: data.intent.language,
    question: data.question, advice: data.advice, references: data.references, warnings: data.warnings,
    budget: data.budget_kzt, remaining: data.remaining_kzt };
}

export async function recommend(query: string, category: Category | "", project: Project,
  products: Record<string, Product>, signal: AbortSignal, previous?: string, source?: Store): Promise<Results> {
  const elsewhere = Object.values(project.apartment?.visited ?? {}).flatMap(v => v.items)
    .reduce((total, item) => total + products[item.item_id].price, 0);
  if (project.budget <= elsewhere) throw new ServiceError(tr("The other rooms have used the furniture budget."));
  const data = await call<Raw>("recommendations", signal, {
    query, source, previous_query: previous ?? null, existing: describeRoom(project, products),
    room: serviceRoom(project.room), budget: project.budget - elsewhere,
    style: project.style || null, category: category || null,
  });
  try {
    return readResults(data);
  } catch (error) {
    throw error instanceof ServiceError ? error : new ServiceError(tr("The AI service returned an invalid product."));
  }
}

/** A position the service found for a piece in the room, by the piece's uid. */
export interface Arranged extends Placement { relationships: string[] }

export const ARRANGE_LIMIT = 30;

/**
 * Qwen interprets optional preferences. The solver owns the coordinates.
 * Pieces go by size and kind, so demo samples and marketplace products are arranged alike.
 */
export async function arrangeRoom(project: Project, products: Record<string, Product>, signal: AbortSignal,
  instructions = "") {
  const pieces = project.items.map(({ uid, item_id }) => {
    const item = products[item_id];
    return { id: uid, category: serviceCategory(item), width: item.width, depth: item.depth, height: item.height };
  });
  const data = await call<{ placements: Arranged[]; unplaced: string[]; warnings: string[] }>("layout", signal,
    { room: serviceRoom(project.room), pieces, instructions: instructions.trim() || undefined });
  const uids = new Set(pieces.map(p => p.id));
  const valid = Array.isArray(data.placements) && Array.isArray(data.unplaced) && data.placements.every(p =>
    uids.has(p.item_id) && [p.x, p.z].every(Number.isFinite) && [0, 90, 180, 270].includes(p.rotation));
  if (!valid) throw new ServiceError(tr("The AI service returned an unexpected layout."));
  const note = data.warnings?.find(w => typeof w === "string" && w.length > 0);
  return { placements: data.placements, unplaced: data.unplaced.filter(id => uids.has(id)), ...(note && { note }) };
}

/** Preview one confirmed room. Independent offers are alternatives, never a set. */
export async function furnishPlan(project: Project, instructions: string, signal: AbortSignal, store?: Store) {
  if (store) {
    const result = await recommend(instructions, "", project, demo, signal, undefined, store);
    if (result.status === "clarify" || !result.offers.length) {
      throw new ServiceError(result.question || tr("No match. Change the brief, budget or store."));
    }
    const offers = result.status === "validated_set" ? result.offers : result.offers.slice(0, 1);
    const listings: Record<string, Listing> = {};
    const catalog = { ...demo };
    const items: Project["items"] = [];
    let total = 0;
    for (const { item, placement } of offers) {
      if (item.listing?.source !== store || !fitsAt(item, placement, project.room, items, catalog) ||
          total + item.price > Math.min(project.budget, result.remaining, result.budget)) {
        throw new ServiceError(tr("The selected listings failed the store, space or budget checks."));
      }
      total += item.price;
      catalog[item.id] = item;
      listings[item.id] = item.listing;
      const { x, z, rotation } = placement;
      items.push({ uid: crypto.randomUUID(), item_id: item.id, x, z, rotation });
    }
    const warnings = [...result.warnings];
    if (offers.length < result.offers.length) warnings.push(tr("Showing the first fitting alternative only."));
    return { plan: { ...project, items, listings }, total, warnings };
  }
  const options = samples.map(p => ({
    id: p.id, name: p.name, category: serviceCategory(p), styles: p.styles, finish: p.finish,
    width: p.width, depth: p.depth, height: p.height, price_kzt: p.price,
  }));
  const data = await call<{ placements: Arranged[]; unplaced: string[]; style: Style | null; warnings: string[] }>(
    "plan", signal, { room: serviceRoom(project.room), instructions, options, budget: project.budget,
      style: project.style || null });
  if (!Array.isArray(data.placements) || !data.placements.length) {
    throw new ServiceError(tr("No sample pieces fit this request. Check the budget, dimensions and furniture list."));
  }
  const items: Project["items"] = [];
  let total = 0;
  for (const spot of data.placements) {
    const item = demo[spot.item_id];
    if (!item || !fitsAt(item, spot, project.room, items, demo) || total + item.price > project.budget) {
      throw new ServiceError(tr("The proposed plan failed its size or budget checks. Try fewer pieces."));
    }
    total += item.price;
    items.push({ uid: crypto.randomUUID(), item_id: item.id, x: spot.x, z: spot.z, rotation: spot.rotation });
  }
  const style = data.style && STYLES.includes(data.style) ? data.style : project.style;
  const warnings = [...data.warnings, ...data.unplaced.map(id => tr("{name} didn’t fit.", { name: demo[id]?.name ?? tr("A piece") }))];
  return { plan: { ...project, items, style }, total, warnings };
}

export interface Recognition {
  model: string;
  rooms: DetectedRoom[];
  /** How the scale was found, and how far to trust it. Sizes are always confirmed by the user. */
  scale: { metresPerPixel: number | null; source: "printed" | "doors" | "typical" | "none";
    confidence: "none" | "low" | "medium" | "high"; basis: string };
  warnings: string[];
}

type RawPlan = {
  model: string; image_width: number; image_height: number; warnings: string[];
  scale: { metres_per_pixel: number | null; source?: Recognition["scale"]["source"];
    confidence: Recognition["scale"]["confidence"]; basis: string };
  rooms: { type: string; x: number; y: number; width: number; height: number; width_m: number | null;
    length_m: number | null; printed?: boolean; openings: PlanOpening[] }[];
};

const fraction = (v: unknown) => typeof v === "number" && v >= 0 && v <= 1;

/** Sends the preview (already downscaled in the browser) to the CNN. Coordinates come back in its pixels. */
export async function recognizeFloorPlan(preview: string, width: number, height: number,
  signal: AbortSignal): Promise<Recognition> {
  const data = await call<RawPlan>("floorplan", signal, { image: preview });
  const valid = data.image_width === width && data.image_height === height && Array.isArray(data.rooms) &&
    data.rooms.every(r => ROOM_TYPES.includes(r.type as never) && [r.x, r.y, r.width, r.height].every(Number.isFinite) &&
      Array.isArray(r.openings) && r.openings.every(o => ["door", "window"].includes(o.kind) &&
        WALLS.includes(o.wall) && fraction(o.centre) && fraction(o.span)));
  if (!valid) throw new ServiceError(tr("The floor plan service returned an unexpected response."));
  const rooms = data.rooms.map((r): DetectedRoom => {
    const door = r.openings.find(o => o.kind === "door");
    return {
      x: r.x, y: r.y, width: r.width, height: r.height, type: r.type as DetectedRoom["type"],
      widthM: r.width_m ?? undefined, lengthM: r.length_m ?? undefined, openings: r.openings, printed: !!r.printed,
      entrance: door && { wall: door.wall, fraction: door.centre, span: door.span },
    };
  });
  return { model: data.model, rooms, warnings: data.warnings ?? [],
    scale: { metresPerPixel: data.scale.metres_per_pixel, source: data.scale.source ?? "none",
      confidence: data.scale.confidence, basis: data.scale.basis } };
}

export interface Reconstruction {
  model: string;
  flat: Flat;
  scale: Recognition["scale"];
  /** Where the apartment's origin sits on the preview, to draw it over the plan. */
  image: { x: number; y: number; metresPerPixel: number } | null;
  warnings: string[];
}

type RawApartment = Flat & {
  model: string; warnings: string[]; scale: RawPlan["scale"];
  image: { x: number; y: number; metres_per_pixel: number } | null;
};

/** The whole apartment from the preview: walls, doors, windows and rooms in metres. */
export async function recreateApartment(preview: string, signal: AbortSignal): Promise<Reconstruction> {
  const data = await call<RawApartment>("apartment", signal, { image: preview });
  const { model, warnings, scale, image, ...flat } = data;
  if (!validFlat(flat) || !Array.isArray(warnings) || !scale ||
      (image && ![image.x, image.y, image.metres_per_pixel].every(Number.isFinite))) {
    throw new ServiceError(tr("The floor plan service returned an unexpected apartment."));
  }
  return {
    model, warnings,
    flat: { width: flat.width, length: flat.length, height: flat.height, walls: flat.walls, openings: flat.openings,
      rooms: flat.rooms.map(r => ({ id: r.id, name: r.name, x: r.x, z: r.z, width: r.width, length: r.length,
        printed: r.printed, note: r.note ?? null, doors: r.doors, windows: r.windows, open: r.open })) },
    scale: { metresPerPixel: scale.metres_per_pixel, source: scale.source ?? "none",
      confidence: scale.confidence, basis: scale.basis },
    image: image && { x: image.x, y: image.y, metresPerPixel: image.metres_per_pixel },
  };
}

const plainWords: Record<Category, string> = {
  Sofas: "sofa", Chairs: "armchair chair", Tables: "table", Storage: "storage shelf wardrobe", Beds: "bed",
};

/**
 * Real products from the configured marketplace snapshot by semantic search alone: no language
 * model, no placement. Each catalogue category under the planner category is asked separately
 * and the answers are interleaved, so one kind does not crowd out the others.
 */
export async function browseCatalog(query: string, category: Category | "", budget: number,
  signal: AbortSignal, source?: Store): Promise<Product[]> {
  const q = query.trim() || (category ? plainWords[category] : "furniture");
  const kinds = category ? listingCategories(category) : [undefined];
  const per = Math.max(10, Math.ceil(40 / kinds.length));
  const lists = await Promise.all(kinds.map(kind => {
    const params = new URLSearchParams({ q, limit: String(per), max_price: String(budget) });
    if (source) params.set("source", source);
    if (kind) params.set("category", kind);
    return call<Listing[]>(`catalog?${params}`, signal);
  }));
  if (!lists.every(Array.isArray)) throw new ServiceError(tr("The AI service returned an unexpected catalogue."));
  const seen = new Set<string>();
  const out: Product[] = [];
  for (let i = 0; i < per; i++) {
    for (const list of lists) {
      const row = list[i];
      if (!row || seen.has(row.id)) continue;
      try {
        out.push(listingProduct(row));
        seen.add(row.id);
      } catch {
        throw new ServiceError(tr("The AI service returned an invalid product."));
      }
    }
  }
  return out;
}
