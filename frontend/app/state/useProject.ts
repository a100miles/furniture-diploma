import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { tr, trn } from "../i18n";
import type { Door, PlacedItem, Placement, Room, Style, Wall } from "../../src/lib/types";
import { footprint } from "../../src/lib/geometry";
import type { Product } from "../services/catalog";
import { conflicts as findConflicts, openingProblem, refit, wallLength, type PlannerRoom, type Window } from "../services/openings";
import { carry, DECOR_LIMIT, newDecor, placeDecor, settleDecor, type Decor, type DecorKind } from "../services/decor";
import type { Floor } from "../services/floors";
import { freeWall, WALL_LIMITS, wallsProblem, type InnerWall } from "../services/walls";
import { focusable, plannerRoom, type Flat } from "../services/apartment";
import { shared, withGaps } from "../services/structure";
import { allItems, catalogFor, emptyProject, type Design, type Project } from "../services/projects";
import { defaultLight } from "../features/room/windowLight";
import { localProjects, SaveError, StaleProject, type SavedProject } from "../services/projectStore";
import { arranged, blocksDoor, fitsAt, newItem, position } from "./edit";

const newUid = () => crypto.getRandomValues(new Uint32Array(2)).join("-");

export function useProject(initial: SavedProject | null, error: string) {
  const [project, setProject] = useState<Project>(() => {
    const source = initial?.project ?? emptyProject;
    if (source.design) return source;
    const design = { watercolor: false, detailed: true, light: defaultLight };
    try {
      design.watercolor = localStorage.getItem("aula.watercolor") !== "off";
      design.detailed = localStorage.getItem("aula.model-detail") !== "simple";
    } catch { /* Browser storage is optional. */ }
    return { ...source, design };
  });
  const [entry, setEntry] = useState(initial);
  const last = useRef({ entry: initial, project });
  const [message, setMessage] = useState(error);
  const [storageError, setStorageError] = useState("");
  const [resizeError, setResizeError] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  // Whole projects are cheap to keep: an edit replaces only the parts that it changes.
  const [history, setHistory] = useState<{ past: Project[]; future: Project[] }>({ past: [], future: [] });
  const gesture = useRef({ name: "", at: 0 });
  const [canUndoArrangement, offerUndo] = useState(false);
  const { room, items, listings } = project;
  // Every product the room can show: the samples plus saved marketplace snapshots.
  const products = useMemo(() => catalogFor({ listings }), [listings]);
  const selected = items.find(i => i.uid === selectedId);
  const decor = room.decor?.find(d => d.id === selectedId);
  // In an apartment the budget covers every room.
  const total = useMemo(() => allItems(project).reduce((sum, i) => sum + products[i.item_id].price, 0), [items, project.apartment, products]);
  const conflicts = useMemo(() => findConflicts(room, items, products), [room, items, products]);

  /** Steps with the same name that follow each other quickly, such as a drag, are undone together. */
  function update(changes: Partial<Project>, name = "") {
    const now = performance.now(), last = gesture.current;
    const goesOn = name !== "" && last.name === name && now - last.at < 1200;
    gesture.current = { name, at: now };
    setHistory(({ past }) => ({ past: goesOn && past.length ? past : [...past.slice(-79), project], future: [] }));
    setProject(prev => ({ ...prev, ...changes }));
    setMessage("");
    setResizeError("");
    offerUndo(false);
  }

  function travel(back: boolean) {
    const { past, future } = history;
    const next = back ? past[past.length - 1] : future[future.length - 1];
    if (!next) return;
    setHistory(back ? { past: past.slice(0, -1), future: [...future, project] } : { past: [...past, project], future: future.slice(0, -1) });
    gesture.current.name = "";
    // How the room is drawn is not part of the work on it.
    setProject({ ...next, design: project.design });
    setMessage("");
    setResizeError("");
    offerUndo(false);
  }

  function select(id: string | null) {
    setSelectedId(id);
    setMessage("");
  }

  /** Gives the room a new size. Returns why not, or "" when done. */
  function resize(size: Room, shift?: { x: number; z: number }, name = "") {
    const next = resized(size, shift);
    if (typeof next === "string") setResizeError(next);
    else update(next, name);
    return typeof next === "string" ? next : "";
  }

  /** `shift` moves everything from the back left corner, for a new place of the back or left wall. */
  function resized(size: Room, shift = { x: 0, z: 0 }): Pick<Project, "room" | "items"> | string {
    for (const visit of Object.values(project.apartment?.visited ?? {})) {
      if (visit.items.some(i => products[i.item_id].height > size.height) ||
          typeof refit(visit.room, { ...visit.room, height: size.height }) === "string") {
        return tr("This ceiling is too low for the furniture or windows in another room.");
      }
    }
    const openings = refit(room, size, shift);
    if (typeof openings === "string") return openings;
    const next = settleDecor({ ...room, ...size, ...openings }, shift);
    const adjusted: PlacedItem[] = [];
    for (const item of items) {
      const placed = position(item, next, item.x + shift.x, item.z + shift.z, item.rotation, products);
      if (!placed) return tr("{name} won’t fit. Make the room larger or remove the piece first.", { name: tr(products[item.item_id].name) });
      // A piece that is in the way already is marked, and does not hold up the walls.
      if (blocksDoor(placed, next, products) && !blocksDoor(item, room, products)) {
        return tr("Move the furniture or door before resizing the room.");
      }
      adjusted.push(placed);
    }
    return { room: next, items: adjusted };
  }

  /** Places pieces in order. A suggested spot is used only if it is still free; otherwise a free spot is found. */
  function arrange(entries: { product: Product; spot?: Placement }[]) {
    const catalog = { ...products };
    const placed = [...items];
    const added: PlacedItem[] = [];
    let moved = false;
    for (const { product, spot } of entries) {
      // A refreshed listing may share an ID with a saved snapshot. Never resize
      // earlier copies under their existing placements while adding another.
      const previous = catalog[product.id];
      if (previous && (allItems(project).some(i => i.item_id === product.id) || placed.some(i => i.item_id === product.id)) &&
          (previous.width !== product.width || previous.depth !== product.depth || previous.height !== product.height || previous.price !== product.price)) {
        return null;
      }
      catalog[product.id] = product;
      const uid = newUid();
      const fits = spot && fitsAt(product, spot, room, placed, catalog);
      const item = fits ? { uid, item_id: product.id, x: spot.x, z: spot.z, rotation: spot.rotation }
        : newItem(product, room, placed, uid, catalog);
      if (!item) return null;
      moved ||= Boolean(spot && !fits);
      placed.push(item);
      added.push(item);
    }
    const snapshots = Object.fromEntries(entries.filter(e => e.product.listing)
      .map(e => [e.product.id, e.product.listing!]));
    return { items: placed, listings: { ...listings, ...snapshots }, added, moved };
  }

  function add(product: Product, spot?: Placement) {
    const next = arrange([{ product, spot }]);
    if (!next) {
      setMessage(tr("No free space found. Move a piece or enlarge the room."));
      return false;
    }
    update({ items: next.items, listings: next.listings });
    select(next.added[0].uid);
    if (next.moved) setMessage(tr("The suggested spot is taken now, so the piece went to the nearest free space."));
    return true;
  }

  function addSet(entries: { product: Product; spot: Placement }[]) {
    const next = arrange(entries);
    if (!next || next.moved) {
      setMessage(tr("The room changed since this set was checked. Search again to place it together."));
      return false;
    }
    update({ items: next.items, listings: next.listings });
    select(next.added[0].uid);
    setMessage(trn(entries.length, "Added {n} piece in its checked position.", "Added {n} pieces in their checked positions."));
    return true;
  }

  /** Replaces the doors and windows. Returns why not, or "" when applied. */
  function setOpenings(doors: Door[], windows: Window[]) {
    if ([...doors, ...windows].some(o => room.open?.some(gap => gap.wall === o.wall &&
        Math.abs(o.offset - gap.offset) < (o.width + gap.width) / 2 - 1e-6))) {
      return tr("Choose a solid wall away from an open passage.");
    }
    const all = [...doors.map(d => ["door", d] as const), ...windows.map(w => ["window", w] as const)];
    for (const [i, [kind, o]] of all.entries()) {
      const problem = openingProblem(room, kind, o, all.filter((_, j) => j !== i).map(([, x]) => x));
      if (problem) return problem;
    }
    if (items.some(item => blocksDoor(item, { ...room, doors }, products))) {
      return tr("Move furniture out of the door swing first.");
    }
    if (wallsProblem({ ...room, doors, windows })) return tr("An interior wall is in the way.");
    update({ room: settleDecor({ ...room, doors, windows }) });
    return "";
  }

  /** Replaces the interior walls. Returns why not, or "" when applied. Pieces in the way are marked. */
  function setWalls(walls: InnerWall[], name = "") {
    const problem = wallsProblem({ ...room, walls });
    if (!problem) update({ room: settleDecor({ ...room, walls }) }, name);
    return problem;
  }

  /** Adds an interior wall across the room. Returns its id, or null when there is no place for one. */
  function addWall() {
    const walls = room.walls ?? [];
    const wall = walls.length < WALL_LIMITS.count
      ? freeWall(room, newUid(), items.map(i => footprint(products[i.item_id], i))) : null;
    if (!wall || setWalls([...walls, wall])) {
      setMessage(tr("There is no free place for another wall."));
      return null;
    }
    return wall.id;
  }

  /**
   * Takes an outer wall down with its doors and windows, or puts it back up. In an apartment only
   * walls to other rooms can go, and those rooms then have the same gap.
   */
  function toggleWall(wall: Wall, gone: boolean) {
    const { apartment } = project;
    const target = apartment?.plan.rooms.find(r => r.id === apartment.focus);
    if (apartment && target) {
      const sides = shared(apartment.plan, target, wall);
      if (!sides.length) return setMessage(tr("There is no room behind this wall, so it stays."));
      const visited = { ...apartment.visited };
      for (const { room: next, theirs } of sides) if (focusable(next)) {
        const visit = visited[next.id] ?? { room: plannerRoom(next, room.height), items: [] };
        visited[next.id] = { ...visit, room: withGaps(visit.room, next, [theirs], !gone) };
      }
      return update({ room: settleDecor(withGaps(room, target, sides.map(s => s.mine), !gone)), apartment: { ...apartment, visited } });
    }
    const elsewhere = <T extends { wall: Wall }>(list: T[] = []) => list.filter(o => o.wall !== wall);
    const length = wallLength(room, wall);
    const next: PlannerRoom = { ...room, open: gone ? elsewhere(room.open) : [...elsewhere(room.open), { wall, offset: length / 2, width: length }],
      ...(!gone && { doors: elsewhere(room.doors), windows: elsewhere(room.windows) }) };
    update({ room: settleDecor(next) });
  }

  /** Puts a sample lamp, rug, plant or picture where such a thing usually goes. */
  function addDecor(kind: DecorKind, model: { id: string; size: Decor["size"] }) {
    const list = room.decor ?? [];
    if (list.length >= DECOR_LIMIT) return setMessage(tr("This room has enough decor. Remove something first."));
    const item = newDecor(kind, model, room, items, products, newUid());
    update({ room: { ...room, decor: [...list, item] } });
    select(item.id);
  }

  function moveDecor(item: Decor, x: number, z: number, rotation = item.rotation) {
    const list = room.decor ?? [];
    const now = list.find(d => d.id === item.id), next = now && placeDecor({ ...now, rotation }, room, x, z);
    if (!next || (now.x === next.x && now.z === next.z && now.rotation === next.rotation)) return;
    update({ room: { ...room, decor: list.map(d => d.id === item.id ? next : d) } }, `move ${item.id}`);
  }

  /** The room with the lamps and vases of moved pieces still standing on them. */
  function carried(moved: PlacedItem[]): PlannerRoom {
    const before = room.decor;
    if (!before?.length) return room;
    const after = moved.reduce((list, to) => {
      const from = items.find(i => i.uid === to.uid);
      return from ? carry(list, products[to.item_id], from, to) : list;
    }, before);
    return after === before ? room : { ...room, decor: after };
  }

  /**
   * Moves every piece to the position given for its uid. Applied only when every piece has
   * one and the planner's own checks pass, so a partial or stale layout never lands.
   */
  function applyArrangement(placements: Placement[], unplaced: string[], note?: string) {
    const result = arranged(room, items, products, placements, unplaced);
    if ("missing" in result) {
      const names = result.missing.map(i => products[i.item_id].name).join(", ");
      setMessage(tr("No arrangement fits {names}. Nothing was moved. Remove a piece or enlarge the room.", { names }));
      return false;
    }
    if ("invalid" in result) {
      setMessage(tr("The arrangement didn’t pass the planner’s checks. Nothing was moved."));
      return false;
    }
    const next = result.items;
    update({ items: next, room: carried(next) });
    offerUndo(true);
    setMessage(note || trn(next.length, "Arranged {n} piece.", "Arranged {n} pieces."));
    return true;
  }

  function importPlan(plan: Project) {
    const catalog = catalogFor(plan);
    if (findConflicts(plan.room, plan.items, catalog).size ||
        plan.items.some(i => catalog[i.item_id].height > plan.room.height)) return false;
    update({ ...plan, design: plan.design ?? project.design, apartment: plan.apartment });
    setSelectedId(null);
    offerUndo(true);
    setMessage(tr("Applied the new floor plan."));
    return true;
  }

  /** Replaces the project's room with a recreated apartment, opening one of its rooms. */
  function importApartment(plan: Flat, focus: string) {
    const target = plan.rooms.find(r => r.id === focus);
    if (!target) return false;
    update({ room: plannerRoom(target, plan.height), items: [], apartment: { plan, focus, visited: {} } });
    setSelectedId(null);
    offerUndo(true);
    setMessage(tr("Recreated the apartment. Furnishing: {room}.", { room: tr(target.name).toLowerCase() }));
    return true;
  }

  /** Opens another room of the apartment. The current room keeps its furniture and edits. */
  function focusRoom(id: string) {
    const apartment = project.apartment;
    const target = apartment?.plan.rooms.find(r => r.id === id);
    if (!apartment || !target || id === apartment.focus) return;
    const { [id]: visit, ...others } = apartment.visited;
    const visited = { ...others, [apartment.focus]: { room, items } };
    const next = visit ? refit(visit.room, { ...visit.room, height: room.height }) : null;
    const nextRoom = visit && typeof next !== "string" && next
      ? { ...visit.room, height: room.height, ...next } : plannerRoom(target, room.height);
    update({ room: nextRoom, items: visit?.items ?? [], apartment: { ...apartment, focus: id, visited } });
    setSelectedId(null);
    setMessage(tr("Furnishing: {room}.", { room: tr(target.name).toLowerCase() }));
  }

  function undoArrangement() {
    travel(true);
    setMessage(tr("Arrangement undone."));
  }

  function move(item: PlacedItem, x: number, z: number, rotation = item.rotation) {
    const next = position(item, room, x, z, rotation, products);
    if (!next) {
      setMessage(tr("This piece is too wide to rotate. Increase the room size first."));
      return;
    }
    if (blocksDoor(next, room, products)) {
      setMessage(tr("Keep the door swing clear."));
      return;
    }
    const current = items.find(entry => entry.uid === item.uid);
    if (!current || (current.x === next.x && current.z === next.z && current.rotation === rotation)) return;
    update({ items: items.map(entry => entry.uid === item.uid ? next : entry), room: carried([next]) }, `move ${item.uid}`);
  }

  function remove() {
    update(decor ? { room: { ...room, decor: room.decor!.filter(d => d !== decor) } } : { items: items.filter(i => i.uid !== selectedId) });
    select(null);
  }

  const persist = useCallback((name?: string) => {
    const previous = last.current;
    if (name === undefined && project === previous.project) return previous.entry;
    try {
      const next = localProjects().save(project, name ?? previous.entry?.name ?? "", previous.entry);
      last.current = { entry: next, project };
      setEntry(next);
      setStorageError("");
      return next;
    } catch (e) {
      const problem = e instanceof StaleProject
        ? tr("This project changed in another tab. Save a copy to keep these edits.")
        : tr("Couldn’t save. Allow browser storage and try again.");
      setStorageError(problem);
      throw new SaveError(problem);
    }
  }, [project]);

  // Coalesce continuous dragging. Flush before leaving the page, including mobile suspension.
  useEffect(() => {
    if (last.current.project === project) return;
    function flush() {
      try { persist(); } catch { /* storageError stays visible until a successful save */ }
    }
    function hidden() { if (document.hidden) flush(); }
    function leaving(event: BeforeUnloadEvent) {
      flush();
      if (last.current.project !== project) event.preventDefault();
    }
    const timer = window.setTimeout(flush, 500);
    document.addEventListener("visibilitychange", hidden);
    window.addEventListener("pagehide", flush);
    window.addEventListener("beforeunload", leaving);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", hidden);
      window.removeEventListener("pagehide", flush);
      window.removeEventListener("beforeunload", leaving);
    };
  }, [project, persist]);

  function renamed(next: SavedProject) {
    last.current.entry = next;
    setEntry(next);
  }

  return { project, entry, persist, renamed, storageError, products, selected, select, total, conflicts, message, resizeError, resize, add, addSet,
    move, remove, setOpenings, setWalls, addWall, toggleWall, importPlan, importApartment, focusRoom, applyArrangement, undoArrangement, canUndoArrangement,
    undo: history.past.length ? () => travel(true) : undefined,
    redo: history.future.length ? () => travel(false) : undefined,
    say: setMessage,
    isSaved: Boolean(entry && last.current.project === project),
    setDesign: (change: Partial<Design>) => setProject(prev => ({ ...prev, design: { ...prev.design!, ...change } })),
    setFloor: (floor: Floor) => update({ room: { ...room, floor } }, "floor"),
    setRates: (rates: Project["rates"]) => update({ rates }),
    setBudget: (budget: number) => update({ budget }),
    setStyle: (style: Style | "") => update({ style }),
    decor, addDecor, moveDecor,
    rotate: (direction = 1) => {
      const turn = (rotation: number) => (rotation + 360 + 90 * direction) % 360;
      if (selected) move(selected, selected.x, selected.z, turn(selected.rotation));
      else if (decor) moveDecor(decor, decor.x, decor.z, turn(decor.rotation));
    },
  };
}

export type Editor = ReturnType<typeof useProject>;
