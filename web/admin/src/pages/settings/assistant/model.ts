import { translate } from "../../../i18n";
type Rights = { examples: boolean; stats: boolean; dictionary: boolean };
export type Settings = {
  enabled: boolean;
  version: number;
  telegram_enabled: boolean;
  max_enabled: boolean;
  mini_enabled: boolean;
  telegram_available: boolean;
  max_available: boolean;
  threshold: number;
  interval_days: number;
  auto_training: boolean;
};
type Run = {
  id: string;
  status: string;
  reason: string;
  created_at: string;
  version?: string;
  invalidated: boolean;
  published_at?: string;
  active: boolean;
  metrics: Record<string, unknown>;
};
export type Overview = {
  loaded_version?: string;
  rights: Rights;
  configured: boolean;
  settings?: Settings[];
  runs?: Run[];
  admins?: (Rights & { name: string; id: string })[];
  examples?: { id: string; phrase: string; reason: string; labels?: { label: string } }[];
  dictionary?: { alias: string; value: string; kind: string; university_id?: string }[];
  universities?: { id: string; name: string }[];
};
export const roles = { examples: translate("Проверка примеров"), dictionary: translate("Словари"), stats: translate("Статистика") };
export const labels = {
  "schedule.day": translate("Расписание"),
  "schedule.first": translate("Начало"),
  "schedule.last": translate("Окончание"),
  "schedule.span": translate("Длительность"),
  "schedule.count": translate("Количество"),
  "schedule.gaps": translate("Окна"),
  "schedule.lunch": translate("Обед"),
  "next_lesson.current": translate("Текущая пара"),
  "next_lesson.next": translate("Следующая пара"),
  unknown: translate("Вне темы"),
};
export type Act = (action: string, params?: object) => Promise<void>;
