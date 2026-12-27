import { useCallback, useEffect, useMemo, useState } from "react";
import { STYLES, type Style } from "../../../src/lib/types";
import type { Product } from "../../services/catalog";
import { DECOR_KINDS, type DecorKind } from "../../services/decor";
import { NEUTRAL, serviceCategory, type ListingCategory } from "../../services/listing";

/**
 * Generic 3D models from Amazon Berkeley Objects (CC BY 4.0), installed by
 * `npm run models` into public/models. For a store product the planner takes the model
 * closest in size, colour and style, and scales it to the product's catalogue width, height
 * and depth. It shows the kind of piece at the right size, never the product itself. Decor is
 * drawn at its own size and is not for sale. ABO models face +z and stand on y = 0.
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
  /** The average colour of its surface. */
  color?: string;
  /** For a lamp: where its light comes from, in metres from the middle of its base, and the share of its height above which it glows. */
  light?: [number, number, number];
  glow?: number;
}
export type GenericIndex = Partial<Record<ListingCategory, GenericModel[]>>;
export type DecorIndex = Partial<Record<DecorKind, GenericModel[]>>;

export const ATTRIBUTION = "Amazon Berkeley Objects, © Amazon.com, CC BY 4.0";
export const LICENSE_URL = "https://creativecommons.org/licenses/by/4.0/";

const CATEGORIES = new Set<string>(["sofa", "armchair", "office_chair", "coffee_table", "desk", "bed",
  "bookshelf", "wardrobe", "tv_stand", "nightstand"]);

function valid(m: Partial<GenericModel> | null): m is GenericModel {
  return Boolean(m && typeof m.id === "string" && /^[A-Z0-9]{10}$/.test(m.id) && m.file === `${m.id}.glb` &&
    typeof m.name === "string" && Array.isArray(m.size) && m.size.length === 3 &&
    m.size.every(v => Number.isFinite(v) && v > .003 && v < 5) && m.size[0] > .05 &&
    (m.color === undefined || /^#[0-9a-f]{6}$/.test(m.color)) &&
    (m.light === undefined || Array.isArray(m.light) && m.light.length === 3 && m.light.every(Number.isFinite)) &&
    (m.glow === undefined || Number.isFinite(m.glow)) &&
    typeof m.page === "string" && m.page.startsWith("https://amazon-berkeley-objects.s3.amazonaws.com/") &&
    (!m.styles || Array.isArray(m.styles) && m.styles.every(s => STYLES.includes(s))) &&
    m.license === "CC BY 4.0");
}

function entries(part: unknown, kinds: ReadonlySet<string>) {
  const out: Record<string, GenericModel[]> = {};
  if (!part || typeof part !== "object") return out;
  for (const [kind, list] of Object.entries(part as Record<string, unknown>)) {
    if (!kinds.has(kind) || !Array.isArray(list)) continue;
    const kept = list.filter(valid);
    if (kept.length) out[kind] = kept;
  }
  return out;
}

/** Keeps only well-formed entries; anything else falls back to the parametric shape. */
export const readIndex = (data: unknown): GenericIndex => entries((data as { models?: unknown } | null)?.models, CATEGORIES);
export const readDecor = (data: unknown): DecorIndex => entries((data as { decor?: unknown } | null)?.decor, new Set(DECOR_KINDS));

/** How much a model must be stretched to reach a size: 0 when the proportions already match. */
export function distortion(model: GenericModel, size: { width: number; height: number; depth: number }) {
  const [w, h, d] = model.size;
  return Math.abs(Math.log(size.width / w)) + Math.abs(Math.log(size.height / h)) + Math.abs(Math.log(size.depth / d));
}

/** Lightness and two axes of hue in Oklab, where equal steps look equally large. */
function oklab(hex: string) {
  const [r, g, b] = [1, 3, 5].map(i => (parseInt(hex.slice(i, i + 2), 16) / 255) ** 2.2);
  const l = Math.cbrt(.4122 * r + .5363 * g + .0515 * b), m = Math.cbrt(.2119 * r + .6807 * g + .1074 * b), s = Math.cbrt(.0883 * r + .2817 * g + .63 * b);
  return [.2105 * l + .7936 * m - .0041 * s, 1.978 * l - 2.4286 * m + .4506 * s, .026 * l + .7828 * m - .8087 * s];
}

/** How far apart two colours are: 0 for the same, 1 for clearly different. A dark and a light green are closer than green and beige. */
export function colorGap(a: string, b: string) {
  const [p, q] = [oklab(a), oklab(b)];
  return Math.min(1, Math.hypot(.35 * (p[0] - q[0]), 6 * (p[1] - q[1]), 6 * (p[2] - q[2])) / .4);
}

/** What a wrong style and a wrong colour are worth, next to stretching a model by the same share. */
const STYLE = .5, COLOR = .6;

/** The model that needs the least stretching, preferring the listed colour and the style of the room, or else of the product. */
export function genericFor(product: Product, index: GenericIndex, style: Style | "" = ""): GenericModel | undefined {
  const preferred = style || product.styles[0];
  const color = product.color === NEUTRAL ? "" : product.color;
  let best: GenericModel | undefined, least = Infinity;
  for (const model of index[serviceCategory(product)] ?? []) {
    const cost = distortion(model, product) + (preferred && !model.styles?.includes(preferred) ? STYLE : 0) +
      (color && model.color ? COLOR * colorGap(color, model.color) : 0);
    if (cost < least) [best, least] = [model, cost];
  }
  return best;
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

let request: Promise<{ models: GenericIndex; decor: DecorIndex }> | null = null;

/** The installed models, or none when `npm run models` has not been run. */
export function loadIndex() {
  request ??= fetch(`${import.meta.env.BASE_URL}models/index.json`)
    .then(response => response.ok ? response.json() : null)
    .then(data => ({ models: readIndex(data), decor: readDecor(data) }), () => ({ models: {}, decor: {} }));
  return request;
}

/** Share the installed model index across projects, using each project’s detail preference. */
export function useGenericModels(detailed: boolean) {
  const [index, setIndex] = useState<GenericIndex>({});
  const [decor, setDecor] = useState<DecorIndex>({});
  const [failed, setFailed] = useState<ReadonlySet<string>>(new Set());
  useEffect(() => {
    let live = true;
    loadIndex().then(found => {
      if (!live) return;
      setIndex(found.models);
      setDecor(found.decor);
    });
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
  return { index: detailed ? usable : simpleModels, decor, available, fail };
}

const simpleModels: GenericIndex = {};
