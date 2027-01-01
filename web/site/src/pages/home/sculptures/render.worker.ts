import type { RequestFrame } from "./frames";
import { createRenderer } from "./renderer";

const unavailable = () => postMessage(null);
const renderer = createRenderer(unavailable);

onmessage = async ({ data }: MessageEvent<RequestFrame[]>) => {
  try {
    const draw = await renderer;
    if (!draw) return unavailable();
    const images = data.map(({ id, kind, phase, size, seconds }) => ({ id, bitmap: draw(kind, phase, size, seconds) }));
    postMessage(images, { transfer: images.map(({ bitmap }) => bitmap) });
  } catch (error) {
    if (import.meta.env.DEV) console.warn(error);
    unavailable();
  }
};
