import { useMemo, useState } from "react";
import type { Door, PlacedItem, Placement, Room, Style } from "../../src/lib/types";
import type { Product } from "../services/catalog";
import { conflicts as findConflicts, openingProblem, refit, type Window } from "../services/openings";
import { catalogFor, localProjects, type Project } from "../services/projects";
import { arranged, blocksDoor, fitsAt, newItem, position } from "./edit";

const newUid = () => crypto.getRandomValues(new Uint32Array(2)).join("-");

export function useProject() {
  const [initial] = useState(localProjects.load);
  const [project, setProject] = useState(initial.project);
  const [saved, setSaved] = useState<Project | null>(initial.saved ? initial.project : null);
  const [message, setMessage] = useState(initial.error);
  const [resizeError, setResizeError] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  // A whole-room snapshot also allows undoing a floor plan import.
  const [beforeArrange, setBeforeArrange] = useState<Project | null>(null);
  const { room, items, listings } = project;
  // Every product the room can show: the samples plus saved marketplace snapshots.
  const products = useMemo(() => catalogFor({ listings }), [listings]);
  const selected = items.find(i => i.uid === selectedId);
  const total = items.reduce((sum, i) => sum + products[i.item_id].price, 0);
  const conflicts = findConflicts(room, items, products);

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
    const openings = refit(room, size);
    if (typeof openings === "string") {
      setResizeError(openings);
      return false;
    }
    const next = { ...size, ...openings };
    const adjusted: PlacedItem[] = [];
    for (const item of items) {
      const placed = position(item, next, item.x, item.z, item.rotation, products);
      if (!placed) {
        setResizeError(`${products[item.item_id].name} won’t fit. Enter a larger dimension or remove the piece first.`);
        return false;
      }
      if (blocksDoor(placed, next, products)) {
        setResizeError("Move the furniture or door before resizing the room.");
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
      if (previous && placed.some(i => i.item_id === product.id) &&
          (previous.width !== product.width || previous.depth !== product.depth || previous.height !== product.height)) {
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
      setMessage("No free space found. Move a piece or enlarge the room.");
      return false;
    }
    update({ items: next.items, listings: next.listings });
    select(next.added[0].uid);
    if (next.moved) setMessage("The suggested spot is taken now, so the piece went to the nearest free space.");
    return true;
  }

  function addSet(entries: { product: Product; spot: Placement }[]) {
    const next = arrange(entries);
    if (!next || next.moved) {
      setMessage("The room changed since this set was checked. Search again to place it together.");
      return false;
    }
    update({ items: next.items, listings: next.listings });
    select(next.added[0].uid);
    setMessage(`Added ${entries.length} pieces in their checked positions.`);
    return true;
  }

  /** Replaces the doors and windows. Returns why not, or "" when applied. */
  function setOpenings(doors: Door[], windows: Window[]) {
    const all = [...doors.map(d => ["door", d] as const), ...windows.map(w => ["window", w] as const)];
    for (const [i, [kind, o]] of all.entries()) {
      const problem = openingProblem(room, kind, o, all.filter((_, j) => j !== i).map(([, x]) => x));
      if (problem) return problem;
    }
    if (items.some(item => blocksDoor(item, { ...room, doors }, products))) {
      return "Move furniture out of the door swing first.";
    }
    update({ room: { ...room, doors, windows } });
    return "";
  }

  /**
   * Moves every piece to the position given for its uid. Applied only when every piece has
   * one and the planner's own checks pass, so a partial or stale layout never lands.
   */
  function applyArrangement(placements: Placement[], unplaced: string[]) {
    const result = arranged(room, items, products, placements, unplaced);
    if ("missing" in result) {
      const names = result.missing.map(i => products[i.item_id].name).join(", ");
      setMessage(`No arrangement fits ${names}. Nothing was moved. Remove a piece or enlarge the room.`);
      return false;
    }
    if ("invalid" in result) {
      setMessage("The arrangement didn’t pass the planner’s checks. Nothing was moved.");
      return false;
    }
    const next = result.items;
    const previous = project;
    update({ items: next });
    setBeforeArrange(previous);
    setMessage(`Arranged ${next.length} ${next.length === 1 ? "piece" : "pieces"}.`);
    return true;
  }

  function importPlan(plan: Project) {
    const catalog = catalogFor(plan);
    if (findConflicts(plan.room, plan.items, catalog).size ||
        plan.items.some(i => catalog[i.item_id].height > plan.room.height)) return false;
    update(plan);
    setSelectedId(null);
    setBeforeArrange(project);
    setMessage("Applied the new floor plan.");
    return true;
  }

  function undoArrangement() {
    if (!beforeArrange) return;
    update(beforeArrange);
    setSelectedId(null);
    setMessage("Arrangement undone.");
  }

  function move(item: PlacedItem, x: number, z: number, rotation = item.rotation) {
    const next = position(item, room, x, z, rotation, products);
    if (!next) {
      setMessage("This piece is too wide to rotate. Increase the room size first.");
      return;
    }
    if (blocksDoor(next, room, products)) {
      setMessage("Keep the door swing clear.");
      return;
    }
    if (item.x === next.x && item.z === next.z && item.rotation === rotation) return;
    update({ items: items.map(entry => entry.uid === item.uid ? next : entry) });
  }

  function remove() {
    update({ items: items.filter(i => i.uid !== selectedId) });
    select(null);
  }

  function save() {
    try {
      localProjects.save(project);
      setSaved(project);
      setMessage("Project saved in this browser.");
    } catch {
      setMessage("Couldn’t save. Allow browser storage and try again.");
    }
  }

  return { project, products, selected, select, total, conflicts, message, resizeError, resize, add, addSet,
    move, remove, save, setOpenings, importPlan, applyArrangement, undoArrangement, canUndoArrangement: Boolean(beforeArrange),
    say: setMessage,
    isSaved: saved === project,
    setBudget: (budget: number) => update({ budget }),
    setStyle: (style: Style | "") => update({ style }),
    rotate: () => selected && move(selected, selected.x, selected.z, (selected.rotation + 90) % 360),
  };
}

export type Editor = ReturnType<typeof useProject>;
