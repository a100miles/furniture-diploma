#!/usr/bin/env node
// Download the generic models listed in scripts/generic-models.json from
// Amazon Berkeley Objects (ABO, CC BY 4.0) into public/models/<id>.glb and
// write public/models/index.json for the planner.
//
//   npm run models              download and verify
//   npm run models -- --pin     also record the MD5 of models added to the manifest
//
// Every file must match the manifest's size and pinned MD5, which must also equal
// the S3 ETag. The model's bounds (read from the GLB) must match the manifest's
// ABO extents, so a model can only be used the way the planner expects. The
// planner works without these files: it draws parametric shapes until this has run.
import { createHash } from "node:crypto";
import { mkdir, readFile, rename, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, "..", "public", "models");
const BASE = "https://amazon-berkeley-objects.s3.amazonaws.com/3dmodels/original/";
const AGENT = "aula-furniture-planner/1.0 (+https://github.com/a100miles/furniture-diploma)";
const pin = process.argv.includes("--pin");
const md5 = data => createHash("md5").update(data).digest("hex");

async function request(url, method = "GET") {
  const response = await fetch(url, { method, headers: { "User-Agent": AGENT } });
  if (!response.ok) throw new Error(`${url}: HTTP ${response.status}`);
  return response;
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

/** The JSON chunk of a GLB file. */
function glbJson(data) {
  if (data.readUInt32LE(0) !== 0x46546c67 || data.readUInt32LE(16) !== 0x4e4f534a) throw new Error("not a GLB file");
  return JSON.parse(data.subarray(20, 20 + data.readUInt32LE(12)).toString("utf8"));
}

/** Model min and max in metres from the POSITION min/max that glTF requires. */
export function bounds(gltf) {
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
  return { min: lo, max: hi };
}

const manifestPath = join(here, "generic-models.json");
const manifest = JSON.parse(await readFile(manifestPath, "utf8"));
const installed = {};
let pinned = 0;
await mkdir(root, { recursive: true });
for (const [category, models] of Object.entries(manifest.models)) {
  installed[category] = [];
  for (const model of models) {
    if (!/^[A-Z0-9]{10}$/.test(model.id) || model.path !== `${model.id.at(-1)}/${model.id}.glb`) {
      throw new Error(`bad model entry ${model.id}`);
    }
    const path = join(root, `${model.id}.glb`);
    let data = await readFile(path).catch(() => null);
    let status = "kept";
    if (!data || data.length !== model.bytes || (model.md5 && md5(data) !== model.md5)) {
      const etag = (await request(BASE + model.path, "HEAD")).headers.get("etag")?.replaceAll('"', "");
      data = Buffer.from(await (await request(BASE + model.path)).arrayBuffer());
      if (data.length !== model.bytes) throw new Error(`${model.id}: size ${data.length}, manifest ${model.bytes}`);
      if (etag && /^[0-9a-f]{32}$/.test(etag) && etag !== md5(data)) throw new Error(`${model.id}: MD5 differs from the S3 ETag`);
      if (!model.md5 && !pin) throw new Error(`${model.id}: no pinned MD5; run with --pin to record it`);
      if (model.md5 && md5(data) !== model.md5) throw new Error(`${model.id}: MD5 differs from the manifest`);
      await writeFile(path + ".part", data);
      await rename(path + ".part", path);
      status = "fetched";
    }
    if (!model.md5) { model.md5 = md5(data); pinned++; }
    const { min, max } = bounds(glbJson(data));
    const size = max.map((v, i) => +(v - min[i]).toFixed(3));
    if (size.some((v, i) => Math.abs(v - model.size[i]) > .03 + model.size[i] * .03) || Math.abs(min[1]) > .02) {
      throw new Error(`${model.id}: bounds ${size} (floor at ${min[1].toFixed(3)}) do not match the manifest ${model.size}`);
    }
    installed[category].push({
      id: model.id, name: model.name, size, styles: model.styles, file: `${model.id}.glb`, license: "CC BY 4.0",
      page: "https://amazon-berkeley-objects.s3.amazonaws.com/index.html",
    });
    console.log(`${category}: ${model.id} ${status}, ${(data.length / 1e6).toFixed(1)} MB, ${size.join(" x ")} m`);
  }
}
if (pinned) {
  await writeFile(manifestPath, JSON.stringify(manifest, null, 2) + "\n");
  console.log(`Pinned ${pinned} MD5 values in ${manifestPath}`);
}
await writeFile(join(root, "index.json"), JSON.stringify({
  source: "Amazon Berkeley Objects", attribution: manifest.attribution, license: manifest.license,
  fetched_at: new Date().toISOString(), models: installed,
}, null, 2) + "\n");
console.log(`Wrote ${join(root, "index.json")}`);
