import { describe, expect, it } from "vitest";
import { invalidIndices } from "../../src/lib/geometry";
import { products, sampleRecommendations, samples } from "../services/catalog";
import { emptyProject, readProject } from "../services/projects";
import { newItem, position } from "./edit";

const { room } = emptyProject;
const sofa = newItem(products.oslo, room, [], "first")!;

describe("sample catalog", () => {
  const request = { ...emptyProject, query: "", category: "" } as const;

  it("starts empty and shows all matching sample products", () => {
    expect(emptyProject.items).toHaveLength(0);
    expect(sampleRecommendations(request)).toEqual(samples);
  });

  it("combines category, style, budget and query constraints", () => {
    const filter = {
      ...request, budget: 100000, style: "modern", category: "Chairs",
      query: "Find furniture that fits a modern living room...",
    } as const;
    expect(sampleRecommendations(filter)).toEqual([products.lund]);
    expect(sampleRecommendations({ ...filter, budget: 88000 })).toEqual([]);
    expect(sampleRecommendations({ ...request, query: "unknown" })).toEqual([]);
  });

  it("checks ceiling height and considers both orientations", () => {
    const small = { ...room, width: 1, length: 2.2, height: 1.5 };
    const matches = sampleRecommendations({ ...request, room: small });
    expect(matches).toContain(products.oslo);
    expect(matches).not.toContain(products.alma);
    expect(newItem(products.oslo, small, [], "narrow")?.rotation).toBe(90);
  });
});

describe("project edits", () => {
  it("adds separate copies without stacking them", () => {
    const copy = newItem(products.oslo, room, [sofa], "second")!;
    expect(copy.uid).not.toBe(sofa.uid);
    expect(invalidIndices(room, [sofa, copy], products).size).toBe(0);
  });

  it("clamps rotated pieces to walls and rejects moves that cannot fit", () => {
    const rotated = position(sofa, room, -1, 0, 90);
    expect(rotated).toMatchObject({ x: .45, z: 1.05, rotation: 90 });
    expect(position(sofa, { ...room, length: 2 }, 1, 1, 90)).toBeNull();
    expect(newItem(products.oslo, { ...room, length: 1, width: 1 }, [], "large")).toBeNull();
  });

  it("round trips placements and preferences", () => {
    const project = { ...emptyProject, items: [sofa], style: "loft", budget: 420000 };
    expect(readProject(JSON.stringify(project))).toEqual(project);
  });

  it.each([
    { room: { ...room, width: -1 } }, { budget: 0 }, { items: [sofa, sofa] },
    { items: [{ ...sofa, item_id: "unavailable" }] }, { items: [{ ...sofa, rotation: 17 }] },
  ])("rejects invalid browser data %j", invalid => {
    expect(() => readProject(JSON.stringify({ ...emptyProject, ...invalid }))).toThrow();
  });
});

describe("catalogue browsing", () => {
  it("shows only pieces that fit the empty room in some orientation", async () => {
    const { fitsRoom } = await import("./useCatalog");
    expect(fitsRoom(products.oslo, room)).toBe(true);
    expect(fitsRoom(products.oslo, { ...room, width: 2, length: 2.2 })).toBe(true);   // turned 90°
    expect(fitsRoom(products.oslo, { ...room, width: 2, length: 2 })).toBe(false);
    expect(fitsRoom(products.alma, { ...room, height: 1.7 })).toBe(false);
  });
});
