import { memo, useEffect, useLayoutEffect, useMemo, useState } from "react";
import { Box3, BoxGeometry, CylinderGeometry, Group, Mesh, MeshStandardMaterial, type Object3D } from "three";
import type { PlacedItem } from "../../../src/lib/types";
import { decorHeight, decorKinds, growth, wallOf, type Decor } from "../../services/decor";
import type { PlannerRoom } from "../../services/openings";
import type { Editor } from "../../state/useProject";
import { loaded, loadModel } from "./Furniture";
import { foliage, leaves } from "./foliage";
import type { DecorIndex, GenericModel } from "./generic";
import { useStage } from "./Stage";

/** Stands in until the model has loaded, and for good when it is not installed. */
function stand({ kind, size: [w, h, d] }: Pick<Decor, "kind" | "size">) {
  const group = new Group(), pale = new MeshStandardMaterial({ color: "#cfc4b1", roughness: .8 });
  const add = (geometry: BoxGeometry | CylinderGeometry, y: number) => {
    const mesh = new Mesh(geometry, pale);
    mesh.position.y = y;
    mesh.castShadow = mesh.receiveShadow = true;
    group.add(mesh);
  };
  if (kind === "floor_lamp" || kind === "table_lamp") {
    add(new CylinderGeometry(.012, .012, h * .75, 8), h * .375);
    add(new CylinderGeometry(w * .1, w * .3, .02, 24), .01);
    add(new CylinderGeometry(Math.min(w, d) * .36, Math.min(w, d) * .46, h * .25, 24), h * .86);
  } else if (kind === "plant" || kind === "vase" || kind === "pendant" || kind === "ottoman") add(new CylinderGeometry(w * .5, w * .42, h, 24), h / 2);
  else add(new BoxGeometry(w, h, d), h / 2);
  return group;
}

/** The model at its real size, with the middle of its base at the origin. */
function assemble(source: Object3D, item: Pick<Decor, "kind">, model: GenericModel) {
  const group = new Group(), copy = source.clone(true), { min, max } = new Box3().setFromObject(source);
  copy.position.set(-(min.x + max.x) / 2, -min.y, -(min.z + max.z) / 2);
  copy.traverse(child => { if (child instanceof Mesh) child.castShadow = child.receiveShadow = true; });
  group.add(copy);
  if (item.kind === "plant") {
    const { up, spread, broad } = growth(model.size), [w, h] = model.size;
    // The pots are hollow. Earth fills them to just below the rim.
    const earth = new Mesh(new CylinderGeometry(w * .4, w * .4, .01, 24), new MeshStandardMaterial({ color: "#3b2f27", roughness: 1 }));
    earth.position.y = h * .9;
    const plant = new Mesh(foliage(broad, h * .88, h + up, spread), leaves);
    plant.castShadow = plant.receiveShadow = true;
    group.add(earth, plant);
  }
  return group;
}

export const DecorModel = memo(function DecorModel({ kind, model: id, size, decor }: Pick<Decor, "kind" | "model" | "size"> & { decor: DecorIndex }) {
  const { warm, hold, refresh } = useStage();
  const model = decor[kind]?.find(m => m.id === id);
  const [shown, setShown] = useState(() => Boolean(model && loaded.has(id)));
  useEffect(() => {
    if (!model || shown) return;
    let live = true;
    hold(loadModel(model).then(source => warm(source)).then(() => { if (live) setShown(true); }, () => {}));
    return () => { live = false; };
  }, [model, shown, warm, hold]);
  const [w, h, d] = size;
  const object = useMemo(() => {
    const source = model && shown && loaded.get(id);
    return source ? assemble(source, { kind }, model) : stand({ kind, size: [w, h, d] });
  }, [shown, model, id, kind, w, h, d]);
  useLayoutEffect(refresh, [refresh, object]);
  return <primitive object={object} dispose={null} />;
});

/**
 * Everything in a room that is not furniture. Things on furniture and on walls find their own height.
 * `standing` names the walls that are drawn in full: a picture goes with its wall when that is lowered.
 */
export const DecorPieces = memo(function DecorPieces({ room, products, items, decor, standing, pick }: {
  standing: string; room: PlannerRoom; products: Editor["products"]; items: PlacedItem[]; decor: DecorIndex; pick?: (item: Decor) => boolean;
}) {
  const { refresh } = useStage();
  useLayoutEffect(refresh, [refresh, room.decor, items, standing]);
  return <>{(room.decor ?? []).filter(d => decorKinds[d.kind].level !== "wall" || standing === "all" || standing.includes(wallOf(d, room))).map(item => {
    const y = decorHeight(item, room, items, products), [w, h, d] = item.size;
    return <group key={item.id} position={[item.x, y, item.z]} rotation-y={-item.rotation * Math.PI / 180}>
      {pick && <mesh visible={false} position-y={Math.max(h, .04) / 2} onPointerDown={event => { if (pick(item)) event.stopPropagation(); }}>
        <boxGeometry args={[w, Math.max(h, .04), Math.max(d, .1)]} />
      </mesh>}
      <DecorModel kind={item.kind} model={item.model} size={item.size} decor={decor} />
    </group>;
  })}</>;
});
