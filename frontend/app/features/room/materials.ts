import { Color, CustomBlending, DoubleSide, MeshBasicMaterial, MeshStandardMaterial, MirroredRepeatWrapping, OneFactor, OneMinusSrcAlphaFactor,
  RepeatWrapping, ShaderMaterial, SRGBColorSpace, Texture, Vector2, Vector4, type WebGLProgramParametersWithUniforms } from "three";
import { floors, type Floor } from "../../services/floors";
import { LOW } from "./architecture";

/** Shared by everything built: sine and cosine of the camera's azimuth, the ceiling, and 0 cutaway, 1 low, 2 full walls. */
export const cutaway = { value: new Vector4(0, 1, 2.7, 0) };
/** 1 while the view moves, when shading in corners is estimated. 0 once real shadows are gathered. */
export const estimate = { value: 1 };
/** The face of a cut through a wall. It is drawn evenly, like a section on an architect's drawing, and not lit. */
export const section = { value: new Color("#efe6d8") };

/** Lowers walls on the viewer's side. What stood higher collapses, so the cut closes itself. */
const lower = /* glsl */`
  {
    float near = cutaway.w > 1.5 ? 0. : cutaway.w > .5 || cut.xy == vec2(0.) ? 1.
      : smoothstep(0., .14, max(cut.x * cutaway.x, cut.y * cutaway.y));
    float limit = mix(cutaway.z, ${LOW}, near);
    float whole = transformed.y;
    if (cut.z < 0.) transformed.y = near > .5 ? whole + limit : -50.;
    else if (cut.z > limit - .003) transformed = vec3(0., -50., 0.);
    else if (whole > limit) {
      transformed.y = limit;
      #ifdef USE_COLOR
        if (normal.y > .5) vColor = vec3(0.);
      #endif
      #ifdef USE_NORMALMAP
        if (abs(normal.y) < .5) vNormalMapUv += (normalMapTransform * vec3(0., limit - whole, 0.)).xy;
      #endif
      #ifdef USE_MAP
        if (abs(normal.y) < .5) vMapUv.y += (limit - whole) / 1.83;
      #endif
    }
    vHeight = transformed.y;
  }`;
const inputs = "attribute vec3 cut;\nuniform vec4 cutaway;\nvarying float vHeight;\n";

function cuttable(material: MeshStandardMaterial, corners = 0) {
  material.vertexColors = true;
  material.onBeforeCompile = (shader: WebGLProgramParametersWithUniforms) => {
    Object.assign(shader.uniforms, { cutaway, estimate, section });
    shader.vertexShader = inputs + shader.vertexShader.replace("#include <begin_vertex>", `#include <begin_vertex>${lower}`);
    shader.fragmentShader = "uniform float estimate;\nuniform vec3 section;\nvarying float vHeight;\n" + shader.fragmentShader
      .replace("#include <color_fragment>", `#include <color_fragment>
        diffuseColor.rgb *= 1. - estimate * ${corners.toFixed(2)} * exp(-max(vHeight, 0.) * 3.6);`)
      .replace("#include <opaque_fragment>", `
        #ifdef USE_COLOR
          outgoingLight = mix(section, outgoingLight, step(.02, vColor.r));
        #endif
        #include <opaque_fragment>`);
  };
  material.customProgramCacheKey = () => `cut${corners}`;
  return material;
}

export const plaster = cuttable(new MeshStandardMaterial({ color: "#efeae1", roughness: .93, normalScale: new Vector2(.22, .22) }), .2);
/** Lacquered frames, casings and skirting. */
export const paint = cuttable(new MeshStandardMaterial({ color: "#f4f1ea", roughness: .42 }));
export const wood = cuttable(new MeshStandardMaterial({ roughness: .5 }));
export const metal = cuttable(new MeshStandardMaterial({ color: "#8d8a85", metalness: 1, roughness: .34 }));
export const slab = new MeshStandardMaterial({ color: "#d3cabd", roughness: .95 });
/** Glass on top of a lowered wall, as plans draw it. Like the section, it is not lit. */
export const mark = cuttable(new MeshStandardMaterial({ color: "#000000", emissive: "#9dbccb", roughness: 1, envMapIntensity: 0 }));

/** Only what the glass reflects is added, and the view behind it is dimmed slightly. */
export const glass = cuttable(new MeshStandardMaterial({
  color: "#000000", roughness: .04, transparent: true, opacity: .07, side: DoubleSide, depthWrite: false,
  blending: CustomBlending, blendSrc: OneFactor, blendDst: OneMinusSrcAlphaFactor, forceSinglePass: true,
}));

/** A landscape some way behind the glass: it shifts as the view turns, like a real one. */
export const view = new ShaderMaterial({
  uniforms: { picture: { value: null as Texture | null }, cutaway, light: { value: new Color().setScalar(1.55) } },
  vertexShader: `${inputs}
    varying vec2 vAt;
    void main() {
      vec3 transformed = position;${lower}
      vec4 world = modelMatrix * vec4(transformed, 1.);
      vec3 inward = normalize(mat3(modelMatrix) * normal);
      vec3 ray = isOrthographic ? -vec3(viewMatrix[0][2], viewMatrix[1][2], viewMatrix[2][2]) : normalize(world.xyz - cameraPosition);
      vec2 slope = vec2(dot(ray, cross(vec3(0., 1., 0.), inward)), ray.y) / max(-dot(ray, inward), .25);
      vAt = uv + vec2(clamp(slope.x, -2., 2.) * .7, clamp(slope.y, -1.4, .3) * .8);
      gl_Position = projectionMatrix * viewMatrix * world;
    }`,
  fragmentShader: `
    uniform sampler2D picture;
    uniform vec3 light;
    varying vec2 vAt;
    varying float vHeight;
    void main() {
      vec2 at = vec2(vAt.x / 5.6 + .42, clamp((vAt.y + .62) / 2.8, .01, .99));
      gl_FragColor = vec4(mix(texture2D(picture, at).rgb, vec3(1.), .1) * light, 1.);
    }`,
});

/** The light inside lampshades, and the bulbs of lamps that hide theirs. */
const shades = { value: new Color(0, 0, 0) };
export const bulb = new MeshBasicMaterial({ color: "#efe9df" });

/** The material of a lamp, whose shade glows as far as the `glow` of its vertices says. */
export function glowing(material: MeshStandardMaterial) {
  const own = material.clone();
  own.onBeforeCompile = shader => {
    shader.uniforms.shades = shades;
    shader.vertexShader = "attribute float glow;\nvarying float vGlow;\n" + shader.vertexShader.replace("#include <begin_vertex>", "#include <begin_vertex>\nvGlow = glow;");
    shader.fragmentShader = "uniform vec3 shades;\nvarying float vGlow;\n" + shader.fragmentShader.replace("#include <emissivemap_fragment>",
      "#include <emissivemap_fragment>\ntotalEmissiveRadiance += (.25 + .75 * diffuseColor.rgb) * shades * vGlow;");
  };
  own.customProgramCacheKey = () => "lamp";
  return own;
}

/** What shines by itself, or is drawn without light, by day and after dark. */
export function dusk(night: boolean) {
  section.value.set(night ? "#565b66" : "#efe6d8");
  mark.emissive.set(night ? "#3d5a70" : "#9dbccb");
  if (night) view.uniforms.light.value.setRGB(.05, .085, .16);
  else view.uniforms.light.value.setScalar(1.55);
  if (night) {
    shades.value.setRGB(2.6, 1.6, .8);
    bulb.color.setRGB(9, 6.6, 4);
  } else {
    shades.value.setRGB(0, 0, 0);
    bulb.color.set("#efe9df");
  }
}

const pictures = new Map<string, Promise<Texture>>();

/** Decoded before it reaches the scene, so that showing it does not stall a frame. */
function picture(name: string, colour: boolean) {
  let found = pictures.get(name);
  if (!found) {
    found = (async () => {
      const image = new Image();
      image.src = `${import.meta.env.BASE_URL}textures/${name}.webp`;
      await image.decode();
      const texture = new Texture(image);
      texture.wrapS = texture.wrapT = RepeatWrapping;
      texture.anisotropy = 8;
      if (colour) texture.colorSpace = SRGBColorSpace;
      texture.needsUpdate = true;
      return texture;
    })();
    // A failed download is tried again the next time the picture is needed.
    found.catch(() => pictures.delete(name));
    pictures.set(name, found);
  }
  return found;
}

/** Textures of walls, doors and the view. The plain colours stay if one is missing. */
export async function loadFinishes() {
  await Promise.all([
    picture("plaster-normal", false).then(t => {
      t.repeat.set(1 / 1.2, 1 / 1.2);
      plaster.normalMap = t;
      plaster.needsUpdate = true;
    }),
    picture("veneer", true).then(t => {
      wood.map = t;
      wood.needsUpdate = true;
    }),
    picture("view", true).then(t => {
      t.wrapS = MirroredRepeatWrapping;
      view.uniforms.picture.value = t;
    }),
  ].map(job => job.catch(() => {})));
}

const coverings = new Map<Floor, MeshStandardMaterial>();
const loading = new Map<Floor, Promise<MeshStandardMaterial>>();
export const coveringNow = (floor: Floor) => coverings.get(floor);

/** The material of a floor covering, with its textures ready to draw. */
export function covering(floor: Floor): Promise<MeshStandardMaterial> {
  const known = loading.get(floor);
  if (known) return known;
  const job = Promise.all([picture(floor, true), picture(`${floor}-normal`, false), picture(`${floor}-rough`, false)])
    .then(([map, normalMap, roughnessMap]) => {
      const material = new MeshStandardMaterial({ map, normalMap, roughnessMap, normalScale: new Vector2(.8, .8) });
      material.onBeforeCompile = shader => {
        shader.uniforms.estimate = estimate;
        shader.vertexShader = "attribute vec4 room;\nvarying vec4 vEdge;\n" + shader.vertexShader.replace("#include <begin_vertex>",
          "#include <begin_vertex>\nvEdge = vec4(position.xz - room.xy, room.zw - position.xz);");
        shader.fragmentShader = "uniform float estimate;\nvarying vec4 vEdge;\n" + shader.fragmentShader
          .replace("#include <color_fragment>", `#include <color_fragment>
            {
              float edge = max(min(min(vEdge.x, vEdge.y), min(vEdge.z, vEdge.w)), 0.);
              diffuseColor.rgb *= 1. - estimate * .24 * exp(-edge * 3.6);
            }`);
      };
      material.customProgramCacheKey = () => "floor";
      coverings.set(floor, material);
      return material;
    });
  job.catch(() => loading.delete(floor));
  loading.set(floor, job);
  return job;
}

/** Plain colour of the same covering, for when its textures cannot be loaded. */
export const plainFloor = (floor: Floor) => new MeshStandardMaterial({ color: floors[floor].tint, roughness: .7 });
