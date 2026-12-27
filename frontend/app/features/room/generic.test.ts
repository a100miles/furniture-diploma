import { describe, expect, it } from "vitest";
import { Box3, BoxGeometry, Group, Mesh } from "three";
import { footprint } from "../../../src/lib/geometry";
import { samples } from "../../services/catalog";
import { createModel, genericModel } from "./model";
import { NEUTRAL } from "../../services/listing";
import { colorGap, distortion, fit, genericFor, modelUrl, readDecor, readIndex, type GenericModel } from "./generic";

const entry = (id: string, size: [number, number, number] = [1, 1, 1]): GenericModel => ({
  id, name: "Model", size, file: `${id}.glb`,
  page: "https://amazon-berkeley-objects.s3.amazonaws.com/index.html", license: "CC BY 4.0",
});

describe("generic model index", () => {
  it("prefers the room's style among models of a similar size, but not at any price", () => {
    const loft = { ...entry("B07J2JGT7Y", [2.04, .94, .98]), styles: ["loft"] };
    const modern = { ...entry("B07B4M6CN1", [2.1, .82, .9]), styles: ["modern"] };
    const corner = { ...entry("B07B4MYQM6", [3, .86, 2]), styles: ["loft"] };
    const index = readIndex({ models: { sofa: [corner, loft, modern] } });
    expect(genericFor(samples[0], index, "loft")).toBe(loft);
    expect(genericFor(samples[0], index, "modern")).toBe(modern);
    expect(genericFor(samples[0], index, "minimalist")).toBe(modern);
    // A corner sofa stays a corner sofa in every style.
    expect(genericFor({ ...samples[0], width: 2.9, depth: 1.9 }, index, "modern")).toBe(corner);
  });

  it("takes the model in the listed colour when the sizes are alike", () => {
    const green = { ...entry("B075X4F3PF", [1.9, .8, .9]), color: "#2f4433" };
    const beige = { ...entry("B071SLGYB3", [1.9, .82, .9]), color: "#c9bda8" };
    const index = readIndex({ models: { sofa: [green, beige] } });
    const sofa = { ...samples[0], width: 1.9, height: .8, depth: .9 };
    expect(genericFor({ ...sofa, color: "#d8c7a9" }, index)).toBe(beige);
    expect(genericFor({ ...sofa, color: "#8d9b78" }, index)).toBe(green);
    expect(genericFor({ ...sofa, color: NEUTRAL }, index)).toBe(green);  // colour not listed: size alone
    expect(colorGap("#a3a39c", "#a3a39c")).toBe(0);
    expect(colorGap("#ece9e0", "#45453f")).toBeGreaterThan(colorGap("#ece9e0", "#a3a39c"));
  });

  it("reads decor apart from furniture, so that neither can stand in for the other", () => {
    const data = { models: { rug: [entry("B07HSM29ST", [2.4, .015, 1.5])] }, decor: { rug: [entry("B07HSM29ST", [2.4, .015, 1.5])], sofa: [entry("B07B4M6CN1")] } };
    expect(readIndex(data)).toEqual({});
    expect(Object.keys(readDecor(data))).toEqual(["rug"]);
  });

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
  it.each([0, 90, 180, 270])("keeps model vertices inside the rotated catalogue footprint at %i°", rotation => {
    const source = new Group();
    const mesh = new Mesh(new BoxGeometry(2, 1, .7));
    mesh.position.set(.4, .5, -.3);
    source.add(mesh);
    const item = { ...samples[0], width: 4.18, depth: .95 };
    const first = genericModel(source, item);
    first.position.set(12, 0, 20);
    first.updateMatrixWorld();
    const spot = { x: 2.5, z: 2.5, rotation, item_id: item.id };
    const rect = footprint(item, spot);
    for (const visual of [genericModel(source, { ...item }), createModel(item)]) {
      const placed = new Group();
      placed.position.set(spot.x, 0, spot.z);
      placed.rotation.y = -rotation * Math.PI / 180;
      placed.add(visual);
      placed.updateMatrixWorld();
      const box = new Box3().setFromObject(placed, true);
      expect(box.min.x).toBeCloseTo(rect.x0, 6);
      expect(box.max.x).toBeCloseTo(rect.x1, 6);
      expect(box.min.z).toBeCloseTo(rect.z0, 6);
      expect(box.max.z).toBeCloseTo(rect.z1, 6);
      expect(box.min.y).toBeCloseTo(0, 6);
      expect(box.max.y).toBeCloseTo(item.height, 6);
    }
  });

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
