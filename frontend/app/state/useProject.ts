import { useMemo, useState } from "react";
import type { Door, PlacedItem, Placement, Room, Style } from "../../src/lib/types";
import type { Product } from "../services/catalog";
import { conflicts as findConflicts, openingProblem, refit, type Window } from "../services/openings";
import { catalogFor, localProjects, type Project } from "../services/projects";
import { arranged, fitsAt, newItem, position } from "./edit";

const newUid = () => crypto.getRandomValues(new Uint32Array(2)).join("-");

export function useProject() {
  const [initial] = useState(localProjects.load);
  const [project, setProject] = useState(initial.project);
  const [saved, setSaved] = useState<Project | null>(initial.saved ? initial.project : null);
  const [message, setMessage] = useState(initial.error);
  const [resizeError, setResizeError] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  // The placements before the last automatic arrangement, while nothing else has changed.
  const [beforeArrange, setBeforeArrange] = useState<PlacedItem[] | null>(null);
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
    const previous = items;
    update({ items: next });
    setBeforeArrange(previous);
    setMessage(`Arranged ${next.length} ${next.length === 1 ? "piece" : "pieces"}.`);
    return true;
  }

  function undoArrangement() {
    if (!beforeArrange) return;
    update({ items: beforeArrange });
    setMessage("Arrangement undone.");
  }

  function move(item: PlacedItem, x: number, z: number, rotation = item.rotation) {
    const next = position(item, room, x, z, rotation, products);
    if (!next) {
      setMessage("This piece is too wide to rotate. Increase the room size first.");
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
    move, remove, save, setOpenings, applyArrangement, undoArrangement, canUndoArrangement: Boolean(beforeArrange),
    say: setMessage,
    isSaved: saved === project,
    setBudget: (budget: number) => update({ budget }),
    setStyle: (style: Style | "") => update({ style }),
    rotate: () => selected && move(selected, selected.x, selected.z, (selected.rotation + 90) % 360),
  };
}

export type Editor = ReturnType<typeof useProject>;
