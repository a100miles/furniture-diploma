// The 3D room. Units are metres; poses follow spec/conventions.md (rotation 0 faces +z).
import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import { RoomEnvironment } from "three/addons/environments/RoomEnvironment.js";
import { RoundedBoxGeometry } from "three/addons/geometries/RoundedBoxGeometry.js";

const rad = Math.PI / 180;
const mat = (color, roughness = 0.75, extra = {}) => new THREE.MeshStandardMaterial({ color, roughness, ...extra });
const shade = (color, by) => new THREE.Color(color).offsetHSL(0, 0, by);
const METAL = mat("#2c2c2c", 0.45, { metalness: 0.6 });

function add(group, geometry, material, x, y, z) {
  const mesh = new THREE.Mesh(geometry, material);
  mesh.position.set(x, y, z);
  mesh.castShadow = mesh.receiveShadow = true;
  group.add(mesh);
  return mesh;
}
// x and z are the centre, y is the bottom.
const box = (g, m, w, h, d, x, y, z) => add(g, new THREE.BoxGeometry(w, h, d), m, x, y + h / 2, z);
const soft = (g, m, w, h, d, x, y, z, r = 0.05) =>
  add(g, new RoundedBoxGeometry(w, h, d, 4, Math.min(r, w / 2.1, h / 2.1, d / 2.1)), m, x, y + h / 2, z);
const rod = (g, m, r, h, x, y, z) => add(g, new THREE.CylinderGeometry(r, r, h, 20), m, x, y + h / 2, z);

function legs(g, m, w, d, h, inset = 0.05, r = 0.018) {
  for (const x of [-1, 1]) for (const z of [-1, 1]) rod(g, m, r, h, x * (w / 2 - inset), 0, z * (d / 2 - inset));
}

// Fronts of doors or drawers: panels slightly proud of the body, with handles.
function fronts(g, m, w, h, d, y, columns, rows, handles = true) {
  const pw = w / columns, ph = h / rows;
  for (let c = 0; c < columns; c++) for (let r = 0; r < rows; r++) {
    const x = -w / 2 + pw * (c + 0.5), py = y + ph * r;
    box(g, m, pw - 0.008, ph - 0.008, 0.016, x, py + 0.004, d / 2 - 0.018);
    if (!handles) continue;
    if (rows > 1 || columns === 1) box(g, METAL, Math.min(0.14, pw / 3), 0.012, 0.01, x, py + ph * 0.8, d / 2 - 0.006);
    else box(g, METAL, 0.012, Math.min(0.25, ph / 3), 0.01, x + (c % 2 ? -1 : 1) * (pw / 2 - 0.05), py + ph / 2, d / 2 - 0.006);
  }
}

function seat(g, m, w, d, h, x, z, arms) {
  const legH = Math.min(0.1, h * 0.12), seatH = Math.min(0.44, h * 0.52), back = Math.min(0.24, d * 0.26);
  const arm = arms ? Math.min(0.17, w * 0.13) : 0, inner = w - 2 * arm;
  const n = Math.max(1, Math.round(inner / 0.8)), cw = inner / n, light = m.clone();
  light.color = shade(m.color, 0.025);
  soft(g, m, w, seatH - legH - 0.13, d, x, legH, z, 0.03);
  soft(g, m, w, h * 0.86 - legH, back, x, legH, z - d / 2 + back / 2, 0.07);
  for (let i = 0; i < n; i++) {
    const cx = x - inner / 2 + cw * (i + 0.5);
    soft(g, light, cw - 0.01, 0.16, d - back - 0.02, cx, seatH - 0.14, z + back / 2 - 0.01, 0.06);
    const pillow = soft(g, light, cw - 0.03, h - seatH - 0.05, 0.17, cx, seatH + 0.01, z - d / 2 + back + 0.06, 0.08);
    pillow.rotation.x = -0.12;
  }
  if (arms) for (const s of [-1, 1]) soft(g, m, arm, Math.min(h * 0.72, seatH + 0.18) - legH, d, x + s * (w / 2 - arm / 2), legH, z, 0.06);
  return { legH, seatH, arm };
}

const BUILD = {
  sofa(g, w, h, d, m, wood, type) {
    const corner = type === "sofa.corner" || d > 1.3, main = corner ? Math.min(1, d * 0.62) : d;
    const { legH, seatH, arm } = seat(g, m, w, main, h, 0, -d / 2 + main / 2, true);
    if (corner) { // the chaise is on the right, as in the catalogue convention
      const cw = Math.min(1, w * 0.4), light = m.clone();
      light.color = shade(m.color, 0.025);
      soft(g, m, cw, seatH - legH - 0.13, d - main + 0.1, w / 2 - cw / 2, legH, main / 2 - 0.05, 0.03);
      soft(g, light, cw - arm * 0.2, 0.16, d - main + 0.08, w / 2 - cw / 2, seatH - 0.14, main / 2 - 0.05, 0.06);
    }
    legs(g, wood, w, d, legH, 0.08, 0.022);
  },
  armchair(g, w, h, d, m, wood) { const { legH } = seat(g, m, w, d, h, 0, 0, true); legs(g, wood, w, d, legH, 0.07, 0.018); },
  bed(g, w, h, d, m) {
    const head = 0.09, base = Math.min(0.32, h * 0.4), linen = mat("#f3efe8", 0.95);
    soft(g, m, w, h, head, 0, 0, -d / 2 + head / 2, 0.03);
    soft(g, m, w, base, d - head, 0, 0, head / 2, 0.02);
    soft(g, linen, w - 0.1, 0.2, d - head - 0.08, 0, base - 0.02, head / 2 - 0.02, 0.07);
    soft(g, mat(shade(m.color, 0.12), 0.95), w - 0.04, 0.1, (d - head) * 0.62, 0, base + 0.12, d / 2 - (d - head) * 0.33, 0.05);
    const n = w > 1.25 ? 2 : 1;
    for (let i = 0; i < n; i++)
      soft(g, linen, Math.min(0.68, w / n - 0.12), 0.14, 0.42, n === 1 ? 0 : (i - 0.5) * w * 0.47, base + 0.17, -d / 2 + 0.36, 0.07);
  },
  coffee_table(g, w, h, d, m) {
    if (Math.abs(w - d) < 0.05) {
      const top = add(g, new THREE.CylinderGeometry(w / 2, w / 2, 0.035, 48), m, 0, h - 0.0175, 0);
      top.scale.z = d / w;
      for (let i = 0; i < 3; i++) rod(g, m, 0.02, h - 0.035, Math.cos(i * 2.094) * w * 0.32, 0, Math.sin(i * 2.094) * d * 0.32);
    } else { soft(g, m, w, 0.04, d, 0, h - 0.04, 0, 0.015); legs(g, m, w, d, h - 0.04, 0.07, 0.022); }
  },
  desk(g, w, h, d, m) {
    box(g, m, w, 0.035, d, 0, h - 0.035, 0);
    legs(g, METAL, w, d, h - 0.035, 0.05, 0.018);
    box(g, m, w * 0.35, 0.12, d * 0.8, w * 0.28, h - 0.155, 0);
  },
  office_chair(g, w, h, d, m) {
    const s = Math.min(w, d);
    for (let i = 0; i < 5; i++) { const leg = box(g, METAL, 0.04, 0.03, s * 0.46, 0, 0.05, 0); leg.rotation.y = i * 1.2566; leg.translateZ(s * 0.23); }
    rod(g, METAL, 0.028, 0.34, 0, 0.06, 0);
    soft(g, m, w * 0.8, 0.09, d * 0.74, 0, 0.42, 0.02, 0.04);
    soft(g, m, w * 0.74, h - 0.58, 0.08, 0, 0.58, -d * 0.36, 0.04);
    for (const x of [-1, 1]) { box(g, METAL, 0.03, 0.2, 0.03, x * w * 0.43, 0.47, 0); box(g, METAL, 0.05, 0.03, d * 0.42, x * w * 0.43, 0.66, 0); }
  },
  shelving(g, w, h, d, m, wood, type) {
    const t = 0.02, rows = Math.max(2, Math.round(h / 0.36));
    for (const x of [-1, 1]) box(g, m, t, h, d, x * (w / 2 - t / 2), 0, 0);
    box(g, mat(shade(m.color, -0.03)), w - 2 * t, h, 0.008, 0, 0, -d / 2 + 0.006);
    for (let i = 0; i <= rows; i++) box(g, m, w - 2 * t, t, d - 0.01, 0, i * (h - t) / rows, 0);
    if (type === "cabinet.display")
      box(g, mat("#dfe8e8", 0.05, { transparent: true, opacity: 0.25 }), w - 0.02, h - 0.04, 0.006, 0, 0.02, d / 2 - 0.004).castShadow = false;
  },
  cabinet(g, w, h, d, m, wood, type) { // wardrobe, dresser, TV stand, nightstand
    const role = type.split(".")[0], legH = role === "wardrobe" || type.endsWith("wall_hung") || h < 0.35 ? 0 : 0.1;
    if (legH) legs(g, wood, w, d, legH);
    box(g, m, w, h - legH, d - 0.02, 0, legH, -0.01);
    const front = mat(shade(m.color, 0.015), m.roughness);
    if (role === "wardrobe") fronts(g, front, w, h - 0.06, d, 0.05, Math.max(1, Math.round(w / (type.endsWith("sliding") ? 0.8 : 0.48))), 1);
    else if (role === "tv_stand") fronts(g, front, w - 0.03, h - legH - 0.03, d, legH + 0.015, Math.max(2, Math.round(w / 0.55)), 1, false);
    else fronts(g, front, w - 0.03, h - legH - 0.03, d, legH + 0.015, w > 1 ? 2 : 1, Math.max(1, Math.round((h - legH) / 0.22)));
  },
};
BUILD.kitchen = (g, w, h, d, m) => {
  const stone = mat("#e9e6e0", 0.35), steel = mat("#b9bdbf", 0.3, { metalness: 0.7 }), black = mat("#17181a", 0.2), front = mat(shade(m.color, 0.02), 0.6);
  const fridge = 0.6, run = w - fridge, cx = fridge / 2, n = Math.max(2, Math.round(run / 0.6)), cw = run / n;
  const at = (z, depth) => -d / 2 + depth / 2 + z;
  box(g, m, fridge, h, d - 0.02, -w / 2 + fridge / 2, 0, -0.01);
  for (const [y, height] of [[0.08, 0.72], [0.82, h - 0.86]]) {
    box(g, front, fridge - 0.01, height, 0.016, -w / 2 + fridge / 2, y, d / 2 - 0.018);
    box(g, METAL, 0.012, 0.22, 0.01, -w / 2 + fridge - 0.05, y + 0.2, d / 2 - 0.006);
  }
  box(g, METAL, run, 0.1, d - 0.08, cx, 0, -0.04);
  box(g, m, run, 0.76, d - 0.03, cx, 0.1, -0.015);
  box(g, stone, run, 0.04, d, cx, 0.86, 0);
  box(g, stone, run, 0.55, 0.012, cx, 0.9, at(0, 0.012));
  box(g, m, run, h - 1.45, 0.32, cx, 1.45, at(0, 0.32));
  for (let i = 0; i < n; i++) {
    const x = -w / 2 + fridge + cw * (i + 0.5), oven = i === n - 1;
    box(g, oven ? black : front, cw - 0.008, oven ? 0.58 : 0.74, 0.016, x, oven ? 0.26 : 0.11, d / 2 - 0.02);
    box(g, METAL, Math.min(0.2, cw / 2), 0.012, 0.01, x, oven ? 0.8 : 0.79, d / 2 - 0.006);
    box(g, front, cw - 0.008, h - 1.458, 0.016, x, 1.454, at(0.31, 0.016));
  }
  box(g, black, Math.min(0.56, cw), 0.006, 0.48, w / 2 - cw / 2, 0.9, 0);
  box(g, steel, Math.min(0.5, cw), 0.006, 0.38, -w / 2 + fridge + cw / 2, 0.9, 0.02);
  rod(g, steel, 0.012, 0.28, -w / 2 + fridge + cw / 2, 0.9, -d / 2 + 0.09);
  box(g, steel, 0.02, 0.02, 0.18, -w / 2 + fridge + cw / 2, 1.17, -d / 2 + 0.17);
};
BUILD.dining_table = (g, w, h, d, m) => {
  const deep = d - 0.7, chairs = w > 1 ? 2 : 1, dark = mat(shade(m.color, -0.06), 0.7);
  soft(g, m, w, 0.04, deep, 0, h - 0.04, 0, 0.015);
  legs(g, m, w, deep, h - 0.04, 0.07, 0.024);
  for (const side of [-1, 1]) for (let i = 0; i < chairs; i++) {
    const x = chairs === 1 ? 0 : (i - 0.5) * w * 0.5, z = side * (d / 2 - 0.22), chair = new THREE.Group();
    legs(chair, dark, 0.42, 0.42, 0.43, 0.03, 0.014);
    soft(chair, dark, 0.43, 0.04, 0.43, 0, 0.43, 0, 0.015);
    soft(chair, dark, 0.42, 0.24, 0.03, 0, h - 0.24, side * 0.2, 0.012);
    chair.position.set(x, 0, z);
    g.add(chair);
  }
};
for (const role of ["wardrobe", "dresser", "tv_stand", "nightstand"]) BUILD[role] = BUILD.cabinet;

export function furniture(product) {
  const [w, d, h] = product.dims_mm.map(v => v / 1000), g = new THREE.Group();
  const fabric = ["sofa", "armchair", "bed", "office_chair"].includes(product.role);
  const wood = /черн/i.test(product.name) ? METAL : mat("#b08d63", 0.6);
  BUILD[product.role](g, w, h, d, mat(product.color, fabric ? 0.95 : 0.6), wood, product.type);
  g.children.forEach(c => { c.position.y += product.bottom_mm / 1000; });
  return g;
}

export function footprint(node, product, margin = 0) {
  const turned = Math.round(node.pose.rot_deg / 90) % 2 !== 0, [w, d] = product.dims_mm;
  const hx = (turned ? d : w) / 2 + margin, hz = (turned ? w : d) / 2 + margin;
  return { x0: node.pose.x_mm - hx, x1: node.pose.x_mm + hx, z0: node.pose.z_mm - hz, z1: node.pose.z_mm + hz };
}
export const overlaps = (a, b) => a.x0 < b.x1 - 1 && b.x0 < a.x1 - 1 && a.z0 < b.z1 - 1 && b.z0 < a.z1 - 1;

function floorTexture(hex) {
  const c = Object.assign(document.createElement("canvas"), { width: 512, height: 512 }), x = c.getContext("2d");
  let seed = 7;
  const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  for (let r = 0; r < 8; r++) for (let i = -1; i < 3; i++) {
    const px = i * 256 + (r % 2) * 128;
    x.fillStyle = `#${shade(hex, (random() - 0.5) * 0.05).getHexString()}`;
    x.fillRect(px, r * 64, 256, 64);
    x.strokeStyle = "rgba(60,40,20,.10)";
    for (let k = 0; k < 5; k++) { const y = r * 64 + random() * 64; x.beginPath(); x.moveTo(px, y); x.lineTo(px + 256, y + random() * 6 - 3); x.stroke(); }
    x.strokeStyle = "rgba(40,25,10,.28)"; x.strokeRect(px, r * 64, 256, 64);
  }
  const t = new THREE.CanvasTexture(c);
  t.wrapS = t.wrapT = THREE.RepeatWrapping; t.colorSpace = THREE.SRGBColorSpace; t.anisotropy = 8;
  return t;
}

export class RoomView {
  constructor(host, events) {
    this.host = host; this.events = events;
    this.renderer = new THREE.WebGLRenderer({ antialias: true, preserveDrawingBuffer: true });
    this.renderer.shadowMap.enabled = true;
    this.renderer.shadowMap.type = THREE.PCFSoftShadowMap;
    this.renderer.toneMapping = THREE.ACESFilmicToneMapping;
    this.renderer.toneMappingExposure = 1.05;
    this.renderer.setPixelRatio(Math.min(2, devicePixelRatio));
    host.prepend(this.renderer.domElement);
    this.scene = new THREE.Scene();
    this.scene.background = new THREE.Color("#e9ebe6");
    this.scene.environment = new THREE.PMREMGenerator(this.renderer).fromScene(new RoomEnvironment(), 0.04).texture;
    this.scene.environmentIntensity = 0.55;
    this.camera = new THREE.PerspectiveCamera(45, 1, 0.05, 80);
    this.controls = new OrbitControls(this.camera, this.renderer.domElement);
    this.controls.maxPolarAngle = Math.PI / 2 - 0.02;
    this.shell = new THREE.Group(); this.content = new THREE.Group();
    this.scene.add(this.shell, this.content);
    new ResizeObserver(() => this.resize()).observe(host);
    this.pointer();
    this.renderer.setAnimationLoop(() => { if (!host.closest("[hidden]")) { this.controls.update(); this.draw(); } });
  }

  resize() {
    const { clientWidth: w, clientHeight: h } = this.host;
    if (!w || !h) return;
    this.renderer.setSize(w, h);
    this.camera.aspect = w / h; this.camera.updateProjectionMatrix();
  }

  draw() {
    // Walls between the camera and the room are hidden, with everything that hangs on them.
    for (const wall of this.walls ?? []) wall.group.visible = this.camera.position.clone().sub(wall.origin).dot(wall.normal) > 0;
    this.renderer.render(this.scene, this.camera);
  }

  setRoom(room, look) {
    this.room = room;
    this.clear(this.shell);
    const [W, L] = room.polygon_mm[2].map(v => v / 1000), H = room.height_mm / 1000;
    this.size = { W, L, H };
    const texture = floorTexture(look.floor_hex);
    texture.repeat.set(W / 2, L / 1.3);
    const floor = add(this.shell, new THREE.PlaneGeometry(W, L), mat("#ffffff", 0.65, { map: texture }), W / 2, 0, L / 2);
    floor.rotation.x = -Math.PI / 2;
    // Faces down, so it is only seen from inside the room.
    this.ceiling = new THREE.Mesh(new THREE.PlaneGeometry(W, L), mat("#fbfaf7", 0.95));
    this.ceiling.position.set(W / 2, H, L / 2); this.ceiling.rotation.x = Math.PI / 2;
    this.shell.add(this.ceiling);
    const paint = mat(look.wall_hex, 0.95), trim = mat("#f4f2ee", 0.7);
    this.walls = room.polygon_mm.map(([x, z], i) => {
      const [x2, z2] = room.polygon_mm[(i + 1) % 4], length = Math.hypot(x2 - x, z2 - z) / 1000;
      const along = new THREE.Vector3(x2 - x, 0, z2 - z).normalize(), normal = new THREE.Vector3(-along.z, 0, along.x);
      const group = new THREE.Group(), origin = new THREE.Vector3(x / 1000, 0, z / 1000);
      group.setRotationFromMatrix(new THREE.Matrix4().makeBasis(along, new THREE.Vector3(0, 1, 0), normal));
      group.position.copy(origin);
      const shape = new THREE.Shape([[0, 0], [length, 0], [length, H], [0, H]].map(p => new THREE.Vector2(...p)));
      const openings = room.openings.filter(o => o.wall === i).map(o => {
        const y = (o.sill_mm ?? 0) / 1000, w = o.width_mm / 1000, h = o.height_mm / 1000, s = o.offset_mm / 1000;
        shape.holes.push(new THREE.Path([[s - w / 2, y], [s - w / 2, y + h], [s + w / 2, y + h], [s + w / 2, y]].map(p => new THREE.Vector2(...p))));
        if (o.kind === "door") {
          box(group, mat("#e8e3da", 0.6), w, h, 0.04, s, y, -0.03);
          rod(group, METAL, 0.012, 0.12, s + w / 2 - 0.09, 0.98, 0.02);
        } else {
          const sky = new THREE.Mesh(new THREE.PlaneGeometry(w, h), new THREE.MeshBasicMaterial({ color: "#dcebf5" }));
          sky.position.set(s, y + h / 2, -0.09); group.add(sky);
          box(group, trim, 0.04, h, 0.05, s, y, -0.03);
          box(group, trim, w + 0.12, 0.03, 0.16, s, y - 0.03, 0.04);
        }
        for (const e of [-1, 1]) box(group, trim, 0.05, h, 0.09, s + e * (w / 2 + 0.005), y, -0.02);
        box(group, trim, w + 0.06, 0.05, 0.09, s, y + h - 0.02, -0.02);
        return { ...o, s, w, h, y };
      });
      const wall = add(group, new THREE.ShapeGeometry(shape), paint, 0, 0, 0);
      wall.castShadow = false;
      let from = 0; // baseboard, interrupted by doors
      for (const o of [...openings.filter(o => o.kind === "door").sort((a, b) => a.s - b.s), { s: length, w: 0 }]) {
        const to = o.s - o.w / 2;
        if (to - from > 0.02) box(group, trim, to - from, 0.08, 0.012, (from + to) / 2, 0, 0.007);
        from = o.s + o.w / 2;
      }
      this.shell.add(group);
      return { group, origin, along, normal, length, openings };
    });
    const window = this.walls.find(w => w.openings.some(o => o.kind === "window"));
    const sun = new THREE.DirectionalLight("#fff1dc", 2.1), middle = new THREE.Vector3(W / 2, 0, L / 2);
    sun.position.copy(middle).addScaledVector(window.normal, -4).addScaledVector(window.along, 1.6).setY(6);
    sun.target.position.copy(middle);
    sun.castShadow = true;
    sun.shadow.mapSize.set(2048, 2048); sun.shadow.normalBias = 0.03; sun.shadow.radius = 5;
    const r = Math.hypot(W, L) / 2 + 0.5;
    Object.assign(sun.shadow.camera, { left: -r, right: r, top: r, bottom: -r, near: 0.5, far: 20 });
    this.shell.add(sun, sun.target, new THREE.HemisphereLight("#ffffff", "#cbb89d", 0.55));
  }

  // Rebuilds furniture and decor. bad and selected are sets of node ids.
  setNodes(nodes, products, look, decor, selected, bad) {
    this.clear(this.content);
    for (const wall of this.walls) wall.group.children.filter(c => c.userData.decor).forEach(c => { wall.group.remove(c); this.dispose(c); });
    this.nodes = nodes; this.products = products;
    this.groups = nodes.map(node => {
      const g = furniture(products[node.product]);
      g.userData.node = node;
      this.pose(g, node.pose);
      this.content.add(g);
      if (selected === node.id || bad.has(node.id)) {
        const [w, d, h] = products[node.product].dims_mm.map(v => v / 1000 + 0.02);
        const line = new THREE.LineSegments(new THREE.EdgesGeometry(new THREE.BoxGeometry(w, h, d)),
          new THREE.LineBasicMaterial({ color: bad.has(node.id) ? "#d0301c" : "#2f7d55" }));
        line.position.y = h / 2 + products[node.product].bottom_mm / 1000; line.userData.outline = true;
        g.add(line);
      }
      return g;
    });
    if (decor) this.decorate(look);
  }

  pose(g, p) { g.position.set(p.x_mm / 1000, 0, p.z_mm / 1000); g.rotation.y = p.rot_deg * rad; }

  // Decor is not sold by the store: it follows the colours of the concept and never blocks a rule.
  decorate(look) {
    const { W, L, H } = this.size, find = role => this.groups.find(g => g.userData.node.role === role);
    const onWall = (wall, mesh) => { mesh.userData.decor = true; wall.group.add(mesh); };
    if (look.curtains) for (const wall of this.walls) for (const o of wall.openings.filter(o => o.kind === "window")) {
      const g = new THREE.Group(), cloth = mat(look.curtain_hex, 0.95, { side: THREE.DoubleSide });
      for (const e of [-1, 1]) {
        const w = 0.32, geometry = new THREE.PlaneGeometry(w, H - 0.14, 48, 1), p = geometry.attributes.position;
        for (let i = 0; i < p.count; i++) p.setZ(i, Math.sin(p.getX(i) * 95) * 0.022);
        geometry.computeVertexNormals();
        const x = Math.min(wall.length - w / 2, Math.max(w / 2, o.s + e * (o.w / 2 + 0.12)));
        add(g, geometry, cloth, x, (H - 0.14) / 2 + 0.02, 0.05).castShadow = false;
      }
      box(g, METAL, o.w + 0.7, 0.02, 0.02, o.s, H - 0.11, 0.05);
      onWall(wall, g);
    }
    const anchor = find("sofa") ?? find("bed") ?? find("desk");
    if (anchor) {
      const [w, d, h] = this.products[anchor.userData.node.product].dims_mm.map(v => v / 1000);
      const front = new THREE.Vector3(0, 0, 1).applyAxisAngle(new THREE.Vector3(0, 1, 0), anchor.rotation.y);
      if (look.rug) {
        const role = anchor.userData.node.role, along = Math.min(3, w + (role === "bed" ? 0.9 : 0.3)), deep = role === "desk" ? 1.3 : 1.7;
        const centre = anchor.position.clone().addScaledVector(front, role === "bed" ? d * 0.22 : d / 2 + 0.55);
        const side = Math.abs(front.x) > 0.5, hx = Math.min(W / 2 - 0.1, (side ? deep : along) / 2), hz = Math.min(L / 2 - 0.1, (side ? along : deep) / 2);
        const rx = Math.min(W - hx - 0.1, Math.max(hx + 0.1, centre.x)), rz = Math.min(L - hz - 0.1, Math.max(hz + 0.1, centre.z));
        box(this.content, mat(look.rug_hex, 1), hx * 2, 0.012, hz * 2, rx, 0.001, rz);
        box(this.content, mat(shade(look.rug_hex, 0.05), 1), hx * 2 - 0.16, 0.013, hz * 2 - 0.16, rx, 0.001, rz);
      }
      const back = anchor.position.clone().addScaledVector(front, -d / 2);
      for (const wall of this.walls) {
        const rel = back.clone().sub(wall.origin), s = rel.dot(wall.along);
        if (!look.wall_art || rel.dot(wall.normal) > 0.15 || wall.normal.dot(front) < 0.9) continue;
        const size = Math.min(0.62, w * 0.3), y = Math.max(h + 0.25, 1.25);
        const clear = wall.openings.every(o => Math.abs(o.s - s) > o.w / 2 + size + 0.15);
        if (!clear || y + size * 1.25 > H - 0.1 || s < size + 0.1 || s > wall.length - size - 0.1) continue;
        for (const [e, color] of [[-1, look.accent_hex], [1, look.rug_hex]]) {
          const g = new THREE.Group(), x = s + e * (size / 2 + 0.04);
          box(g, mat("#b08d63", 0.6), size, size * 1.25, 0.025, x, y, 0.014);
          box(g, mat("#f5f1ea", 0.9), size - 0.04, size * 1.25 - 0.04, 0.004, x, y + 0.02, 0.028);
          const dot = add(g, new THREE.CircleGeometry(size * 0.24, 40), mat(color, 0.95), x, y + size * (0.62 + e * 0.08), 0.032);
          dot.castShadow = false;
          onWall(wall, g);
        }
      }
      if (find("sofa")) for (const e of [-1, 1]) {
        const cushion = soft(anchor, mat(e < 0 ? look.accent_hex : look.rug_hex, 0.95), 0.4, 0.38, 0.13, e * (w / 2 - 0.42), 0.46, -d / 2 + Math.min(0.24, d * 0.26) + 0.2, 0.06);
        cushion.rotation.set(-0.3, e * -0.2, 0);
      }
    }
    const tv = find("tv_stand");
    if (tv) {
      const p = this.products[tv.userData.node.product], [w, d, h] = p.dims_mm.map(v => v / 1000), sw = Math.min(1.25, w * 0.8);
      box(tv, mat("#111214", 0.25), sw, sw * 0.565, 0.035, 0, Math.max(p.bottom_mm / 1000 + h + 0.06, 0.6), -d / 2 + 0.06);
    }
    if (look.floor_lamp) {
      const at = this.freeSpot(0.17, anchor?.position, [[1, 0], [0.5, 0], [0, 0], [0, 0.5]]);
      if (at) {
        const [x, z] = at;
        rod(this.content, METAL, 0.14, 0.02, x, 0, z); rod(this.content, METAL, 0.011, 1.45, x, 0.02, z);
        add(this.content, new THREE.CylinderGeometry(0.12, 0.19, 0.25, 32, 1, true),
          mat("#fff3dd", 0.9, { emissive: "#ffd9a0", emissiveIntensity: 0.75, side: THREE.DoubleSide }), x, 1.56, z).castShadow = false;
        const glow = new THREE.PointLight("#ffd6a0", 2.2, 4); glow.position.set(x, 1.5, z); this.content.add(glow);
        this.taken = [x, z];
      }
    }
    if (look.plant) {
      const at = this.freeSpot(0.24, null, []);
      if (at) {
        const [x, z] = at, leaf = mat("#4f7345", 0.8, { side: THREE.DoubleSide });
        add(this.content, new THREE.CylinderGeometry(0.16, 0.12, 0.3, 28), mat(look.accent_hex, 0.9), x, 0.15, z);
        for (let i = 0; i < 16; i++) {
          const blade = add(this.content, new THREE.SphereGeometry(1, 10, 8), leaf, x, 0.3, z), tilt = 0.18 + (i % 4) * 0.14, turn = i * 2.4;
          const length = 0.28 + (i % 3) * 0.08;
          blade.scale.set(0.045, length, 0.012);
          blade.rotation.set(0, turn, 0); blade.rotateX(tilt); blade.translateY(length);
        }
      }
    }
    this.taken = null;
  }

  // A corner or wall spot that is clear of furniture, doors and the space in front of furniture.
  freeSpot(r, near) {
    const { W, L } = this.size, m = r + 0.08, spots = [];
    for (const x of [m, W - m]) for (let z = m; z <= L - m + 0.001; z += (L - 2 * m) / 12) spots.push([x, z]);
    for (const z of [m, L - m]) for (let x = m; x <= W - m + 0.001; x += (W - 2 * m) / 12) spots.push([x, z]);
    const corner = ([x, z]) => Math.min(Math.hypot(x - m, z - m), Math.hypot(W - m - x, z - m), Math.hypot(x - m, L - m - z), Math.hypot(W - m - x, L - m - z));
    const cost = s => near ? Math.hypot(s[0] - near.x, s[1] - near.z) : corner(s);
    const clear = ([x, z]) => {
      const me = { x0: (x - r) * 1000, x1: (x + r) * 1000, z0: (z - r) * 1000, z1: (z + r) * 1000 };
      if (this.taken && Math.hypot(x - this.taken[0], z - this.taken[1]) < 0.6) return false;
      if (this.nodes.some(n => {
        const f = footprint(n, this.products[n.product], 20), a = Math.round(n.pose.rot_deg / 90) & 3;
        const reach = ["bed", "nightstand", "coffee_table", "dining_table"].includes(n.role) ? 0 : 600; // keep the front usable
        if (a === 0) f.z1 += reach; if (a === 1) f.x1 += reach; if (a === 2) f.z0 -= reach; if (a === 3) f.x0 -= reach;
        return overlaps(me, f);
      })) return false;
      return this.walls.every(wall => wall.openings.every(o => {
        const px = x - wall.origin.x, pz = z - wall.origin.z, s = px * wall.along.x + pz * wall.along.z, n = px * wall.normal.x + pz * wall.normal.z;
        const depth = o.kind === "door" ? o.w + 0.3 : 0.3;
        return Math.abs(s - o.s) > o.w / 2 + r || n > depth + r;
      }));
    };
    return spots.sort((a, b) => cost(a) - cost(b)).find(clear);
  }

  view(kind) {
    const { W, L, H } = this.size, target = new THREE.Vector3(W / 2, 0.5, L / 2);
    this.camera.fov = kind === "inside" ? 68 : 42;
    this.controls.enableRotate = kind !== "plan";
    if (kind === "plan") {
      const fit = Math.max(L, W / this.camera.aspect) / (2 * Math.tan(21 * rad)) * 1.2;
      this.camera.position.set(W / 2, fit + 0.5, L / 2 + 0.001);
    } else if (kind === "inside") {
      const [eye, look] = this.insideCamera();
      this.camera.position.copy(eye); target.copy(look);
    } else {
      // Look from a side where no tall furniture stands in the way, towards the window if possible.
      const r = Math.max(W, L) * 1.25 + 1.6, tall = this.groups.filter(g => this.products[g.userData.node.product].dims_mm[2] > 1200);
      let best = null;
      for (const wall of this.walls) for (const e of [1, -1]) {
        const side = wall.normal.clone().addScaledVector(wall.along, 0.45 * e);
        const hidden = tall.reduce((sum, g) => sum + Math.max(0, (g.position.x - W / 2) / W * side.x + (g.position.z - L / 2) / L * side.z), 0);
        const score = (wall.openings.some(o => o.kind === "window") ? 0.5 : 0) + 0.01 * e - 3 * hidden;
        if (!best || score > best[0]) best = [score, side];
      }
      this.camera.position.set(W / 2, H + r * 0.42, L / 2).addScaledVector(best[1], r);
    }
    this.controls.target.copy(target);
    this.camera.updateProjectionMatrix(); this.controls.update();
  }

  // The spot by the walls that has most furniture in view, seen from the front and not too close.
  insideCamera() {
    const { W, L } = this.size, m = 0.22, middle = new THREE.Vector3(W / 2, 0.85, L / 2);
    let best = null;
    const spots = [[m, m], [W - m, m], [m, L - m], [W - m, L - m], [W / 2, m], [W / 2, L - m], [m, L / 2], [W - m, L / 2]];
    for (const [x, z] of spots) {
      const eye = new THREE.Vector3(x, 1.5, z), ahead = middle.clone().sub(eye).setY(0).normalize();
      let score = 0;
      for (const g of this.groups) {
        const node = g.userData.node, h = this.products[node.product].dims_mm[2], f = footprint(node, this.products[node.product], 250);
        const inside = x * 1000 > f.x0 && x * 1000 < f.x1 && z * 1000 > f.z0 && z * 1000 < f.z1;
        if (inside && h > 1100) score -= 10;
        const front = new THREE.Vector3(Math.sin(g.rotation.y), 0, Math.cos(g.rotation.y));
        const away = g.position.clone().sub(eye).setY(0), distance = away.length();
        away.normalize();
        const seen = Math.min(1, Math.max(0, (away.dot(ahead) - 0.7) / 0.15)) * Math.min(1, distance / 1.8);
        score += seen * (1 - 0.6 * front.dot(away)) * (["sofa", "bed", "desk"].includes(node.role) ? 2 : 1);
      }
      if (!best || score > best[0]) best = [score, eye];
    }
    return [best[1], middle];
  }

  // A clean picture from inside the room, without outlines.
  snapshot() {
    const camera = this.camera.clone(), [eye, look] = this.insideCamera(), outlines = [];
    this.content.traverse(o => { if (o.userData.outline) { outlines.push(o); o.visible = false; } });
    for (const o of this.content.children) // decor right in front of the camera
      if (!o.userData.node && o.isMesh && o.position.y > 0.05 && Math.hypot(o.position.x - eye.x, o.position.z - eye.z) < 1.3) { outlines.push(o); o.visible = false; }
    const { width, height } = this.host.getBoundingClientRect(), ratio = this.renderer.getPixelRatio();
    this.renderer.setPixelRatio(1); this.renderer.setSize(1200, 900, false);
    this.camera.fov = 72; this.camera.aspect = 4 / 3; this.camera.updateProjectionMatrix();
    this.camera.position.copy(eye); this.camera.lookAt(look); this.camera.updateMatrixWorld();
    this.draw();
    const url = this.renderer.domElement.toDataURL("image/jpeg", 0.92);
    this.camera.copy(camera); this.renderer.setPixelRatio(ratio); this.renderer.setSize(width, height);
    this.camera.updateProjectionMatrix();
    outlines.forEach(o => { o.visible = true; });
    this.draw();
    return url;
  }

  pointer() {
    const dom = this.renderer.domElement, ray = new THREE.Raycaster(), floor = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0);
    const aim = e => { const r = dom.getBoundingClientRect(); ray.setFromCamera(new THREE.Vector2((e.clientX - r.left) / r.width * 2 - 1, 1 - (e.clientY - r.top) / r.height * 2), this.camera); };
    let held = null;
    dom.addEventListener("pointerdown", e => {
      if (e.button !== 0 || !this.groups) return;
      aim(e);
      const hit = ray.intersectObjects(this.groups, true).find(h => h.object.isMesh);
      let g = hit?.object;
      while (g && !g.userData.node) g = g.parent;
      held = { g, x: e.clientX, y: e.clientY, moved: false };
      if (g) {
        const start = ray.ray.intersectPlane(floor, new THREE.Vector3());
        held.offset = start ? g.position.clone().sub(start) : new THREE.Vector3();
        this.controls.enabled = false; dom.setPointerCapture(e.pointerId);
      }
    }, true);
    dom.addEventListener("pointermove", e => {
      if (!held || !held.moved && Math.hypot(e.clientX - held.x, e.clientY - held.y) < 5) return;
      held.moved = true;
      if (!held.g) return;
      aim(e);
      const at = ray.ray.intersectPlane(floor, new THREE.Vector3());
      if (!at) return;
      const node = held.g.userData.node;
      held.pose = this.snap({ ...node, pose: { ...node.pose, x_mm: (at.x + held.offset.x) * 1000, z_mm: (at.z + held.offset.z) * 1000 } });
      this.pose(held.g, held.pose);
    });
    const end = () => {
      if (!held) return;
      const { g, moved, pose } = held;
      held = null; this.controls.enabled = true;
      if (g && pose) this.events.move(g.userData.node.id, pose);
      else if (!moved) this.events.select(g?.userData.node.id ?? null);
    };
    dom.addEventListener("pointerup", end);
    dom.addEventListener("pointercancel", end);
  }

  // Keeps the item in the room and flush with a wall that is closer than 10 cm.
  snap(node) {
    const product = this.products[node.product], f = footprint(node, product), pose = { ...node.pose };
    const [w, l] = this.room.polygon_mm[2], hx = (f.x1 - f.x0) / 2, hz = (f.z1 - f.z0) / 2;
    const fit = (v, half, size) => v - half < 100 ? half : v + half > size - 100 ? size - half : v;
    pose.x_mm = Math.round(fit(pose.x_mm, hx, w)); pose.z_mm = Math.round(fit(pose.z_mm, hz, l));
    return pose;
  }

  dispose(object) { object.traverse(o => { o.geometry?.dispose(); if (o.material && o.material !== METAL) { o.material.map?.dispose(); o.material.dispose(); } }); }
  clear(group) { for (const c of [...group.children]) { group.remove(c); this.dispose(c); } }
}
