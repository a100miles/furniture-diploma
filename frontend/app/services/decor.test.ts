import { describe, expect, it } from "vitest";
import { footprint, intersects } from "../../src/lib/geometry";
import type { PlacedItem } from "../../src/lib/types";
import { products } from "./catalog";
import { carry, decorHeight, decorRect, decorSize, DECOR_KINDS, newDecor, placeDecor, settleDecor, validDecor, type Decor, type DecorKind } from "./decor";
import { emptyProject, readProject } from "./projects";
import { serviceRoom, type PlannerRoom } from "./openings";

const room: PlannerRoom = { width: 5, length: 4, height: 2.7, doors: [{ wall: "back", offset: 4.3, width: .9 }],
  windows: [{ wall: "left", offset: 2, width: 1.4, sill: .9, height: 1.4 }] };
const items: PlacedItem[] = [
  { uid: "sofa", item_id: "oslo", x: 1.6, z: .45, rotation: 0 },
  { uid: "table", item_id: "birch", x: 1.6, z: 1.7, rotation: 0 },
  { uid: "stand", item_id: "forma", x: 3.4, z: 3.79, rotation: 180 },
];
const sizes: Record<DecorKind, Decor["size"]> = { floor_lamp: [.46, 1.5, .46], table_lamp: [.3, .55, .3], pendant: [.5, .87, .5], rug: [2.4, .02, 1.5],
  plant: [.62, 1.33, .62], vase: [.19, .27, .19], picture: [1, .76, .04], mirror: [.81, 2.03, .03], ottoman: [.6, .45, .6], dining_table: [1.6, .76, .8], dining_chair: [.5, .8, .5] };
const make = (kind: DecorKind, at: PlannerRoom = room, id = "n") => newDecor(kind, { id: "B000000000", size: sizes[kind] }, at, items, products, id);

describe("decor", () => {
  it("finds a sensible first place for every kind", () => {
    for (const kind of DECOR_KINDS) {
      const item = make(kind), r = decorRect(item);
      expect([r.x0, r.z0].every(v => v >= -1e-6) && r.x1 <= room.width + 1e-6 && r.z1 <= room.length + 1e-6, kind).toBe(true);
      expect(validDecor([item], room), kind).toBe(true);
      if (["floor_lamp", "plant", "ottoman"].includes(kind)) {
        expect(items.some(i => intersects(footprint(products[i.item_id], i), r)), kind).toBe(false);
      }
    }
    // The rug lies under the coffee table, the lamp stands in a corner and the picture hangs over the sofa.
    expect(make("rug")).toMatchObject({ x: 1.6, z: 1.7, rotation: 0 });
    const lamp = make("floor_lamp");
    expect(Math.min(lamp.x, 5 - lamp.x) + Math.min(lamp.z, 4 - lamp.z)).toBeLessThan(1.1);
    expect(make("picture")).toMatchObject({ rotation: 0 });
    expect(make("picture").x).toBeCloseTo(1.6);
  });

  it("stands lamps on low furniture and takes them along when it moves or turns", () => {
    const lamp = make("table_lamp"), stand = items[2];
    expect(decorHeight(lamp, room, items, products)).toBe(products.forma.height);
    const [moved] = carry([lamp], products.forma, stand, { ...stand, x: 2, z: 2, rotation: 270 });
    expect(moved.rotation).toBe((lamp.rotation + 90) % 360);
    expect(moved.x - 2).toBeCloseTo(-(lamp.z - stand.z));
    expect(moved.z - 2).toBeCloseTo(lamp.x - stand.x);
    const alone = [{ ...lamp, x: 4.5, z: 2 }];
    expect(carry(alone, products.forma, stand, { ...stand, x: 2 })).toBe(alone);
    expect(decorHeight(alone[0], room, items, products)).toBe(0);
  });

  it("hangs pictures on free wall only, facing the room", () => {
    const picture = make("picture");
    const near = (x: number, z: number) => placeDecor(picture, room, x, z);
    expect(near(2.5, 3.9)).toMatchObject({ rotation: 180, x: 2.5 });
    expect(near(4.9, 2)).toMatchObject({ rotation: 90, z: 2 });
    const window = near(.1, 2.2);  // the window is there
    expect(window.rotation).toBe(270);
    expect(Math.abs(window.z - 2)).toBeGreaterThanOrEqual(.7 + .5);
    expect(near(4.3, .1)).toMatchObject({ rotation: 90 });  // the door is there, and the next wall is nearer than its other side
    const walled: PlannerRoom = { ...room, walls: [{ id: "w", along: "z", at: 3, from: 0, to: 4, doors: [] }] };
    expect(placeDecor(picture, walled, 3.3, 2.5)).toMatchObject({ rotation: 270 });
    expect(placeDecor(picture, walled, 2.8, 2.5)).toMatchObject({ rotation: 90 });
  });

  it("seats chairs around the table, facing it", () => {
    const table: Decor = { id: "t", kind: "dining_table", model: "B000000000", size: sizes.dining_table, x: 2.5, z: 2, rotation: 0 };
    let at: PlannerRoom = { ...room, decor: [table] };
    for (let i = 0; i < 4; i++) at = { ...at, decor: [...at.decor!, newDecor("dining_chair", { id: "B000000000", size: sizes.dining_chair }, at, [], products, `c${i}`)] };
    const chairs = at.decor!.slice(1);
    expect(new Set(chairs.map(c => `${c.x.toFixed(2)},${c.z.toFixed(2)}`)).size).toBe(4);
    for (const c of chairs) expect(c.rotation).toBe(c.z < 2 ? 0 : 180);
  });

  it("follows the room when its size or walls change", () => {
    const lamp = { ...make("floor_lamp"), x: 4.7, z: 3.7 }, picture = placeDecor(make("picture", room, "p"), room, 4.9, 2);
    const smaller = settleDecor({ ...room, width: 4, decor: [lamp, picture] });
    expect(smaller.decor![0].x).toBeCloseTo(4 - .23);
    expect(smaller.decor![1].x).toBeCloseTo(4 - .024);
    const plain = { ...room };
    expect(settleDecor(plain)).toBe(plain);
  });

  it("saves with the project, and is never sent to the shop search or the arrangement", () => {
    const decor = [make("rug"), make("plant", room, "m")];
    const project = { ...emptyProject, room: { ...emptyProject.room, decor } };
    expect(readProject(JSON.stringify(project)).room.decor).toEqual(decor);
    expect(() => readProject(JSON.stringify({ ...project, room: { ...project.room, decor: [{ ...decor[0], kind: "sofa" }] } }))).toThrow();
    expect(() => readProject(JSON.stringify({ ...project, room: { ...project.room, decor: [decor[0], decor[0]] } }))).toThrow();
    expect(serviceRoom(project.room)).not.toHaveProperty("decor");
    expect(decorSize("plant", [.31, .48, .32])[1]).toBeGreaterThan(1.2);
  });
});
