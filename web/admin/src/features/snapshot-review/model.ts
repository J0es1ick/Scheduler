import { translate, formatLocale } from "../../i18n";
import type { SnapshotGroupStatus, SnapshotLesson } from "../../shared/model";

export const snapshotDays = [
  translate("Понедельник"),
  translate("Вторник"),
  translate("Среда"),
  translate("Четверг"),
  translate("Пятница"),
  translate("Суббота"),
  translate("Воскресенье"),
];

export const snapshotGroupStatusLabels: Record<SnapshotGroupStatus, string> = {
  added: translate("Новая группа"),
  removed: translate("Исчезла"),
  changed: translate("Изменена"),
  unchanged: translate("Без изменений"),
};

export const snapshotWeekLabels: Record<SnapshotLesson["week_type"], string> = {
  every: translate("Каждую неделю"),
  odd: translate("Нечётная неделя"),
  even: translate("Чётная неделя"),
  date: translate("Точная дата"),
};

export const snapshotLessonTypeLabels: Record<string, string> = {
  lecture: translate("Лекция"),
  practice: translate("Практика"),
  lab: translate("Лабораторная"),
  seminar: translate("Семинар"),
  exam: translate("Экзамен"),
  credit: translate("Зачёт"),
  consultation: translate("Консультация"),
  other: translate("Другое"),
};

export function snapshotLessonDay(lesson: SnapshotLesson) {
  if (lesson.day_of_week) return lesson.day_of_week;
  if (!lesson.special_date) return 1;
  const day = new Date(`${lesson.special_date.slice(0, 10)}T12:00:00`).getDay();
  return day === 0 ? 7 : day;
}

export function formatSnapshotDate(value?: string | null) {
  if (!value || value.startsWith("0001-01-01")) return translate("не указана");
  return new Intl.DateTimeFormat(formatLocale, {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  }).format(new Date(value));
}
