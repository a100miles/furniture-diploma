import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { invalidIndices } from "../../src/lib/geometry";
import { arranged, fitsAt, newItem } from "../state/edit";
import { products } from "./catalog";
import { checkListing, listingProduct, swatch, type Listing } from "./listing";
import { catalogFor, compact, emptyProject, readProject } from "./projects";
import { flat } from "./apartment.fixture";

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
    // The sofa's back-left corner reaches 2 cm into the strip in front of the default window.
    expect(fitsAt(sofa, spot, room, [], catalog)).toBe(false);
    const bare = { ...room, windows: [] };
    expect(fitsAt(sofa, spot, bare, [], catalog)).toBe(true);
    const taken = [{ uid: "s", item_id: "oslo", x: 1.2, z: .5, rotation: 0 }];
    expect(fitsAt(sofa, spot, bare, taken, catalog)).toBe(false);
    expect(fitsAt(sofa, { ...spot, x: .5 }, bare, [], catalog)).toBe(false);          // through the wall
    expect(fitsAt(sofa, { ...spot, rotation: 45 }, bare, [], catalog)).toBe(false);
    expect(fitsAt(sofa, spot, { ...bare, height: .8 }, [], catalog)).toBe(false);
    const door = { ...bare, doors: [{ wall: "back" as const, offset: 1, width: .9 }] };
    expect(fitsAt(sofa, spot, door, [], catalog)).toBe(false);
  });
});

describe("automatic arrangement", () => {
  const bare = { ...room, windows: [] };
  const items = [{ uid: "a", item_id: "oslo", x: 1.2, z: 2, rotation: 0 },
    { uid: "b", item_id: "birch", x: 3, z: 3, rotation: 0 }];

  it("moves every piece or none", () => {
    const spots = [{ item_id: "a", x: 2.5, z: .45, rotation: 0 }, { item_id: "b", x: 2.5, z: 1.6, rotation: 90 }];
    expect(arranged(bare, items, products, spots, [])).toEqual({ items: [
      { uid: "a", item_id: "oslo", x: 2.5, z: .45, rotation: 0 },
      { uid: "b", item_id: "birch", x: 2.5, z: 1.6, rotation: 90 }] });
    expect(arranged(bare, items, products, spots.slice(0, 1), [])).toEqual({ missing: [items[1]] });
    expect(arranged(bare, items, products, spots, ["b"])).toEqual({ missing: [items[1]] });
  });

  it("rejects a layout that fails the planner's own checks", () => {
    const stacked = [{ item_id: "a", x: 2.5, z: .45, rotation: 0 }, { item_id: "b", x: 2.5, z: .45, rotation: 0 }];
    expect(arranged(bare, items, products, stacked, [])).toEqual({ invalid: true });
    const door = { ...bare, doors: [{ wall: "back" as const, offset: 2.5, width: .9 }] };
    const apart = [{ item_id: "a", x: 2.5, z: .45, rotation: 0 }, { item_id: "b", x: 2.5, z: 2, rotation: 0 }];
    expect(arranged(door, items, products, apart, [])).toEqual({ invalid: true });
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
      budget: 600000, room: { ...room, windows: [{ wall: "left", offset: 2, width: 2.2, sill: .58, clearance: .5 }] } });
    expect(body.existing).toEqual([{ item_id: "lund", x: 1, z: 1, rotation: 90, width: .82, depth: .8, height: .85,
      price_kzt: 89000, category: "armchair" }]);
    expect(results).toMatchObject({ status: "validated_set", language: "ru", budget: 300000, advice: "Leave a walkway." });
    expect(results.offers[0].item).toEqual(sofa);
    expect(results.offers[0].placement).toMatchObject({ x: 2.5, z: .46, rotation: 0 });
  });

  it("passes the chosen store and deducts purchases in other rooms exactly once", async () => {
    const fetch = stub(200, response);
    const item = { uid: "a", item_id: "lund", x: 1, z: 1, rotation: 0 };
    const project = { ...emptyProject, apartment: { plan: flat, focus: "room1",
      visited: { room2: { room, items: [item] } } } };
    await ai.recommend("диван", "", project, products, new AbortController().signal, undefined, "lifedeco_kz");
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toMatchObject({
      budget: emptyProject.budget - products.lund.price, source: "lifedeco_kz", existing: [],
    });
  });

  it("previews a room from the chosen seller, retaining the exact listing and checking its price", async () => {
    const fetch = stub(200, response);
    const plan = await ai.furnishPlan(emptyProject, "sofa", new AbortController().signal, "mebel_kz");
    expect(JSON.parse(fetch.mock.calls[0][1].body).source).toBe("mebel_kz");
    expect(plan.plan.listings?.[listing.id]).toEqual(listing);
    expect(plan.total).toBe(listing.price_kzt);
    expect(readProject(JSON.stringify(plan.plan)).items[0].item_id).toBe(listing.id);
    await expect(ai.furnishPlan({ ...emptyProject, budget: 100000 }, "sofa", new AbortController().signal, "mebel_kz"))
      .rejects.toThrow("budget");
    await expect(ai.furnishPlan(emptyProject, "sofa", new AbortController().signal, "lifedeco_kz"))
      .rejects.toThrow("store");
  });

  it("asks the service to arrange every piece by size and kind and checks the answer", async () => {
    const items = [{ uid: "u1", item_id: "oslo", x: 1, z: 1, rotation: 0 },
      { uid: "u2", item_id: sofa.id, x: 3, z: 3, rotation: 0 }];
    const project = { ...emptyProject, items, listings: { [sofa.id]: listing } };
    const placements = [{ item_id: "u1", x: 2, z: .45, rotation: 0, relationships: [] },
      { item_id: "u2", x: 2, z: 3, rotation: 180, relationships: [] }];
    const fetch = stub(200, { status: "validated_set", placements, unplaced: [], warnings: [], references: [] });
    const result = await ai.arrangeRoom(project, catalogFor(project), new AbortController().signal);
    const [url, init] = fetch.mock.calls[0];
    expect(url).toBe("http://ai.test/v1/layout");
    expect(JSON.parse(init.body).pieces).toEqual([
      { id: "u1", category: "sofa", width: 2.1, depth: .9, height: .82 },
      { id: "u2", category: "sofa", width: 2.01, depth: .92, height: .89 }]);
    expect(result).toEqual({ placements, unplaced: [] });
    stub(200, { placements: [{ ...placements[0], item_id: "someone-else" }], unplaced: [] });
    await expect(ai.arrangeRoom(project, catalogFor(project), new AbortController().signal))
      .rejects.toThrow("unexpected layout");
  });

  it("sends the preview to the floor plan CNN and reads rooms in its pixels", async () => {
    const door = { kind: "door", wall: "right", centre: .4, span: .2, guessed: true };
    const plan = { model: "DeepFloorplan", image_width: 600, image_height: 400, warnings: ["Check sizes."],
      scale: { metres_per_pixel: .02, source: "printed", labels_used: 2, doors_used: 0, confidence: "high", basis: "Read from 2 printed room sizes." },
      rooms: [{ id: "r1", type: "bedroom", x: 10, y: 20, width: 150, height: 200, rectangular: true,
        width_m: 3, length_m: 4, printed: true, openings: [door, { ...door, kind: "window", wall: "back" }] }] };
    const fetch = stub(200, plan);
    const result = await ai.recognizeFloorPlan("data:image/png;base64,AAAA", 600, 400, new AbortController().signal);
    const [url, init] = fetch.mock.calls[0];
    expect(url).toBe("http://ai.test/v1/floorplan");
    expect(JSON.parse(init.body)).toEqual({ image: "data:image/png;base64,AAAA" });
    expect(result.scale).toEqual({ metresPerPixel: .02, source: "printed", confidence: "high", basis: "Read from 2 printed room sizes." });
    expect(result.rooms[0]).toMatchObject({ x: 10, y: 20, width: 150, height: 200, type: "bedroom", widthM: 3,
      lengthM: 4, printed: true, entrance: { wall: "right", fraction: .4, span: .2 } });
    expect(result.rooms[0].openings).toHaveLength(2);
    stub(200, { ...plan, image_width: 599 });
    await expect(ai.recognizeFloorPlan("x", 600, 400, new AbortController().signal)).rejects.toThrow("unexpected");
    stub(200, { ...plan, rooms: [{ ...plan.rooms[0], openings: [{ ...door, wall: "up" }] }] });
    await expect(ai.recognizeFloorPlan("x", 600, 400, new AbortController().signal)).rejects.toThrow("unexpected");
  });

  it("recreates the whole apartment and checks the answer", async () => {
    const answer = { ...flat, model: "dfp", warnings: ["Check one wall."], image: { x: 10, y: 12, metres_per_pixel: .01 },
      scale: { metres_per_pixel: .01, source: "printed", confidence: "medium", basis: "Read from printed room sizes." } };
    const fetch = stub(200, answer);
    const result = await ai.recreateApartment("data:image/png;base64,AAAA", new AbortController().signal);
    expect(fetch.mock.calls[0][0]).toBe("http://ai.test/v1/apartment");
    expect(result.flat.rooms.map(r => r.name)).toEqual(["Living Room", "Bedroom", "Closet"]);
    expect(result.image).toEqual({ x: 10, y: 12, metresPerPixel: .01 });
    expect(result.scale.source).toBe("printed");
    stub(200, { ...answer, walls: "none" });
    await expect(ai.recreateApartment("x", new AbortController().signal)).rejects.toThrow("unexpected apartment");
  });

  it("browses the catalogue without the model, one request per kind, interleaved", async () => {
    const shelf = { ...listing, id: "mebel_kz:T-2", external_id: "T-2", category: "bookshelf" as const };
    const wardrobe = { ...listing, id: "mebel_kz:T-3", external_id: "T-3", category: "wardrobe" as const };
    const fetch = vi.fn().mockImplementation((url: string) => {
      const kind = new URL(url).searchParams.get("category");
      const rows = kind === "bookshelf" ? [shelf, wardrobe] : kind === "wardrobe" ? [wardrobe] : [];
      return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(rows) });
    });
    vi.stubGlobal("fetch", fetch);
    const items = await ai.browseCatalog("", "Storage", 500000, new AbortController().signal);
    expect(fetch).toHaveBeenCalledTimes(4);
    const first = new URL(fetch.mock.calls[0][0]);
    expect(first.pathname).toBe("/v1/catalog");
    expect(Object.fromEntries(first.searchParams)).toEqual({ q: "storage shelf wardrobe", limit: "10",
      max_price: "500000", category: "bookshelf" });
    expect(items.map(i => i.id)).toEqual(["mebel_kz:T-2", "mebel_kz:T-3"]);
    stub(200, [{ ...listing, url: "https://example.com/x" }]);
    await expect(ai.browseCatalog("sofa", "", 500000, new AbortController().signal)).rejects.toThrow("invalid product");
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
