#!/usr/bin/env node
// Download the models listed in scripts/generic-models.json from Amazon Berkeley
// Objects (ABO, CC BY 4.0), make them small (scripts/optimize-model.mjs), and write
// public/models/<id>.glb and public/models/index.json for the planner.
//
//   npm run models                     whatever is missing or was made by older steps
//   npm run models -- --pin            also record the MD5 of models added to the manifest
//   npm run models -- --cache <dir>    keep the originals there (about 0.6 GB)
//
// Every original must match the manifest's size and pinned MD5, which must also equal
// the S3 ETag. Its bounds must match the manifest's ABO extents, and the small model
// must have the same bounds, so a piece keeps its real size. The planner works without
// these files: it draws parametric shapes until this has run.
import { createHash } from "node:crypto";
import { mkdir, readdir, readFile, rename, unlink, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { optimize, RECIPE, thumbnail } from "./optimize-model.mjs";

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, "..", "public", "models");
const BASE = "https://amazon-berkeley-objects.s3.amazonaws.com/3dmodels/original/";
const PICTURES = "https://amazon-berkeley-objects.s3.amazonaws.com/images/small/";
const PAGE = "https://amazon-berkeley-objects.s3.amazonaws.com/index.html";
const AGENT = "aula-furniture-planner/1.0 (+https://github.com/a100miles/furniture-diploma)";
const pin = process.argv.includes("--pin");
const cache = process.argv.includes("--cache") ? resolve(process.argv[process.argv.indexOf("--cache") + 1]) : "";
const md5 = data => createHash("md5").update(data).digest("hex");
const read = path => readFile(path).catch(() => null);

async function save(path, data) {
  await writeFile(path + ".part", data);
  await rename(path + ".part", path);
}

async function request(url, method = "GET") {
  for (let left = 3; ; left--) {
    try {
      const response = await fetch(url, { method, headers: { "User-Agent": AGENT }, signal: AbortSignal.timeout(180_000) });
      if (!response.ok) throw new Error(`${url}: HTTP ${response.status}`);
      return response;
    } catch (error) {
      if (!left) throw error;
    }
  }
}

/** The manifest with one model on a line, so that a change to a model is one changed line. */
function tidy(manifest) {
  const kinds = part => Object.entries(part).map(([kind, models]) =>
    `    ${JSON.stringify(kind)}: [\n${models.map(m => "      " + JSON.stringify(m)).join(",\n")}\n    ]`).join(",\n");
  return "{\n" + Object.entries(manifest).map(([key, value]) =>
    `  ${JSON.stringify(key)}: ${typeof value === "string" ? JSON.stringify(value) : `{\n${kinds(value)}\n  }`}`).join(",\n") + "\n}\n";
}

/** The original file of a model, from the cache folder or from ABO. */
async function original(model) {
  const known = data => data?.length === model.bytes && model.md5 && md5(data) === model.md5;
  const kept = cache && join(cache, `${model.id}.glb`);
  for (const path of [kept, join(root, `${model.id}.glb`)]) {
    const data = path && await read(path);
    if (known(data)) return data;
  }
  const etag = (await request(BASE + model.path, "HEAD")).headers.get("etag")?.replaceAll('"', "");
  const data = Buffer.from(await (await request(BASE + model.path)).arrayBuffer());
  if (data.length !== model.bytes) throw new Error(`size ${data.length}, manifest ${model.bytes}`);
  if (etag && /^[0-9a-f]{32}$/.test(etag) && etag !== md5(data)) throw new Error("MD5 differs from the S3 ETag");
  if (!model.md5 && !pin) throw new Error("no pinned MD5; run with --pin to record it");
  if (model.md5 && md5(data) !== model.md5) throw new Error("MD5 differs from the manifest");
  if (kept) await save(kept, data);
  return data;
}

const manifestPath = join(here, "generic-models.json");
const manifest = JSON.parse(await readFile(manifestPath, "utf8"));
const credit = `${manifest.attribution}. Simplified and compressed for aula.`;
await mkdir(join(root, "thumbs"), { recursive: true });
if (cache) await mkdir(cache, { recursive: true });
const before = JSON.parse(await read(join(root, "index.json")) ?? "{}");
const made = new Map(Object.values({ ...before.models, ...before.decor }).flat().map(m => [m.id, m]));

/** Decor is chosen by its picture. */
async function picture(model) {
  const path = join(root, "thumbs", `${model.id}.webp`);
  if (!model.image || await read(path)) return;
  if (!/^[0-9a-z]{2}\/[0-9a-z]+\.jpg$/i.test(model.image)) throw new Error("bad picture path");
  await save(path, await thumbnail(Buffer.from(await (await request(PICTURES + model.image)).arrayBuffer())));
}

async function install(kind, model) {
  if (!/^[A-Z0-9]{10}$/.test(model.id) || model.path !== `${model.id.at(-1)}/${model.id}.glb`) throw new Error("bad model entry");
  const path = join(root, `${model.id}.glb`), last = made.get(model.id);
  if (last?.recipe === RECIPE && last.source === model.md5 && (await read(path))?.length === last.bytes) {
    return { ...last, name: model.name, styles: model.styles };
  }
  const data = await original(model);
  const { glb, size, ...facts } = await optimize(data, kind, credit);
  if (size.some((v, i) => Math.abs(v - model.size[i]) > .03 + model.size[i] * .03)) throw new Error(`bounds ${size} do not match the manifest ${model.size}`);
  model.md5 ??= md5(data);
  await save(path, glb);
  console.log(`${kind}: ${model.id} ${(data.length / 1e6).toFixed(1)} MB -> ${Math.round(glb.length / 1e3)} KB, ${facts.triangles} triangles, ${size.join(" x ")} m`);
  return { id: model.id, name: model.name, size, styles: model.styles, file: `${model.id}.glb`, license: "CC BY 4.0", page: PAGE,
    ...facts, bytes: glb.length, source: model.md5, recipe: RECIPE };
}

const jobs = [["models", manifest.models], ["decor", manifest.decor ?? {}]]
  .flatMap(([part, kinds]) => Object.entries(kinds).flatMap(([kind, models]) => models.map(model => ({ part, kind, model }))));
const failed = [];
let next = 0;
await Promise.all(Array.from({ length: 4 }, async () => {
  while (next < jobs.length) {
    const job = jobs[next++];
    try {
      job.done = await install(job.kind, job.model);
      await picture(job.model);
    } catch (error) {
      failed.push(`${job.kind} ${job.model.id}: ${error.message}`);
    }
  }
}));

if (pin) await writeFile(manifestPath, tidy(manifest));
const index = { source: "Amazon Berkeley Objects", attribution: manifest.attribution, license: manifest.license, fetched_at: new Date().toISOString(), models: {}, decor: {} };
for (const { part, kind, done } of jobs) if (done) (index[part][kind] ??= []).push(done);
await save(join(root, "index.json"), JSON.stringify(index, null, 2) + "\n");
// Models that left the manifest are not served any more.
const wanted = new Set(jobs.map(j => `${j.model.id}.glb`));
for (const file of await readdir(root)) if (/^[A-Z0-9]{10}\.glb$/.test(file) && !wanted.has(file)) await unlink(join(root, file));
const done = jobs.filter(j => j.done).map(j => j.done);
console.log(`${done.length} models, ${(done.reduce((sum, m) => sum + m.bytes, 0) / 1e6).toFixed(1)} MB in ${root}`);
if (failed.length) {
  console.error(`Failed:\n${failed.join("\n")}`);
  process.exitCode = 1;
}
