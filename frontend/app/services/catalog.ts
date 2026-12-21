import type { FurnitureItem, Room, Style } from "../../src/lib/types";
import type { Listing } from "./listing";

export const categories = ["Sofas", "Chairs", "Tables", "Storage", "Beds"] as const;
export type Category = typeof categories[number];
export type Product = FurnitureItem & {
  category: Category;
  finish: string;
  /** Parametric stand-in drawn in the planner. Real products have no dedicated 3D model yet. */
  model: "sofa" | "chair" | "table" | "console" | "desk" | "shelf" | "bed";
  /** Present only for real marketplace products; sample products have none. */
  listing?: Listing;
};

function sample(id: string, name: string, category: Category, model: Product["model"],
  finish: string, color: string, price: number, styles: Style[],
  [width, depth, height]: [number, number, number]): Product {
  return { id, name, category, model, finish, color, price, styles, width, depth, height,
    against_wall: ["sofa", "bed", "shelf", "console"].includes(model) };
}

// Illustrative prices in KZT, dimensions in metres. These IDs belong only to the local demo.
export const samples = [
  sample("oslo", "Oslo sofa", "Sofas", "sofa", "Sand linen", "#cbbca7", 289000, ["scandinavian", "minimalist"], [2.1, .9, .82]),
  sample("lund", "Lund armchair", "Chairs", "chair", "Sage green wool", "#91a082", 89000, ["modern", "scandinavian"], [.82, .8, .85]),
  sample("birch", "Birch coffee table", "Tables", "table", "Light oak", "#c99c6d", 49000, ["minimalist", "scandinavian"], [1.1, .6, .42]),
  sample("forma", "Forma sideboard", "Storage", "console", "Walnut", "#a47651", 119000, ["modern", "loft"], [1.6, .42, .74]),
  sample("milo", "Milo sofa", "Sofas", "sofa", "Sky blue cotton", "#96acb5", 219000, ["modern", "minimalist"], [1.7, .85, .78]),
  sample("nord", "Nord double bed", "Beds", "bed", "Natural linen", "#b9ae9e", 249000, ["scandinavian", "modern"], [1.7, 2.1, .95]),
  sample("alma", "Alma bookcase", "Storage", "shelf", "Natural oak", "#c49a6c", 69000, ["scandinavian", "loft"], [.87, .35, 1.8]),
  sample("nova", "Nova armchair", "Chairs", "chair", "Clay velvet", "#b67b62", 135000, ["classic", "loft"], [.87, .85, .84]),
  sample("linden", "Linden desk", "Tables", "desk", "Honey oak", "#bf936c", 79000, ["modern", "scandinavian"], [1.2, .62, .75]),
  sample("kaia", "Kaia sofa", "Sofas", "sofa", "Olive green cotton", "#868769", 345000, ["classic", "loft"], [2.25, .96, .88]),
  sample("alto", "Alto coffee table", "Tables", "table", "Dark walnut", "#795441", 74000, ["classic", "modern"], [.9, .55, .4]),
  sample("vela", "Vela double bed", "Beds", "bed", "Woven charcoal", "#777975", 279000, ["minimalist", "classic"], [1.9, 2.2, 1.1]),
];

export const products: Record<string, Product> = Object.fromEntries(samples.map(p => [p.id, p]));

export interface RecommendationRequest {
  room: Room;
  budget: number;
  style: Style | "";
  category: Category | "";
  query: string;
}

const ignore = new Set("a an and are can find for furniture fits give i in is living me my of please room show some that the to want with".split(" "));

function keywords(text: string) {
  return text.toLowerCase().split(/[^a-z0-9]+/).filter(w => w && !ignore.has(w))
    .map(w => w.replace(/s$/, "").replace(/^armchair$/, "chair").replace(/^couch$/, "sofa"));
}

// Local adapter for the discovery panel. No scores, NLP or network requests.
export function sampleRecommendations({ room, budget, style, category, query }: RecommendationRequest) {
  const words = keywords(query);
  return samples.filter(p => {
    if (category && p.category !== category || style && !p.styles.includes(style)) return false;
    if (p.price > budget || p.height > room.height) return false;
    if (!(p.width <= room.width && p.depth <= room.length ||
          p.depth <= room.width && p.width <= room.length)) return false;
    const tags = keywords([p.name, p.category, p.finish, ...p.styles].join(" "));
    return words.every(word => tags.includes(word));
  });
}
