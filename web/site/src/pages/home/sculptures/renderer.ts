import type { SculptureKind } from "./art";
import { meshes, surfacesByKind, vertex } from "./models";
import finish from "./models/finish.glsl?raw";
import studio from "./studio.webp";

function shader(gl: WebGL2RenderingContext, type: number, source: string) {
  const stage = gl.createShader(type);
  if (!stage) throw new Error("Unable to allocate shader");
  gl.shaderSource(stage, source);
  gl.compileShader(stage);
  return stage;
}

export async function createRenderer(onLost: () => void) {
  const surface = new OffscreenCanvas(1, 1);
  const gl = surface.getContext("webgl2", { antialias: true, powerPreference: "low-power" });
  if (!gl) return null;
  surface.addEventListener("webglcontextlost", onLost, { once: true });
  const program = gl.createProgram();
  if (!program) return null;
  const stages = [shader(gl, gl.VERTEX_SHADER, vertex), shader(gl, gl.FRAGMENT_SHADER, finish)];
  for (const stage of stages) gl.attachShader(program, stage);
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
    throw new Error(stages.map(stage => gl.getShaderInfoLog(stage)).join("\n") + gl.getProgramInfoLog(program));
  }
  for (const stage of stages) gl.deleteShader(stage);
  gl.useProgram(program);
  gl.enable(gl.DEPTH_TEST);
  const response = await fetch(studio);
  const lighting = await createImageBitmap(await response.blob());
  const texture = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, texture);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, lighting);
  lighting.close();
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  const motion = gl.getUniformLocation(program, "motion");
  const seconds = gl.getUniformLocation(program, "seconds");
  const part = gl.getUniformLocation(program, "part");
  const grid = gl.getUniformLocation(program, "grid");
  const buffers = new Map(meshes.map(mesh => {
    const buffer = gl.createBuffer();
    gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, buffer);
    gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, mesh.indices, gl.STATIC_DRAW);
    return [mesh.name, { ...mesh, buffer }];
  }));

  return (kind: SculptureKind, phase: number, size: number, time: number) => {
    if (surface.width !== size) surface.width = surface.height = size;
    gl.viewport(0, 0, size, size);
    gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
    gl.uniform1f(motion, phase);
    gl.uniform1f(seconds, time);
    for (const name of surfacesByKind[kind]) {
      const mesh = buffers.get(name)!;
      gl.uniform2i(grid, mesh.width, mesh.height);
      gl.uniform1i(part, mesh.id);
      gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, mesh.buffer);
      gl.drawElementsInstanced(gl.TRIANGLES, mesh.indices.length, gl.UNSIGNED_SHORT, 0, mesh.count);
    }
    return surface.transferToImageBitmap();
  };
}
