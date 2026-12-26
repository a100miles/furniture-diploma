import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { tr, trn } from "../i18n";
import type { Door, PlacedItem, Placement, Room, Style } from "../../src/lib/types";
import type { Product } from "../services/catalog";
import { conflicts as findConflicts, openingProblem, refit, type Window } from "../services/openings";
import { plannerRoom, type Flat } from "../services/apartment";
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
      design.watercolor = localStorage.getItem("aula.watercolor") === "on";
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
  // A whole-room snapshot also allows undoing a floor plan import.
  const [beforeArrange, setBeforeArrange] = useState<Project | null>(null);
  const { room, items, listings } = project;
  // Every product the room can show: the samples plus saved marketplace snapshots.
  const products = useMemo(() => catalogFor({ listings }), [listings]);
  const selected = items.find(i => i.uid === selectedId);
  // In an apartment the budget covers every room.
  const total = useMemo(() => allItems(project).reduce((sum, i) => sum + products[i.item_id].price, 0), [items, project.apartment, products]);
  const conflicts = useMemo(() => findConflicts(room, items, products), [room, items, products]);

  function update(changes: Partial<Project>) {
    setProject(prev => ({ ...prev, ...changes }));
    setMessage("");
    setResizeError("");
    setBeforeArrange(null);
  }

  function select(id: string | null) {
    setSelectedId(id);
    setMessage("");
  }

  function resize(size: Room) {
    for (const visit of Object.values(project.apartment?.visited ?? {})) {
      if (visit.items.some(i => products[i.item_id].height > size.height) ||
          typeof refit(visit.room, { ...visit.room, height: size.height }) === "string") {
        setResizeError(tr("This ceiling is too low for the furniture or windows in another room."));
        return false;
      }
    }
    const openings = refit(room, size);
    if (typeof openings === "string") {
      setResizeError(openings);
      return false;
    }
    const next = { ...room, ...size, ...openings };
    const adjusted: PlacedItem[] = [];
    for (const item of items) {
      const placed = position(item, next, item.x, item.z, item.rotation, products);
      if (!placed) {
        setResizeError(`${products[item.item_id].name} won’t fit. Enter a larger dimension or remove the piece first.`);
        return false;
      }
      if (blocksDoor(placed, next, products)) {
        setResizeError(tr("Move the furniture or door before resizing the room."));
        return false;
      }
      adjusted.push(placed);
    }
    update({ room: next, items: adjusted });
    return true;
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
    update({ room: { ...room, doors, windows } });
    return "";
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
    const previous = project;
    update({ items: next });
    setBeforeArrange(previous);
    setMessage(note || trn(next.length, "Arranged {n} piece.", "Arranged {n} pieces."));
    return true;
  }

  function importPlan(plan: Project) {
    const catalog = catalogFor(plan);
    if (findConflicts(plan.room, plan.items, catalog).size ||
        plan.items.some(i => catalog[i.item_id].height > plan.room.height)) return false;
    update({ ...plan, design: plan.design ?? project.design, apartment: plan.apartment });
    setSelectedId(null);
    setBeforeArrange(project);
    setMessage(tr("Applied the new floor plan."));
    return true;
  }

  /** Replaces the project's room with a recreated apartment, opening one of its rooms. */
  function importApartment(plan: Flat, focus: string) {
    const target = plan.rooms.find(r => r.id === focus);
    if (!target) return false;
    const previous = project;
    update({ room: plannerRoom(target, plan.height), items: [], apartment: { plan, focus, visited: {} } });
    setSelectedId(null);
    setBeforeArrange(previous);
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
    if (!beforeArrange) return;
    update({ ...beforeArrange, apartment: beforeArrange.apartment, design: project.design });
    setSelectedId(null);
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
    update({ items: items.map(entry => entry.uid === item.uid ? next : entry) });
  }

  function remove() {
    update({ items: items.filter(i => i.uid !== selectedId) });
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
    move, remove, setOpenings, importPlan, importApartment, focusRoom, applyArrangement, undoArrangement, canUndoArrangement: Boolean(beforeArrange),
    say: setMessage,
    isSaved: Boolean(entry && last.current.project === project),
    setDesign: (change: Partial<Design>) => setProject(prev => ({ ...prev, design: { ...prev.design!, ...change } })),
    setRates: (rates: Project["rates"]) => update({ rates }),
    setBudget: (budget: number) => update({ budget }),
    setStyle: (style: Style | "") => update({ style }),
    rotate: (direction = 1) => selected && move(selected, selected.x, selected.z, (selected.rotation + 360 + 90 * direction) % 360),
  };
}

export type Editor = ReturnType<typeof useProject>;
