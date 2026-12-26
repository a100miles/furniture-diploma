import { useEffect, useRef } from "react";
import { clouds } from "./clouds";

const between = (value: number, from: number, to: number) => { const x = Math.min(1, Math.max(0, (value - from) / (to - from))); return x * x * (3 - 2 * x); };
/** One thin glaze of colour: a crisp, darker rim on one side, fading out on the other. */
const glaze = (depth: number) => between(depth, 0, .016) * (.3 + .7 * Math.exp(-depth * 13));
let noise: Uint8Array | undefined;

/** Watercolour that runs over its parent from one point, given in parts of its width and height. */
export function Wash({ colour, from: [x0, y0], on }: { colour: readonly [number, number, number]; from: readonly [number, number]; on: boolean }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const sheet = canvas.current, context = sheet?.getContext("2d");
    if (!on || !sheet?.clientWidth || !context) return;
    const width = sheet.width = Math.round(sheet.clientWidth * .7), height = sheet.height = Math.round(sheet.clientHeight * .7);
    const field = noise ??= clouds(), image = context.createImageData(width, height);
    const when = new Float32Array(width * height), depth = new Float32Array(width * height);
    const sample = (x: number, y: number, channel: number) => {
      const i = Math.floor(x), j = Math.floor(y), u = x - i, v = y - j, at = (a: number, b: number) => field[((b & 255) * 256 + (a & 255)) * 4 + channel];
      return ((at(i, j) * (1 - u) + at(i + 1, j) * u) * (1 - v) + (at(i, j + 1) * (1 - u) + at(i + 1, j + 1) * u) * v) / 255;
    };
    const reach = Math.max(...[[0, 0], [1, 0], [0, 1], [1, 1]].map(([x, y]) => Math.hypot((x - x0) * width, (y - y0) * height)));
    const seed = colour[0] * 3.1;
    for (let y = 0, i = 0; y < height; y++) for (let x = 0; x < width; x++, i++) {
      const big = sample(x * .33 + seed, y * .33, 0), small = sample(x * 1.1, y * 1.1 + seed, 1), grain = sample(x * 2.3, y * 2.3, 2);
      const broad = sample(x * .27 - y * .12, y * .27 + x * .12 + seed, 1) * .8 + small * .2, loose = sample(x * .2 + y * .1 + seed, y * .2 - x * .1, 2) * .8 + small * .2;
      const edge = Math.min(x, y, width - 1 - x, height - 1 - y) - 1 - big * 5 - small * 3;
      const pigment = .62 + .5 * glaze(broad - .52) + .5 * glaze(.45 - loose) + .5 * (big - .5) + .2 * (grain - .5) + .55 * Math.exp(-Math.max(edge, 0) / 2.2);
      depth[i] = .46 * pigment * between(edge, 0, 1.6);
      when[i] = .74 * Math.min(1, Math.max(0, Math.hypot(x - x0 * width, y - y0 * height) / reach * .72 + (big - .5) * .6 + (small - .5) * .16 + .06));
      [image.data[i * 4], image.data[i * 4 + 1], image.data[i * 4 + 2]] = colour;
    }
    const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
    let began = 0, frame = 0;
    const flow = (now: number) => {
      const passed = calm ? 1 : Math.min(1, (now - (began ||= now)) / 1700), time = 1 - (1 - passed) ** 1.7;
      for (let i = 0; i < when.length; i++) {
        const age = (time - when[i]) / .26;
        image.data[i * 4 + 3] = age <= 0 ? 0 : 255 * depth[i] * between(age, 0, .07) * (1 + .9 * Math.exp(-age * 7));
      }
      context.putImageData(image, 0, 0);
      if (passed < 1) frame = requestAnimationFrame(flow);
    };
    frame = requestAnimationFrame(flow);
    return () => cancelAnimationFrame(frame);
  }, [on, colour, x0, y0]);
  return <canvas ref={canvas} className="wash" aria-hidden="true" />;
}
