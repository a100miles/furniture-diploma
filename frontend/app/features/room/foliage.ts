import { BufferAttribute, BufferGeometry, Color, DoubleSide, MeshStandardMaterial } from "three";

/**
 * Leaves for the pots, which come without plants. They are drawn here, not taken from anyone:
 * `broad` is a rubber plant with oval leaves on a few stems, otherwise tall upright blades.
 */
export function foliage(broad: boolean, base: number, top: number, spread: number) {
  const position: number[] = [], colour: number[] = [], index: number[] = [];
  let seed = 7;
  const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  const tint = new Color();

  /** A leaf from a point, `long` metres in direction `turn`, rising at `lift` and bending down by `droop`. */
  function leaf(x: number, y: number, z: number, turn: number, lift: number, long: number, wide: number, droop: number, green: string) {
    const steps = 7, first = position.length / 3;
    const across = [Math.cos(turn), -Math.sin(turn)];
    let along = 0, up = 0;
    for (let i = 0; i <= steps; i++) {
      const s = i / steps, angle = lift - droop * s;
      // Widest below the middle, with a pointed tip.
      const half = wide / 2 * (broad ? Math.sin(Math.PI * Math.min(1, s * .92 + .08)) ** .8 : (1 - s ** 3) * (.75 + .5 * s));
      for (const side of [-1, 0, 1]) {
        position.push(x + Math.sin(turn) * along + across[0] * half * side, y + up + (side ? half * .28 : 0), z + Math.cos(turn) * along + across[1] * half * side);
        tint.set(green).multiplyScalar((side ? 1 : .82) * (.72 + .36 * s));
        colour.push(tint.r, tint.g, tint.b);
      }
      along += Math.cos(angle) * long / steps;
      up += Math.sin(angle) * long / steps;
    }
    for (let i = 0; i < steps; i++) for (const k of [0, 1]) {
      const a = first + i * 3 + k;
      index.push(a, a + 1, a + 3, a + 1, a + 4, a + 3);
    }
  }

  const height = top - base;
  if (broad) {
    for (let stem = 0; stem < 4; stem++) {
      const turn = stem * 1.9 + .4, lean = spread * .1 * (1 + random());
      const tall = height * (stem ? .55 + .3 * random() : .86);
      for (let i = 0; i < 9; i++) {
        const s = (i + 1.5) / 10;
        leaf(Math.sin(turn) * lean * s * 2, base + tall * s, Math.cos(turn) * lean * s * 2, turn + i * 2.4 + random() * .5,
          .75 - .3 * random(), spread * (.42 - .12 * s), spread * .21, 1 + random() * .5, ["#4c6b3c", "#587a45", "#41603a"][i % 3]);
      }
    }
  } else {
    for (let i = 0; i < 17; i++) {
      const turn = i * 2.4, out = spread * .05 * Math.sqrt(i);
      leaf(Math.sin(turn) * out, base - .02, Math.cos(turn) * out, turn, 1.5 - .025 * i, height * (1 - .032 * i), .062, .1 + .18 * random(),
        i % 2 ? "#5b7a4c" : "#6d8a57");
    }
  }
  const geometry = new BufferGeometry();
  geometry.setAttribute("position", new BufferAttribute(new Float32Array(position), 3));
  geometry.setAttribute("color", new BufferAttribute(new Float32Array(colour), 3));
  geometry.setIndex(index);
  geometry.computeVertexNormals();
  return geometry;
}

export const leaves = new MeshStandardMaterial({ vertexColors: true, roughness: .55, side: DoubleSide });
