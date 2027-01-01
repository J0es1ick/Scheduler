#version 300 es
precision highp float;

uniform ivec2 grid;
uniform float motion;
uniform float seconds;
uniform int part;
out vec3 surfaceNormal;
out vec3 position;
out float material;
out float light;

const float PI = 3.14159265;
const float TAU = 2.0 * PI;
const float violet = 0.0;
const float titanium = 1.0;
const float pearl = 2.0;

mat3 spinX(float a) {
  float c = cos(a), s = sin(a);
  return mat3(1,0,0, 0,c,s, 0,-s,c);
}

mat3 spinY(float a) {
  float c = cos(a), s = sin(a);
  return mat3(c,0,-s, 0,1,0, s,0,c);
}

mat3 spinZ(float a) {
  float c = cos(a), s = sin(a);
  return mat3(c,s,0, -s,c,0, 0,0,1);
}

void project(vec3 p, vec3 n, float radius) {
  gl_Position = vec4(p.xy / radius, -p.z * .16, 1.0);
  surfaceNormal = n;
  position = p / radius;
}

vec3 sphere(vec2 uv) {
  float a = uv.x * TAU, b = PI * uv.y;
  return vec3(cos(a) * sin(b), sin(a) * sin(b), cos(b));
}

void plate(vec2 uv, int face, vec3 halfSize, float bevel, out vec3 p, out vec3 n) {
  vec2 q = uv * 2.0 - 1.0;
  vec3 edge = vec3(sign(q) * max(vec2(0), (abs(q) * 7.0 - 1.0) / 6.0), face < 3 ? 1.0 : -1.0);
  vec3 side = vec3(sign(q), edge.z);
  if (face % 3 == 1) { edge = edge.zxy; side = side.zxy; }
  if (face % 3 == 2) { edge = edge.yzx; side = side.yzx; }
  n = normalize(edge);
  p = side * (halfSize - bevel) + bevel * n;
}
