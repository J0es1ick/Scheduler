import { useEffect, useRef } from "react";
import { posters, type SculptureKind } from "./art";
import { mount } from "./motion";
import styles from "./Sculpture.module.css";

type Props = {
  kind: SculptureKind;
  className: string;
  cue?: number;
};

export function Sculpture({ kind, className, cue }: Props) {
  const ref = useRef<HTMLCanvasElement>(null);
  const player = useRef<ReturnType<typeof mount> | null>(null);
  useEffect(() => {
    if (!ref.current || !("IntersectionObserver" in window) || !("ResizeObserver" in window)) return;
    const instance = mount(ref.current, kind);
    player.current = instance;
    return () => {
      player.current = null;
      instance.stop();
    };
  }, [kind]);
  useEffect(() => {
    if (cue !== undefined) player.current?.play();
  }, [cue]);
  return (
    <span className={className + " " + styles.art} aria-hidden="true" data-sculpture={kind}>
      <canvas ref={ref} width={1} height={1} />
      <img src={posters[kind]} alt="" draggable={false} />
    </span>
  );
}
