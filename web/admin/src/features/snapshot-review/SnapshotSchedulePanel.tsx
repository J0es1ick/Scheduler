import { translate } from "../../i18n";
import { classNames } from "../../../../shared/classNames";
import styles from "./SnapshotSchedulePanel.module.css";
import stateStyles from "../../ui/state/State.module.css";
import { CalendarRange, Clock3, MapPin, UserRound } from "lucide-react";
import type { SnapshotLesson } from "../../shared/model";
import { buildScheduleWeekSections } from "../schedule-shared/weekSections";
import {
  formatSnapshotDate,
  snapshotDays,
  snapshotLessonDay,
  snapshotLessonTypeLabels,
  snapshotWeekLabels,
} from "./model";

export function SnapshotSchedulePanel({
  title,
  subtitle,
  lessons,
  emptyText,
  tone,
  splitAlternatingWeeks,
}: {
  title: string;
  subtitle: string;
  lessons: SnapshotLesson[];
  emptyText: string;
  tone: "current" | "candidate";
  splitAlternatingWeeks: boolean;
}) {
  const weekSections = buildScheduleWeekSections(
    lessons,
    "all",
    splitAlternatingWeeks,
  );

  return (
    <section className={classNames(styles["snapshot-schedule-panel"], stateStyles[`is-${tone}`])}>
      <header>
        <div>
          <span>
            {tone === "current" ? translate("До публикации") : translate("После публикации")}
          </span>
          <h4>{title}</h4>
        </div>
        <strong>{lessons.length}</strong>
      </header>
      <p className={styles["snapshot-schedule-subtitle"]}>{subtitle}</p>
      {lessons.length ? (
        <div className={styles["snapshot-week-sections"]}>
          {weekSections.map((section) => (
            <section
              className={classNames(styles["snapshot-week-section"], stateStyles[`is-${section.key}`])}
              key={section.key}
            >
              {section.title && (
                <header className={styles["snapshot-week-heading"]}>
                  <div>
                    <span>{translate("Учебная неделя")}</span>
                    <h5>{section.title}</h5>
                  </div>
                  <p>{section.note}</p>
                  <strong>{section.lessons.length}</strong>
                </header>
              )}
              <SnapshotDays lessons={section.lessons} />
            </section>
          ))}
        </div>
      ) : (
        <div className={styles["snapshot-schedule-empty"]}>
          <CalendarRange size={22} />
          <strong>{translate("Занятий нет")}</strong>
          <p>{emptyText}</p>
        </div>
      )}
    </section>
  );
}

function SnapshotDays({ lessons }: { lessons: SnapshotLesson[] }) {
  if (!lessons.length) {
    return (
      <div className={styles["snapshot-week-empty"]}>{translate("В этой части недели занятий нет")}</div>
    );
  }

  return (
    <div className={styles["snapshot-schedule-days"]}>
      {snapshotDays.map((day, index) => {
        const dayLessons = lessons.filter(
          (lesson) => snapshotLessonDay(lesson) === index + 1,
        );
        if (!dayLessons.length) return null;
        return (
          <section className={styles["snapshot-schedule-day"]} key={day}>
            <header>
              <span>{String(index + 1).padStart(2, "0")}</span>
              <h5>{day}</h5>
              <em>{dayLessons.length}</em>
            </header>
            <div>
              {dayLessons.map((lesson, lessonIndex) => (
                <SnapshotLessonCard
                  key={`${lesson.id}-${lessonIndex}`}
                  lesson={lesson}
                />
              ))}
            </div>
          </section>
        );
      })}
    </div>
  );
}

function SnapshotLessonCard({ lesson }: { lesson: SnapshotLesson }) {
  const validity =
    lesson.valid_from || lesson.valid_to
      ? `${formatSnapshotDate(lesson.valid_from)} — ${formatSnapshotDate(lesson.valid_to)}`
      : translate("Период действия не указан");

  return (
    <article className={classNames(styles["snapshot-lesson-card"], stateStyles[`is-${lesson.diff}`])}>
      <div className={styles["snapshot-lesson-topline"]}>
        <span>
          <Clock3 size={13} /> {lesson.time_start}–{lesson.time_end}
        </span>
        {lesson.diff !== "unchanged" && (
          <em>{lesson.diff === "added" ? translate("добавлено") : translate("удалено")}</em>
        )}
      </div>
      <small>{snapshotLessonTypeLabels[lesson.type] ?? lesson.type}</small>
      <h6>{lesson.subject || translate("Предмет не указан")}</h6>
      <div className={styles["snapshot-lesson-details"]}>
        <span>
          <UserRound size={13} /> {lesson.teacher || translate("Преподаватель не указан")}
        </span>
        <span>
          <MapPin size={13} /> {lesson.room || translate("Аудитория не указана")}
        </span>
      </div>
      <footer>
        <span>{snapshotWeekLabels[lesson.week_type]}</span>
        {lesson.subgroup > 0 && <span>{lesson.subgroup}{" " + translate("подгр.")}</span>}
        <span>{validity}</span>
      </footer>
    </article>
  );
}
