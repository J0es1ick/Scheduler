import type { SculptureKind } from "./art";

export type RequestFrame = { id: number; kind: SculptureKind; phase: number; size: number; seconds: number };
type Result = { id: number; bitmap: ImageBitmap };

const pending = new Map<number, RequestFrame>();
const displays = new Map<number, ImageBitmapRenderingContext>();
let sequence = 0;
let worker: Worker | undefined;
let busy = false;
let unavailable = false;
let sentAt = 0;
let idleAfter = 0;

function stop() {
  worker?.terminate();
  worker = undefined;
  busy = false;
  pending.clear();
}

function fallback() {
  stop();
  unavailable = true;
  for (const display of displays.values()) {
    if (display.canvas instanceof HTMLCanvasElement) display.canvas.removeAttribute("data-rendered");
  }
}

function receive({ data }: MessageEvent<Result[] | null>) {
  if (!data) return fallback();
  for (const { id, bitmap } of data) {
    const display = displays.get(id);
    if (!display || !(display.canvas instanceof HTMLCanvasElement)) {
      bitmap.close();
      continue;
    }
    const canvas = display.canvas;
    if (canvas.width !== bitmap.width) canvas.width = canvas.height = bitmap.width;
    display.transferFromImageBitmap(bitmap);
    if (!canvas.hasAttribute("data-rendered")) canvas.dataset.rendered = "";
  }
  const now = performance.now();
  idleAfter = now + Math.min(80, (now - sentAt) * .75);
  busy = false;
}

export function submit() {
  if (busy || !pending.size || !worker) return;
  busy = true;
  sentAt = performance.now();
  worker.postMessage(Array.from(pending.values()));
  pending.clear();
}

export function displayFor(canvas: HTMLCanvasElement, kind: SculptureKind) {
  if (unavailable || !("OffscreenCanvas" in window) || !("Worker" in window)) return;
  const context = canvas.getContext("bitmaprenderer");
  if (!context) return;
  if (!worker) {
    try {
      worker = new Worker(new URL("./render.worker.ts", import.meta.url), { type: "module" });
      worker.onmessage = receive;
      worker.onerror = fallback;
      worker.onmessageerror = fallback;
    } catch {
      fallback();
      return;
    }
  }
  const id = ++sequence;
  displays.set(id, context);
  return {
    get available() {
      return !unavailable;
    },
    ready(now: number, interactive: boolean) {
      return !busy && (interactive || now >= idleAfter);
    },
    draw(phase: number, size: number, seconds: number) {
      pending.set(id, { id, kind, phase, size, seconds });
    },
    close() {
      displays.delete(id);
      pending.delete(id);
      if (!displays.size) stop();
    },
  };
}
