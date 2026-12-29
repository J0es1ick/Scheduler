import { translate } from "../../i18n";
import type { JSONContent } from "@tiptap/react";
import { type Broadcast } from "../../shared/api/broadcasts";

export const labels: Record<string, string> = {
  draft: translate("Черновик"),
  sending: translate("Отправляется"),
  completed: translate("Завершена"),
  cancelled: translate("Остановлена"),
  delivered: translate("Доставлено"),
  pending: translate("Ожидает"),
  partial: translate("Частично доставлено"),
  failed: translate("Ошибка"),
  skipped: translate("Пропущено"),
  ready: translate("Готов к отправке"),
  blocked: translate("Заблокирован"),
  no_consent: translate("Нет согласия"),
  unknown: translate("Не найден"),
};
export const audienceLabels: Record<Broadcast["audience_mode"], string> = {
  all: translate("Все подписавшиеся"),
  selected: translate("По выбранным никам"),
  all_users: translate("Все пользователи · важное объявление"),
};
export const errorText = (error: unknown) =>
  error instanceof Error ? error.message : translate("Не удалось выполнить действие");

export function extractText(doc: JSONContent): string {
  return (
    doc.text ??
    doc.content?.map(extractText).join(doc.type === "paragraph" ? "" : " ") ??
    ""
  );
}
