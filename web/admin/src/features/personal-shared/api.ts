import { translate, formatLocale, language } from "../../i18n";
export interface Target {
  share_url?: string;
  id: string;
  role: "student" | "teacher";
  name: string;
  university_name: string;
  timezone: string;
  primary: boolean;
}
export interface Profile {
  id: string;
  name: string;
  is_admin: boolean;
  ai_enabled?: boolean;
  csrf_token: string;
  targets: Target[];
}
export interface Lesson {
  ID: string;
  personal_key?: string;
  Subject: string;
  Teacher: string;
  Room: string;
  Type: string;
  TimeStart: string;
  TimeEnd: string;
  Subgroup: number;
}
export interface Patch {
  subject?: string;
  teacher?: string;
  room?: string;
  type?: string;
  time_start?: string;
  time_end?: string;
}
export interface Change {
  id: string;
  version: number;
  lesson_id: string;
  scope: "day" | "semester" | "selected";
  needs_review?: boolean;
  occurrences?: { lesson_id: string; date: string }[];
  valid_from: string;
  valid_to: string;
  patch: Patch;
  cancelled: boolean;
}
export interface PersonalLesson {
  lesson: Lesson;
  original: Lesson;
  cancelled: boolean;
  changes: Change[];
  semester_end: string;
  can_repeat: boolean;
  repeats?: { lesson_id: string; date: string }[];
  pattern?: string;
  group_name: string;
}
export interface Review {
  items: {
    id: string;
    version: number;
    subject: string;
    kept: number;
    dropped: number;
  }[];
  kept: number;
  dropped: number;
}
export interface Schedule {
  freshness?: { State: string; LastSuccess: string | null } | null;
  publication: string;
  patterns?: {
    group_id: string;
    semester_id: string;
    group_name: string;
    kind: string;
    from?: string;
    to?: string;
    weeks: number;
    period: number;
    exceptions?: number;
  }[];
  review?: Review;
  target: Target;
  days: { date: string; lessons: PersonalLesson[] }[];
  changes: Change[];
}
export class PersonalError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
  }
}
let csrf = "";
export async function request<T>(
  path: string,
  method = "GET",
  body?: unknown,
): Promise<T> {
  const response = await fetch(`/api/personal/${path}`, {
    method,
    credentials: "same-origin",
    signal: AbortSignal.timeout(25000),
    headers: {
      "Content-Type": "application/json",
      "Accept-Language": language,
      ...(method === "GET" ? {} : { "X-CSRF-Token": csrf }),
    },
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  });
  if (!response.ok) {
    const result = await response.json().catch(() => null);
    throw new PersonalError(
      translate(typeof result?.error === "string" && result.error ? result.error : "Не удалось выполнить запрос"),
      response.status,
    );
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}
export async function login(expectedUser?: string): Promise<Profile> {
  let profile: Profile;
  try {
    profile = await request<Profile>("me");
  } catch (error) {
    if (!(error instanceof PersonalError) || error.status !== 401) throw error;
    const initData = window.Telegram?.WebApp?.initData;
    if (!initData)
      throw new Error(
        translate("Откройте приложение кнопкой «Расписание» в Telegram-боте."),
        { cause: error },
      );
    profile = await request<Profile>("auth/telegram", "POST", {
      init_data: initData,
    });
  }
  if (expectedUser && profile.id !== expectedUser) {
    csrf = "";
    window.dispatchEvent(new Event("scheduler:account-changed"));
    throw new PersonalError(translate("Аккаунт изменился. Откройте миниапп заново. Запрос не отправлен."), 401);
  }
  csrf = profile.csrf_token;
  return profile;
}
export function dateLabel(date: string): string {
  return new Date(`${date.slice(0, 10)}T12:00:00`).toLocaleDateString(formatLocale, {
    day: "numeric",
    month: "long",
  });
}
export function shiftDate(date: string, days: number): string {
  const value = new Date(`${date}T12:00:00Z`);
  value.setUTCDate(value.getUTCDate() + days);
  return value.toISOString().slice(0, 10);
}
export function today(timezone: string): string {
  return new Intl.DateTimeFormat("sv-SE", { timeZone: timezone }).format(
    new Date(),
  );
}
export const lessonTypes: Record<string, string> = {
  lecture: translate("Лекция"),
  practice: translate("Практика"),
  lab: translate("Лабораторная"),
  seminar: translate("Семинар"),
  exam: translate("Экзамен"),
  credit: translate("Зачёт"),
  consultation: translate("Консультация"),
  other: translate("Занятие"),
};
