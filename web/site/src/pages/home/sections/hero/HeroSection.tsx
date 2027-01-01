import { useState } from "react";
import { ArrowDown, ArrowLeft, ArrowRight } from "lucide-react";
import { translate } from "../../../../i18n";
import { classNames } from "../../../../../../shared/classNames";
import styles from "./HeroSection.module.css";
import sectionStyles from "../../../../shared/ui/section/Section.module.css";
import { MotionHeading } from "../../../../shared/ui/section/MotionHeading";
import linkStyles from "../../../../shared/ui/link/Link.module.css";
import { SchedulePreview } from "./SchedulePreview";
import { LessonGallery } from "./gallery/LessonGallery";
import { lessonAt, lessons } from "./gallery/lessons";
import { useGalleryScroll } from "./useGalleryScroll";

export function HeroSection({ botURL }: { botURL: string }) {
  const root = useGalleryScroll();
  const [teaching, setTeaching] = useState(false);
  const [day, setDay] = useState(0);
  const [index, setIndex] = useState(0);
  const move = (distance: number) => setIndex((current) => current + distance);
  const active = lessonAt(index);

  return (
    <section className={styles.hero} id="about" ref={root} data-gallery>
      <div className={styles.intro} data-intro>
        <div className={styles.title}>
          <h1>
            <span>{translate("Расписание")}</span>{" "}
            <em>{translate("в Telegram")}</em>
          </h1>
          <p>{translate("Пары, переносы и напоминания для студентов и преподавателей")}</p>
        </div>
        <div className={classNames(sectionStyles["public-container"], styles.controls)}>
          <a className={styles.scroll} href="#example">
            <span aria-hidden="true"><ArrowDown size={18} /></span>
            {translate("Как это работает")}
          </a>
          <a className={classNames(linkStyles["public-primary-button"], styles.start)} href={botURL} target="_blank" rel="noreferrer">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
              <path d="M2 10.8 20.6 3c1.3-.5 2 .12 1.7 1.7l-3.1 15.1c-.2 1.2-1 1.5-2.1.8l-5.8-4.3c-.8-.6-.9-1.1-.1-1.9l6.6-6.3c.4-.4.1-.7-.35-.4L8 13.6c-.7.4-1.2.5-2 .2l-4-1.3c-1.2-.4-1.2-1.2 0-1.7Z" />
            </svg>
            {translate("Открыть бота")}
          </a>
          <div className={styles.pager}>
            <span aria-live="polite" aria-atomic="true">
              <b key={index}>{String(lessons.indexOf(active) + 1).padStart(2, "0")}</b>
              <i />{String(lessons.length).padStart(2, "0")}
              <span className={styles.hidden}>{active.subject}</span>
            </span>
            <button type="button" onClick={() => move(-1)} aria-label={translate("Предыдущее занятие")}><ArrowLeft size={19} /></button>
            <button type="button" onClick={() => move(1)} aria-label={translate("Следующее занятие")}><ArrowRight size={19} /></button>
          </div>
        </div>
      </div>
      <LessonGallery index={index} move={move} onPreview={(dayIndex) => {
        setTeaching(false);
        setDay(dayIndex);
      }} />
      <div id="example" className={classNames(sectionStyles["public-container"], styles.example)}>
        <div className={styles.copy} data-reveal>
          <span className={sectionStyles["public-kicker"]}>{translate("Пример расписания")}</span>
          <MotionHeading first={translate("Один день.")} second={translate("Две роли.")} effect="split" />
          <p>{translate("Студент видит свою группу, преподаватель — все свои пары. Переключите роль или нажмите на занятие, чтобы изменить его для себя.")}</p>
          <a href="#how-it-works" className={linkStyles["public-text-link"]}>{translate("Настроить бота")}<ArrowDown size={17} /></a>
        </div>
        <SchedulePreview teaching={teaching} setTeaching={setTeaching} day={day} setDay={setDay} />
      </div>
    </section>
  );
}
