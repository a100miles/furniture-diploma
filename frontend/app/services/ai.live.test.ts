// Live frontend/service integration. Skipped unless AULA_LIVE_AI_URL points at a running AI service:
//   AULA_LIVE_AI_URL=http://127.0.0.1:8001 npx vitest run app/services/ai.live.test.ts
import { beforeAll, describe, expect, it, vi } from "vitest";
import { invalidIndices } from "../../src/lib/geometry";
import type { PlacedItem } from "../../src/lib/types";
import { fitsAt } from "../state/edit";
import { products } from "./catalog";
import { catalogFor, compact, emptyProject, readProject, type Project } from "./projects";

// Read without Node typings: the app tsconfig targets the browser only.
const url = (globalThis as { process?: { env: Record<string, string | undefined> } }).process?.env.AULA_LIVE_AI_URL;

describe.skipIf(!url)("live AI service", () => {
  let ai: typeof import("./ai");
  const signal = () => AbortSignal.timeout(180000);

  beforeAll(async () => {
    vi.stubEnv("VITE_AI_URL", url!);
    vi.resetModules();
    ai = await import("./ai");
  });

  it("is ready", async () => {
    const health = await ai.health(signal());
    expect(health.ready).toBe(true);
  });

  it("adds a validated English set to the room and saves it", async () => {
    const results = await ai.recommend("Find a beige Scandinavian sofa and a coffee table for my 4 by 5 metre " +
      "living room. My budget is 300,000 tenge.", "", emptyProject, products, signal());
    expect(results.status).toBe("validated_set");
    // The TypeScript geometry must accept every placement the Python service validated.
    const catalog = { ...products };
    const items: PlacedItem[] = [];
    for (const [n, offer] of results.offers.entries()) {
      catalog[offer.item.id] = offer.item;
      expect(fitsAt(offer.item, offer.placement, emptyProject.room, items, catalog)).toBe(true);
      const { x, z, rotation } = offer.placement;
      items.push({ uid: `live-${n}`, item_id: offer.item.id, x, z, rotation });
    }
    const listings = Object.fromEntries(results.offers.map(o => [o.item.id, o.item.listing!]));
    const project: Project = { ...emptyProject, items, listings };
    const loaded = readProject(JSON.stringify(compact(project)));
    const registry = catalogFor(loaded);
    expect(invalidIndices(loaded.room, loaded.items, registry).size).toBe(0);
    expect(loaded.items.reduce((sum, i) => sum + registry[i.item_id].price, 0)).toBeLessThanOrEqual(300000);
    expect(registry[items[0].item_id].listing?.url).toMatch(/^https:\/\/mebel\.kz\//);
  }, 200000);

  it("answers a Russian request around a sample piece already in the room", async () => {
    const project: Project = { ...emptyProject, items: [{ uid: "s", item_id: "oslo", x: 2.5, z: .45, rotation: 0 }] };
    const results = await ai.recommend("Найди журнальный столик до 100 000 тенге", "", project, products, signal());
    expect(results.language).toBe("ru");
    expect(results.offers.length).toBeGreaterThan(0);
    for (const offer of results.offers) {
      expect(offer.item.price).toBeLessThanOrEqual(100000);
      expect(fitsAt(offer.item, offer.placement, project.room, project.items, { ...products, [offer.item.id]: offer.item }))
        .toBe(true);
    }
  }, 200000);
});
