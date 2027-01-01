vec3 trefoil(float t) {
  float r = 1.48 + .65 * cos(3.0 * t);
  return vec3(r * cos(2.0 * t), r * sin(2.0 * t), 1.03 * sin(3.0 * t));
}

void rib(vec2 uv, int id) {
  float t = (float(id) + motion * 8.0 + seconds * 1.25) * TAU / 128.0;
  vec3 center = trefoil(t);
  vec3 delta = trefoil(t + .001) - trefoil(t - .001);
  vec3 normal = normalize(delta);
  vec3 right = normalize(cross(normal, vec3(0,0,1)));
  vec3 up = cross(normal, right);
  vec3 radial = right * cos(uv.x * TAU) + up * sin(uv.x * TAU);
  float a = uv.y * TAU;
  float wave = .5 + .5 * cos(6.0 * t - motion * TAU * 2.0 - seconds * 1.9);
  float flex = (.48 + .52 * motion) * wave;
  float radius = .39 + .108 * cos(a) + .055 * flex;
  float thickness = length(delta) * 14.0 * (1.0 - .28 * flex);
  vec3 p = center + radial * radius + normal * thickness * sin(a);
  vec3 n = normalize(radial * cos(a) * thickness + normal * .108 * sin(a));
  mat3 turn = spinZ(-.25 + .67 * motion + .15 * sin(seconds * .68))
            * spinX(-.16 + .57 * motion + .21 * sin(seconds * .87))
            * spinY(.11 - .55 * motion + .16 * cos(seconds * .68));
  light = .91 + .14 * (turn * center).z;
  project(turn * p + vec3(-.09, .07, 0), turn * n, 2.86 + .05 * motion);
}
