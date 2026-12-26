import { useLoader } from "@react-three/fiber";
import { Component, memo, Suspense, useEffect, useMemo, type ReactNode } from "react";
import { Mesh } from "three";
import { GLTFLoader } from "three/examples/jsm/loaders/GLTFLoader.js";
import type { Style } from "../../../src/lib/types";
import type { Product } from "../../services/catalog";
import { genericFor, modelUrl, type GenericIndex, type GenericModel } from "./generic";
import { createModel, genericModel } from "./model";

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
  const object = useMemo(() => genericModel(gltf.scene, product), [gltf, product]);
  // Geometry and materials belong to the loader cache.
  return <primitive object={object} dispose={null} />;
}

function Simple({ product }: { product: Product }) {
  const model = useMemo(() => createModel(product), [product]);
  useEffect(() => () => {
    model.traverse(child => {
      if (child instanceof Mesh) {
        child.geometry.dispose();
        child.material.dispose();
      }
    });
  }, [model]);
  return <primitive object={model} />;
}

/** The product's generic model where one matches, otherwise its parametric shape. */
export const Furniture = memo(function Furniture({ product, models, style, onFail }: {
  product: Product; models: GenericIndex; style: Style | ""; onFail: (asset: string) => void;
}) {
  const simple = <Simple product={product} />;
  const generic = genericFor(product, models, style);
  return generic ? <Fallback key={generic.id} fallback={simple} onError={() => onFail(generic.id)}>
    <Suspense fallback={simple}>
      <Generic model={generic} product={product} />
    </Suspense>
  </Fallback> : simple;
});
