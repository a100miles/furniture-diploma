import { useEffect, useLayoutEffect, useMemo, useState } from "react";
import type { BufferGeometry, Material } from "three";
import type { Floor } from "../../services/floors";
import { buildGeometry, disposeGeometries } from "./architecture";
import type { Building } from "./building";
import type { WallMode } from "./camera";
import { covering, coveringNow, cutaway, glass, loadFinishes, mark, metal, paint, plainFloor, plaster, slab, view, wood } from "./materials";
import { useStage } from "./Stage";

const modes: Record<WallMode, number> = { cut: 0, low: 1, full: 2 };

function FloorMesh({ floor, geometry }: { floor: Floor; geometry: BufferGeometry }) {
  const { refresh, hold } = useStage();
  const [material, setMaterial] = useState<Material | undefined>(() => coveringNow(floor));
  useEffect(() => {
    let live = true;
    hold(covering(floor).catch(() => plainFloor(floor)).then(next => {
      if (live) setMaterial(next);
    }));
    return () => { live = false; };
  }, [floor, hold]);
  useLayoutEffect(refresh, [refresh, material]);
  return material ? <mesh geometry={geometry} material={material} receiveShadow /> : null;
}

/** Walls, floors, doors and windows. One mesh per material, however large the apartment is. */
export function BuildingModel({ building, angle, mode }: { building: Building; angle: number; mode: WallMode }) {
  const { refresh, hold } = useStage();
  const shapes = useMemo(() => buildGeometry(building), [building]);
  useEffect(() => () => disposeGeometries(shapes), [shapes]);
  useLayoutEffect(refresh, [refresh, shapes, mode]);
  useEffect(() => hold(loadFinishes().then(refresh)), [hold, refresh]);
  // Lowering walls as the view turns is up to the shaders.
  cutaway.value.set(Math.sin(angle), Math.cos(angle), building.height, modes[mode]);
  return <group dispose={null}>
    <mesh geometry={shapes.slab} material={slab} receiveShadow />
    {shapes.floors.map(({ floor, geometry }) => <FloorMesh key={floor} floor={floor} geometry={geometry} />)}
    <mesh geometry={shapes.walls} material={plaster} castShadow receiveShadow />
    <mesh geometry={shapes.paint} material={paint} castShadow receiveShadow />
    <mesh geometry={shapes.wood} material={wood} castShadow receiveShadow />
    <mesh geometry={shapes.metal} material={metal} castShadow receiveShadow />
    <mesh geometry={shapes.marks} material={mark} />
    <mesh geometry={shapes.view} material={view} />
    <mesh geometry={shapes.glass} material={glass} renderOrder={2} />
  </group>;
}
