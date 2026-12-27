import { Line } from "@react-three/drei/core/Line";
import { Canvas, createPortal, useThree } from "@react-three/fiber";
import { memo, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { MeshBasicMaterial, NeutralToneMapping, OrthographicCamera, Scene as Overlay, Vector3 } from "three";
import type { PlacedItem } from "../../../src/lib/types";
import { decorHeight, decorRect, type Decor } from "../../services/decor";
import { floorOf, type Floor } from "../../services/floors";
import type { PlannerRoom } from "../../services/openings";
import type { Editor } from "../../state/useProject";
import type { Grip, Walls } from "../../state/useWalls";
import type { Frame } from "./navigation";
import { apartmentBuilding, roomBuilding, type Building } from "./building";
import { BuildingModel } from "./BuildingModel";
import { projectedSize, type View, type WallMode } from "./camera";
import { DecorPieces } from "./Decor";
import { Furniture } from "./Furniture";
import { loadIndex, type DecorIndex, type GenericIndex } from "./generic";
import { lampsIn, type Lamp } from "./lamps";
import { covering, estimate } from "./materials";
import { Neighbours } from "./Neighbours";
import { StageView, useStage } from "./Stage";
import { contactShadow } from "./textures";
import { WallGrips } from "./WallGrips";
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
    camera.updateMatrixWorld();
    invalidate();
  }, [room, size, camera, view, frame, invalidate]);
  return null;
}

/** Soft patches under furniture, shown while the view moves. At rest real shadows replace them. */
let blob: MeshBasicMaterial | undefined;
function contact() {
  if (!blob) {
    blob = new MeshBasicMaterial({ map: contactShadow(), transparent: true, depthWrite: false });
    blob.onBeforeRender = () => { blob!.opacity = estimate.value; };
  }
  return blob;
}

const Piece = memo(function Piece({ item, product, style, selected, invalid, models, onFail, pick }: {
  pick: (item: PlacedItem) => boolean;
  item: PlacedItem; product: Editor["products"][string]; style: Editor["project"]["style"];
  selected: boolean; invalid: boolean; models: GenericIndex; onFail: (asset: string) => void;
}) {
  const { refresh } = useStage();
  useLayoutEffect(refresh, [refresh, item, product, selected, invalid]);
  useLayoutEffect(() => refresh, [refresh]);
  return (
    <group position={[item.x, 0, item.z]} rotation-y={-item.rotation * Math.PI / 180}>
      <mesh visible={false} position-y={product.height / 2}
        onPointerDown={event => { if (pick(item)) event.stopPropagation(); }}>
        <boxGeometry args={[product.width, product.height, product.depth]} />
      </mesh>
      <Furniture product={product} models={models} style={style} onFail={onFail} />
      <mesh rotation-x={-Math.PI / 2} position-y={.006} raycast={() => {}} material={contact()} dispose={null}>
        <planeGeometry args={[product.width * 1.45, product.depth * 1.45]} />
      </mesh>
      {(selected || invalid) && <mesh rotation-x={-Math.PI / 2} position-y={.01}>
        <planeGeometry args={[product.width + .08, product.depth + .08]} />
        <meshBasicMaterial color={invalid ? "#c62d1f" : "#529ac8"} transparent opacity={.5} depthWrite={false} />
      </mesh>}
    </group>
  );
});

/** Keep catalogue footprints sharp and legible on top of both render styles. */
function Outlines({ editor, overlay }: { editor: Editor; overlay: Overlay }) {
  const { decor, project: { room, items } } = editor;
  const box = decor && decorRect(decor), y = decor ? decorHeight(decor, room, items, editor.products) + .01 : 0;
  // Around the base, or around something flat on a wall.
  const flat = decor && (decor.kind === "picture" || decor.kind === "mirror"), top = decor && flat ? decor.size[1] : 0;
  const [ax, az] = decor && flat && decor.rotation % 180 ? [0, 1] : [1, 0];
  return createPortal(<>
    {decor && box && <Outline invalid={false} points={flat ? ([[-1, 0], [1, 0], [1, 1], [-1, 1], [-1, 0]].map(([s, up]) =>
      [decor.x + ax * s * decor.size[0] / 2, y + up * top, decor.z + az * s * decor.size[0] / 2]) as Point[])
      : [[box.x0, y, box.z0], [box.x1, y, box.z0], [box.x1, y, box.z1], [box.x0, y, box.z1], [box.x0, y, box.z0]]} />}
    {editor.project.items.map((item, i) => {
      const invalid = editor.conflicts.has(i);
      if (!invalid && editor.selected?.uid !== item.uid) return null;
      const product = editor.products[item.item_id];
      const x = product.width / 2, z = product.depth / 2;
      const points: Point[] = [[-x, 0, -z], [x, 0, -z], [x, 0, z], [-x, 0, z], [-x, 0, -z]];
      return <group key={item.uid} position={[item.x, .01, item.z]} rotation-y={-item.rotation * Math.PI / 180}>
        <Outline points={points} invalid={invalid} />
      </group>;
    })}
  </>, overlay);
}

function Outline({ points, invalid }: { points: Point[]; invalid: boolean }) {
  return <>
    <Line points={points} color="#fffdf3" lineWidth={4} depthTest={false} toneMapped={false} />
    <Line points={points} color={invalid ? "#c62d1f" : "#15608c"} lineWidth={2.3} depthTest={false} toneMapped={false} renderOrder={1} />
  </>;
}

function Light({ building, room, angles, night, lamps }: { building: Building; room: PlannerRoom; angles: LightAngles; night: boolean; lamps: Lamp[] }) {
  const { lighting, refresh } = useStage();
  useLayoutEffect(() => {
    lighting.dusk(night, lamps, room);
    refresh();
  }, [lighting, refresh, night, lamps, room]);
  useLayoutEffect(() => {
    lighting.aim(building, room, angles);
    refresh();
  }, [lighting, refresh, building, room, angles]);
  return null;
}

/** The soft shadow of the whole model on the page. */
function Ground({ building: { slab } }: { building: Building }) {
  const shadow = useMemo(contactShadow, []);
  useEffect(() => () => shadow.dispose(), [shadow]);
  const w = slab.x1 - slab.x0, l = slab.z1 - slab.z0;
  return <mesh position={[(slab.x0 + slab.x1) / 2, -.17, (slab.z0 + slab.z1) / 2]} rotation-x={-Math.PI / 2}>
    <planeGeometry args={[w * 1.3, l * 1.3]} />
    <meshBasicMaterial transparent map={shadow} depthWrite={false} />
  </mesh>;
}

/** The first picture waits for the list of generic models, and through it for the models. */
function HoldIndex() {
  const { hold } = useStage();
  useEffect(() => hold(loadIndex()), [hold]);
  return null;
}

/** The outer walls that the cutaway view leaves standing, by the rule in the wall shader. */
function standingWalls(mode: WallMode, azimuth: number) {
  if (mode !== "cut") return mode === "full" ? "all" : "";
  const x = Math.sin(azimuth), z = Math.cos(azimuth);
  return Object.entries({ back: -z, front: z, left: -x, right: x }).filter(([, towards]) => towards < .07).map(([wall]) => wall).join();
}

/** The room without its decor, which changes far more often than the walls. */
function useShell({ width, length, height, doors, windows, open, walls, floor }: PlannerRoom): PlannerRoom {
  return useMemo(() => ({ width, length, height, doors, windows, open, walls, floor }), [width, length, height, doors, windows, open, walls, floor]);
}

/** The floor to draw: the wanted one as soon as its pictures are here, and until then the last one. */
function useLaid(wanted: Floor) {
  const [laid, setLaid] = useState(wanted);
  useEffect(() => {
    let live = true;
    void covering(wanted).catch(() => {}).then(() => { if (live) setLaid(wanted); });
    return () => { live = false; };
  }, [wanted]);
  return laid;
}

export default function Scene({ editor, trying, walls, frame, pick, grab, onOver, models = {}, decor, detailed, onFail = () => {}, onDrawn, watercolor, angles, night, ceiling, page, view, mode, labels, isolate }: {
  /** After dark, with or without the light on the ceiling; and the colour of the page around the room. */
  night: boolean; ceiling: boolean; page: "light" | "dark";
  view: View; pick: (item: PlacedItem | Decor) => boolean; mode: WallMode; labels: boolean; isolate: boolean;
  walls: Walls; grab: (grip: Grip) => void; onOver: (on: boolean) => void;
  /** A floor that is only being looked at. */
  trying: Floor | null;
  editor: Editor; frame: Frame; models?: GenericIndex; decor: DecorIndex; detailed: boolean; onFail?: (asset: string) => void;
  onDrawn: () => void; watercolor: boolean; angles: LightAngles;
}) {
  const { items, style } = editor.project;
  const { products } = editor, room = useShell(editor.project.room);
  // A drag only changes the focused room's pieces. Keep the rest of the apartment mounted
  // and route the next pick or room switch to the current editor, including the latest items.
  const handlers = useRef({ pick, focusRoom: editor.focusRoom });
  useLayoutEffect(() => { handlers.current = { pick, focusRoom: editor.focusRoom }; });
  const selectPiece = useMemo(() => (item: PlacedItem | Decor) => handlers.current.pick(item), []);
  const openRoom = useMemo(() => (id: string) => handlers.current.focusRoom(id), []);
  const apartment = isolate ? undefined : editor.project.apartment;
  const flatRoom = apartment?.plan.rooms.find(r => r.id === apartment.focus);
  const bounds = useMemo(() => apartment && flatRoom
    ? { x: -flatRoom.x, z: -flatRoom.z, width: apartment.plan.width, length: apartment.plan.length, height: room.height }
    : { x: 0, z: 0, ...room }, [apartment, flatRoom, room]);
  const floor = useLaid(trying ?? floorOf(room, editor.project.apartment?.plan.rooms.find(r => r.id === editor.project.apartment?.focus)?.name));
  const building = useMemo(() => {
    const shown = { ...room, floor };
    return apartment ? apartmentBuilding(apartment, shown) : roomBuilding(shown);
  }, [apartment, room, floor]);
  const lamps = useMemo(() => night ? lampsIn(editor.project.room, items, products, decor, ceiling) : [], [night, ceiling, editor.project.room, items, products, decor]);
  const overlay = useMemo(() => new Overlay(), []);
  const shown = walls.editing ? "low" : mode;
  return (
    <Canvas orthographic shadows="percentage" frameloop="demand" dpr={[1, 1.5]} camera={{ far: 250 }}
      gl={{ antialias: false, toneMapping: NeutralToneMapping, powerPreference: "high-performance" }}>
      <StageView watercolor={watercolor} night={night} page={page} overlay={overlay} onDrawn={onDrawn}>
        <FitCamera room={bounds} frame={frame} view={view} />
        <Light building={building} room={room} angles={angles} night={night} lamps={lamps} />
        <Outlines editor={editor} overlay={overlay} />
        {walls.editing && <WallGrips room={room} walls={walls} grab={grab} overlay={overlay} onOver={onOver} />}
        {detailed && <HoldIndex />}
        <Ground building={building} />
        <BuildingModel building={building} angle={view.azimuth} mode={shown} />
        {apartment && <Neighbours apartment={apartment} products={products} style={style} models={models} decor={decor} full={shown === "full"}
          onFail={onFail} labels={labels} open={openRoom} />}
        <DecorPieces room={editor.project.room} products={products} items={items} decor={decor} standing={standingWalls(shown, view.azimuth)} pick={selectPiece} />
        {items.map((item, i) => <Piece key={item.uid} pick={selectPiece} item={item} product={products[item.item_id]}
          style={style} selected={editor.selected?.uid === item.uid} invalid={editor.conflicts.has(i)}
          models={models} onFail={onFail} />)}
      </StageView>
    </Canvas>
  );
}
