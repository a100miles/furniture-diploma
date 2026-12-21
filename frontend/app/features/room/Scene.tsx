import { Canvas, useLoader, useThree, type ThreeEvent } from "@react-three/fiber";
import { Component, Suspense, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Box3, Mesh, type Object3D, OrthographicCamera, Plane, Vector3 } from "three";
import { GLTFLoader } from "three/examples/jsm/loaders/GLTFLoader.js";
import type { PlacedItem, Room } from "../../../src/lib/types";
import type { Product } from "../../services/catalog";
import type { Editor } from "../../state/useProject";
import { fit, genericFor, modelUrl, type GenericIndex, type GenericModel } from "./generic";
import { createModel } from "./model";
import { Shell } from "./Shell";
import { contactShadow } from "./textures";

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

/** A generic CC0 model stretched to the product's catalogue dimensions. */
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
    return fit(box.min.toArray(), box.max.toArray(), model.turn, product);
  }, [object, model.turn, product]);
  return (
    <group rotation-y={placement.rotation}>
      <group scale={placement.scale}>
        <primitive object={object} position={placement.offset} />
      </group>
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
      {generic ? <Fallback key={generic.asset} fallback={<primitive object={model} />}
        onError={() => onFail(generic.asset)}>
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

export default function Scene({ editor, zoom, models = {}, onFail = () => {} }: {
  editor: Editor; zoom: number; models?: GenericIndex; onFail?: (asset: string) => void;
}) {
  const { room, items } = editor.project;
  const [angle, setAngle] = useState(.65);
  const orbit = useRef<number | null>(null);
  const span = Math.max(room.width, room.length, room.height);
  return (
    <Canvas orthographic shadows frameloop="demand" dpr={[1, 2]} camera={{ far: 250 }}
      onPointerMissed={() => editor.select(null)}>
      <FitCamera room={room} zoom={zoom} angle={angle} />
      <hemisphereLight color="#fffdf7" groundColor="#e0cbb9" intensity={1.9} />
      <directionalLight position={[span, 2 * span, span * .35]} intensity={1.55} castShadow
        shadow-mapSize-width={1024} shadow-mapSize-height={1024} shadow-normalBias={.008}
        shadow-camera-left={-span * 1.5} shadow-camera-right={span * 1.5}
        shadow-camera-top={span * 1.5} shadow-camera-bottom={-span * 1.5} shadow-camera-far={span * 4} />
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
