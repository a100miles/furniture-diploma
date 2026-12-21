#!/usr/bin/env node
// Download the generic CC0 models listed in scripts/generic-models.json from
// Poly Haven (1k glTF) into public/models/<asset>/ and write public/models/index.json.
// Every file is checked against the size and MD5 the Poly Haven API publishes.
// The planner works without them: it draws parametric shapes until this has run.
//
//   npm run models              download, verify, check orientation
//   npm run models -- --inspect only report bounds (when choosing a turn)
//
// Poly Haven asks automated clients for a unique User-Agent; this one names the
// project, not a person.
import { createHash } from "node:crypto";
import { mkdir, readFile, rename, writeFile } from "node:fs/promises";
import { dirname, join, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, "..", "public", "models");
const API = "https://api.polyhaven.com";
const AGENT = "aula-furniture-planner/1.0 (+https://github.com/a100miles/furniture-diploma)";
const RESOLUTION = "1k";

async function get(url, as = "json") {
  const response = await fetch(url, { headers: { "User-Agent": AGENT } });
  if (!response.ok) throw new Error(`${url}: HTTP ${response.status}`);
  return as === "json" ? response.json() : Buffer.from(await response.arrayBuffer());
}

/** A relative path inside the asset folder, never above it. */
function inside(folder, name) {
  if (!/^[A-Za-z0-9_.\-/]+$/.test(name) || name.split("/").some(part => part === ".." || part === "")) {
    throw new Error(`unsafe file name ${name}`);
  }
  const path = resolve(folder, name);
  if (!path.startsWith(folder + sep)) throw new Error(`unsafe file name ${name}`);
  return path;
}

async function download(folder, name, file) {
  if (!file.url.startsWith("https://dl.polyhaven.org/")) throw new Error(`unexpected host for ${name}`);
  const path = inside(folder, name);
  try {
    const old = await readFile(path);
    if (old.length === file.size && createHash("md5").update(old).digest("hex") === file.md5) return "kept";
  } catch { /* not downloaded yet */ }
  const data = await get(file.url, "bytes");
  if (data.length !== file.size || createHash("md5").update(data).digest("hex") !== file.md5) {
    throw new Error(`${name}: size or MD5 does not match the Poly Haven listing`);
  }
  await mkdir(dirname(path), { recursive: true });
  await writeFile(path + ".part", data);
  await rename(path + ".part", path);
  return "fetched";
}

// Column-major 4x4 helpers for node transforms.
function multiply(a, b) {
  const out = new Array(16).fill(0);
  for (let c = 0; c < 4; c++) for (let r = 0; r < 4; r++) {
    for (let k = 0; k < 4; k++) out[c * 4 + r] += a[k * 4 + r] * b[c * 4 + k];
  }
  return out;
}

function local(node) {
  if (node.matrix) return node.matrix;
  const [x, y, z, w] = node.rotation ?? [0, 0, 0, 1];
  const [sx, sy, sz] = node.scale ?? [1, 1, 1];
  const [tx, ty, tz] = node.translation ?? [0, 0, 0];
  return [
    (1 - 2 * (y * y + z * z)) * sx, 2 * (x * y + z * w) * sx, 2 * (x * z - y * w) * sx, 0,
    2 * (x * y - z * w) * sy, (1 - 2 * (x * x + z * z)) * sy, 2 * (y * z + x * w) * sy, 0,
    2 * (x * z + y * w) * sz, 2 * (y * z - x * w) * sz, (1 - 2 * (x * x + y * y)) * sz, 0,
    tx, ty, tz, 1,
  ];
}

/** Model bounds in metres from the POSITION min/max that glTF requires. */
function bounds(gltf) {
  const lo = [Infinity, Infinity, Infinity], hi = [-Infinity, -Infinity, -Infinity];
  const visit = (index, parent) => {
    const node = gltf.nodes[index];
    const world = multiply(parent, local(node));
    for (const primitive of node.mesh === undefined ? [] : gltf.meshes[node.mesh].primitives) {
      const { min, max } = gltf.accessors[primitive.attributes.POSITION];
      for (let i = 0; i < 8; i++) {
        const p = [i & 1 ? max[0] : min[0], i & 2 ? max[1] : min[1], i & 4 ? max[2] : min[2]];
        for (let a = 0; a < 3; a++) {
          const v = world[a] * p[0] + world[4 + a] * p[1] + world[8 + a] * p[2] + world[12 + a];
          lo[a] = Math.min(lo[a], v);
          hi[a] = Math.max(hi[a], v);
        }
      }
    }
    for (const child of node.children ?? []) visit(child, world);
  };
  const identity = [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1];
  for (const index of gltf.scenes[gltf.scene ?? 0].nodes) visit(index, identity);
  return hi.map((v, a) => +(v - lo[a]).toFixed(3));
}

const inspect = process.argv.includes("--inspect");
const manifest = JSON.parse(await readFile(join(here, "generic-models.json"), "utf8"));
const installed = {};
for (const [category, { asset, turn }] of Object.entries(manifest.models)) {
  if (!/^[A-Za-z0-9_]+$/.test(asset)) throw new Error(`bad asset id ${asset}`);
  const [info, files] = await Promise.all([get(`${API}/info/${asset}`), get(`${API}/files/${asset}`)]);
  const entry = files.gltf?.[RESOLUTION]?.gltf;
  if (!entry) throw new Error(`${asset}: no ${RESOLUTION} glTF`);
  const folder = join(root, asset);
  const main = `${asset}_${RESOLUTION}.gltf`;
  const results = [await download(folder, main, entry)];
  for (const [name, file] of Object.entries(entry.include ?? {})) results.push(await download(folder, name, file));
  const size = bounds(JSON.parse(await readFile(join(folder, main), "utf8")));
  // Poly Haven lists width, depth, height (Blender X, Y, Z) in mm; glTF is x, height, z.
  const [w, d, h] = info.dimensions.map(v => v / 1000);
  const listed = turn % 2 ? [d, h, w] : [w, h, d];
  if (!inspect && size.some((v, i) => Math.abs(v - listed[i]) > .03 + listed[i] * .03)) {
    throw new Error(`${asset}: glTF bounds ${size} do not match the listed ${listed} for turn ${turn}`);
  }
  installed[category] = {
    asset, turn, name: info.name, authors: Object.keys(info.authors ?? {}), size,
    file: `${asset}/${main}`, page: `https://polyhaven.com/a/${asset}`, license: "CC0 1.0",
  };
  console.log(`${category}: ${asset} (${results.filter(r => r === "fetched").length} fetched, ` +
    `${results.filter(r => r === "kept").length} kept), bounds ${size.join(" x ")} m`);
}
await mkdir(root, { recursive: true });
await writeFile(join(root, "index.json"), JSON.stringify({
  source: "Poly Haven", license: manifest.license, fetched_at: new Date().toISOString(), models: installed,
}, null, 2) + "\n");
console.log(`Wrote ${join(root, "index.json")}`);
