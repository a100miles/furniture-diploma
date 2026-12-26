import { Line } from "@react-three/drei/core/Line";
import { Canvas, createPortal, useFrame, useThree } from "@react-three/fiber";
import { memo, useEffect, useLayoutEffect, useMemo, useRef } from "react";
import { OrthographicCamera, Scene as Overlay, Vector3 } from "three";
import type { PlacedItem } from "../../../src/lib/types";
import type { Editor } from "../../state/useProject";
import type { Frame } from "./navigation";
import { projectedSize, type View, type WallMode } from "./camera";
import { Apartment } from "./Apartment";
import { Furniture } from "./Furniture";
import type { GenericIndex } from "./generic";
import { Shell } from "./Shell";
import { contactShadow } from "./textures";
import { Daylight } from "./Daylight";
import { createWatercolor } from "./watercolor";
import type { LightAngles, Point } from "./windowLight";

/** What the camera frames: the room, or the whole apartment around it. x and z are its top-left corner. */
type Bounds = { x: number; z: number; width: number; length: number; height: number };

function FitCamera({ room, view, frame }: { room: Bounds; view: View; frame: Frame }) {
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
    camera.zoom = frame.zoom * Math.min(size.width * .9 / span, size.height * .9 / rise);
    camera.translateX(-frame.x / camera.zoom);
    camera.translateY(frame.y / camera.zoom);
    camera.updateProjectionMatrix();
    invalidate();
  }, [room, size, camera, view, frame, invalidate]);
  return null;
}

const Piece = memo(function Piece({ item, product, style, selected, invalid, models, onFail, pick }: {
  pick: (item: PlacedItem) => void;
  item: PlacedItem; product: Editor["products"][string]; style: Editor["project"]["style"];
  selected: boolean; invalid: boolean; models: GenericIndex; onFail: (asset: string) => void;
}) {
  const shadow = useMemo(contactShadow, []);
  useEffect(() => () => shadow.dispose(), [shadow]);

  return (
    <group position={[item.x, 0, item.z]} rotation-y={-item.rotation * Math.PI / 180}>
      <mesh visible={false} position-y={product.height / 2}
        onPointerDown={event => { event.stopPropagation(); pick(item); }}>
        <boxGeometry args={[product.width, product.height, product.depth]} />
      </mesh>
      <Furniture product={product} models={models} style={style} onFail={onFail} />
      <mesh rotation-x={-Math.PI / 2} position-y={.005} raycast={() => {}}>
        <planeGeometry args={[product.width * 1.45, product.depth * 1.45]} />
        <meshBasicMaterial map={shadow} transparent depthWrite={false} />
      </mesh>
      {(selected || invalid) && <mesh rotation-x={-Math.PI / 2} position-y={.01}>
        <planeGeometry args={[product.width + .08, product.depth + .08]} />
        <meshBasicMaterial color={invalid ? "#c62d1f" : "#529ac8"} transparent opacity={.64} />
      </mesh>}
    </group>
  );
});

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
        <Line points={points} color={invalid ? "#c62d1f" : "#15608c"} lineWidth={2.3}
          depthTest={false} toneMapped={false} renderOrder={1} />
      </group>;
    })}
  </>, overlay);
}

export default function Scene({ editor, frame, pick, models = {}, onFail = () => {}, watercolor, angles, view, mode, labels, isolate }: {
  view: View; pick: (item: PlacedItem) => void; mode: WallMode; labels: boolean; isolate: boolean;
  editor: Editor; frame: Frame; models?: GenericIndex; onFail?: (asset: string) => void;
  watercolor: boolean; angles: LightAngles;
}) {
  const { room, items, style } = editor.project;
  const { products } = editor;
  // A drag only changes the focused room's pieces. Keep the rest of the apartment mounted
  // and route the next pick or room switch to the current editor, including the latest items.
  const handlers = useRef({ pick, focusRoom: editor.focusRoom });
  useLayoutEffect(() => { handlers.current = { pick, focusRoom: editor.focusRoom }; });
  const selectPiece = useMemo(() => (item: PlacedItem) => handlers.current.pick(item), []);
  const apartment = isolate ? undefined : editor.project.apartment;
  const flatRoom = apartment?.plan.rooms.find(r => r.id === apartment.focus);
  const bounds = useMemo(() => apartment && flatRoom
    ? { x: -flatRoom.x, z: -flatRoom.z, width: apartment.plan.width, length: apartment.plan.length, height: room.height }
    : { x: 0, z: 0, ...room }, [apartment, flatRoom, room]);
  const architecture = useMemo(() => apartment
    ? <Apartment editor={{ project: { apartment, room, style }, products, focusRoom: id => handlers.current.focusRoom(id) }}
        models={models} onFail={onFail} angle={view.azimuth} mode={mode} labels={labels} />
    : <Shell room={room} angle={view.azimuth} mode={mode} />,
    [apartment, room, style, products, models, onFail, view.azimuth, mode, labels]);
  const daylight = useMemo(() => <Daylight room={room} angles={angles} />, [room, angles]);
  return (
    <Canvas orthographic shadows frameloop="demand" dpr={[1, 1.5]} camera={{ far: 250 }}>
      <FitCamera room={bounds} frame={frame} view={view} />
      <RoomRender editor={editor} watercolor={watercolor} />
      <hemisphereLight color="#fffdf7" groundColor="#e3d9cf" intensity={1.83} />
      <directionalLight position={[3, 6, 4]} intensity={1.32} />
      {daylight}
      {architecture}
      {items.map((item, i) => <Piece key={item.uid} pick={selectPiece} item={item} product={products[item.item_id]}
        style={style} selected={editor.selected?.uid === item.uid} invalid={editor.conflicts.has(i)}
        models={models} onFail={onFail} />)}
    </Canvas>
  );
}
