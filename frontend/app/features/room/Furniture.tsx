import { memo, useEffect, useLayoutEffect, useMemo, useState } from "react";
import { Mesh, type Group } from "three";
import { MeshoptDecoder } from "three/examples/jsm/libs/meshopt_decoder.module.js";
import { GLTFLoader } from "three/examples/jsm/loaders/GLTFLoader.js";
import type { Style } from "../../../src/lib/types";
import type { Product } from "../../services/catalog";
import { fetchModel, genericFor, type GenericIndex, type GenericModel } from "./generic";
import { createModel, genericModel } from "./model";
import { useStage } from "./Stage";

const files = new Map<string, Promise<Group>>();
export const loaded = new Map<string, Group>();

/** Downloads a generic model once. Geometry and materials are shared by every copy in the room. */
export function loadModel(model: GenericModel) {
  let file = files.get(model.id);
  if (!file) {
    file = fetchModel(model).then(data => new GLTFLoader().setMeshoptDecoder(MeshoptDecoder).parseAsync(data, "")).then(({ scene }) => {
      loaded.set(model.id, scene);
      return scene;
    });
    files.set(model.id, file);
  }
  return file;
}

function Generic({ source, product }: { source: Group; product: Product }) {
  const { refresh } = useStage();
  const object = useMemo(() => genericModel(source, product), [source, product]);
  useLayoutEffect(refresh, [refresh, object]);
  return <primitive object={object} dispose={null} />;
}

function Simple({ product }: { product: Product }) {
  const { refresh } = useStage();
  const model = useMemo(() => createModel(product), [product]);
  useLayoutEffect(refresh, [refresh, model]);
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

/**
 * The product's generic model where one matches, otherwise its parametric shape. The shape also
 * stands in until a model has loaded, and for good if it cannot be loaded.
 */
export const Furniture = memo(function Furniture({ product, models, style, onFail }: {
  product: Product; models: GenericIndex; style: Style | ""; onFail: (asset: string) => void;
}) {
  const { warm, hold } = useStage();
  const generic = genericFor(product, models, style);
  const [shown, setShown] = useState(() => generic && loaded.has(generic.id) ? generic.id : "");
  useEffect(() => {
    if (!generic || shown === generic.id) return;
    let live = true;
    hold(loadModel(generic).then(source => warm(source))
      .then(() => { if (live) setShown(generic.id); }, () => { if (live) onFail(generic.id); }));
    return () => { live = false; };
  }, [generic, shown, warm, hold, onFail]);
  const source = generic && shown === generic.id ? loaded.get(generic.id) : undefined;
  return source ? <Generic source={source} product={product} /> : <Simple product={product} />;
});
