import { Line } from "@react-three/drei/core/Line";
import { Canvas, createPortal, useFrame, useThree, type ThreeEvent } from "@react-three/fiber";
import { useEffect, useLayoutEffect, useMemo, useRef } from "react";
import { OrthographicCamera, Plane, Scene as Overlay, Vector3 } from "three";
import type { PlacedItem } from "../../../src/lib/types";
import type { Editor } from "../../state/useProject";
import { orbitFrom, projectedSize, type View, type WallMode } from "./camera";
import { Apartment } from "./Apartment";
import { Furniture } from "./Furniture";
import type { GenericIndex } from "./generic";
import { Shell } from "./Shell";
import { contactShadow } from "./textures";
import { Daylight } from "./Daylight";
import { createWatercolor } from "./watercolor";
import type { LightAngles, Point } from "./windowLight";

const ground = new Plane(new Vector3(0, 1, 0), 0);
type Hit = ThreeEvent<PointerEvent>;

function capture(event: Hit) {
  event.stopPropagation();
  (event.target as Element).setPointerCapture(event.pointerId);
}

/** What the camera frames: the room, or the whole apartment around it. x and z are its top-left corner. */
type Bounds = { x: number; z: number; width: number; length: number; height: number };

function FitCamera({ room, view, zoom }: { room: Bounds; view: View; zoom: number }) {
  const { camera, size, invalidate } = useThree();
  useLayoutEffect(() => {
    if (!(camera instanceof OrthographicCamera)) return;
    const { width, length, height } = room;
    const { azimuth: angle, elevation } = view;
    const x = Math.sin(angle);
    const z = Math.cos(angle);
    const [span, rise] = projectedSize(width, length, height, view);
    const target = new Vector3(room.x + width / 2, height / 2, room.z + length / 2);
    const radius = 2 * Math.hypot(width, length, height);
    camera.far = radius * 2;
    camera.position.set(x * Math.cos(elevation), Math.sin(elevation), z * Math.cos(elevation))
      .multiplyScalar(radius).add(target);
    camera.lookAt(target);
    camera.zoom = zoom * Math.min(size.width * .9 / span, size.height * .9 / rise);
    camera.updateProjectionMatrix();
    invalidate();
  }, [room, size, camera, view, zoom, invalidate]);
  return null;
}

function Piece({ item, editor, invalid, models, onFail }: {
  item: PlacedItem; editor: Editor; invalid: boolean; models: GenericIndex; onFail: (asset: string) => void;
}) {
  const product = editor.products[item.item_id];
  const shadow = useMemo(contactShadow, []);
  const offset = useRef<Vector3 | null>(null);
  const selected = editor.selected?.uid === item.uid;
  useEffect(() => () => shadow.dispose(), [shadow]);

  return (
    <group position={[item.x, 0, item.z]} rotation-y={-item.rotation * Math.PI / 180}
      onPointerDown={event => {
        capture(event);
        editor.select(item.uid);
        offset.current = event.ray.intersectPlane(ground, new Vector3())?.sub(new Vector3(item.x, 0, item.z)) ?? null;
      }}
      onPointerMove={event => {
        if (!offset.current || !event.buttons) return;
        event.stopPropagation();
        const next = event.ray.intersectPlane(ground, new Vector3())?.sub(offset.current);
        if (next) editor.move(item, next.x, next.z);
      }}
      onPointerCancel={() => { offset.current = null; }}
      onPointerUp={() => { offset.current = null; }}>
      <Furniture product={product} models={models} style={editor.project.style} onFail={onFail} />
      <mesh rotation-x={-Math.PI / 2} position-y={.005} raycast={() => {}}>
        <planeGeometry args={[product.width * 1.45, product.depth * 1.45]} />
        <meshBasicMaterial map={shadow} transparent depthWrite={false} />
      </mesh>
      {(selected || invalid) && <mesh rotation-x={-Math.PI / 2} position-y={.01}>
        <planeGeometry args={[product.width + .08, product.depth + .08]} />
        <meshBasicMaterial color={invalid ? "#c62d1f" : "#8a5a34"} transparent opacity={.64} />
      </mesh>}
    </group>
  );
}

/** Keep catalogue footprints sharp and legible on top of both render styles. */
function RoomRender({ editor, watercolor }: { editor: Editor; watercolor: boolean }) {
  const overlay = useMemo(() => new Overlay(), []);
  const paint = useMemo(() => watercolor ? createWatercolor() : null, [watercolor]);
  const invalidate = useThree(state => state.invalidate);
  useLayoutEffect(() => {
    invalidate();
    return () => paint?.dispose();
  }, [invalidate, paint]);
  useFrame(({ gl, scene, camera }) => {
    if (paint) paint.render(gl, scene, camera);
    else gl.render(scene, camera);
    if (!overlay.children.length) return;
    const clear = gl.autoClear;
    gl.autoClear = false;
    gl.render(overlay, camera);
    gl.autoClear = clear;
  }, 1);
  return createPortal(<>
    {editor.project.items.map((item, i) => {
      const invalid = editor.conflicts.has(i);
      if (!invalid && editor.selected?.uid !== item.uid) return null;
      const product = editor.products[item.item_id];
      const x = product.width / 2, z = product.depth / 2;
      const points: Point[] = [[-x, 0, -z], [x, 0, -z], [x, 0, z], [-x, 0, z], [-x, 0, -z]];
      return <group key={item.uid} position={[item.x, .01, item.z]} rotation-y={-item.rotation * Math.PI / 180}>
        <Line points={points} color="#fffdf3" lineWidth={4} depthTest={false} toneMapped={false} />
        <Line points={points} color={invalid ? "#c62d1f" : "#5a3a22"} lineWidth={2.3}
          depthTest={false} toneMapped={false} renderOrder={1} />
      </group>;
    })}
  </>, overlay);
}

export default function Scene({ editor, zoom, models = {}, onFail = () => {}, watercolor, angles, view, turn, mode, labels, isolate }: {
  view: View; turn: (view: View) => void; mode: WallMode; labels: boolean; isolate: boolean;
  editor: Editor; zoom: number; models?: GenericIndex; onFail?: (asset: string) => void;
  watercolor: boolean; angles: LightAngles;
}) {
  const { room, items } = editor.project;
  const apartment = isolate ? undefined : editor.project.apartment;
  const flatRoom = apartment?.plan.rooms.find(r => r.id === apartment.focus);
  const bounds = useMemo(() => apartment && flatRoom
    ? { x: -flatRoom.x, z: -flatRoom.z, width: apartment.plan.width, length: apartment.plan.length, height: room.height }
    : { x: 0, z: 0, ...room }, [apartment, flatRoom, room]);
  const orbit = useRef<{ view: View; x: number; y: number; id: number } | null>(null);
  return (
    <Canvas orthographic shadows frameloop="demand" dpr={[1, 2]} camera={{ far: 250 }}
      onPointerMissed={() => editor.select(null)}>
      <FitCamera room={bounds} zoom={zoom} view={view} />
      <RoomRender editor={editor} watercolor={watercolor} />
      <hemisphereLight color="#fffdf7" groundColor="#e3d9cf" intensity={1.83} />
      <directionalLight position={[3, 6, 4]} intensity={1.32} />
      <Daylight room={room} angles={angles} />
      <group
        onPointerDown={event => {
          capture(event);
          editor.select(null);
          orbit.current = { view, x: event.clientX, y: event.clientY, id: event.pointerId };
        }}
        onPointerMove={event => {
          const start = orbit.current;
          if (!start || start.id !== event.pointerId || !event.buttons) return;
          event.stopPropagation();
          turn(orbitFrom(start.view, event.clientX - start.x, event.clientY - start.y));
        }}
        onPointerCancel={() => { orbit.current = null; }}
        onPointerUp={() => { orbit.current = null; }}>
        {/* Allow orbit drags on the entire empty canvas, including around a small apartment. */}
        <mesh rotation-x={-Math.PI / 2} position-y={-.2}>
          <planeGeometry args={[5000, 5000]} />
          <meshBasicMaterial colorWrite={false} depthWrite={false} />
        </mesh>
        {apartment
          ? <Apartment editor={editor} models={models} onFail={onFail} angle={view.azimuth} mode={mode} labels={labels} />
          : <Shell room={room} angle={view.azimuth} mode={mode} />}
      </group>
      {items.map((item, i) => <Piece key={item.uid} item={item} editor={editor} invalid={editor.conflicts.has(i)}
        models={models} onFail={onFail} />)}
    </Canvas>
  );
}
