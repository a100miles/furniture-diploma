import { clouds } from "./clouds";

// The example room of the main page. Every piece of furniture is a picture of its own, with its own shadow,
// so it can be sketched, painted in and taken away again. Made from two photographs of one room.
const files = import.meta.glob<string>("../assets/room/*.webp", { eager: true, query: "?url", import: "default" });

/** The size of the room picture. Everything here is measured in its pixels. */
const ROOM = { width: 3104, height: 1728 };
/** Left of this line is only bare wall: room for text on wide screens. */
const WALL = 800;
/** Where each piece lies, from the back of the room to the front: left, top, width, height. */
const BOXES = {
  shelf: [1365, 571, 536, 697], side: [1770, 884, 604, 407], home: [1174, 162, 1477, 1544],
  chair: [2207, 1054, 853, 620], sofa: [509, 934, 1231, 794], table: [1488, 1177, 554, 331],
} as const;
export type Piece = keyof typeof BOXES;
/** How near a piece stands. Near ones move more when you look around, which gives the flat pictures depth. */
const NEAR: Record<Piece, number> = { home: .08, shelf: .3, side: .34, chair: .85, sofa: .8, table: 1 };
/** How far the nearest piece moves, in pixels of the picture. */
const LEAN = 20;
export const pieces = Object.keys(BOXES) as Piece[];
/** The empty room as an architect would pencil it: walls and ceiling, then windows, then floor boards. */
export const pencilled = ("M739 -14Q1068 171 1536 430M1516 425Q2232 377 2713 341M2703 346Q2838 142 2935 -10M2707 333Q2702 393 2694 475M1525 417Q1528 848 1527 1222"
  + "M305 1731Q808 1512 1548 1197M1519 1204Q2155 1232 2700 1255M134 1730Q703 1507 1151 1330M1555 1182Q2191 1208 2642 1227M2690 1250Q2872 1460 3113 1730"
  + "M2693 1228Q2895 1441 3109 1667M3056 65Q3057 610 3057 1299M3032 270Q3029 711 3033 1189M2960 300Q2953 764 2961 1169M2983 1151Q2985 786 2983 321"
  + "M2929 362Q2927 774 2930 1152M2693 467Q2696 770 2694 1077M2372 1074Q2371 708 2375 457M2758 1068Q2759 823 2757 481M2391 487Q2393 751 2393 1069"
  + "M2665 496Q2669 752 2666 1055M2734 505Q2733 763 2734 1055M2406 505Q2406 798 2405 1057M2682 466Q2823 309 3030 80M2694 477Q2836 328 3039 117"
  + "M3050 1331Q2851 1199 2702 1096M2743 489Q2913 340 3043 223M2369 1085Q2554 1089 2714 1092M2740 1056Q2914 1144 3039 1210M2702 460Q2566 466 2366 477"
  + "M2690 1069Q2498 1066 2366 1063M3030 1231Q2909 1163 2745 1074M2389 502Q2551 493 2698 487M3001 232Q2909 317 2791 425M2402 1046Q2519 1047 2675 1051"
  + "M2396 521Q2554 515 2669 509M2817 1151Q2926 1219 3043 1292M1551 1425Q1323 1585 1110 1734M1256 1496Q1059 1611 839 1737M1718 1428Q1556 1578 1375 1740"
  + "M1322 1509Q1150 1622 976 1733M2719 1735Q2637 1544 2566 1384M2323 1356Q2323 1529 2318 1739M2582 1737Q2529 1541 2481 1380M2849 1733Q2774 1606 2668 1426"
  + "M2451 1731Q2429 1566 2406 1402M917 1579Q778 1649 621 1733M2980 1731Q2893 1611 2803 1491M1940 1481Q1862 1605 1780 1737M2229 1450Q2208 1577 2183 1733"
  + "M1251 1732Q1370 1634 1461 1564M1808 1527Q1729 1627 1647 1733M761 1704Q876 1642 997 1578").match(/M[^M]+/g)!;

const VERTEX = `#version 300 es
in vec2 corner; uniform vec4 box, view; out vec2 uv, at;
void main() {
  uv = corner; at = box.xy + corner * box.zw;
  vec2 p = (at - view.xy) / view.zw * 2. - 1.;
  gl_Position = vec4(p.x, -p.y, 0., 1.);
}`;

// Pencil first, then wet colour that runs out from the middle, darkest at its edge, and dries into the photograph.
const FRAGMENT = `#version 300 es
precision highp float;
uniform sampler2D image, clouds; uniform vec4 box, view;
uniform vec2 start; uniform float reach, paint, pencil, glow, edge, lamp; uniform bool room, night;
in vec2 uv, at; out vec4 colour;
float light(vec3 c) { return dot(c, vec3(.3, .59, .11)); }
/** One thin glaze of colour: a crisp, darker rim on one side, fading out on the other. */
float glaze(float depth) { return smoothstep(0., .014, depth) * (.3 + .7 * exp(-depth * 13.)); }
/** 1 behind the glass of a window: its left and right side, its upper corners, its lower corners. */
float pane(vec2 sides, vec2 top, vec2 low) {
  float t = (at.x - sides.x) / (sides.y - sides.x);
  return step(0., t) * step(t, 1.) * smoothstep(-2., 2., at.y - mix(top.x, top.y, t)) * smoothstep(-2., 2., mix(low.x, low.y, t) - at.y);
}
/** The same room after dark: the moon looks in through the windows, and the paper lamp lights the rest once it hangs. */
vec3 evening(vec3 c) {
  float far = distance(at, vec2(1915., 543.)), near = distance(at * vec2(1., 1.25), vec2(2620., 1180.));
  vec3 moon = vec3(.15, .205, .28) + vec3(.19, .26, .34) * exp(-near * near / 7.4e5);
  vec3 warm = lamp * (vec3(1.02, .75, .46) / (1. + far * far / 4.4e5) + vec3(.13, .085, .045));
  vec3 shine = moon + warm;
  if (room) shine = mix(shine, vec3(.07, .115, .18), max(pane(vec2(2408., 2666.), vec2(519., 508.), vec2(1042., 1047.)),
    max(pane(vec2(2757., 2931.), vec2(488., 340.), vec2(1060., 1143.)), pane(vec2(2973., 3034.), vec2(325., 282.), vec2(1148., 1172.)))));
  else shine = mix(shine, vec3(1.34, 1.13, .82), lamp * smoothstep(110., 98., far));
  // Little light, little colour.
  return mix(c, vec3(light(c)), .4 * (1. - min(warm.r * 1.6, 1.))) * shine;
}
void main() {
  vec3 big = texture(clouds, at / 1310.).rgb, small = texture(clouds, at / 370. + .37).rgb;
  colour = texture(image, uv, -.4);
  float line = 0.;
  if (paint < 1.) {
    vec3 grain = texture(clouds, at / 143. + .71).rgb;

    // The picture as a watercolour: colour runs a little, lies in thin glazes, and gathers at its edge.
    vec2 run = ((small.rg - .5) * 50. + (grain.rg - .5) * 12.) * (room ? .4 : 1.);
    vec4 wash = textureLod(image, uv + run / box.zw, 2.8);
    float body = room ? 1. : smoothstep(.34, .6, wash.a + (grain.b - .5) * .3);
    vec3 tint = clamp(wash.rgb / max(wash.a, .04), .02, 1.);
    float shade = room ? 0. : max(1. - smoothstep(.06, .27, light(tint)), (1. - smoothstep(.6, .9, wash.a)) * (1. - smoothstep(.2, .45, light(tint))));
    tint = mix(tint, vec3(.4, .4, .43), shade);
    body = mix(body, .62 * smoothstep(.12, .7, wash.a + (grain.b - .5) * .2), shade);
    vec3 broad = texture(clouds, mat2(.88, -.48, .48, .88) * at / 2900. + .23).rgb, loose = texture(clouds, mat2(.6, .8, -.8, .6) * at / 1130.).rgb;
    float pigment = .62 + (glaze(broad.r * .8 + loose.g * .2 - .52) + glaze(.44 - broad.g * .8 - loose.r * .2)) * mix(.3, .09, smoothstep(.55, .8, light(tint)))
      + .5 * (broad.b - .5) + .08 * (small.r - .5) + (room ? .04 : .16) * (grain.r - .5);
    if (!room) pigment += .5 * body * (1. - smoothstep(.6, .97, wash.a));
    tint = pow(max(mix(vec3(light(tint)), tint, room ? 1.1 : 1.3), .02), vec3(pigment)) * vec3(1., .992, .97);

    float front = clamp(distance(at, start) / reach * .66 + (big.r - .5) * .5 + (small.b - .5) * .14 + .1, 0., 1.);
    float age = (paint - front * .4) / .6, cover = smoothstep(0., .05, age), dry = smoothstep(.3, 1., age);
    tint *= 1. - (room ? .2 : .42) * exp(-max(age, 0.) * 11.);

    if (!room) {
      vec4 fine = textureLod(image, uv + (grain.rg - .5) * 2.4 / box.zw, .8), soft = textureLod(image, uv, 3.);
      line = smoothstep(.012, .07, light(soft.rgb) - light(fine.rgb)) * smoothstep(.75, 1., fine.a) + smoothstep(.16, .42, abs(fine.a - soft.a));
      line = min(line, 1.) * smoothstep(0., .1, pencil * 1.3 - uv.x * .75 - uv.y * .25 - (big.b - .5) * .4) * (.5 + .5 * grain.r) * (1. - dry * cover);
    }
    colour = mix(vec4(clamp(tint, 0., 1.) * body, body) * (room ? 1. : .95), colour, dry) * cover;
  }
  if (night) colour.rgb = evening(colour.rgb);
  colour = mix(colour, night ? vec4(.8, .82, .8, 1.) : vec4(.09, .15, .2, 1.), line * .85);
  colour.rgb *= 1. + glow * .07;

  // Where the picture stands on the page, its upper edge is a brush edge.
  if (edge > 0.) colour *= smoothstep(0., .5, (at.y - view.y) / edge - big.r * .9 - small.g * .35 + .1);
}`;

/** How far a value may move in one millisecond, up and down. */
const PACE = { paint: [1 / 2300, 1 / 750], pencil: [1 / 650, 1 / 260], glow: [1 / 180, 1 / 260] } as const;
type State = Record<keyof typeof PACE, number> & { goal: Record<keyof typeof PACE, number> };
type Layer = { box: readonly number[]; image: ImageBitmap; texture?: WebGLTexture | null; body: Uint8ClampedArray; state: State };
const MASK = 12;                                          // hit areas are this many times smaller than the picture

/** What the camera sees, and how far the painting has dried into the photograph. */
type View = { x: number; y: number; scale: number; width: number; height: number; close: boolean; dry: number };
export type Scene = ReturnType<typeof createScene>;

/** Draws the room into a canvas. still: everything changes at once, for people who asked for less motion.
 * moved is called when the view has changed. */
export function createScene(canvas: HTMLCanvasElement, still: boolean, moved: (view: View) => void) {
  let gl: WebGL2RenderingContext | null = null, flat: CanvasRenderingContext2D | null = null;
  const layers = new Map<Piece | "room", Layer>();
  const view: View = { x: WALL, y: 0, scale: 1, width: 0, height: 0, close: false, dry: 0 };
  let gone = false, frame = 0, last = 0, focus = ROOM.width, dried = +still, onPaper = false, night = false;
  const uniforms: Record<string, WebGLUniformLocation | null> = {};
  /** Where the visitor looks from, -1 to 1 across and down, and where they are heading. */
  const eye = { x: 0, y: 0, toX: 0, toY: 0 };

  async function prepare(gl: WebGL2RenderingContext) {
    const program = gl.createProgram()!;
    for (const [type, source] of [[gl.VERTEX_SHADER, VERTEX], [gl.FRAGMENT_SHADER, FRAGMENT]] as const) {
      const shader = gl.createShader(type)!;
      gl.shaderSource(shader, source);
      gl.compileShader(shader);
      gl.attachShader(program, shader);
    }
    gl.linkProgram(program);
    // Wait for the graphics driver without holding up the page.
    const waiting = gl.getExtension("KHR_parallel_shader_compile");
    while (waiting && !gone && !gl.getProgramParameter(program, waiting.COMPLETION_STATUS_KHR)) await new Promise(requestAnimationFrame);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) console.error(gl.getProgramInfoLog(program));
    gl.useProgram(program);
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([0, 0, 1, 0, 0, 1, 1, 1]), gl.STATIC_DRAW);
    const corner = gl.getAttribLocation(program, "corner");
    gl.enableVertexAttribArray(corner);
    gl.vertexAttribPointer(corner, 2, gl.FLOAT, false, 0, 0);
    for (const name of ["image", "clouds", "box", "view", "start", "reach", "paint", "pencil", "glow", "edge", "room", "night", "lamp"])
      uniforms[name] = gl.getUniformLocation(program, name);
    gl.uniform1i(uniforms.clouds, 1);
    gl.activeTexture(gl.TEXTURE1);
    gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 256, 256, 0, gl.RGBA, gl.UNSIGNED_BYTE, clouds());
    gl.generateMipmap(gl.TEXTURE_2D);
    gl.activeTexture(gl.TEXTURE0);
    gl.enable(gl.BLEND);
    gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
  }

  function upload(gl: WebGL2RenderingContext, layer: Layer) {
    layer.texture = gl.createTexture();
    gl.bindTexture(gl.TEXTURE_2D, layer.texture);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, layer.image);
    gl.generateMipmap(gl.TEXTURE_2D);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
  }

  // A computer that wakes from sleep may have dropped everything the graphics card held.
  canvas.addEventListener("webglcontextlost", event => event.preventDefault());
  canvas.addEventListener("webglcontextrestored", async () => {
    if (gone || !gl) return;
    await prepare(gl);
    for (const layer of layers.values()) upload(gl, layer);
    wake();
  });

  async function load(name: Piece | "room") {
    const file = await fetch(files[`../assets/room/${name}${canvas.width < 1700 ? "-small" : ""}.webp`]);
    const image = await createImageBitmap(await file.blob(), { premultiplyAlpha: "premultiply" });
    if (gone) return image.close();
    const box = name === "room" ? [0, 0, ROOM.width, ROOM.height] : BOXES[name];
    const layer: Layer = { box, image, body: new Uint8ClampedArray(), state: { paint: 0, pencil: 0, glow: 0, goal: { paint: 0, pencil: 0, glow: 0 } } };
    if (gl) upload(gl, layer);
    if (name !== "room") {
      const width = Math.ceil(box[2] / MASK), height = Math.ceil(box[3] / MASK);
      const sheet = Object.assign(document.createElement("canvas"), { width, height }).getContext("2d", { willReadFrequently: true });
      sheet?.drawImage(image, 0, 0, width, height);
      layer.body = sheet?.getImageData(0, 0, width, height).data ?? layer.body;
      Object.assign(layer.state.goal, wanted.get(name));
      if (still) Object.assign(layer.state, layer.state.goal);
    }
    layers.set(name, layer);
    wake();
  }
  const wanted = new Map<Piece, Partial<State["goal"]>>();

  function draw() {
    const see = [view.x, view.y, view.width / view.scale, view.height / view.scale];
    const order = (["room", ...pieces] as const).map(name => [name, layers.get(name)] as const);
    if (!gl) {
      if (!flat) return;
      flat.setTransform(canvas.width / see[2], 0, 0, canvas.height / see[3], -see[0] * canvas.width / see[2], -see[1] * canvas.height / see[3]);
      for (const [name, layer] of order) if (layer) {
        flat.globalAlpha = name === "room" ? Math.min(1, view.dry * 2) : layer.state.paint;
        flat.drawImage(layer.image, layer.box[0], layer.box[1], layer.box[2], layer.box[3]);
      }
      if (night) {
        Object.assign(flat, { globalAlpha: 1, globalCompositeOperation: "multiply", fillStyle: "#4e5058" });
        flat.fillRect(0, 0, ROOM.width, ROOM.height);
        flat.globalCompositeOperation = "source-over";
      }
      return;
    }
    gl.viewport(0, 0, canvas.width, canvas.height);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.uniform4f(uniforms.view, see[0], see[1], see[2], see[3]);
    gl.uniform1f(uniforms.edge, onPaper ? 68 / view.scale : 0);
    gl.uniform1i(uniforms.night, +night);
    // The lamp belongs to the last things that come into the room, and is switched on when they have dried.
    const on = Math.min(1, Math.max(0, ((layers.get("home")?.state.paint ?? 0) - .5) / .4));
    gl.uniform1f(uniforms.lamp, on * on * (3 - 2 * on));
    for (const [name, layer] of order) {
      if (!layer?.texture || name !== "room" && !layer.state.paint && !layer.state.pencil) continue;
      const room = name === "room", near = room ? 0 : NEAR[name as Piece] * LEAN, [left, top, width, height] = layer.box;
      const x = left - eye.x * near, y = top - eye.y * near * .4;
      gl.bindTexture(gl.TEXTURE_2D, layer.texture);
      gl.uniform4f(uniforms.box, x, y, width, height);
      gl.uniform2f(uniforms.start, room ? 1900 : x + width * .5, room ? 1250 : y + height * .7);
      gl.uniform1f(uniforms.reach, room ? 2300 : Math.hypot(width * .5, height * .7));
      gl.uniform1f(uniforms.paint, room ? view.dry : layer.state.paint);
      gl.uniform1f(uniforms.pencil, layer.state.pencil);
      gl.uniform1f(uniforms.glow, layer.state.glow);
      gl.uniform1i(uniforms.room, +room);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    }
  }

  function tick(now: number) {
    const passed = Math.min(now - (last || now), 60);
    let busy = false;
    last = now;
    for (const { state } of layers.values()) for (const key of ["paint", "pencil", "glow"] as const) {
      const rest = state.goal[key] - state[key];
      if (!rest) continue;
      const step = PACE[key][rest > 0 ? 0 : 1] * passed;
      state[key] = still || Math.abs(rest) <= step ? state.goal[key] : state[key] + Math.sign(rest) * step;
      busy ||= state[key] !== state.goal[key];
    }
    const wet = layers.has("room") ? dried - view.dry : 0, far = view.close ? goalX() - view.x : 0;
    if (wet) { view.dry = still || Math.abs(wet) < .002 ? dried : view.dry + wet * (1 - Math.exp(-passed / 110)); busy ||= view.dry !== dried; }
    if (Math.abs(far) > .5) { view.x += still ? far : far * (1 - Math.exp(-passed / 320)); busy = true; }
    if (eye.x !== eye.toX || eye.y !== eye.toY) {
      const part = 1 - Math.exp(-passed / 240), there = Math.hypot(eye.toX - eye.x, eye.toY - eye.y) < .004;
      eye.x = there ? eye.toX : eye.x + (eye.toX - eye.x) * part;
      eye.y = there ? eye.toY : eye.y + (eye.toY - eye.y) * part;
      busy ||= !there;
    }
    if (wet || far) moved(view);
    draw();
    frame = busy ? requestAnimationFrame(tick) : 0;
    if (!busy) last = 0;
  }
  function wake() { frame ||= requestAnimationFrame(tick); }
  const goalX = () => Math.min(Math.max(focus - view.width / view.scale / 2, WALL), ROOM.width - view.width / view.scale);

  function set(piece: Piece, goal: Partial<State["goal"]>) {
    wanted.set(piece, { ...wanted.get(piece), ...goal });
    const layer = layers.get(piece);
    if (layer) { Object.assign(layer.state.goal, goal); wake(); }
  }

  return {
    view,
    /** Make the paint and fetch the pictures: the room first, then its furniture. */
    async load() {
      if (gone) return;
      gl = canvas.getContext("webgl2", { antialias: false, depth: false, powerPreference: "low-power" });
      if (gl) await prepare(gl);
      else flat = canvas.getContext("2d");
      await load("room");
      await Promise.all(pieces.map(load));
    },
    /** Fit the room to the canvas: all of it on a wide screen, a part that follows the furniture on a narrow one.
     * below: the canvas starts below something else on the page, so its upper edge must not be a straight cut. */
    resize(below = false) {
      const { clientWidth: width, clientHeight: height } = canvas;
      if (!width || !height) return;
      const sharp = Math.min(devicePixelRatio || 1, 2, Math.sqrt(4.2e6 / (width * height)));
      canvas.width = Math.round(width * sharp);
      canvas.height = Math.round(height * sharp);
      view.close = width / height < 1.42;
      view.width = width; view.height = height;
      onPaper = below;
      view.scale = view.close ? Math.max(height / 1690, width / (ROOM.width - WALL)) : Math.max(width / ROOM.width, height / ROOM.height);
      view.y = ROOM.height - height / view.scale;
      view.x = view.close ? goalX() : ROOM.width - width / view.scale;
      moved(view);
      if (layers.size) draw();
    },
    /** After dark the same room is lit by the moon and by its lamp. */
    night(on: boolean) { if (on !== night) { night = on; if (layers.size) draw(); } },
    /** 0: bare paper, half way: a watercolour of the empty room, 1: the photograph. */
    dry(value: number) { if (!still && value !== dried) { dried = value; wake(); } },
    show(piece: Piece, on: boolean) { set(piece, { paint: +on, ...(on ? {} : { pencil: 0 }) }); },
    sketch(piece: Piece, on: boolean) { set(piece, { pencil: +on }); },
    glow(piece: Piece, on: boolean) { set(piece, { glow: +on }); },
    /** On a narrow screen, turn to this piece. */
    lookAt(piece: Piece) { focus = piece === "home" ? 1980 : BOXES[piece][0] + BOXES[piece][2] / 2; wake(); },
    /** Look around a little: -1 to 1 across and down. */
    look(x: number, y: number) { if (!still) { eye.toX = x; eye.toY = y; wake(); } },
    turn(by: number) { focus = view.x + view.width / view.scale / 2 - by / view.scale; view.x = goalX(); wake(); },
    /** The piece at a point of the canvas; those already in the room come first. */
    at(x: number, y: number) {
      const px = view.x + x / view.scale, py = view.y + y / view.scale;
      const hit = [...pieces].reverse().filter(name => {
        const layer = layers.get(name);
        if (!layer) return false;
        const [left, top, width, height] = layer.box, i = Math.floor((px - left) / MASK), j = Math.floor((py - top) / MASK);
        return i >= 0 && j >= 0 && i < Math.ceil(width / MASK) && j < Math.ceil(height / MASK) && layer.body[(j * Math.ceil(width / MASK) + i) * 4 + 3] > 236;
      });
      return hit.find(name => layers.get(name)!.state.goal.paint) ?? hit[0];
    },
    end() {
      gone = true;
      cancelAnimationFrame(frame);
      for (const { image, texture } of layers.values()) { image.close(); gl?.deleteTexture(texture ?? null); }
      layers.clear();
    },
  };
}
