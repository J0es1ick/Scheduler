import { useRef, useState, useLayoutEffect, type CSSProperties } from "react";
import { ArrowDownRight, ArrowUpRight, MapPin, X } from "lucide-react";
import { translate } from "../../../../../i18n";
import { lessonAt } from "./lessons";
import { Sculpture } from "../../../sculptures/Sculpture";
import styles from "./LessonGallery.module.css";

type Lesson = ReturnType<typeof lessonAt>;

type Preview = (day: number) => void;

function LessonDetails({ lesson, close, onPreview }: { lesson: Lesson; close: () => void; onPreview: Preview }) {
  const ref = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return (
    <dialog
      className={styles.detail}
      ref={ref}
      aria-labelledby="poster-subject"
      onCancel={close}
      onClick={(event) => { if (event.target === event.currentTarget) close(); }}
    >
      <div>
        <div className={styles.cover} data-theme={lesson.theme}>
          <Sculpture kind={lesson.theme} className={styles.detailArt} />
          <button type="button" onClick={close} aria-label={translate("Закрыть")}><X size={20} /></button>
        </div>
        <div className={styles.description}>
          <span>{translate("Пример занятия")} · {lesson.type}</span>
          <h2 id="poster-subject">{lesson.subject}</h2>
          <p>{lesson.day}, {lesson.time}</p>
          <p>{lesson.teacher} · {translate("Аудитория")} {lesson.room}</p>
          <a href="#example" onClick={() => {
            onPreview(lesson.dayIndex);
            close();
          }}>{translate("Пример расписания")} <ArrowDownRight size={19} /></a>
        </div>
      </div>
    </dialog>
  );
}

function Poster({ lesson, current }: { lesson: Lesson; current: boolean }) {
  return (
    <span className={styles.poster} data-theme={lesson.theme}>
      <span className={styles.meta}>{lesson.time}</span>
      <span className={styles.arrow}><ArrowUpRight size={18} /></span>
      <Sculpture kind={lesson.theme} className={styles.art} cue={current ? 1 : undefined} />
      <span className={styles.caption}>
        <strong>{lesson.subject}</strong>
        <span>{lesson.type}<i /><MapPin size={14} />{lesson.room}</span>
      </span>
    </span>
  );
}

type GalleryProps = {
  index: number;
  onPreview: Preview;
  move: (distance: number) => void;
};

export function LessonGallery({ index, move, onPreview }: GalleryProps) {
  const [detail, setDetail] = useState<Lesson>();
  const pointer = useRef<number | null>(null);
  const dragged = useRef(false);
  const track = useRef<HTMLDivElement>(null);

  return (
    <>
      <div className={styles.track}>
        <div className={styles.pin}>
          <div
            className={styles.deck}
            ref={track}
            data-deck
            role="group"
            aria-label={translate("Примеры занятий")}
            onKeyDown={(event) => {
              if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
              event.preventDefault();
              const distance = event.key === "ArrowRight" ? 1 : -1;
              move(distance);
              track.current?.querySelector<HTMLButtonElement>('[data-position="' + distance + '"]')?.focus({ preventScroll: true });
            }}
            onPointerDown={(event) => {
              if (!event.isPrimary || event.button !== 0) return;
              dragged.current = false;
              pointer.current = event.clientX;
              (event.target as HTMLElement).closest("button")?.setPointerCapture(event.pointerId);
            }}
            onPointerCancel={() => { pointer.current = null; }}
            onPointerUp={(event) => {
              if (pointer.current === null || !event.isPrimary) return;
              const delta = event.clientX - pointer.current;
              pointer.current = null;
              dragged.current = Math.abs(delta) > 36;
              if (dragged.current) {
                if (document.activeElement instanceof HTMLElement && track.current?.contains(document.activeElement)) {
                  document.activeElement.blur();
                }
                move(delta > 0 ? -1 : 1);
              }
            }}
          >
            {[-3, -2, -1, 0, 1, 2, 3].map((position) => {
              const lesson = lessonAt(index + position);
              const depth = Math.abs(position);
              return (
                <button
                  key={index + position}
                  type="button"
                  className={styles.slot}
                  style={{ "--i": position, "--d": depth, "--square": depth * depth } as CSSProperties}
                  data-position={position}
                  aria-hidden={depth > 2 || undefined}
                  aria-current={position === 0 || undefined}
                  aria-haspopup={position === 0 ? "dialog" : undefined}
                  aria-label={lesson.subject + ", " + lesson.time}
                  disabled={depth > 2}
                  tabIndex={position === 0 ? 0 : -1}
                  onClick={(event) => {
                    if (event.detail && dragged.current) return;
                    if (position) move(position);
                    else setDetail(lesson);
                  }}
                >
                  <span className={styles.flight}><Poster lesson={lesson} current={position === 0} /></span>
                </button>
              );
            })}
          </div>
        </div>
      </div>
      {detail && <LessonDetails lesson={detail} onPreview={onPreview} close={() => setDetail(undefined)} />}
    </>
  );
}
