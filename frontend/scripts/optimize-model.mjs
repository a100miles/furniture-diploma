// Makes a catalogue GLB small enough for the browser: fewer triangles, WebP textures of
// at most 1024 px, and meshopt compression. The shape keeps its size in metres.
import { Logger, NodeIO } from "@gltf-transform/core";
import { ALL_EXTENSIONS } from "@gltf-transform/extensions";
import { dedup, getBounds, meshopt, prune, simplify, textureCompress, weld } from "@gltf-transform/functions";
import { MeshoptDecoder, MeshoptEncoder, MeshoptSimplifier } from "meshoptimizer";
import sharp from "sharp";

/** Raise this when the steps below change: models made by older steps are then made again. */
export const RECIPE = 1;
/** Triangles a model may keep. Flat things need fewer. */
const TRIANGLES = { rug: 4000, picture: 1500, mirror: 3000, vase: 4000, plant: 4000, table_lamp: 8000, pendant: 8000 };
const LAMPS = ["floor_lamp", "table_lamp", "pendant"];

await Promise.all([MeshoptDecoder.ready, MeshoptEncoder.ready, MeshoptSimplifier.ready]);
const io = new NodeIO().registerExtensions(ALL_EXTENSIONS)
  .registerDependencies({ "meshopt.decoder": MeshoptDecoder, "meshopt.encoder": MeshoptEncoder });

function triangles(doc) {
  let count = 0;
  for (const mesh of doc.getRoot().listMeshes()) for (const p of mesh.listPrimitives()) {
    count += (p.getIndices() ?? p.getAttribute("POSITION")).getCount() / 3;
  }
  return count;
}

/** Every triangle of the model as { area, at, light, rgb }, with its colour from the texture in linear light. */
async function surface(doc) {
  const out = [], pictures = new Map();
  for (const node of doc.getRoot().listNodes()) {
    const matrix = node.getWorldMatrix();
    const world = ([x, y, z]) => [0, 1, 2].map(i => matrix[i] * x + matrix[4 + i] * y + matrix[8 + i] * z + matrix[12 + i]);
    for (const p of node.getMesh()?.listPrimitives() ?? []) {
      const material = p.getMaterial(), texture = material?.getBaseColorTexture();
      const factor = material?.getBaseColorFactor() ?? [1, 1, 1, 1];
      if (texture && !pictures.has(texture)) {
        pictures.set(texture, await sharp(texture.getImage()).resize(256, 256, { fit: "fill" }).removeAlpha().raw().toBuffer());
      }
      const pixels = pictures.get(texture), position = p.getAttribute("POSITION"), uv = p.getAttribute("TEXCOORD_0"), index = p.getIndices();
      const count = (index ?? position).getCount();
      for (let i = 0; i < count; i += 3) {
        const corners = [0, 1, 2].map(k => index ? index.getScalar(i + k) : i + k);
        const [a, b, c] = corners.map(v => world(position.getElement(v, [])));
        const u = b.map((v, k) => v - a[k]), v = c.map((w, k) => w - a[k]);
        const area = Math.hypot(u[1] * v[2] - u[2] * v[1], u[2] * v[0] - u[0] * v[2], u[0] * v[1] - u[1] * v[0]) / 2;
        let rgb = factor.slice(0, 3);
        if (pixels && uv) {
          const [s, t] = [0, 1].map(k => corners.reduce((sum, w) => sum + uv.getElement(w, [])[k], 0) / 3);
          const wrap = n => Math.min(255, Math.floor((n - Math.floor(n)) * 256));
          const at = (wrap(t) * 256 + wrap(s)) * 3;
          rgb = rgb.map((f, k) => f * (pixels[at + k] / 255) ** 2.2);
        }
        out.push({ area, at: a.map((w, k) => (w + b[k] + c[k]) / 3), light: rgb[0] * .21 + rgb[1] * .72 + rgb[2] * .07, rgb });
      }
    }
  }
  return out;
}

/** A small square picture without the empty margin around the product. */
export const thumbnail = data => sharp(data).trim({ background: "#fff", threshold: 12 })
  .resize(112, 112, { fit: "contain", background: "#fff" }).webp({ quality: 78 }).toBuffer();

const mean = (parts, value) => {
  const area = parts.reduce((sum, p) => sum + p.area, 0);
  return [0, 1, 2].map(k => parts.reduce((sum, p) => sum + p.area * value(p)[k], 0) / area);
};
const hex = rgb => "#" + rgb.map(v => Math.round(Math.min(1, v) ** (1 / 2.2) * 255).toString(16).padStart(2, "0")).join("");

/**
 * Returns the small GLB and what the planner needs to know about it: size in metres, the average
 * colour of its surface, and for a lamp where its light comes from and above what height it glows.
 */
export async function optimize(data, kind, credit) {
  const doc = await io.readBinary(new Uint8Array(data));
  doc.setLogger(new Logger(Logger.Verbosity.ERROR));
  const root = doc.getRoot(), scene = root.getDefaultScene() ?? root.listScenes()[0];
  const before = getBounds(scene);
  await doc.transform(dedup(), prune(), weld());
  const limit = TRIANGLES[kind] ?? 14000, count = triangles(doc);
  if (count > limit) await doc.transform(simplify({ simplifier: MeshoptSimplifier, ratio: limit / count, error: .003 }));

  const parts = await surface(doc);
  const { min, max } = before, size = max.map((v, i) => v - min[i]);
  // A bed's own colour is on its frame and headboard, not on the mattress.
  const frame = kind === "bed" ? parts.filter(p => Math.abs(p.at[0] - (min[0] + max[0]) / 2) > size[0] * .42 || p.at[2] < min[2] + size[2] * .12) : parts;
  const facts = { color: hex(mean(frame.length ? frame : parts, p => p.rgb)) };
  if (LAMPS.includes(kind)) {
    const high = p => (p.at[1] - min[1]) / size[1];
    const all = parts.reduce((sum, p) => sum + p.area, 0);
    const shade = parts.filter(p => p.light > .3 && (kind === "pendant" || high(p) > .5));
    const lit = shade.reduce((sum, p) => sum + p.area, 0) > all * .06;
    const at = mean(lit ? shade : parts.filter(p => kind === "pendant" ? high(p) < .3 : high(p) > .78), p => p.at);
    const middle = [(min[0] + max[0]) / 2, min[1], (min[2] + max[2]) / 2];
    facts.light = at.map((v, i) => +(v - middle[i]).toFixed(3));
    if (lit) facts.glow = +Math.min(...shade.map(high)).toFixed(3);
  }

  const webp = (slots, side, quality) => textureCompress({ encoder: sharp, targetFormat: "webp", slots, resize: [side, side], quality, effort: 5 });
  await doc.transform(
    webp(/^(baseColor|emissive)Texture$/, 1024, 82), webp(/^normalTexture$/, 1024, 86),
    webp(/^(metallicRoughness|occlusion)Texture$/, 512, 80),
    prune(), meshopt({ encoder: MeshoptEncoder, level: "medium", quantizePosition: 14, quantizeTexcoord: 13, quantizeNormal: 10 }),
  );
  const asset = root.getAsset();
  asset.copyright = credit;
  const after = getBounds(scene);
  if ([...after.min, ...after.max].some((v, i) => Math.abs(v - [...min, ...max][i]) > .004 + .004 * Math.max(...size))) {
    throw new Error(`the size changed from ${size.map(v => v.toFixed(3))} to ${after.max.map((v, i) => (v - after.min[i]).toFixed(3))}`);
  }
  return { glb: Buffer.from(await io.writeBinary(doc)), size: size.map(v => +v.toFixed(3)), triangles: Math.round(triangles(doc)), ...facts };
}
