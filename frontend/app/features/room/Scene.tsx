import { Line } from "@react-three/drei/core/Line";
import { Canvas, createPortal, useFrame, useLoader, useThree, type ThreeEvent } from "@react-three/fiber";
import { Component, Suspense, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Box3, Mesh, type Object3D, OrthographicCamera, Plane, Scene as Overlay, Vector3 } from "three";
import { GLTFLoader } from "three/examples/jsm/loaders/GLTFLoader.js";
import type { PlacedItem, Room } from "../../../src/lib/types";
import type { Product } from "../../services/catalog";
import type { Editor } from "../../state/useProject";
import { fit, genericFor, modelUrl, type GenericIndex, type GenericModel } from "./generic";
import { createModel } from "./model";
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

function FitCamera({ room, angle, zoom }: { room: Room; angle: number; zoom: number }) {
  const { camera, size, invalidate } = useThree();
  useLayoutEffect(() => {
    if (!(camera instanceof OrthographicCamera)) return;
    const { width, length, height } = room;
    const x = Math.sin(angle);
    const z = Math.cos(angle);
    const elevation = .53;
    const span = (width + .2) * z + (length + .2) * x;
    const rise = ((width + .2) * x + (length + .2) * z) * Math.sin(elevation)
      + (height + .16) * Math.cos(elevation);
    const target = new Vector3(width / 2, height / 2, length / 2);
    camera.position.set(x * 90, Math.tan(elevation) * 90, z * 90).add(target);
    camera.lookAt(target);
    camera.zoom = zoom * Math.min(size.width * .9 / span, size.height * .9 / rise);
    camera.updateProjectionMatrix();
    invalidate();
  }, [room, size, camera, angle, zoom, invalidate]);
  return null;
}

/** Shows the parametric shape if the generic model cannot be loaded. */
class Fallback extends Component<{ fallback: ReactNode; children: ReactNode; onError: () => void },
  { failed: boolean }> {
  state = { failed: false };
  static getDerivedStateFromError() { return { failed: true }; }
  componentDidCatch() { this.props.onError(); }
  render() { return this.state.failed ? this.props.fallback : this.props.children; }
}

/** A generic ABO model stretched to the product's catalogue dimensions. */
function Generic({ model, product }: { model: GenericModel; product: Product }) {
  const gltf = useLoader(GLTFLoader, modelUrl(model));
  // Clones share geometry and materials with the loader cache, so they are not disposed here.
  const object = useMemo(() => {
    const copy: Object3D = gltf.scene.clone(true);
    copy.traverse(child => {
      if (child instanceof Mesh) child.castShadow = child.receiveShadow = true;
    });
    return copy;
  }, [gltf]);
  const placement = useMemo(() => {
    object.updateMatrixWorld(true);
    const box = new Box3().setFromObject(object);
    return fit(box.min.toArray(), box.max.toArray(), product);
  }, [object, product]);
  return (
    <group scale={placement.scale}>
      <primitive object={object} position={placement.offset} />
    </group>
  );
}

function Piece({ item, editor, invalid, models, onFail }: {
  item: PlacedItem; editor: Editor; invalid: boolean; models: GenericIndex; onFail: (asset: string) => void;
}) {
  const product = editor.products[item.item_id];
  const model = useMemo(() => createModel(product), [product]);
  const generic = genericFor(product, models);
  const shadow = useMemo(contactShadow, []);
  const offset = useRef<Vector3 | null>(null);
  const selected = editor.selected?.uid === item.uid;
  useEffect(() => () => {
    model.traverse(child => {
      if (child instanceof Mesh) {
        child.geometry.dispose();
        child.material.dispose();
      }
    });
    shadow.dispose();
  }, [model, shadow]);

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
      onPointerUp={() => { offset.current = null; }}>
      {generic ? <Fallback key={generic.id} fallback={<primitive object={model} />}
        onError={() => onFail(generic.id)}>
        <Suspense fallback={<primitive object={model} />}>
          <Generic model={generic} product={product} />
        </Suspense>
      </Fallback> : <primitive object={model} />}
      <mesh rotation-x={-Math.PI / 2} position-y={.005} raycast={() => {}}>
        <planeGeometry args={[product.width * 1.45, product.depth * 1.45]} />
        <meshBasicMaterial map={shadow} transparent depthWrite={false} />
      </mesh>
      {(selected || invalid) && <mesh rotation-x={-Math.PI / 2} position-y={.01}>
        <planeGeometry args={[product.width + .08, product.depth + .08]} />
        <meshBasicMaterial color={invalid ? "#b3452f" : "#51694a"} transparent opacity={.64} />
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
        <Line points={points} color={invalid ? "#bd361b" : "#255a38"} lineWidth={2.3}
          depthTest={false} toneMapped={false} renderOrder={1} />
      </group>;
    })}
  </>, overlay);
}

export default function Scene({ editor, zoom, models = {}, onFail = () => {}, watercolor, angles }: {
  editor: Editor; zoom: number; models?: GenericIndex; onFail?: (asset: string) => void;
  watercolor: boolean; angles: LightAngles;
}) {
  const { room, items } = editor.project;
  const [angle, setAngle] = useState(.65);
  const orbit = useRef<number | null>(null);
  return (
    <Canvas orthographic shadows frameloop="demand" dpr={[1, 2]} camera={{ far: 250 }}
      onPointerMissed={() => editor.select(null)}>
      <FitCamera room={room} zoom={zoom} angle={angle} />
      <RoomRender editor={editor} watercolor={watercolor} />
      <hemisphereLight color="#fffdf7" groundColor="#e3d9cf" intensity={2.05} />
      <directionalLight position={[1, 2, .55]} intensity={1.18} />
      <Daylight room={room} angles={angles} />
      <group
        onPointerDown={event => {
          capture(event);
          editor.select(null);
          orbit.current = angle + event.clientX / 240;
        }}
        onPointerMove={event => {
          if (orbit.current !== null && event.buttons) {
            setAngle(Math.min(1.41, Math.max(.16, orbit.current - event.clientX / 240)));
          }
        }}
        onPointerUp={() => { orbit.current = null; }}>
        <Shell room={room} />
      </group>
      {items.map((item, i) => <Piece key={item.uid} item={item} editor={editor} invalid={editor.conflicts.has(i)}
        models={models} onFail={onFail} />)}
    </Canvas>
  );
}
