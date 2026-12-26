uniform sampler2D live;
uniform sampler2D still;
uniform sampler2D depth;
uniform sampler2D paper;
uniform vec2 size;
uniform float depthRange;
uniform float settled;
uniform vec3 page;
varying vec2 vUv;

// All brush sizes are in CSS pixels. Keep the paper fixed as the camera turns.
vec4 noiseAt(vec2 p, float scale) {
  return texture2D(paper, p / (256. * scale)) - .5;
}

// The room is kept in linear light. Develop it, work with sRGB pigments and
// composite the translucent shadows over the colour of the page.
vec3 pigment(vec2 uv) {
  vec4 c = mix(texture2D(live, uv), texture2D(still, uv), settled);
  #ifdef TONE_MAPPING
    c.rgb = toneMapping(c.rgb / max(c.a, 1e-4)) * c.a;
  #endif
  return sRGBTransferOETF(vec4(c.rgb + (1. - c.a) * sRGBTransferEOTF(vec4(page, 1.)).rgb, 1.)).rgb;
}

float luma(vec3 c) { return dot(c, vec3(.299, .587, .114)); }

void main() {
  vec2 p = vUv * size;
  vec4 grain = noiseAt(p, .86);
  vec4 fibre = noiseAt(p, 2.7);
  vec4 brush = noiseAt(p + fibre.xy * 3., 9.);
  vec4 pool = noiseAt(p + brush.zw * 14. + fibre.xy * 4., 32.);
  vec4 wash = noiseAt(p + pool.xy * 36. + brush.xy * 9., 83.);
  vec2 uv = vUv + (.42 * grain.xy + .73 * fibre.xy + 1.02 * brush.xy) / size;
  vec2 dx = vec2(1.05, 0.) / size;
  vec2 dy = vec2(0., 1.05) / size;
  vec3 base = pigment(uv);
  vec3 l = pigment(uv - dx), r = pigment(uv + dx);
  vec3 b = pigment(uv - dy), t = pigment(uv + dy);
  vec3 nearWash = (l + r + b + t) * .25;
  vec2 bleed = (vec2(3.1) + brush.zw * 4. + fibre.zw * 2.) / size;
  vec2 across = vec2(bleed.x, -bleed.y);
  vec3 wet = .25 * (pigment(uv + bleed) + pigment(uv - bleed)
                 + pigment(uv + across) + pigment(uv - across));
  vec3 color = mix(mix(base, nearWash, .41), wet, .19 + brush.w * .2);

  // A second difference in orthographic depth finds folds without outlining
  // every sloped surface. Tone edges pick up seams and window light.
  float z = texture2D(depth, uv).r;
  vec2 curvature = vec2(
    texture2D(depth, uv - dx).r + texture2D(depth, uv + dx).r,
    texture2D(depth, uv - dy).r + texture2D(depth, uv + dy).r
  ) - 2. * z;
  float contour = smoothstep(.012, .13, length(curvature) * depthRange);
  float seam = smoothstep(.046, .38, length(vec2(luma(l - r), luma(b - t))));
  float ink = max(contour, seam * .78);
  float inside = 1. - step(.99999, z);
  float edge = max(inside, ink);

  // Transparent cool shadows, honey-coloured light and irregular tide lines
  // where pigment gathers on the darker side of each wash.
  float value = luma(color);
  float water = pool.x + .53 * brush.x + .26 * fibre.z + .68 * wash.y;
  float tide = 1. - smoothstep(.0, .07, abs(water - .17));
  vec3 tint = mix(vec3(.10, .29, .46), vec3(1., .86, .60), smoothstep(.43, .94, value));
  vec3 paint = mix(vec3(value), color, 1.28);
  paint = mix(paint, tint, .16 + pool.z * .09);
  paint = mix(paint, vec3(1., .989, .952), .17 + .14 * water);
  paint += (wash.z * .12 + pool.y * .072) * vec3(1., .36, -.66);
  paint += .063 * water - .03 * tide;
  paint -= max(luma(wet - base), 0.) * .52;
  color = mix(color, paint, inside);
  color += (.074 * grain.z + .042 * fibre.y + .032 * brush.y) * edge;
  float pencil = clamp(.47 + .34 * fibre.w + .39 * grain.a + .32 * brush.z, .09, .84);
  color = mix(color, vec3(.154, .178, .175), ink * pencil);
  gl_FragColor = vec4(color, 1.);
}
