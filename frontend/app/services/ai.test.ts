import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { invalidIndices } from "../../src/lib/geometry";
import { fitsAt, newItem } from "../state/edit";
import { products } from "./catalog";
import { checkListing, listingProduct, swatch, type Listing } from "./listing";
import { catalogFor, compact, emptyProject, readProject } from "./projects";

// A test record in the shape the AI service returns. Not a real listing.
const listing: Listing = {
  id: "mebel_kz:T-1", source: "mebel_kz", external_id: "T-1", category: "sofa", subcategory: "Прямые диваны",
  name: "Тестовый диван Бежевый", width: 2.01, depth: .92, height: .89, price_kzt: 229000, color: "Бежевый",
  material: null, style: null, url: "https://mebel.kz/product/test-sofa", image_url: null, available: null,
  collected_at: "2026-10-23T17:11:41Z",
};
const sofa = listingProduct(listing);
const { room } = emptyProject;

describe("marketplace listings", () => {
  it("become planner products with real dimensions, price and identity", () => {
    expect(sofa).toMatchObject({ id: "mebel_kz:T-1", price: 229000, width: 2.01, depth: .92, height: .89,
      category: "Sofas", model: "sofa", finish: "Бежевый", color: swatch("Бежевый"), listing });
    expect(swatch("Бежевый")).not.toBe(swatch(null));
    expect(listingProduct({ ...listing, category: "wardrobe" })).toMatchObject({ category: "Storage", model: "shelf" });
  });

  it.each([
    { url: "https://example.com/sofa" }, { url: "http://mebel.kz/x" }, { id: "mebel_kz:other" },
    { source: "shop" }, { category: "lamp" }, { price_kzt: 1.5 }, { price_kzt: 0 }, { width: 0 }, { height: 9 },
    { name: " " }, { image_url: "http://cdn.example/x.jpg" }, { collected_at: "yesterday" }, { available: "yes" },
  ])("rejects an invalid listing %j", change => {
    expect(() => checkListing({ ...listing, ...change } as unknown as Listing)).toThrow();
  });
});

describe("saved projects with real products", () => {
  const placed = newItem(sofa, room, [], "real", catalogFor({ listings: { [sofa.id]: listing } }))!;

  it("loads browser saves made before real products existed", () => {
    const legacy = { room, budget: 600000, style: "", items: [{ uid: "a", item_id: "oslo", x: 2.5, z: 2, rotation: 0 }] };
    expect(readProject(JSON.stringify(legacy))).toEqual({ ...legacy, listings: {} });
  });

  it("round trips a real product snapshot with its placement", () => {
    const project = { ...emptyProject, items: [placed], listings: { [sofa.id]: listing } };
    const loaded = readProject(JSON.stringify(project));
    expect(loaded).toEqual(project);
    expect(catalogFor(loaded)[sofa.id]).toEqual(sofa);
  });

  it.each([
    { items: [{ uid: "x", item_id: "mebel_kz:T-1", x: 1, z: 1, rotation: 0 }] },            // snapshot missing
    { listings: { "mebel_kz:T-1": { ...listing, price_kzt: -5 } } },                       // corrupted snapshot
    { listings: { "mebel_kz:T-2": listing } },                                             // key mismatch
    { listings: { oslo: { ...listing, id: "oslo" } } },                                    // shadows a sample
    { listings: [] },
  ])("rejects inconsistent snapshots %#", invalid => {
    expect(() => readProject(JSON.stringify({ ...emptyProject, ...invalid }))).toThrow();
  });

  it("drops snapshots no placed piece uses when saving", () => {
    const project = { ...emptyProject, items: [], listings: { [sofa.id]: listing } };
    expect(compact(project).listings).toEqual({});
  });
});

describe("adding recommendations to the room", () => {
  const catalog = { ...products, [sofa.id]: sofa };

  it("uses the listing's real footprint", () => {
    const item = newItem(sofa, room, [], "first", catalog)!;
    expect(item.item_id).toBe("mebel_kz:T-1");
    const copy = newItem(sofa, room, [item], "second", catalog)!;
    expect(invalidIndices(room, [item, copy], catalog).size).toBe(0);
  });

  it("accepts a suggested spot only while it is still free", () => {
    const spot = { item_id: sofa.id, x: 1.005, z: .46, rotation: 0 };
    expect(fitsAt(sofa, spot, room, [], catalog)).toBe(true);
    const taken = [{ uid: "s", item_id: "oslo", x: 1.2, z: .5, rotation: 0 }];
    expect(fitsAt(sofa, spot, room, taken, catalog)).toBe(false);
    expect(fitsAt(sofa, { ...spot, x: .5 }, room, [], catalog)).toBe(false);          // through the wall
    expect(fitsAt(sofa, { ...spot, rotation: 45 }, room, [], catalog)).toBe(false);
    expect(fitsAt(sofa, spot, { ...room, height: .8 }, [], catalog)).toBe(false);
    const door = { ...room, doors: [{ wall: "back" as const, offset: 1, width: .9 }] };
    expect(fitsAt(sofa, spot, door, [], catalog)).toBe(false);
  });
});

describe("AI service client", () => {
  let ai: typeof import("./ai");
  const response = {
    source: "mebel_kz", status: "validated_set", question: null, advice: "Leave a walkway.", warnings: ["w"],
    references: [{ source: "design", source_id: "clearance", collection: "design", kind: "project-guidance", snippet: "…" }],
    budget_kzt: 300000, remaining_kzt: 300000, intent: { language: "ru" },
    results: [{ product: listing, reasons: ["Цвет · Бежевый"], reference: {},
      placement: { item_id: listing.id, x: 2.5, z: .46, rotation: 0, width: 2.01, depth: .92, height: .89,
        relationships: [], validation: "validated" } }],
  };

  beforeAll(async () => {
    vi.stubEnv("VITE_AI_URL", "http://ai.test/");
    vi.resetModules();
    ai = await import("./ai");
  });
  afterEach(() => vi.unstubAllGlobals());

  function stub(status: number, body: unknown) {
    const fetch = vi.fn().mockResolvedValue({ ok: status < 400, status,
      json: () => typeof body === "string" ? Promise.reject(new SyntaxError(body)) : Promise.resolve(body) });
    vi.stubGlobal("fetch", fetch);
    return fetch;
  }

  it("sends the planner state and reads grounded offers", async () => {
    const fetch = stub(200, response);
    const project = { ...emptyProject, style: "" as const,
      items: [{ uid: "a", item_id: "lund", x: 1, z: 1, rotation: 90 }] };
    const results = await ai.recommend("бежевый диван", "Sofas", project, products, new AbortController().signal, "диван");
    const [url, init] = fetch.mock.calls[0];
    const body = JSON.parse(init.body);
    expect(url).toBe("http://ai.test/v1/recommendations");
    expect(body).toMatchObject({ query: "бежевый диван", previous_query: "диван", category: "Sofas", style: null,
      budget: 600000, room: { ...room, windows: [] } });
    expect(body.existing).toEqual([{ item_id: "lund", x: 1, z: 1, rotation: 90, width: .82, depth: .8, height: .85,
      price_kzt: 89000, category: "armchair" }]);
    expect(results).toMatchObject({ status: "validated_set", language: "ru", budget: 300000, advice: "Leave a walkway." });
    expect(results.offers[0].item).toEqual(sofa);
    expect(results.offers[0].placement).toMatchObject({ x: 2.5, z: .46, rotation: 0 });
  });

  it("shows the service's explanation for errors", async () => {
    stub(503, { detail: "No market_kz catalogue is indexed. Import an authorized snapshot first." });
    await expect(ai.recommend("sofa", "", emptyProject, products, new AbortController().signal))
      .rejects.toThrow("No market_kz catalogue is indexed");
    stub(422, { detail: [{ loc: ["body", "query"] }] });
    await expect(ai.recommend("1", "", emptyProject, products, new AbortController().signal))
      .rejects.toThrow("Check your request and room settings.");
    stub(502, "<html>");
    await expect(ai.recommend("sofa", "", emptyProject, products, new AbortController().signal))
      .rejects.toBeInstanceOf(ai.ServiceError);
  });

  it("rejects responses with products or placements it cannot verify", async () => {
    stub(200, { ...response, results: [{ ...response.results[0], product: { ...listing, url: "https://evil.test" } }] });
    await expect(ai.recommend("sofa", "", emptyProject, products, new AbortController().signal))
      .rejects.toThrow("invalid product");
    stub(200, { ...response, results: [{ ...response.results[0],
      placement: { ...response.results[0].placement, item_id: "other" } }] });
    await expect(ai.recommend("sofa", "", emptyProject, products, new AbortController().signal))
      .rejects.toThrow("unexpected placement");
  });

  it("lets network failures and cancellations through for the caller to handle", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));
    await expect(ai.recommend("sofa", "", emptyProject, products, new AbortController().signal))
      .rejects.toBeInstanceOf(TypeError);
  });
});
