import type { SculptureKind } from "../../../sculptures/art";
import { days, slots, student } from "../samples";

function poster(theme: SculptureKind, dayIndex: number, period: number) {
  const [subject, room, teacher] = student[dayIndex + period];
  const [from, to, type] = slots[period];
  return { theme, dayIndex, day: days[dayIndex], subject, room, teacher, type, time: from + " – " + to };
}

export const lessons = [
  poster("algebra", 0, 0),
  poster("code", 0, 2),
  poster("chemistry", 4, 1),
  poster("design", 4, 2),
  poster("physics", 3, 0),
];

export function lessonAt(index: number) {
  return lessons[((index % lessons.length) + lessons.length) % lessons.length];
}
