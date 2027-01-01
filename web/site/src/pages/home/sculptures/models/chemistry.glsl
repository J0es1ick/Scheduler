void helix(vec2 uv, int id) {
  float stepIndex = float(id / 3);
  float angle = stepIndex * PI / 8.0 + motion * (2.1 + .21 * stepIndex) + .54 * seconds;
  mat3 view = spinZ(.76) * spinX(.1) * spinY(1.33 + .26 * motion);
  mat3 axis = view * spinZ(angle);
  vec3 n = sphere(uv);
  float span = 1.1 + (.055 + .105 * motion) * sin(stepIndex * .77 - 4.0 * motion - 1.35 * seconds);
  vec3 p = vec3(0, 0, (stepIndex - 7.5) * .335);
  if (id % 3 == 2) {
    n = vec3(0, cos(uv.x * TAU), sin(uv.x * TAU));
    p += vec3(mix(-span, span, uv.y), 0, 0) + .052 * n;
    material = 1.4;
  } else {
    p.x = id % 3 == 0 ? -span : span;
    p += .252 * n;
    material = id % 3 == 0 ? violet : titanium;
  }
  light = 1.0 + .15 * (axis * p).z;
  project(axis * p, axis * n, 2.97);
}
