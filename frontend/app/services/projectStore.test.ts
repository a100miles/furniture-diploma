import { describe, expect, it } from "vitest";
import { plannerRoom } from "./apartment";
import { flat } from "./apartment.fixture";
import { defaultRates, estimate } from "./estimate";
import { catalogFor, emptyProject, type Project } from "./projects";
import { projectStore, StaleProject } from "./projectStore";

function memory() {
  const data = new Map<string, string>();
  const storage = {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => { data.set(key, value); },
  };
  return { data, storage, store: projectStore(storage) };
}

describe("browser projects", () => {
  it("reads and upgrades a pre-window single save once, without overwriting the original", () => {
    const { data, store } = memory();
    const original = JSON.stringify({ ...emptyProject, budget: 987654, room: { ...emptyProject.room, windows: undefined } });
    data.set("arca.sample-project.v1", original);
    const old = store.current()!;
    expect(old.project.room.windows).toHaveLength(1);
    expect(old.project.budget).toBe(987654);
    const renamed = store.rename(old, "Астана");
    expect(store.current()?.name).toBe("Астана");
    store.remove(renamed);
    expect(store.current()).toBeNull();
    expect(store.list().entries).toEqual([]);
    expect(data.get("arca.sample-project.v1")).toBe(original);
  });

  it("preserves independent apartment copies, room edits, focus, style, budget and estimates across reload", () => {
    const { store, storage } = memory();
    const item = { item_id: "oslo", uid: "s", x: 1.7, z: 1.8, rotation: 90 };
    const project: Project = {
      ...emptyProject, design: { watercolor: true, detailed: true, light: { direction: -40, elevation: 55 }, night: true, ceiling: false },
      budget: 890000, style: "scandinavian", rates: { ...defaultRates, floor: 4555 },
      items: [item], room: plannerRoom(flat.rooms[0], 2.7),
      apartment: { plan: flat, focus: "room1", visited: {
        room2: { room: plannerRoom(flat.rooms[1], 2.7), items: [{ ...item, uid: "b", rotation: 180 }] },
      } },
    };
    const saved = store.save(project, "  Әсем үй  ");
    const copy = store.duplicate(saved, "Study");
    expect(copy.id).not.toEqual(saved.id);
    expect(store.current()?.name).toBe("Әсем үй");
    store.save({ ...copy.project, items: [], budget: 20000 }, copy.name, copy);
    const blank = store.create("New");
    expect(blank.project.apartment).toBeUndefined();
    expect(blank.project.items).toEqual([]);
    store.open(saved);
    const loaded = projectStore(storage).current()!.project;
    expect(loaded).toEqual(project);
    const cost = (p: Project) => estimate(p, catalogFor(p), true, p.rates!);
    expect(cost(loaded)).toEqual(cost(project));
    store.remove(blank);
    expect(store.current()?.id).toBe(saved.id);
    expect(store.list().entries).toHaveLength(2);
  });

  it("rejects stale edits, preserving changes from another tab", () => {
    const { store, storage } = memory();
    const file = store.create("Studio");
    const other = projectStore(storage);
    other.rename(file, "Flat");
    expect(() => store.save(emptyProject, "old", file)).toThrow(StaleProject);
    expect(store.current()?.name).toBe("Flat");
    other.remove(other.current()!);
    expect(() => store.open(file)).toThrow(StaleProject);
  });

  it("keeps the last save when quota is exhausted or a new room is invalid", () => {
    const { store, storage } = memory();
    const file = store.create("A");
    expect(() => store.save({ ...emptyProject, budget: -1 }, "B", file)).toThrow();
    expect(() => store.save({ ...emptyProject, design: { watercolor: true, detailed: true, light: { direction: 500, elevation: 55 } } }, "B", file)).toThrow();
    expect(() => store.save({ ...emptyProject, design: { watercolor: true, detailed: true, light: { direction: 5, elevation: 55 }, night: "yes" as never } }, "B", file)).toThrow();
    storage.setItem = () => { throw new Error("Full"); };
    expect(() => store.create("C")).toThrow("Full");
    expect(store.current()).toEqual(file);
  });

  it("allows new projects without rewriting a damaged legacy save", () => {
    const { store, data } = memory();
    data.set("arca.sample-project.v1", "bad");
    expect(() => store.current()).toThrow();
    store.create("New");
    expect(store.current()?.name).toBe("New");
    expect(store.list().damaged).toBe(1);
    expect(data.get("arca.sample-project.v1")).toBe("bad");
  });

  it("isolates a damaged entry and never discards its data", () => {
    const { store, data } = memory();
    store.create("A");
    store.create("B");
    const raw = JSON.parse(data.get("aula.projects.v2")!);
    raw.entries[1].project.items = "bad";
    data.set("aula.projects.v2", JSON.stringify(raw));
    expect(store.list().damaged).toBe(1);
    expect(store.current()?.name).toBe("B");
    store.create("C");
    expect(store.list().entries).toHaveLength(2);
    expect(data.get("aula.projects.v2")).toContain('"items":"bad"');
  });
});
