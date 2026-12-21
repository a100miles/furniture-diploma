import { useEffect, useMemo } from "react";
import type { Room } from "../../../src/lib/types";
import { contactShadow, oakFloor } from "./textures";

type Point = [number, number, number];

function Block({ at, size, color }: { at: Point; size: Point; color: string }) {
  return (
    <mesh position={at} receiveShadow>
      <boxGeometry args={size} />
      <meshStandardMaterial color={color} />
    </mesh>
  );
}

export function Shell({ room }: { room: Room }) {
  const { width: w, length: d, height: h } = room;
  const flooring = useMemo(() => oakFloor(w, d), [w, d]);
  const shadow = useMemo(contactShadow, []);
  useEffect(() => () => flooring.dispose(), [flooring]);
  useEffect(() => () => shadow.dispose(), [shadow]);
  const white = "#fffdf4";
  const frame = "#d2b38c";
  const span = Math.min(2.4, d * .55);
  const height = Math.min(1.84, h * .67);
  const center = h * .55;

  return (
    <group>
      <mesh position={[w / 2, -.15, d / 2]} rotation-x={-Math.PI / 2} raycast={() => {}}>
        <planeGeometry args={[w * 1.36, d * 1.36]} />
        <meshBasicMaterial transparent map={shadow} depthWrite={false} />
      </mesh>
      <Block at={[(w - .12) / 2, -.07, (d - .12) / 2]} size={[w + .12, .13, d + .12]} color="#c6b49d" />
      <mesh position={[w / 2, 0, d / 2]} rotation-x={-Math.PI / 2} receiveShadow>
        <planeGeometry args={[w, d]} />
        <meshStandardMaterial map={flooring} />
      </mesh>
      <Block at={[(w - .12) / 2, h / 2, -.06]} size={[w + .12, h, .12]} color="#efece1" />
      <Block at={[-.06, h / 2, d / 2]} size={[.12, h, d]} color="#f5f3e9" />
      <Block at={[w / 2, .052, .018]} size={[w, .104, .036]} color={white} />
      <Block at={[.018, .052, d / 2]} size={[.036, .104, d]} color={white} />
      <group position={[0, center, d / 2]}>
        <mesh position={[.01, 0, 0]} rotation-y={Math.PI / 2}>
          <planeGeometry args={[span, height]} />
          <meshBasicMaterial color="#d6e5ec" />
        </mesh>
        {[-1, 1].map(side => <group key={side}>
          <Block at={[.044, 0, side * span / 2]} size={[.085, height, .067]} color={frame} />
          <Block at={[.044, side * height / 2, 0]} size={[.085, .07, span + .066]} color={frame} />
        </group>)}
        <Block at={[.043, 0, 0]} size={[.074, height, .046]} color={frame} />
        <Block at={[.043, height * .22, 0]} size={[.074, .046, span]} color={frame} />
        <Block at={[.08, -height / 2 - .039, 0]} size={[.16, .042, span + .17]} color="#f7e3c7" />
      </group>
    </group>
  );
}
