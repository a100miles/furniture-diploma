import { BackSide, BoxGeometry, DirectionalLight, DoubleSide, Group, HemisphereLight, Mesh, MeshBasicMaterial, Object3D,
  PlaneGeometry, PMREMGenerator, PointLight, Scene, ShaderChunk, Vector3, type Texture, type WebGLRenderer } from "three";
import type { PlannerRoom } from "../../services/openings";
import type { Building } from "./building";
import { LAMP_LIMIT, type Lamp } from "./lamps";
import { lightPosition, sunnyWall, type LightAngles } from "./windowLight";

// The library compares 17 points of a shadow map, written out one by one, which takes long to compile
// for every material. A short loop over a spiral looks the same and starts sooner.
ShaderChunk.shadowmap_pars_fragment = ShaderChunk.shadowmap_pars_fragment.replace(
  /#if defined\( SHADOWMAP_TYPE_PCF \)\s+vec2 texelSize[\s\S]+?#elif defined\( SHADOWMAP_TYPE_PCF_SOFT \)/, `
  #if defined( SHADOWMAP_TYPE_PCF )
    shadow = 0.;
    for (int i = 0; i < 12; i++) {
      float turn = float(i) * 2.39996;
      vec2 at = shadowCoord.xy + vec2(cos(turn), sin(turn)) * sqrt((float(i) + .5) / 12.) * 1.25 * shadowRadius / shadowMapSize;
      shadow += step(shadowCoord.z, unpackRGBAToDepth(textureLod(shadowMap, at, 0.)));
    }
    shadow /= 12.;
  #elif defined( SHADOWMAP_TYPE_PCF_SOFT )`)
  .replace(/vec2 offset = vec2\( - 1, 1 \) \* shadowRadius \* texelSize\.y;[\s\S]+?\( 1\.0 \/ 9\.0 \);/, `
    shadow = 0.;
    for (int i = 0; i < 9; i++) {
      vec3 to = i == 8 ? vec3(0.) : vec3((i & 1) * 2 - 1, (i & 2) - 1, (i & 4) / 2 - 1) * shadowRadius * texelSize.y;
      shadow += step(dp, unpackRGBAToDepth(textureLod(shadowMap, cubeToUV(bd3D + to, texelSize.y), 0.)));
    }
    shadow /= 9.;`);
// The same for lamps: one loop over all of them, which also skips those that are off. Only the first casts shadows.
ShaderChunk.lights_fragment_begin = ShaderChunk.lights_fragment_begin.replace(
  /#pragma unroll_loop_start\s+for \( int i = 0; i < NUM_POINT_LIGHTS;[\s\S]+?#pragma unroll_loop_end/, `
  for (int i = 0; i < NUM_POINT_LIGHTS; i++) {
    getPointLightInfo(pointLights[i], geometryPosition, directLight);
    if (!directLight.visible) continue;
    #if defined( USE_SHADOWMAP ) && NUM_POINT_LIGHT_SHADOWS > 0
      if (i == 0 && receiveShadow) {
        pointLightShadow = pointLightShadows[0];
        directLight.color *= getPointShadow(pointShadowMap[0], pointLightShadow.shadowMapSize, pointLightShadow.shadowIntensity, pointLightShadow.shadowBias,
          pointLightShadow.shadowRadius, vPointShadowCoord[0], pointLightShadow.shadowCameraNear, pointLightShadow.shadowCameraFar);
      }
    #endif
    RE_Direct(directLight, geometryPosition, geometryNormal, geometryViewDir, geometryClearcoatNormal, material, reflectedLight);
  }`);

/** Light by day and after dark: the sun or the moon, the sky, and what walls and floor throw back. */
const DAY = { sun: "#ffedd2", bright: 4.6, sky: "#fdfaf5", above: "#fffdf8", below: "#d8c9b8" };
const NIGHT = { sun: "#a3c0ff", bright: 1.4, sky: "#ffe3c4", above: "#ffe9d2", below: "#a98d70" };
/** With every lamp off only the night sky is left. */
const DARK = { ...NIGHT, sky: "#8fb0ec", above: "#a9c1ee", below: "#6f7d98" };

/** How far apart the sun's rays are, as an angle in radians. A little wider than the real sun, for softer edges. */
const SUN_SIZE = .022;

/** Evenly spread points in the unit square, whichever number of them is used. */
const spread = (i: number) => [(.5 + i * .7548776662466927) % 1, (.5 + i * .5698402909980532) % 1];

/**
 * Sunlight through the windows and light from the open sky above the cutaway room. While the view moves
 * the sky is estimated. At rest every frame takes the light from one direction, and their average
 * is the soft shadow of a real sky. After dark the moon takes the place of the sun and lamps light
 * the room: one lamp casts shadows, and at rest it visits all of them in turn.
 */
export class Lighting {
  readonly group = new Group();
  private sun = new DirectionalLight("#ffedd2");
  private sky = new DirectionalLight("#fdfaf5");
  private fill = new HemisphereLight("#fffdf8", "#d8c9b8");
  private middle = new Object3D();
  /** Closes the room for the sun, which enters through windows only. */
  private roof = new Mesh(new PlaneGeometry(1, 1), new MeshBasicMaterial({ colorWrite: false, depthWrite: false, side: DoubleSide }));
  private direction = new Vector3(0, 1, 0);
  private radius = 5;
  private sunny = 0;
  /** The light that casts shadows after dark, and the ones that do not. */
  private lamp = new PointLight();
  private others = Array.from({ length: LAMP_LIMIT - 1 }, () => new PointLight());
  private lamps: Lamp[] = [];
  private bright = DAY.bright;
  /** Light from all around, next to that of the day. */
  private around = 1;
  night = false;

  constructor() {
    const { sun, sky, roof, lamp } = this;
    lamp.castShadow = true;
    lamp.shadow.mapSize.set(512, 512);
    lamp.shadow.camera.near = .04;
    lamp.shadow.bias = -.002;
    lamp.shadow.normalBias = .025;
    for (const light of [lamp, ...this.others]) light.visible = false;
    for (const light of [sun, sky]) {
      light.castShadow = true;
      light.target = this.middle;
      light.shadow.mapSize.set(2048, 2048);
      light.shadow.bias = -.0004;
      light.shadow.normalBias = .012;
    }
    sky.shadow.mapSize.set(1024, 1024);
    sky.shadow.normalBias = .03;
    sky.shadow.bias = -.0015;
    // Wide edges hide the steps between one direction of the sky and the next.
    sky.shadow.radius = 9;
    roof.rotation.x = -Math.PI / 2;
    roof.castShadow = true;
    roof.raycast = () => {};
    roof.onBeforeShadow = (_, __, ___, camera, geometry) => {
      geometry.setDrawRange(0, camera === sun.shadow.camera ? Infinity : 0);
    };
    this.group.add(sun, sky, this.fill, this.middle, roof, lamp, ...this.others);
  }

  /** Day or night, and the lamps that are on. When day turns into night, materials have to be compiled for the lamps. */
  dusk(night: boolean, lamps: Lamp[], { width, length, height }: PlannerRoom) {
    this.night = night;
    this.lamps = night ? lamps : [];
    const colors = !night ? DAY : lamps.length ? NIGHT : DARK;
    this.sun.color.set(colors.sun);
    this.sky.color.set(colors.sky);
    this.fill.color.set(colors.above);
    this.fill.groundColor.set(colors.below);
    this.bright = colors.bright;
    // Walls, floor and furniture throw part of the lamplight back into the room.
    const flux = lamps.reduce((sum, l) => sum + 4 * Math.PI * l.power, 0), surface = 2 * (width * length + width * height + length * height);
    this.around = night ? (lamps.length ? .035 : .075) + .17 * flux / surface : 1;
    for (const light of [this.lamp, ...this.others]) light.visible = night;
    this.sky.shadow.needsUpdate = this.sun.shadow.needsUpdate = true;
  }

  /** Fits the lights around a building and points the sun through the windows of its edited room. */
  aim({ slab, height }: Building, room: PlannerRoom, angles: LightAngles) {
    const w = slab.x1 - slab.x0, l = slab.z1 - slab.z0;
    this.middle.position.set((slab.x0 + slab.x1) / 2, height / 2, (slab.z0 + slab.z1) / 2);
    this.middle.updateMatrixWorld();
    this.roof.position.set(this.middle.position.x, height + .04, this.middle.position.z);
    this.roof.scale.set(w, l, 1);
    this.radius = Math.hypot(w, l, height) / 2 + .1;
    const wall = sunnyWall(room);
    this.sunny = wall ? 1 : 0;
    this.direction.set(...lightPosition(room, wall?.rotation ?? 0, angles))
      .sub(v.set(room.width / 2, room.height / 2, room.length / 2)).normalize();
    for (const { shadow } of [this.sun, this.sky]) {
      const c = shadow.camera;
      c.left = c.bottom = -this.radius;
      c.right = c.top = this.radius;
      c.near = this.radius * .5;
      c.far = this.radius * 3.6;
      c.updateProjectionMatrix();
    }
    this.lamp.shadow.camera.far = this.radius * 2.4;
    this.lamp.shadow.camera.updateProjectionMatrix();
  }

  private place(light: PointLight, lamp: Lamp | undefined, times = 1) {
    light.intensity = lamp ? lamp.power * times : 0;
    if (!lamp) return;
    light.position.set(lamp.x, lamp.y, lamp.z);
    light.color.set(lamp.color);
  }

  private from(light: DirectionalLight, direction: Vector3) {
    light.position.copy(direction).multiplyScalar(this.radius * 2).add(this.middle.position);
  }

  /** One steady light setting for a moving view. */
  estimated() {
    const { sun, sky, fill } = this;
    this.from(sun, this.direction);
    sun.intensity = this.bright * this.sunny;
    sun.shadow.radius = 2.4;
    sky.position.copy(this.middle.position).add(v.set(.5, 1.4, .8));
    sky.intensity = .62 * this.around;
    sky.shadow.intensity = 0;
    sky.shadow.autoUpdate = false;
    fill.intensity = 1.55 * this.around;
    this.place(this.lamp, this.lamps[0]);
    this.lamp.shadow.radius = 5;
    this.others.forEach((light, i) => this.place(light, this.lamps[i + 1]));
  }

  /** The light of one direction out of many: a point on the sun and a point in the sky. */
  sample(i: number) {
    const { sun, sky, fill } = this;
    const [a, b] = spread(i), angle = 2 * Math.PI * b;
    v.crossVectors(this.direction, up).normalize();
    u.crossVectors(v, this.direction);
    const r = SUN_SIZE * Math.sqrt(a);
    this.from(sun, d.copy(this.direction).addScaledVector(v, r * Math.cos(angle)).addScaledVector(u, r * Math.sin(angle)).normalize());
    sun.intensity = this.bright * this.sunny;
    sun.shadow.radius = 1;
    const [c, e] = spread(i + 7), high = .14 + .86 * c, flat = Math.sqrt(1 - high * high);
    this.from(sky, d.set(flat * Math.cos(2 * Math.PI * e), high, flat * Math.sin(2 * Math.PI * e)));
    sky.intensity = 5.3 * this.around;
    sky.shadow.intensity = 1;
    sky.shadow.autoUpdate = true;
    fill.intensity = .52 * this.around;
    const n = this.lamps.length;
    if (!n) return;
    // One lamp at a time, for all of them: a point on its shade, with a shadow.
    const lamp = this.lamps[i % n], [f, g] = spread(Math.floor(i / n) + 3), y = 1 - 2 * f, ring = Math.sqrt(1 - y * y) * lamp.size;
    this.place(this.lamp, lamp, n);
    this.lamp.position.add(d.set(ring * Math.cos(2 * Math.PI * g), y * lamp.size, ring * Math.sin(2 * Math.PI * g)));
    this.lamp.shadow.radius = 2;
    for (const light of this.others) light.intensity = 0;
  }

  dispose() {
    this.sun.dispose();
    this.sky.dispose();
    this.lamp.dispose();
    this.roof.geometry.dispose();
    this.roof.material.dispose();
  }
}

const up = new Vector3(0, 1, 0);
const v = new Vector3(), u = new Vector3(), d = new Vector3();

/** What polished surfaces reflect: a bright room with a warm floor, daylight above and tall windows. */
export function surroundings(gl: WebGLRenderer): { texture: Texture; dispose(): void } {
  const scene = new Scene();
  const paint = (r: number, g: number, b: number) => {
    const material = new MeshBasicMaterial({ side: BackSide });
    material.color.setRGB(r, g, b);
    return material;
  };
  const wall = paint(.62, .6, .56);
  const box = new BoxGeometry(9, 5, 9);
  scene.add(new Mesh(box, [wall, wall, paint(1.15, 1.17, 1.2), paint(.4, .33, .26), wall, wall]));
  const pane = new PlaneGeometry(1.5, 3), bright = paint(9, 9.4, 10);
  bright.side = DoubleSide;
  for (const [x, z, turn] of [[-4.4, -2, 1], [-4.4, 1.2, 1], [-1.4, -4.4, 0], [2.6, -4.4, 0], [4.4, 2, 1]]) {
    const mesh = new Mesh(pane, bright);
    mesh.position.set(x, .5, z);
    mesh.rotation.y = turn * Math.PI / 2;
    scene.add(mesh);
  }
  const generator = new PMREMGenerator(gl);
  const target = generator.fromScene(scene, .03);
  generator.dispose();
  box.dispose();
  pane.dispose();
  return { texture: target.texture, dispose: () => target.dispose() };
}
