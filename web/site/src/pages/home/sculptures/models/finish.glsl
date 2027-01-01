#version 300 es
precision highp float;
uniform sampler2D studio;
in vec3 surfaceNormal;
in vec3 position;
in float material;
in float light;
out vec4 color;

vec3 reflection(vec2 uv, float slot) {
  return texture(studio, vec2((slot + uv.x) / 3.0, uv.y)).rgb;
}

void main() {
  vec3 n = normalize(surfaceNormal + vec3(position.xy * .17, 0));
  vec2 uv = n.xy * vec2(.492, -.492) + .5;
  float slot = floor(material);
  vec3 metal = mix(reflection(uv, slot), reflection(uv, min(2.0, slot + 1.0)), fract(material));
  float rim = pow(1.0 - abs(n.z), 3.0);
  float sheen = smoothstep(-.5, .95, position.x - position.y + .35 * n.y);
  vec3 illumination = mix(vec3(.79, .76, .95), vec3(1.17, 1.18, 1.2), sheen);
  color = vec4(metal * light * illumination + vec3(.24, .19, .40) * rim, 1);
}
