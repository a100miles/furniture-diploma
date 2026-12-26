import { RoomView } from "./scene.js";

const $ = id => document.getElementById(id);
const money = n => Math.round(n).toLocaleString("ru-RU") + " ₸";
const title = role => { const s = role.replace("_", " "); return role === "tv_stand" ? "TV stand" : s[0].toUpperCase() + s.slice(1); };
const lower = role => role === "tv_stand" ? "TV stand" : title(role).toLowerCase();
let run = null, design = null, view = null, selected = null, violations = [], decor = true, past = [], checks = 0, checked = false, busy = false;

// Strings become text nodes, so model output is never parsed as HTML.
function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props);
  if (props.pressed !== undefined) node.setAttribute("aria-pressed", props.pressed);
  node.append(...children.flat().filter(c => c != null && c !== false));
  return node;
}
const button = (text, onclick, props = {}) => el("button", { type: "button", onclick, ...props }, text);

async function post(path, body) {
  const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error);
  return data;
}

// One long request at a time, with a visible timer.
async function work(message, path, body) {
  if (busy) return null;
  busy = true;
  const start = Date.now(), status = $("status");
  const show = () => { status.textContent = `${message} ${Math.round((Date.now() - start) / 1000)} s`; };
  status.className = ""; show();
  const timer = setInterval(show, 1000);
  try { const data = await post(path, body); status.textContent = ""; return data; }
  catch (error) { status.className = "bad"; status.textContent = error.message; return null; }
  finally { clearInterval(timer); busy = false; }
}

// --- Start page -------------------------------------------------------------

const form = $("form");
function drawPlan() {
  const v = Object.fromEntries(new FormData(form)), W = +v.width || 4, L = +v.length || 5, k = 0.35;
  const at = (wall, s, n) => [[s, n], [W - n, s], [W - s, L - n], [n, L - s]][wall];
  const line = (kind, color) => {
    const wall = +v[`${kind}_wall`], w = +v[`${kind}_width`] || 1, len = wall % 2 ? L : W, m = w / 2 + 0.1;
    const p = v[`${kind}_position`] / 100, s = m + (wall > 1 ? 1 - p : p) * (len - 2 * m), [x1, y1] = at(wall, s - w / 2, 0), [x2, y2] = at(wall, s + w / 2, 0), [tx, ty] = at(wall, s, 0.28);
    return `<line x1="${x1}" y1="${y1}" x2="${x2}" y2="${y2}" stroke="${color}" stroke-width=".13"/><text x="${tx}" y="${ty + 0.08}" font-size=".24" text-anchor="middle" fill="${color}">${kind}</text>`;
  };
  $("plan").setAttribute("viewBox", `${-k} ${-k} ${W + 2 * k} ${L + 2 * k}`);
  $("plan").innerHTML = `<rect width="${W}" height="${L}" fill="#f6f7f3" stroke="#22251f" stroke-width=".06"/>${line("door", "#a35a18")}${line("window", "#2a6fa8")}`;
}
form.oninput = drawPlan;
form.onsubmit = async event => {
  event.preventDefault();
  const body = Object.fromEntries(new FormData(form));
  const data = await work(body.method === "image" ? "Choosing real furniture and drawing concepts, usually 1-2 minutes..." : "Planning the room...", "/api/concepts", body);
  if (data) { run = data; showConcepts(); if (run.method !== "image" && run.concepts.length === 1) return createDesign(0); $("concepts").scrollIntoView({ behavior: "smooth" }); }
};

function showConcepts() {
  $("concepts").replaceChildren(el("h2", {}, run.method === "image" ? "Pick the concept you like" : "Pick a direction"), el("div", { className: "concepts" },
    run.concepts.map((c, i) => el("div", {}, run.method === "image" ? el("img", { src: `/files/${run.id}/concept${i}.jpg`, alt: c.name }) : null,
      el("h3", {}, c.name), el("p", { className: "muted" }, c.summary),
      button("Design this room", () => createDesign(i), { className: "main" })))));
}

async function createDesign(concept, extra = {}) {
  const data = await work("Comparing products and solving the layout, up to 2 minutes the first time...", "/api/design", { run: run.id, concept, method: extra.method ?? run.method, ...extra });
  if (data) openStudio(data);
  return data;
}

// --- Studio -------------------------------------------------------------------

const nodes = () => design.proposals[design.active].nodes;
const total = list => list.reduce((sum, n) => sum + design.products[n.product].price_kzt, 0);

function openStudio(data) {
  design = data; selected = null; past = []; violations = [];
  $("start").hidden = true; $("studio").hidden = false;
  view ??= new RoomView($("view"), { select, move });
  view.resize(); view.setRoom(run.room, design.look);
  refresh(); view.view("orbit"); validate();
  history.replaceState(null, "", `#${run.id}/${design.concept}${(design.method ?? "image") === run.method ? "" : "/" + design.method}`);
}

function refresh() {
  const bad = new Set(violations.flatMap(v => v.nodes));
  view.setNodes(nodes(), design.products, design.look, decor, selected, bad);
  toolbar(); panel();
}

function toolbar() {
  $("top").replaceChildren(
    button("Back", () => { $("studio").hidden = true; $("start").hidden = false; showConcepts(); }),
    ...design.proposals.map((p, i) => button(`Option ${i + 1}: ${money(total(p.nodes))}`, () => { change(() => { design.active = i; }, null); }, { pressed: i === design.active })));
  const node = nodes().find(n => n.id === selected);
  $("bottom").replaceChildren(
    button("Orbit", () => view.view("orbit")), button("Inside", () => view.view("inside")), button("Plan", () => view.view("plan")),
    button("Decor", () => { decor = !decor; refresh(); }, { pressed: decor }),
    button("Undo", undo, { disabled: !past.length }),
    ...(node ? [button("Rotate", rotate), button("Remove", remove)] : [el("span", { className: "chip muted" }, "Click furniture to select it, drag to move it")]));
}

const RULES = {
  H1: "sticks out of the room", H2: "overlaps another item", H3: "blocks the door", H4: "covers the window",
  H5: "has too little free space around it", H6: "cannot be reached: the walkway is too narrow", H8: "does not fit through the door",
};

function panel() {
  const list = nodes(), sum = total(list), p = design.proposals[design.active];
  const problems = [...new Set(violations.map(v => {
    const node = list.find(n => v.nodes.includes(n.id));
    return node ? `${title(node.role)} ${RULES[v.rule] ?? v.rule}` : RULES[v.rule] ?? v.rule;
  }))];
  const budget = el("input", { type: "number", min: 50000, step: 1000, value: design.budget });
  $("side").replaceChildren(...[
    el("h1", {}, money(sum)),
    el("p", { className: sum > design.budget ? "bad" : "muted" }, sum > design.budget ? `${money(sum - design.budget)} over the budget` : `${money(design.budget - sum)} left of ${money(design.budget)}`),
    problems.length ? el("div", { className: "bad" }, problems.map(t => el("p", {}, t))) : el("p", { className: "muted" }, checked ? "All placement rules pass." : "Checking the layout..."),
    p.left_out?.length ? el("p", { className: "muted" }, `Left out to fit the room and budget: ${p.left_out.map(lower).join(", ")}`) : null,
    ...(design.notes ?? []).map(t => el("p", { className: "muted" }, t)),
    design.missing.length ? el("p", { className: "muted" }, `Nothing suitable in the store: ${design.missing.map(lower).join(", ")}`) : null,
    el("div", { className: "row" }, el("label", {}, "Budget, KZT", budget), button("Rearrange", () => rearrange(+budget.value))),
    el("p", { className: "muted" }, "Rearrange keeps the items marked Keep and designs the rest again."),
    el("div", { className: "row" }, button("Realistic picture", realistic, { className: "main" }), button("Shopping list", exportList)),
    ...list.flatMap(itemRow),
    design.extras.length ? el("p", { className: "muted" }, `Decor is only a suggestion and not in the price: ${design.extras.join(", ")}`) : null].filter(Boolean));
}

function itemRow(n) {
  const p = design.products[n.product], on = n.id === selected;
  const keep = el("input", { type: "checkbox", checked: design.locked.includes(n.id), onclick: e => {
    e.stopPropagation();
    design.locked = e.target.checked ? [...design.locked, n.id] : design.locked.filter(id => id !== n.id);
    save();
  } });
  const row = el("div", { className: `item${on ? " on" : ""}`, onclick: () => select(n.id) },
    p.generic ? el("div", { className: "swatch", style: `background:${p.color}` }) : el("img", { src: `/photo/${p.id}`, alt: "" }),
    el("div", {}, el("strong", {}, title(n.role)), el("p", {}, p.name),
      el("p", { className: "muted" }, `${p.dims_mm.map(v => v / 10).join(" x ")} cm`, p.generic ? null : ", ", p.generic ? null : el("a", { href: p.url, target: "_blank", rel: "noreferrer", onclick: e => e.stopPropagation() }, "open in store")),
      on && p.reason ? el("p", {}, p.reason) : null, on && n.why ? el("p", { className: "muted" }, n.why) : null),
    el("div", {}, p.generic ? el("span", { className: "muted" }, "Not in price") : money(p.price_kzt), el("label", { onclick: e => e.stopPropagation() }, keep, "Keep")));
  if (!on) return [row];
  const others = Object.values(design.products).filter(o => o.role === n.role && o.id !== p.id && o.score != null).sort((a, b) => b.score - a.score).slice(0, 9);
  if (p.generic) return [row];
  return [row, el("div", { className: "options" }, others.map(o => button("", () => swap(n.id, o.id), { title: o.reason }))
    .map((b, i) => { b.append(el("img", { src: `/photo/${others[i].id}`, alt: others[i].name }), money(others[i].price_kzt), el("br"), `match ${others[i].score}/10`); return b; }))];
}

function select(id) {
  selected = id; refresh();
  document.querySelector(".item.on")?.scrollIntoView({ block: "nearest" });
}

// Every edit goes through here, so it can be undone, checked and saved.
function change(edit, keepSelected = selected) {
  past.push(JSON.stringify(design)); if (past.length > 50) past.shift();
  edit(); selected = keepSelected; violations = [];
  refresh(); validate(); save();
}
function undo() {
  if (!past.length) return;
  design = JSON.parse(past.pop());
  if (!nodes().some(n => n.id === selected)) selected = null;
  violations = []; refresh(); validate(); save();
}
const edit = (id, update) => change(() => { const n = nodes().find(n => n.id === id); update(n); n.why = ""; });
const move = (id, pose) => { selected = id; edit(id, n => { n.pose = pose; }); };
const rotate = () => edit(selected, n => { n.pose.rot_deg = (n.pose.rot_deg + 90) % 360; n.pose = view.snap(n); });
const remove = () => change(() => {
  const p = design.proposals[design.active];
  p.nodes = p.nodes.filter(n => n.id !== selected); design.locked = design.locked.filter(id => id !== selected);
}, null);
function swap(id, product) {
  edit(id, n => { // the back stays where it was
    const shift = (design.products[product].dims_mm[1] - design.products[n.product].dims_mm[1]) / 2, a = n.pose.rot_deg * Math.PI / 180;
    n.product = product;
    n.pose.x_mm = Math.round(n.pose.x_mm + Math.sin(a) * shift); n.pose.z_mm = Math.round(n.pose.z_mm + Math.cos(a) * shift);
    n.pose = view.snap(n);
  });
}

async function validate() {
  const mine = ++checks;
  checked = false; panel();
  try {
    const { violations: found } = await post("/api/check", { run: run.id, nodes: nodes() });
    if (mine !== checks) return;
    violations = found; checked = true; refresh();
  } catch (error) { $("status").className = "bad"; $("status").textContent = `Could not check the layout: ${error.message}`; }
}

let saving;
function save() {
  clearTimeout(saving);
  const body = { run: run.id, concept: design.concept, design };
  saving = setTimeout(() => post("/api/save", body).catch(error => { $("status").className = "bad"; $("status").textContent = `Not saved: ${error.message}`; }), 500);
}

async function rearrange(budget) {
  const roles = new Set(nodes().map(n => n.role)), had = new Set(design.proposals.flatMap(p => p.nodes.map(n => n.role)));
  const keep = nodes().filter(n => design.locked.includes(n.id));
  const data = await createDesign(design.concept, { budget, keep, method: design.method ?? "image", removed: [...had].filter(r => !roles.has(r) && !design.proposals[design.active].left_out?.includes(r)) });
  if (data) { design.locked = nodes().filter(n => n.id.includes("#keep")).map(n => n.id); refresh(); save(); }
}

async function realistic() {
  const snapshot = view.snapshot();
  const data = await work("Drawing the realistic picture...", "/api/picture", { run: run.id, concept: design.concept, nodes: nodes(), snapshot });
  if (!data) return;
  $("dialog").replaceChildren(el("div", { className: "pair" },
    el("div", {}, el("img", { src: snapshot, alt: "3D model" }), el("p", { className: "muted" }, "3D model with exact sizes")),
    el("div", {}, el("img", { src: data.image, alt: "Realistic picture" }), el("p", { className: "muted" }, "AI visualization, details can differ from the products"))),
    button("Close", () => $("dialog").close()));
  $("dialog").showModal();
}

function exportList() {
  const cell = v => { const s = String(v); return `"${(/^[=+\-@]/.test(s) ? "'" + s : s).replaceAll('"', '""')}"`; };
  const rows = [["Item", "Product", "Width x depth x height, cm", "Price, KZT", "Link"],
    ...nodes().map(n => { const p = design.products[n.product]; return [title(n.role), p.name, p.dims_mm.map(v => v / 10).join(" x "), p.generic ? "not in price" : p.price_kzt, p.url ?? ""]; }),
    ["Total", "", "", total(nodes()), ""]];
  const url = URL.createObjectURL(new Blob(["\ufeff" + rows.map(r => r.map(cell).join(";")).join("\r\n")], { type: "text/csv" }));
  el("a", { href: url, download: "shopping-list.csv" }).click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

document.addEventListener("keydown", e => {
  if (!design || $("studio").hidden || e.target.matches("input, textarea, select") || $("dialog").open) return;
  if ((e.ctrlKey || e.metaKey) && e.code === "KeyZ") { e.preventDefault(); undo(); }
  else if (selected && e.code === "KeyR" && !e.ctrlKey && !e.metaKey) rotate();
  else if (selected && (e.key === "Delete" || e.key === "Backspace")) remove();
});

drawPlan();
const [, savedRun, savedConcept, savedMethod] = location.hash.match(/^#([0-9a-f]{12})\/(\d)(\/(?:text|image|sets))?$/) ?? [];
if (savedRun) {
  const response = await fetch(`/api/run/${savedRun}/${savedConcept}${savedMethod ?? ""}`);
  if (response.ok) { const data = await response.json(); run = data.run; showConcepts(); if (data.design) openStudio(data.design); }
}
