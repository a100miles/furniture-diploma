import { useEffect, useState } from "react";
import type { Product } from "../../services/catalog";
import { serviceCategory, type ListingCategory } from "../../services/listing";

/**
 * Generic CC0 models (Poly Haven) installed by `npm run models` into public/models.
 * One model per category, scaled to each product's catalogue width, height and
 * depth. It shows the kind of piece at the right size, never the product itself.
 */
export interface GenericModel {
  asset: string;
  /** Quarter turns about the vertical axis that put width on x and the front on +z. */
  turn: number;
  name: string;
  authors: string[];
  file: string;
  page: string;
  license: string;
}
export type GenericIndex = Partial<Record<ListingCategory, GenericModel>>;

const CATEGORIES = new Set<string>(["sofa", "armchair", "office_chair", "coffee_table", "desk", "bed",
  "bookshelf", "wardrobe", "tv_stand", "nightstand"]);

/** Keeps only well-formed entries; anything else falls back to the parametric shape. */
export function readIndex(data: unknown): GenericIndex {
  const out: GenericIndex = {};
  const models = (data as { models?: unknown } | null)?.models;
  if (!models || typeof models !== "object") return out;
  for (const [category, value] of Object.entries(models as Record<string, unknown>)) {
    const m = value as Partial<GenericModel> | null;
    const valid = CATEGORIES.has(category) && m && typeof m.asset === "string" && /^[A-Za-z0-9_]+$/.test(m.asset) &&
      typeof m.file === "string" && m.file.startsWith(`${m.asset}/`) && /^[A-Za-z0-9_]+\/[A-Za-z0-9_]+\.gltf$/.test(m.file) &&
      Number.isInteger(m.turn) && (m.turn as number) >= 0 && (m.turn as number) <= 3 &&
      typeof m.name === "string" && Array.isArray(m.authors) && m.authors.every(a => typeof a === "string") &&
      typeof m.page === "string" && m.page.startsWith("https://polyhaven.com/a/") && m.license === "CC0 1.0";
    if (valid) out[category as ListingCategory] = m as GenericModel;
  }
  return out;
}

export function genericFor(product: Product, index: GenericIndex): GenericModel | undefined {
  return index[serviceCategory(product)];
}

export function modelUrl(model: GenericModel) {
  return `${import.meta.env.BASE_URL}models/${model.file}`;
}

type Vec = [number, number, number];

/**
 * Scale and offset for a model whose bounds are min..max (model units), so that
 * after turning it spans width x height x depth metres, centred on the floor origin.
 * Apply as: rotation.y = turn * 90° > scale > position(offset) > model.
 */
export function fit(min: Vec, max: Vec, turn: number, size: { width: number; height: number; depth: number }) {
  const span = max.map((v, i) => Math.max(v - min[i], 1e-6)) as Vec;
  const across = turn % 2 ? size.depth : size.width;
  const along = turn % 2 ? size.width : size.depth;
  return {
    rotation: turn * Math.PI / 2,
    scale: [across / span[0], size.height / span[1], along / span[2]] as Vec,
    offset: [-(min[0] + max[0]) / 2, -min[1], -(min[2] + max[2]) / 2] as Vec,
  };
}

let request: Promise<GenericIndex> | null = null;

/** The installed models, or none when `npm run models` has not been run. */
export function loadIndex(): Promise<GenericIndex> {
  request ??= fetch(`${import.meta.env.BASE_URL}models/index.json`)
    .then(response => response.ok ? response.json() : null)
    .then(readIndex, () => ({}));
  return request;
}

const KEY = "aula.model-detail";

/** Detailed generic models where installed, or the simple parametric shapes; remembered per browser. */
export function useGenericModels() {
  const [index, setIndex] = useState<GenericIndex>({});
  const [failed, setFailed] = useState<ReadonlySet<string>>(new Set());
  const [detailed, setDetailed] = useState(() => {
    try { return localStorage.getItem(KEY) !== "simple"; } catch { return true; }
  });
  useEffect(() => {
    let live = true;
    loadIndex().then(found => { if (live) setIndex(found); });
    return () => { live = false; };
  }, []);
  function choose(next: boolean) {
    setDetailed(next);
    try { localStorage.setItem(KEY, next ? "detailed" : "simple"); } catch { /* private mode */ }
  }
  /** A model that failed to load is drawn (and labelled) as the parametric shape from then on. */
  function fail(asset: string) {
    setFailed(old => old.has(asset) ? old : new Set([...old, asset]));
  }
  const usable = Object.fromEntries(Object.entries(index).filter(([, m]) => !failed.has(m.asset))) as GenericIndex;
  const available = Object.keys(usable).length > 0;
  return { index: available && detailed ? usable : {}, available, detailed, choose, fail };
}
