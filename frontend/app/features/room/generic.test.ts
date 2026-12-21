import { describe, expect, it } from "vitest";
import { samples } from "../../services/catalog";
import { fit, genericFor, modelUrl, readIndex } from "./generic";

const entry = (asset: string, turn = 0) => ({
  asset, turn, name: "Model", authors: ["Someone"], file: `${asset}/${asset}_1k.gltf`,
  page: `https://polyhaven.com/a/${asset}`, license: "CC0 1.0",
});

describe("generic model index", () => {
  it("keeps well-formed entries and drops the rest", () => {
    const index = readIndex({ models: {
      armchair: entry("modern_arm_chair_01"),
      coffee_table: entry("modern_coffee_table_01", 1),
      sofa: { ...entry("sofa_02"), file: "../../secret/sofa.gltf" },
      desk: { ...entry("desk"), page: "https://example.com/a/desk" },
      bed: { ...entry("bed"), turn: 4 },
      nightstand: { ...entry("side_table_01"), license: "CC BY" },
      lamp: entry("lamp"),
    } });
    expect(Object.keys(index).sort()).toEqual(["armchair", "coffee_table"]);
    expect(readIndex(null)).toEqual({});
    expect(readIndex({ models: "x" })).toEqual({});
  });

  it("maps planner products to their service category", () => {
    const index = readIndex({ models: { armchair: entry("chair"), coffee_table: entry("table") } });
    const byId = Object.fromEntries(samples.map(p => [p.id, p]));
    expect(genericFor(byId.lund, index)?.asset).toBe("chair");
    expect(genericFor(byId.birch, index)?.asset).toBe("table");
    expect(genericFor(byId.oslo, index)).toBeUndefined();  // sofas stay parametric
    expect(modelUrl(entry("chair"))).toBe("/models/chair/chair_1k.gltf");
  });
});

describe("fit", () => {
  const size = { width: 2, height: .5, depth: .4 };

  it("stretches the model's own axes to the catalogue size and stands it on the floor", () => {
    const { rotation, scale, offset } = fit([-1.22, 0, -.27], [1.22, .68, .25], 0, size);
    expect(rotation).toBe(0);
    expect(scale[0] * 2.44).toBeCloseTo(2);
    expect(scale[1] * .68).toBeCloseTo(.5);
    expect(scale[2] * .52).toBeCloseTo(.4);
    expect(offset[0]).toBeCloseTo(0);
    expect(offset[1]).toBeCloseTo(0);
    expect(offset[2]).toBeCloseTo(.01);  // re-centred: the model's box is not centred on its origin
  });

  it("swaps axes for a quarter turn so width still ends up on x", () => {
    // A table modelled with its long side on z.
    const { rotation, scale } = fit([-.3, 0, -.6], [.3, .39, .6], 1, { width: 1.1, height: .45, depth: .6 });
    expect(rotation).toBeCloseTo(Math.PI / 2);
    expect(scale[2] * 1.2).toBeCloseTo(1.1);  // local z becomes world x after the turn
    expect(scale[0] * .6).toBeCloseTo(.6);
    expect(scale[1] * .39).toBeCloseTo(.45);
  });
});
