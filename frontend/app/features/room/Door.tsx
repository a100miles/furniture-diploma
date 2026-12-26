import { DOOR_HEIGHT } from "../../services/openings";
import { Timber } from "./Finishes";
import type { Point } from "./windowLight";

function Fitting({ at, size, finish = "#403e39" }: { at: Point; size: Point; finish?: string }) {
  return <mesh position={at} castShadow receiveShadow>
    <boxGeometry args={size} />
    <meshStandardMaterial color={finish} roughness={.38} metalness={.32} />
  </mesh>;
}

function Lever({ side }: { side: number }) {
  return <group rotation-y={side === 1 ? 0 : Math.PI} position-z={side * .022}>
    <mesh rotation-x={Math.PI / 2} position-z={.004}>
      <cylinderGeometry args={[.032, .032, .01, 24]} />
      <meshStandardMaterial color="#433e39" metalness={.48} roughness={.26} />
    </mesh>
    <Fitting at={[0, 0, .032]} size={[.019, .022, .058]} />
    <Fitting at={[-side * .059, 0, .065]} size={[.147, .023, .019]} />
    <Fitting at={[0, -.096, .004]} size={[.024, .037, .009]} />
  </group>;
}

/** The local origin is the middle of the opening on the hinge-side wall face. */
export function DoorModel({ width, depth = .12, ceiling, angle = 24 }: {
  width: number; depth?: number; ceiling: number; angle?: number;
}) {
  const h = Math.min(DOOR_HEIGHT, ceiling - .065);
  const leaf = width - .068;
  const lh = h - .05;
  return <group>
    {/* Rebated jamb and architrave on both sides of a through opening. */}
    {[-1, 1].map(side => <group key={side}>
      <Timber at={[side * (width - .029) / 2, h / 2, -depth / 2]} size={[.029, h, depth]} tint="#967454" />
      <Timber at={[side * (width - .07) / 2, h / 2, -.053]} size={[.014, h, .018]} tint="#996947" />
      {[-depth - .009, .009].map(z =>
        <Timber key={z} at={[side * (width + .033) / 2, h / 2, z]} size={[.071, h, .018]} />)}
    </group>)}
    <Timber at={[0, h - .015, -depth / 2]} size={[width, .03, depth]} horizontal tint="#967454" />
    {[-depth - .009, .009].map(z =>
      <Timber key={z} at={[0, h + .024, z]} size={[width + .104, .064, .018]} horizontal />)}
    <Fitting at={[0, .005, -depth / 2]} size={[width, .01, depth]} finish="#a68a65" />
    <group position={[-width / 2 + .034, .014, .001]} rotation-y={-angle * Math.PI / 180}>
      <Timber at={[leaf / 2, lh / 2, 0]} size={[leaf, lh, .043]} tint="#b78e69" />
      {/* Vertical stiles and cross-grain rails enclose a recessed veneer panel. */}
      {[-1, 1].map(side => <group key={side} position-z={side * .025}>
        {[.055, leaf - .055].map(x =>
          <Timber key={x} at={[x, lh / 2, 0]} size={[.11, lh, .009]} />)}
        {[.07, lh - .055].map((y, i) =>
          <Timber key={i} at={[leaf / 2, y, 0]} size={[leaf - .22, i ? .11 : .14, .009]} horizontal />)}
        <Timber at={[leaf / 2, lh / 2 + .015, -side * .004]} size={[leaf - .24, lh - .27, .006]} tint="#e4c6a6" />
      </group>)}
      {[.15, .52, .86].map(y =>
        <mesh key={y} position={[0, y * lh, .023]}>
          <cylinderGeometry args={[.009, .009, .092, 12]} />
          <meshStandardMaterial color="#7e705c" metalness={.44} roughness={.35} />
        </mesh>)}
      <group position={[leaf - .072, Math.min(1, lh * .52), 0]}>
        <Lever side={1} /><Lever side={-1} />
      </group>
    </group>
  </group>;
}
