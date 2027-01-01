import type { SculptureKind } from "./art";
import { displayFor, submit } from "./frames";

type Frame = (now: number, modal: Element | null) => void;

const scenes = new WeakMap<HTMLElement, { pose: number; shown: boolean; viewers: Set<Frame> }>();
const queue = new Set<Frame>();
let raf = 0;

function schedule(draw: Frame) {
  queue.add(draw);
  if (!raf) raf = requestAnimationFrame(flush);
}

function flush(now: number) {
  raf = 0;
  const pending = Array.from(queue);
  queue.clear();
  const modal = document.querySelector("dialog[open]");
  for (const draw of pending) draw(now, modal);
  submit();
}

function scene(root: HTMLElement) {
  let state = scenes.get(root);
  if (!state) {
    state = { pose: 0, shown: true, viewers: new Set() };
    scenes.set(root, state);
  }
  return state;
}

export function setPose(root: HTMLElement, pose: number, shown = true) {
  const state = scene(root);
  if (state.pose === pose && state.shown === shown) return;
  state.pose = pose;
  state.shown = shown;
  state.viewers.forEach(schedule);
}

export function mount(canvas: HTMLCanvasElement, kind: SculptureKind) {
  const root = canvas.closest<HTMLElement>("[data-motion-title], [data-scene], [data-gallery]") ?? canvas;
  const state = scene(root);
  const target = canvas.closest("button") ?? canvas.parentElement!;
  const image = canvas.nextElementSibling as HTMLImageElement;
  const tempo = { algebra: .73, chemistry: .92, code: .81, design: .62, physics: 1.05 }[kind];
  const poster = root.hasAttribute("data-gallery");
  const reduced = window.matchMedia("(prefers-reduced-motion: reduce)");
  let reduceMotion = reduced.matches;
  let display: ReturnType<typeof displayFor>;
  let phase = -1;
  let visible = false;
  let peripheral = false;
  let over = false;
  let focus = false;
  let pulse = -Infinity;
  let last = 0;
  let seconds = 0;
  let size = 0;
  let lastSize = 0;

  const draw: Frame = (now, modal) => {
    if (!visible || !state.shown || reduceMotion || document.hidden) return;
    schedule(draw);
    if ((modal && !modal.contains(canvas)) || target.hasAttribute("disabled")) {
      last = 0;
      return;
    }
    const delta = now - last;
    if (delta < 24 && phase >= 0) return;
    const elapsed = Math.max(0, now - pulse);
    const swell = elapsed < 1150 ? Math.sin(Math.PI * elapsed / 1150) : 0;
    const pose = poster && !target.hasAttribute("aria-current") ? 0 : state.pose;
    const goal = over || focus ? 1 : pose + (1 - pose) * swell * .92;
    const next = phase < 0 ? goal : phase + (goal - phase) * (1 - Math.exp(-Math.min(delta, 55) / 105));
    const value = Math.abs(next - goal) > .003 ? next : goal;
    const interactive = value !== phase || size !== lastSize;
    if (!interactive && delta < (peripheral ? 110 : 32)) return;
    if (display?.available && !display.ready(now, interactive)) return;
    if (last) seconds += Math.min(delta, 140) / 1000;
    last = now;
    phase = value;
    lastSize = size;
    if (display?.available) {
      display.draw(value, size, seconds);
    } else {
      const t = seconds * tempo;
      image.style.transform = `translateY(${1.8 * Math.sin(t)}%) rotate(${5 * Math.sin(t * .81) + value * 7}deg)`;
    }
  };

  const resize = () => {
    if (!visible) return;
    const width = poster && target instanceof HTMLButtonElement ? target.offsetWidth * .61 : canvas.offsetWidth;
    const pixels = width * Math.min(2, window.devicePixelRatio * 1.25);
    size = [192, 288, 400, 512].find(step => pixels <= step) ?? 640;
    schedule(draw);
  };
  const play = () => {
    if (!visible || reduceMotion) return;
    pulse = performance.now();
    schedule(draw);
  };
  const update = () => {
    if (!visible || document.hidden || reduceMotion) {
      state.viewers.delete(draw);
      queue.delete(draw);
      last = 0;
      if (reduceMotion) {
        display?.close();
        display = undefined;
        canvas.removeAttribute("data-rendered");
        image.style.removeProperty("transform");
        phase = -1;
      }
      return;
    }
    display ??= displayFor(canvas, kind);
    state.viewers.add(draw);
    resize();
    if (phase < 0 && (target.hasAttribute("aria-current") || canvas.closest("dialog"))) play();
  };
  const onPreference = (event: MediaQueryListEvent) => {
    reduceMotion = event.matches;
    update();
  };
  const enter = (event: PointerEvent) => { over = event.pointerType !== "touch"; schedule(draw); };
  const leave = () => { over = false; schedule(draw); };
  const onFocus = () => { focus = target.matches(":focus-visible"); schedule(draw); };
  const onBlur = () => { focus = false; schedule(draw); };
  const viewport = new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    peripheral = poster && entry.intersectionRatio < .25;
    update();
  }, { threshold: [0, .25] });
  const dimensions = new ResizeObserver(resize);
  viewport.observe(canvas);
  dimensions.observe(canvas);
  reduced.addEventListener("change", onPreference);
  document.addEventListener("visibilitychange", update);
  target.addEventListener("pointerenter", enter);
  target.addEventListener("pointerleave", leave);
  target.addEventListener("focus", onFocus);
  target.addEventListener("blur", onBlur);
  return {
    play,
    stop() {
      display?.close();
      state.viewers.delete(draw);
      queue.delete(draw);
      viewport.disconnect();
      dimensions.disconnect();
      reduced.removeEventListener("change", onPreference);
      document.removeEventListener("visibilitychange", update);
      target.removeEventListener("pointerenter", enter);
      target.removeEventListener("pointerleave", leave);
      target.removeEventListener("focus", onFocus);
      target.removeEventListener("blur", onBlur);
    },
  };
}
