import { useLayoutEffect, type RefObject } from "react";
import { interval } from "./scrollProgress";
import { setPose } from "./sculptures/motion";

export function useSceneMotion(root: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    if (!root.current) return;
    const sections = Array.from(root.current.querySelectorAll<HTMLElement>("[data-scene]"));
    const titles = Array.from(root.current.querySelectorAll<HTMLElement>("[data-motion-title]"));
    const preference = window.matchMedia("(prefers-reduced-motion: reduce)");
    let frame = 0;
    const update = () => {
      frame = 0;
      const height = window.innerHeight;
      const remaining = Math.max(0, document.documentElement.scrollHeight - window.scrollY - height);
      const rects = sections.map((section) => section.getBoundingClientRect());
      const bounds = titles.map((title) => title.getBoundingClientRect());
      sections.forEach((section, index) => {
        const rect = rects[index];
        if (preference.matches) {
          section.style.removeProperty("--entry");
          section.style.removeProperty("--pass");
          return;
        }
        if (rect.bottom < -100 || rect.top > height + 100) return;
        const progress = (height - rect.top) / (height + rect.height);
        setPose(section, interval(progress, 0, 1) * .73);
        section.style.setProperty("--entry", String(Math.max(0, 1 - progress * 2.8)));
        section.style.setProperty("--pass", String(1 - progress * 2));
      });
      titles.forEach((title, index) => {
        const { top, bottom } = bounds[index];
        if (preference.matches) {
          title.style.removeProperty("--enter");
          title.style.removeProperty("--leave");
          return;
        }
        const enter = interval(top / height, .64, .99) * interval(remaining / height, 0, .28);
        const leave = 1 - interval(bottom / height, .02, .27);
        setPose(title, Math.max(interval(top / height, .2, .95), leave));
        title.style.setProperty("--enter", String(enter));
        title.style.setProperty("--leave", String(leave));
      });
    };
    const request = () => {
      if (!frame && !preference.matches) frame = requestAnimationFrame(update);
    };
    const onPreference = () => {
      cancelAnimationFrame(frame);
      update();
    };
    const observer = "ResizeObserver" in window ? new ResizeObserver(request) : null;
    observer?.observe(root.current);
    update();
    window.addEventListener("scroll", request, { passive: true });
    window.addEventListener("resize", request);
    preference.addEventListener("change", onPreference);
    return () => {
      cancelAnimationFrame(frame);
      observer?.disconnect();
      window.removeEventListener("scroll", request);
      window.removeEventListener("resize", request);
      preference.removeEventListener("change", onPreference);
    };
  }, [root]);
}
