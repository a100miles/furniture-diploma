import { useLoader } from "@react-three/fiber";
import { useEffect, useMemo } from "react";
import { BoxGeometry, BufferGeometry, CanvasTexture, Float32BufferAttribute, RepeatWrapping,
  SRGBColorSpace, TextureLoader } from "three";
import { RoundedBoxGeometry } from "three/examples/jsm/geometries/RoundedBoxGeometry.js";
import type { Point } from "./windowLight";

// One continuous panel of the ABO albedo atlas, with the grain running up the leaf.
function useVeneer() {
  const texture = useLoader(TextureLoader, "/textures/veneer.jpg");
  texture.colorSpace = SRGBColorSpace;
  texture.anisotropy = 8;
  return texture;
}

function plaster() {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 512;
  const ctx = canvas.getContext("2d")!;
  const pixels = ctx.createImageData(512, 512);
  let seed = 813;
  for (let i = 0; i < pixels.data.length; i += 4) {
    seed = seed * 16807 % 2147483647;
    const tone = 234 + Math.floor(22 * seed / 2147483647);
    pixels.data.set([tone, tone, tone, 255], i);
  }
  ctx.putImageData(pixels, 0, 0);
  const texture = new CanvasTexture(canvas);
  texture.wrapS = texture.wrapT = RepeatWrapping;
  return texture;
}

let finish: CanvasTexture | undefined;

export function Plaster({ at, size, cut = false }: { at: Point; size: Point; cut?: boolean }) {
  const [w, h, d] = size, [x, y, z] = at;
  const map = finish ??= plaster();
  const box = useMemo(() => {
    const shape = new BoxGeometry(w, h, d, 1, 6, 1);
    const { position, normal, uv } = shape.attributes;
    const color = [];
    for (let i = 0; i < position.count; i++) {
      const side = normal.getX(i) !== 0, top = normal.getY(i) > 0;
      const worldY = position.getY(i) + y;
      uv.setXY(i, side ? position.getZ(i) + z : position.getX(i) + x, top ? position.getZ(i) + z : worldY);
      const shade = top ? (cut ? .57 : .88) : 1 - .26 * Math.exp(-worldY * 4);
      color.push(shade, shade, shade);
    }
    shape.setAttribute("color", new Float32BufferAttribute(color, 3));
    return shape;
  }, [w, h, d, x, y, z, cut]);
  useEffect(() => () => box.dispose(), [box]);
  return <mesh geometry={box} position={at} receiveShadow>
    <meshStandardMaterial vertexColors map={map} color={cut ? "#c1b9aa" : "#e7e1d6"}
      roughness={.94} bumpMap={map} bumpScale={.008} />
  </mesh>;
}

export function Timber({ at, size, horizontal = false, tint = "#dbb492" }: {
  at: Point; size: Point; horizontal?: boolean; tint?: string;
}) {
  const map = useVeneer();
  const [w, h, d] = size;
  const shape = useMemo(() => {
    const g = new RoundedBoxGeometry(w, h, d, 2, .004);
    const { uv } = g.attributes;
    const across = Math.min(.38, .44 * (horizontal ? h : w));
    const length = Math.min(.73, .37 * (horizontal ? w : h));
    for (let i = 0; i < uv.count; i++) {
      const u = uv.getX(i), v = uv.getY(i);
      uv.setXY(i, .17 + across * (horizontal ? v : u), .205 + length * (horizontal ? u : v));
    }
    return g;
  }, [w, h, d, horizontal]);
  useEffect(() => () => shape.dispose(), [shape]);
  return <mesh geometry={shape} position={at} castShadow receiveShadow>
    <meshStandardMaterial map={map} color={tint} roughness={.48} bumpMap={map} bumpScale={.002} />
  </mesh>;
}

/** Staggered boards in metres. One draw call, even for the whole apartment. */
export function Flooring({ width, length, y = 0 }: { width: number; length: number; y?: number }) {
  const map = useVeneer();
  const floor = useMemo(() => {
    const vertices: number[] = [], uv: number[] = [], colors: number[] = [], indices: number[] = [];
    let seed = 73;
    const random = () => (seed = seed * 16807 % 2147483647) / 2147483647;
    const board = Math.max(.19, length / 180);
    const span = Math.max(1.65, width / 80);
    for (let z = 0; z < length; z += board) {
      for (let x = -random() * span; x < width; x += span) {
        const start = Math.max(0, x), end = Math.min(width, x + span);
        const u = .17 + random() * .28, v = .205 + random() * .13;
        const tone = .86 + random() * .14;
        const base = vertices.length / 3;
        for (const [px, pz] of [[start, z], [start, z + board], [end, z + board], [end, z]]) {
          const edge = Math.min(length, pz);
          vertices.push(px, 0, edge);
          uv.push(u + (edge - z) / board * .085, v + (px - x) / span * .56);
          colors.push(tone, tone, tone);
        }
        indices.push(base, base + 1, base + 2, base, base + 2, base + 3);
      }
    }
    const g = new BufferGeometry();
    g.setAttribute("position", new Float32BufferAttribute(vertices, 3));
    g.setAttribute("uv", new Float32BufferAttribute(uv, 2));
    g.setAttribute("color", new Float32BufferAttribute(colors, 3));
    g.setIndex(indices);
    g.computeVertexNormals();
    return g;
  }, [width, length]);
  useEffect(() => () => floor.dispose(), [floor]);
  return <mesh geometry={floor} position-y={y} receiveShadow>
    <meshStandardMaterial vertexColors map={map} roughness={.62} color="#fff1df" />
  </mesh>;
}
