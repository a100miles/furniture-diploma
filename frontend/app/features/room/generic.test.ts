import { describe, expect, it } from "vitest";
import { samples } from "../../services/catalog";
import { distortion, fit, genericFor, modelUrl, readIndex, type GenericModel } from "./generic";

const entry = (id: string, size: [number, number, number] = [1, 1, 1]): GenericModel => ({
  id, name: "Model", size, file: `${id}.glb`,
  page: "https://amazon-berkeley-objects.s3.amazonaws.com/index.html", license: "CC BY 4.0",
});

describe("generic model index", () => {
  it("keeps well-formed entries and drops the rest", () => {
    const index = readIndex({ models: {
      armchair: [entry("B07B4MRLRJ"), { ...entry("B07DBH52YB"), file: "../../secret.glb" }],
      sofa: [{ ...entry("B07B4M6CN1"), page: "https://example.com/" }],
      desk: [{ ...entry("B07HSJDN75"), license: "CC0" }],
      bed: [{ ...entry("B075Z8767S"), size: [1, -1, 2] }],
      lamp: [entry("B000000000")],
      coffee_table: "not a list",
    } });
    expect(Object.keys(index)).toEqual(["armchair"]);
    expect(index.armchair?.map(m => m.id)).toEqual(["B07B4MRLRJ"]);
    expect(readIndex(null)).toEqual({});
  });

  it("picks the model whose proportions need the least stretching", () => {
    const index = readIndex({ models: {
      sofa: [entry("B07B4M6CN1", [2.02, .83, .81]), entry("B072FVHS93", [1.78, .84, .97])],
      armchair: [entry("B07B4MRLRJ", [1, .84, .8])],
    } });
    const byId = Object.fromEntries(samples.map(p => [p.id, p]));
    expect(genericFor(byId.oslo, index)?.id).toBe("B07B4M6CN1");  // 2.1 x 0.9 sofa
    expect(genericFor({ ...byId.oslo, width: 1.7, depth: .95, height: .85 }, index)?.id).toBe("B072FVHS93");
    expect(genericFor(byId.lund, index)?.id).toBe("B07B4MRLRJ");
    expect(genericFor(byId.birch, index)).toBeUndefined();  // no coffee table installed
    expect(distortion(entry("x", [2, 1, 1]), { width: 2, height: 1, depth: 1 })).toBe(0);
    expect(modelUrl(entry("B07B4MRLRJ"))).toBe("/models/B07B4MRLRJ.glb");
  });
});

describe("fit", () => {
  it("stretches the model to the catalogue size and stands it on the floor", () => {
    const { scale, offset } = fit([-.74, 0, -.227], [.74, .506, .227], { width: 1.6, height: .5, depth: .4 });
    expect(scale[0] * 1.48).toBeCloseTo(1.6);
    expect(scale[1] * .506).toBeCloseTo(.5);
    expect(scale[2] * .454).toBeCloseTo(.4);
    offset.forEach(v => expect(v).toBeCloseTo(0));
  });

  it("re-centres a model whose box is not centred on its origin", () => {
    const { offset } = fit([-1.011, .01, -.42], [1.011, .833, .388], { width: 2, height: .8, depth: .9 });
    expect(offset[0]).toBeCloseTo(0);
    expect(offset[1]).toBeCloseTo(-.01);
    expect(offset[2]).toBeCloseTo(.016);
  });
});
