import { useEffect, useRef, useState, type PointerEvent as Pointer, type MouseEvent } from "react";
import type { PlacedItem } from "../../../src/lib/types";
import type { Decor } from "../../services/decor";
import type { Editor } from "../../state/useProject";
import type { Grip, Walls } from "../../state/useWalls";
import { homeView, orbitFrom, projectedSize, type View } from "./camera";

type Point = { x: number; y: number };
export type Frame = Point & { zoom: number };
const initial: Frame = { x: 0, y: 0, zoom: 1 };
const centre = { x: 0, y: 0 };
const point = (e: Pointer) => ({ x: e.clientX, y: e.clientY });
const distance = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y);
const midpoint = (a: Point, b: Point) => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });
const relative = (p: Point, rect: DOMRect) => ({
  x: p.x - rect.left - rect.width / 2, y: p.y - rect.top - rect.height / 2,
});

/** Preserve the world point under a wheel cursor or the moving pinch midpoint. */
export function reframe(start: Frame, factor: number, from = centre, to = from): Frame {
  const zoom = Math.max(.45, Math.min(6, start.zoom * factor));
  const ratio = zoom / start.zoom;
  return { x: to.x + (start.x - from.x) * ratio, y: to.y + (start.y - from.y) * ratio, zoom };
}

/** Inverse of the orthographic ground projection, in metres. */
export function groundDelta(view: View, dx: number, dy: number, scale: number) {
  const sin = Math.sin(view.azimuth), cos = Math.cos(view.azimuth);
  const depth = dy / Math.sin(view.elevation);
  return { x: (dx * cos + depth * sin) / scale, z: (depth * cos - dx * sin) / scale };
}

type Gesture = {
  first: Point; second?: Point; pan: boolean; item?: PlacedItem | Decor; grip?: Grip;
  view: View; frame: Frame; rect: DOMRect; moved: boolean;
};

export function useNavigation(editor: Editor, three: boolean, isolated: boolean, walls: Walls) {
  const viewport = useRef<HTMLDivElement>(null);
  const pointers = useRef(new Map<number, Point>());
  const gesture = useRef<Gesture>();
  const [camera, setCamera] = useState(homeView);
  const [frame, setFrame] = useState(initial);
  const [hand, setHand] = useState(false);
  const pending = useRef<number>();
  const suppressClick = useRef(false);
  const { room, apartment } = editor.project;
  const bounds = (!isolated && apartment?.plan) || room;
  function reset() {
    setFrame(initial);
    setCamera(homeView);
    setHand(false);
  }
  useEffect(() => {
    const el = viewport.current!;
    function wheel(e: WheelEvent) {
      if (e.ctrlKey && e.deltaMode !== 0) return;
      e.preventDefault();
      const anchor = relative({ x: e.clientX, y: e.clientY }, el.getBoundingClientRect());
      const delta = e.deltaY * (e.deltaMode ? 16 : 1);
      setFrame(f => reframe(f, Math.exp(-delta * (e.ctrlKey ? .008 : .0018)), anchor));
    }
    el.addEventListener("wheel", wheel, { passive: false });
    return () => {
      el.removeEventListener("wheel", wheel);
      if (pending.current !== undefined) cancelAnimationFrame(pending.current);
    };
  }, []);
  useEffect(() => {
    setFrame(initial);
    gesture.current = undefined;
    pointers.current.clear();
    if (pending.current !== undefined) cancelAnimationFrame(pending.current);
  }, [three, isolated, apartment?.plan]);

  function start(event: Pointer<HTMLDivElement>) {
    const target = event.target as Element;
    if (target.closest(".flat-label")) return;
    const active = pointers.current;
    if (active.size >= 2) return;
    target.setPointerCapture(event.pointerId);
    active.set(event.pointerId, point(event));
    const [first, second] = active.values();
    const pan = hand || event.shiftKey || event.button !== 0;
    suppressClick.current = !!second || pan;
    if (pending.current !== undefined) cancelAnimationFrame(pending.current);
    gesture.current = { first, second, view: camera, frame, pan, rect: event.currentTarget.getBoundingClientRect(), moved: false };
  }
  // Only hit-test on press. Later movement is independent of the complexity of the mesh.
  /** Whether the press was on something to take. Furniture stays put while walls are edited. */
  function pick(item: PlacedItem | Decor) {
    const drag = gesture.current;
    if (walls.editing || !drag || drag.second || drag.pan) return false;
    drag.item = item;
    editor.select("uid" in item ? item.uid : item.id);
    return true;
  }
  function grab(grip: Grip) {
    const drag = gesture.current;
    if (!drag || drag.second || drag.pan) return;
    drag.grip = grip;
    walls.select("inner" in grip ? grip.inner.id : grip.outer);
  }
  function apply(drag: Gesture, done = false) {
    const [a, b] = pointers.current.values();
    if (!a || !drag.moved) return;
    const { first, second, rect, view, frame: base, item } = drag;
    if (second && b) {
      setFrame(reframe(base, distance(a, b) / Math.max(1, distance(first, second)),
        relative(midpoint(first, second), rect), relative(midpoint(a, b), rect)));
      return;
    }
    const dx = a.x - first.x, dy = a.y - first.y;
    if (item || drag.grip) {
      const [span, rise] = projectedSize(bounds.width, bounds.length, room.height, view);
      const scale = three ? base.zoom * Math.min(rect.width * .9 / span, rect.height * .9 / rise)
        : viewport.current!.querySelector(".floor")!.getBoundingClientRect().width / room.width;
      if (!scale) return;
      const delta = three ? groundDelta(view, dx, dy, scale) : { x: dx / scale, z: dy / scale };
      if (drag.grip) walls.drag(drag.grip, delta.x, delta.z, done);
      else if (item && "uid" in item) editor.move(item, item.x + delta.x, item.z + delta.z);
      else if (item) editor.moveDecor(item, item.x + delta.x, item.z + delta.z);
    } else if (drag.pan || !three) {
      setFrame({ ...base, x: base.x + dx, y: base.y + dy });
    } else setCamera(orbitFrom(view, dx, dy));
  }
  function move(e: Pointer<HTMLDivElement>) {
    const drag = gesture.current;
    if (!drag || !pointers.current.has(e.pointerId)) return;
    pointers.current.set(e.pointerId, point(e));
    if (!drag.second && !drag.moved && distance(point(e), drag.first) < (e.pointerType === "touch" ? 6 : 3)) return;
    drag.moved = suppressClick.current = true;
    if (pending.current !== undefined) cancelAnimationFrame(pending.current);
    pending.current = requestAnimationFrame(() => apply(drag));
  }
  function finish(e: Pointer<HTMLDivElement>) {
    const drag = gesture.current;
    if (!pointers.current.has(e.pointerId)) return;
    if (pending.current !== undefined) cancelAnimationFrame(pending.current);
    if (drag && e.type === "pointerup") {
      if (drag.moved) {
        pointers.current.set(e.pointerId, point(e));
        apply(drag, true);
      }
      else if (!drag.item && !drag.grip && !drag.second && !drag.pan) {
        editor.select(null);
        walls.select(null);
      }
    }
    pointers.current.delete(e.pointerId);
    if (drag?.grip && e.type !== "pointerup") walls.release();
    // Don't let the remaining finger turn a pinch into an accidental furniture drag.
    gesture.current = undefined;
  }
  return {
    viewport, camera, setCamera, frame, hand, setHand, reset, pick, grab,
    zoom: (factor: number) => setFrame(f => reframe(f, factor)),
    events: {
      onPointerDownCapture: start, onPointerMoveCapture: move, onPointerUpCapture: finish,
      onPointerCancelCapture: finish, onLostPointerCapture: finish,
      onContextMenu: (e: MouseEvent) => e.preventDefault(),
      onClickCapture: (e: MouseEvent) => {
        if (e.detail && suppressClick.current && !(e.target as Element).closest(".flat-label")) {
          e.preventDefault();
          e.stopPropagation();
        }
      },
    },
  };
}
