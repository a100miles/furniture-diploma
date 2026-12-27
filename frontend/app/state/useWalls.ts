import { useEffect, useState } from "react";
import type { Wall } from "../../src/lib/types";
import { validDimension } from "../services/projects";
import { wallLength, WALLS } from "../services/openings";
import { removed } from "../services/structure";
import { freeWallDoor, movedWall, turnedWall, wallProblem, WALL_LIMITS, type InnerWall, type WallPart } from "../services/walls";
import { tr } from "../i18n";
import type { Editor } from "./useProject";

/** What a drag holds: an interior wall or one of its ends as they were, or an outer wall. */
export type Grip = { inner: InnerWall; part: WallPart } | { outer: Wall };
export const isOuter = (id: string | null): id is Wall => WALLS.includes(id as Wall);

const step = (v: number) => Math.round(v / .05) * .05;
const key = ({ id, along, at, from, to }: InnerWall) => [id, along, at, from, to].join();

/** Editing walls in the view: which wall is selected, and where an outer wall is being dragged to. */
export function useWalls(editor: Editor) {
  const [editing, setEditing] = useState(false);
  const [selected, select] = useState<string | null>(null);
  /** An outer wall moves when it is let go, because the whole view is fitted to the room. */
  const [ghost, setGhost] = useState<{ wall: Wall; out: number } | null>(null);
  const { room, apartment } = editor.project;
  const inner = room.walls?.find(w => w.id === selected);
  const target = apartment?.plan.rooms.find(r => r.id === apartment.focus);
  useEffect(() => { select(null); }, [apartment?.focus]);

  /** An outer wall stands, was taken down here, or is missing on the floor plan already. */
  function state(wall: Wall): "up" | "down" | "open" {
    if ((target ? removed(target, room) : room.open ?? []).some(o => o.wall === wall)) return "down";
    const gaps = (room.open ?? []).reduce((n, o) => o.wall === wall ? n + o.width : n, 0);
    return gaps > wallLength(room, wall) - .05 ? "open" : "up";
  }

  function change(next: InnerWall, name = "") {
    const problem = editor.setWalls((room.walls ?? []).map(w => w.id === next.id ? next : w), name);
    if (problem) editor.say(problem);
    return problem;
  }

  function drag(grip: Grip, dx: number, dz: number, done: boolean, sticky = true) {
    if ("inner" in grip) {
      const next = movedWall(room, grip.inner, grip.part, dx, dz, sticky);
      const now = room.walls?.find(w => w.id === next.id);
      if (!now || key(now) === key(next)) return;
      const problem = wallProblem(room, next);
      // Where it cannot stand, the wall waits at its last good place.
      if (problem) editor.say(problem);
      else change(next, `wall ${next.id}`);
      return;
    }
    const { outer } = grip;
    if (apartment) return editor.say(tr("The outer walls of this room follow the floor plan. You can take one down or add walls inside."));
    const across = outer === "left" || outer === "right";
    const size = across ? room.width : room.length;
    const out = step({ left: -dx, right: dx, back: -dz, front: dz }[outer]);
    const next = Math.round((size + out) * 100) / 100;
    if (!validDimension(next)) return;
    if (!done) {
      setGhost({ wall: outer, out });
      return editor.say(tr("{w} × {l} m", { w: across ? next : room.width, l: across ? room.length : next }));
    }
    setGhost(null);
    if (Math.abs(next - size) < .01) return;
    const problem = editor.resize({ ...room, [across ? "width" : "length"]: next },
      { x: outer === "left" ? next - size : 0, z: outer === "back" ? next - size : 0 }, `outer ${outer}`);
    if (problem) editor.say(problem);
  }

  return {
    editing, selected, select, ghost, inner, change, drag, state,
    /** The outer walls of a room from a floor plan stay where they are. */
    fixed: Boolean(apartment),
    toggle(on = !editing) {
      setEditing(on);
      setGhost(null);
      select(null);
      if (on) editor.select(null);
    },
    add() {
      const id = editor.addWall();
      if (id) {
        setEditing(true);
        select(id);
      }
    },
    addDoor(wall = inner) {
      if (!wall) return;
      const next = wall.doors.length < WALL_LIMITS.doors ? freeWallDoor(room, wall) : null;
      if (next) change(next);
      else editor.say(tr("There is no place for another door in this wall."));
    },
    /** The drag was interrupted: an outer wall stays where it was. */
    release: () => setGhost(null),
    turn() { if (inner) change(turnedWall(room, inner)); },
    /** Takes the selected wall away, or puts an outer wall back. */
    remove() {
      if (inner) {
        editor.setWalls(room.walls!.filter(w => w !== inner));
        select(null);
      } else if (isOuter(selected) && state(selected) !== "open") editor.toggleWall(selected, state(selected) === "down");
    },
    nudge(dx: number, dz: number) {
      if (inner) drag({ inner, part: "body" }, dx, dz, true, false);
      else if (isOuter(selected)) drag({ outer: selected }, dx, dz, true);
    },
  };
}

export type Walls = ReturnType<typeof useWalls>;
