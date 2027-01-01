void layers(vec2 uv, int id) {
  int index = id / 6;
  float level = float(index - 3);
  float ripple = .5 + .5 * sin(seconds * 1.16 - .62 * level);
  float open = mix(.34 * ripple, 1.0, smoothstep(.055 * (3.0 - level), 1.0, motion));
  float angle = level * (.12 + open * .14);
  mat3 view = spinZ(.25 + .16 * motion + .085 * sin(seconds * .71))
            * spinX(-.19 + .12 * sin(seconds * .91)) * spinY(.98 - .26 * motion);
  mat3 turn = spinZ(angle);
  vec3 p, n;
  plate(uv, id % 6, vec3(1.68, 1.68, .1175), .1, p, n);
  vec3 center = vec3(0, .13 * sin(level) * open, level * (.47 + .33 * open));
  material = index % 3 == 1 || index == 6 ? pearl : (index % 3 == 0 ? 1.46 : .24);
  light = .81 + .19 * open + .07 * level + .16 * abs(n.x);
  project(view * (center + turn * p), view * turn * n, 2.95 + .48 * motion);
}
