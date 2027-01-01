import { useLayoutEffect, useRef } from "react";
import { interval } from "../../scrollProgress";
import { setPose } from "../../sculptures/motion";

export function useGalleryScroll() {
  const root = useRef<HTMLElement>(null);

  useLayoutEffect(() => {
    const hero = root.current!;
    const intro = hero.querySelector<HTMLElement>("[data-intro]")!;
    const deck = hero.querySelector<HTMLElement>("[data-deck]")!;
    const preference = window.matchMedia("(prefers-reduced-motion: reduce)");
    let frame = 0;
    let last = -1;
    let lastHeight = 0;
    let idle = 0;
    const update = () => {
      frame = 0;
      const height = intro.offsetHeight;
      const progress = preference.matches ? 0 : Math.max(0, Math.min(1,
        (hero.offsetTop - hero.getBoundingClientRect().top) / height,
      ));
      if (progress === last && lastHeight === height) return;
      last = progress;
      lastHeight = height;
      hero.toggleAttribute("data-scrolling", true);
      window.clearTimeout(idle);
      idle = window.setTimeout(() => hero.removeAttribute("data-scrolling"), 130);
      const fold = interval(progress, 0, 0.62);
      const settle = interval(progress, 0.35, 1);
      const away = interval(progress, .44, .9);
      setPose(hero, fold, away < 1);
      const props = hero.style;
      props.setProperty("--fold", String(fold));
      props.setProperty("--settle", String(settle));
      props.setProperty("--sweep", String(Math.sin(Math.PI * fold)));
      props.setProperty("--travel", Math.min(progress, .62) * height + "px");
      props.setProperty("--cross", String(interval(progress, .1, .52)));
      props.setProperty("--out", String(interval(progress, .34, .51)));
      props.setProperty("--exit", String(interval(progress, 0, .14)));
      props.setProperty("--away", String(away));
      const folded = progress > 0.32;
      hero.toggleAttribute("data-intro-hidden", progress >= .14);
      if (deck.inert !== folded) deck.inert = folded;
      hero.toggleAttribute("data-folded", folded);
    };
    const request = () => { if (!frame) frame = requestAnimationFrame(update); };
    update();
    window.addEventListener("scroll", request, { passive: true });
    window.addEventListener("resize", request);
    preference.addEventListener("change", request);
    return () => {
      window.removeEventListener("scroll", request);
      window.removeEventListener("resize", request);
      preference.removeEventListener("change", request);
      cancelAnimationFrame(frame);
      window.clearTimeout(idle);
      hero.removeAttribute("data-scrolling");
    };
  }, []);
  return root;
}
