mat3 orbit(float index) {
  float tilt = 1.23 + (.09 + .11 * motion) * sin(index * 2.1 + motion * TAU + seconds * .71);
  return spinZ(.10 + index * PI / 3.0 + .48 * motion + .14 * sin(seconds * .49)) * spinX(tilt) * spinY(.1);
}

void rings(vec2 uv, int id) {
  mat3 axis = orbit(float(id));
  vec3 radial = vec3(cos(uv.x * TAU), sin(uv.x * TAU), 0);
  vec3 n = radial * cos(uv.y * TAU) + vec3(0, 0, sin(uv.y * TAU));
  vec3 p = axis * (radial * 2.16 + n * .065);
  material = titanium;
  light = 1.0 + .12 * p.z;
  project(p, axis * n, 2.56);
}

void particles(vec2 uv, int id) {
  vec3 n = sphere(uv);
  vec3 center = vec3(0);
  float radius = .85 + .035 * sin(seconds * 1.6) + .065 * sin(motion * TAU);
  if (id > 0) {
    float index = float(id - 1);
    float phase = index * PI + motion * (4.7 + index * 1.3) + seconds * (.74 + .14 * index);
    center = orbit(index) * vec3(2.16 * cos(phase), 2.16 * sin(phase), 0);
    radius = .255;
    material = id == 1 ? pearl : .46;
  }
  project(center + radius * n, n, 2.56);
}
