import { STYLES } from "../../src/lib/types";
import type { Product } from "./catalog";

/** Marketplaces the AI service may return. The service reports which stores have indexed snapshots. */
export const stores = { market_kz: "Market.kz", mebel_kz: "Mebel.kz", lifedeco_kz: "LifeDeco.kz" } as const;
export type Store = keyof typeof stores;

/** AI service category -> planner category and provisional parametric model. */
const kinds = {
  sofa: ["Sofas", "sofa"], armchair: ["Chairs", "chair"], office_chair: ["Chairs", "chair"],
  coffee_table: ["Tables", "table"], desk: ["Tables", "desk"], bed: ["Beds", "bed"],
  bookshelf: ["Storage", "shelf"], wardrobe: ["Storage", "shelf"],
  tv_stand: ["Storage", "console"], nightstand: ["Storage", "console"],
} as const;
export type ListingCategory = keyof typeof kinds;

/** The catalogue categories shown under a planner category, e.g. Storage -> bookshelf, wardrobe, … */
export function listingCategories(category: Product["category"]): ListingCategory[] {
  return (Object.keys(kinds) as ListingCategory[]).filter(k => kinds[k][0] === category);
}

/** A product exactly as the catalogue lists it: metres, whole tenge, stable ID. */
export interface Listing {
  id: string;
  source: Store;
  external_id: string;
  category: ListingCategory;
  subcategory?: string | null;
  name: string;
  width: number;
  depth: number;
  height: number;
  price_kzt: number;
  color: string | null;
  material: string | null;
  style: string | null;
  description?: string | null;
  url: string;
  image_url: string | null;
  available: boolean | null;
  collected_at: string;
}

const has = (record: object, key: string) => Object.prototype.hasOwnProperty.call(record, key);

function https(value: string, host?: string) {
  try {
    const url = new URL(value);
    return url.protocol === "https:" && (!host || url.hostname.replace(/^www\./, "") === host);
  } catch {
    return false;
  }
}

/** Throws unless every field the planner relies on is present and plausible. */
export function checkListing(row: Listing): Listing {
  const valid = row && typeof row === "object" && has(stores, row.source) && has(kinds, row.category) &&
    typeof row.external_id === "string" && row.external_id.trim() !== "" &&
    row.id === `${row.source}:${row.external_id}` &&
    typeof row.name === "string" && row.name.trim() !== "" &&
    https(row.url, stores[row.source].toLowerCase()) &&
    Number.isSafeInteger(row.price_kzt) && row.price_kzt > 0 &&
    [row.width, row.depth, row.height].every(n => Number.isFinite(n) && n >= .1 && n <= 5) &&
    [row.material, row.color, row.style, row.image_url, row.subcategory, row.description]
      .every(v => v == null || typeof v === "string") &&
    (row.image_url == null || https(row.image_url)) &&
    (row.available === null || typeof row.available === "boolean") &&
    typeof row.collected_at === "string" && !Number.isNaN(Date.parse(row.collected_at));
  if (!valid) throw new Error("Invalid marketplace product");
  return row;
}

// Provisional model colours from the listed colour name. Unknown colours stay neutral.
const swatches: [RegExp, string][] = [
  [/светл\S* дерев|light wood/, "#cfae84"], [/темн\S* дерев|dark wood/, "#6e4e37"], [/голуб|light blue/, "#a9c3d1"],
  [/графит|graphite/, "#55575a"], [/беж|beige/, "#d8c7a9"], [/сер|gr[ae]y/, "#a3a39c"], [/зел|green/, "#8d9b78"],
  [/бел|white/, "#ece9e0"], [/коричн|brown/, "#8a6a4f"], [/оранж|orange/, "#d08a52"], [/черн|чёрн|black/, "#45453f"],
  [/син|blue/, "#5d7390"], [/молочн|milk/, "#efe8d8"], [/оливк|olive/, "#8a8a5c"], [/красн|red/, "#a5493b"],
  [/терракот|terracotta/, "#b8694d"], [/желт|жёлт|yellow/, "#d9bf62"], [/розов|pink/, "#d6a3a0"],
  [/бордов|burgundy/, "#7a2f35"], [/мятн|mint/, "#a8cfb9"], [/кремов|cream/, "#eadfc6"],
  [/горчичн|mustard/, "#c49a3a"], [/фиолет|purple|violet/, "#7d6a96"],
];

/** Drawn when a listing names no colour that is known. */
export const NEUTRAL = "#b6a996";

export function swatch(color: string | null) {
  const name = (color ?? "").toLowerCase();
  return swatches.find(([pattern]) => pattern.test(name))?.[1] ?? NEUTRAL;
}

/** A planner product for a real listing, drawn with a parametric stand-in model. */
export function listingProduct(row: Listing): Product {
  checkListing(row);
  const [category, model] = kinds[row.category];
  return {
    id: row.id, name: row.name, category, model, width: row.width, depth: row.depth, height: row.height,
    price: row.price_kzt, listing: row, color: swatch(row.color),
    styles: STYLES.filter(s => s === row.style),
    finish: [row.color, row.material].filter(Boolean).join(" · ") || "Not listed",
    against_wall: ["sofa", "bed", "shelf", "console"].includes(model),
  };
}

/** Planner model -> AI service category, for describing sample pieces already in the room. */
export const sampleCategory: Record<Product["model"], ListingCategory> = {
  sofa: "sofa", chair: "armchair", table: "coffee_table", desk: "desk", bed: "bed", shelf: "bookshelf",
  console: "tv_stand",
};

export function serviceCategory(product: Product): ListingCategory {
  return product.listing?.category ?? sampleCategory[product.model];
}
