import type { SculptureKind } from "../art";
import surfaces from "./surfaces.glsl?raw";
import algebra from "./algebra.glsl?raw";
import physics from "./physics.glsl?raw";
import chemistry from "./chemistry.glsl?raw";
import code from "./code.glsl?raw";
import design from "./design.glsl?raw";

const parts = {
  rib: [24, 8, 128],
  rings: [96, 12, 3],
  particles: [32, 20, 4],
  helix: [20, 12, 16 * 3],
  layers: [7, 7, 7 * 6],
  fan: [7, 7, 42 * 6],
};

export const surfacesByKind: Record<SculptureKind, (keyof typeof parts)[]> = {
  algebra: ["rib"],
  chemistry: ["helix"],
  physics: ["rings", "particles"],
  code: ["layers"],
  design: ["fan"],
};

export const meshes = Object.entries(parts).map(([name, [width, height, count]], id) => {
  const indices = new Uint16Array(width * height * 6);
  let offset = 0;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const a = y * (width + 1) + x;
      const b = a + width + 1;
      indices.set([a, a + 1, b, b, a + 1, b + 1], offset);
      offset += 6;
    }
  }
  return { name, id, width, height, count, indices };
});

export const vertex = [surfaces, algebra, physics, chemistry, code, design, `
void main() {
  int stride = grid.x + 1;
  vec2 uv = vec2(gl_VertexID % stride, gl_VertexID / stride) / vec2(grid);
  light = 1.0;
  material = violet;
  switch (part) {
    ${meshes.map(({ id, name }) => `case ${id}: ${name}(uv, gl_InstanceID); break;`).join("\n")}
  }
}
`].join("\n");
