import { Box3, BoxGeometry, Color, CylinderGeometry, Group, Mesh, MeshStandardMaterial, type Object3D } from "three";
import { fit } from "./generic";
import { RoundedBoxGeometry } from "three/examples/jsm/geometries/RoundedBoxGeometry.js";
import type { Product } from "../../services/catalog";

/** Measure a detached model in local coordinates. Applying transforms to a wrapper keeps
 * the source intact and prevents previous room positions from entering the next fit. */
export function fitModel(object: Object3D, item: Pick<Product, "width" | "height" | "depth">) {
  const bounds = new Box3().setFromObject(object, true);
  const placement = fit(bounds.min.toArray(), bounds.max.toArray(), item);
  const origin = new Group();
  origin.position.fromArray(placement.offset);
  origin.add(object);
  const fitted = new Group();
  fitted.scale.fromArray(placement.scale);
  fitted.add(origin);
  return fitted;
}

export function genericModel(source: Object3D, item: Product) {
  const copy = source.clone(true);
  copy.traverse(child => {
    if (child instanceof Mesh) child.castShadow = child.receiveShadow = true;
  });
  return fitModel(copy, item);
}

/** Lightweight stand-ins for GLBs, with floor-centred origins and metre units. */
export function createModel(item: Product) {
  const { width: w, height: h, depth: d, color, model } = item;
  const group = new Group();
  const oak = "#9b6d47";
  const shade = (ratio: number) => new Color(color).multiplyScalar(ratio).getStyle();

  function part(geometry: BoxGeometry | CylinderGeometry, material: string, x: number, y: number, z: number) {
    const mesh = new Mesh(geometry, new MeshStandardMaterial({ color: material, roughness: .86 }));
    mesh.position.set(x, y, z);
    mesh.castShadow = mesh.receiveShadow = true;
    group.add(mesh);
    return mesh;
  }

  function box(material: string, x: number, y: number, z: number,
    width: number, height: number, depth: number, radius = 0) {
    const geometry = radius ? new RoundedBoxGeometry(width, height, depth, 3, radius)
      : new BoxGeometry(width, height, depth);
    return part(geometry, material, x, y, z);
  }

  function legs(height: number, inset: number, material = oak, radius = .035) {
    for (const x of [-1, 1]) for (const z of [-1, 1]) {
      const leg = part(new CylinderGeometry(radius, radius * .65, height, 16), material,
        x * (w / 2 - inset), height / 2, z * (d / 2 - inset));
      leg.rotation.z = .08 * x;
      leg.rotation.x = -.08 * z;
    }
  }

  if (model === "sofa" || model === "chair") {
    const seats = model === "chair" ? 1 : w >= 2 ? 3 : 2;
    const arm = seats === 1 ? .115 : .15;
    legs(.15, .1);
    box(shade(.86), 0, .215, 0, w, .17, d, .04);
    box(color, 0, h * .62, -.41 * d, w - .025, h * .61, .18 * d, .06);
    for (const side of [-1, 1]) {
      box(color, side * (w - arm) / 2, .4, 0, arm, .43, d, .048);
    }
    const seat = (w - 2 * arm) / seats;
    for (let i = 0; i < seats; i++) {
      const x = (i - (seats - 1) / 2) * seat;
      box(shade(1.04), x, .36, .082 * d, seat - .006, .16, .83 * d, .055);
      box(color, x, (h + .41) / 2, -.245 * d, seat - .008, h - .42, d * .24, .068).rotation.x = -.14;
    }
  } else if (model === "table" || model === "desk") {
    legs(h - .05, .1, shade(.8), model === "table" ? .047 : .035);
    box(shade(.85), 0, h - .095, 0, w - .18, .095, d - .18, .012);
    box(color, 0, h - .033, 0, w, .066, d, .027);
  } else if (model === "console") {
    legs(.16, .07, shade(.75));
    box(shade(.72), 0, (h + .15) / 2, -.015, w, h - .15, d - .03, .008);
    for (let i = 0; i < 4; i++) {
      const x = (i - 1.5) * w / 4;
      box(color, x, (h + .15) / 2, d / 2 - .025, w / 4 - .008, h - .18, .03, .004);
      box("#544432", x + (i % 2 ? -.15 : .15), h * .65, d / 2, .012, .15, .02);
    }
    box(color, 0, h - .016, 0, w, .032, d, .007);
  } else if (model === "shelf") {
    box(shade(.68), 0, h / 2, -.49 * d, w, h, .02);
    for (const side of [-1, 1]) box(color, side * (w - .04) / 2, h / 2, 0, .04, h, d);
    for (let i = 0; i <= 5; i++) box(color, 0, .02 + i * (h - .04) / 5, 0, w - .08, .04, d);
  } else {
    legs(.14, .08);
    box(color, 0, .23, 0, w, .23, d, .04);
    box(color, 0, h / 2, .06 - d / 2, w, h, .12, .055);
    box("#f5eee0", 0, .43, .06, w - .06, .2, d - .12, .065);
    box("#d1d0bd", 0, .484, .36, w, .16, d - .72, .067);
    for (const side of [-1, 1]) {
      box("#fffaf0", side * w / 4, .61, .41 - d / 2, w * .45, .17, .45, .085).rotation.x = .14;
    }
  }
  // Fixed-size cushions, legs and handles can exceed a small listing's bounds.
  return fitModel(group, item);
}
