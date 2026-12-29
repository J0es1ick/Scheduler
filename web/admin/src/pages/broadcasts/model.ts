import type { JSONContent } from "@tiptap/react";
import { type Broadcast } from "../../shared/api/broadcasts";

export const labels: Record<string, string> = {
  draft: "Черновик",
  sending: "Отправляется",
  completed: "Завершена",
  cancelled: "Остановлена",
  delivered: "Доставлено",
  pending: "Ожидает",
  partial: "Частично доставлено",
  failed: "Ошибка",
  skipped: "Пропущено",
  ready: "Готов к отправке",
  blocked: "Заблокирован",
  no_consent: "Нет согласия",
  unknown: "Не найден",
};
export const audienceLabels: Record<Broadcast["audience_mode"], string> = {
  all: "Все подписавшиеся",
  selected: "По выбранным никам",
  all_users: "Все пользователи · важное объявление",
};
export const errorText = (error: unknown) =>
  error instanceof Error ? error.message : "Не удалось выполнить действие";

export function extractText(doc: JSONContent): string {
  return (
    doc.text ??
    doc.content?.map(extractText).join(doc.type === "paragraph" ? "" : " ") ??
    ""
  );
}
