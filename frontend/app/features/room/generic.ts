import { useCallback, useEffect, useMemo, useState } from "react";
import { STYLES, type Style } from "../../../src/lib/types";
import type { Product } from "../../services/catalog";
import { serviceCategory, type ListingCategory } from "../../services/listing";

/**
 * Generic 3D models from Amazon Berkeley Objects (CC BY 4.0), installed by
 * `npm run models` into public/models. The planner uses style and proportions to
 * select a model and scales it to
 * the product's catalogue width, height and depth. It shows the kind of piece
 * at the right size, never the product itself. ABO models face +z and stand on y = 0.
 */
export interface GenericModel {
  id: string;
  name: string;
  /** ABO extents in metres: width (x), height (y), depth (z). */
  size: [number, number, number];
  file: string;
  page: string;
  license: string;
  styles?: Style[];
}
export type GenericIndex = Partial<Record<ListingCategory, GenericModel[]>>;

export const ATTRIBUTION = "Amazon Berkeley Objects, © Amazon.com, CC BY 4.0";
export const LICENSE_URL = "https://creativecommons.org/licenses/by/4.0/";

const CATEGORIES = new Set<string>(["sofa", "armchair", "office_chair", "coffee_table", "desk", "bed",
  "bookshelf", "wardrobe", "tv_stand", "nightstand"]);

function valid(m: Partial<GenericModel> | null): m is GenericModel {
  return Boolean(m && typeof m.id === "string" && /^[A-Z0-9]{10}$/.test(m.id) && m.file === `${m.id}.glb` &&
    typeof m.name === "string" && Array.isArray(m.size) && m.size.length === 3 &&
    m.size.every(v => Number.isFinite(v) && v > .05 && v < 5) &&
    typeof m.page === "string" && m.page.startsWith("https://amazon-berkeley-objects.s3.amazonaws.com/") &&
    (!m.styles || Array.isArray(m.styles) && m.styles.every(s => STYLES.includes(s))) &&
    m.license === "CC BY 4.0");
}

/** Keeps only well-formed entries; anything else falls back to the parametric shape. */
export function readIndex(data: unknown): GenericIndex {
  const out: GenericIndex = {};
  const models = (data as { models?: unknown } | null)?.models;
  if (!models || typeof models !== "object") return out;
  for (const [category, list] of Object.entries(models as Record<string, unknown>)) {
    if (!CATEGORIES.has(category) || !Array.isArray(list)) continue;
    const kept = list.filter(valid);
    if (kept.length) out[category as ListingCategory] = kept;
  }
  return out;
}

/** How much a model must be stretched to reach a size: 0 when the proportions already match. */
export function distortion(model: GenericModel, size: { width: number; height: number; depth: number }) {
  const [w, h, d] = model.size;
  return Math.abs(Math.log(size.width / w)) + Math.abs(Math.log(size.height / h)) + Math.abs(Math.log(size.depth / d));
}

/** Prefer the room style, then the product style. Choose the closest size among matches. */
export function genericFor(product: Product, index: GenericIndex, style: Style | "" = ""): GenericModel | undefined {
  const list = index[serviceCategory(product)] ?? [];
  const preferred = style || product.styles[0];
  const matches = list.filter(model => model.styles?.includes(preferred));
  return (matches.length ? matches : list).reduce<GenericModel | undefined>((best, m) =>
    !best || distortion(m, product) < distortion(best, product) ? m : best, undefined);
}

export function modelUrl(model: GenericModel) {
  return `${import.meta.env.BASE_URL}models/${model.file}`;
}

const files = new Map<string, Promise<ArrayBuffer>>();

/** The file of a model, downloaded once. */
export function fetchModel(model: GenericModel) {
  let file = files.get(model.id);
  if (!file) {
    file = fetch(modelUrl(model)).then(response => {
      if (!response.ok) throw new Error(`${model.file}: ${response.status}`);
      return response.arrayBuffer();
    });
    // The caller that shows the model handles a failure.
    file.catch(() => {});
    files.set(model.id, file);
  }
  return file;
}

type Vec = [number, number, number];

/**
 * Scale and offset for a model whose bounds are min..max, so that it spans
 * width x height x depth metres, centred on the floor origin. The model faces +z.
 * Apply as: scale > position(offset) > model.
 */
export function fit(min: Vec, max: Vec, size: { width: number; height: number; depth: number }) {
  const span = max.map((v, i) => Math.max(v - min[i], 1e-6)) as Vec;
  return {
    scale: [size.width / span[0], size.height / span[1], size.depth / span[2]] as Vec,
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

/** Share the installed model index across projects, using each project’s detail preference. */
export function useGenericModels(detailed: boolean) {
  const [index, setIndex] = useState<GenericIndex>({});
  const [failed, setFailed] = useState<ReadonlySet<string>>(new Set());
  useEffect(() => {
    let live = true;
    loadIndex().then(found => { if (live) setIndex(found); });
    return () => { live = false; };
  }, []);
  /** A model that failed to load is drawn (and labelled) as the parametric shape from then on. */
  const fail = useCallback((id: string) => {
    setFailed(old => old.has(id) ? old : new Set([...old, id]));
  }, []);
  const usable = useMemo(() => {
    const result: GenericIndex = {};
    for (const [category, list] of Object.entries(index)) {
      const kept = (list ?? []).filter(m => !failed.has(m.id));
      if (kept.length) result[category as ListingCategory] = kept;
    }
    return result;
  }, [index, failed]);
  const available = Object.keys(usable).length > 0;
  return { index: detailed ? usable : simpleModels, available, fail };
}

const simpleModels: GenericIndex = {};
