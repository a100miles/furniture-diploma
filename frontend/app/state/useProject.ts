import { useState } from "react";
import { invalidIndices } from "../../src/lib/geometry";
import type { PlacedItem, Room, Style } from "../../src/lib/types";
import { products, type Product } from "../services/catalog";
import { localProjects, type Project } from "../services/projects";
import { newItem, position } from "./edit";

export function useProject() {
  const [initial] = useState(localProjects.load);
  const [project, setProject] = useState(initial.project);
  const [saved, setSaved] = useState<Project | null>(initial.saved ? initial.project : null);
  const [message, setMessage] = useState(initial.error);
  const [resizeError, setResizeError] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const { room, items } = project;
  const selected = items.find(i => i.uid === selectedId);
  const total = items.reduce((sum, i) => sum + products[i.item_id].price, 0);
  const conflicts = invalidIndices(room, items, products);

  function update(changes: Partial<Project>) {
    setProject(prev => ({ ...prev, ...changes }));
    setMessage("");
    setResizeError("");
  }

  function select(id: string | null) {
    setSelectedId(id);
    setMessage("");
  }

  function resize(next: Room) {
    const adjusted: PlacedItem[] = [];
    for (const item of items) {
      const placed = position(item, next, item.x, item.z);
      if (!placed) {
        setResizeError(`${products[item.item_id].name} won’t fit. Enter a larger dimension or remove the piece first.`);
        return false;
      }
      adjusted.push(placed);
    }
    update({ room: next, items: adjusted });
    return true;
  }

  function add(product: Product) {
    const uid = crypto.getRandomValues(new Uint32Array(2)).join("-");
    const item = newItem(product, room, items, uid);
    if (!item) {
      setMessage("No free space found. Move a piece or enlarge the room.");
      return false;
    }
    update({ items: [...items, item] });
    select(item.uid);
    return true;
  }

  function move(item: PlacedItem, x: number, z: number, rotation = item.rotation) {
    const next = position(item, room, x, z, rotation);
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

  return { project, selected, select, total, conflicts, message, resizeError, resize, add, move, remove, save,
    isSaved: saved === project,
    setBudget: (budget: number) => update({ budget }),
    setStyle: (style: Style | "") => update({ style }),
    rotate: () => selected && move(selected, selected.x, selected.z, (selected.rotation + 90) % 360),
  };
}

export type Editor = ReturnType<typeof useProject>;
