void fan(vec2 uv, int id) {
  float blade = float(id / 6);
  float a = TAU * blade / 42.0;
  float wave = sin(3.0 * a + motion * TAU - seconds * 1.12);
  float twist = .5 * a + .3 + motion * 1.65 + wave * .19 + .26 * sin(seconds * .65);
  mat3 view = spinZ(.36 + .7 * motion + seconds * .105) * spinX(.20) * spinY(.83 - .37 * motion);
  mat3 axis = view * spinZ(a);
  mat3 turn = spinY(twist);
  vec3 p, n;
  plate(uv, id % 6, vec3(.88, .0585, 1.05), .052, p, n);
  vec3 center = vec3(1.67 + .27 * motion, 0, .28 * wave * motion);
  material = id / 6 % 3 == 0 ? titanium : pearl;
  light = .93 + .14 * (turn * p).x;
  project(axis * (center + turn * p), axis * turn * n, 3.19 + .32 * motion);
}
