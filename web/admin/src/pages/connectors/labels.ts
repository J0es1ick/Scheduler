import type { ConnectorStatus, IntegrationMode } from "../../shared/model";

export const statusLabels: Record<ConnectorStatus, string> = {
  draft: "Черновик",
  testing: "Тестирование",
  pending_review: "Ожидает проверки",
  active: "Активна",
  suspended: "Приостановлена",
  archived: "Архив",
};

export const modeLabels: Record<IntegrationMode, string> = {
  managed_parser: "Управляемый парсер",
  declarative_pull: "JSON по HTTPS",
  external_push: "Внешний сервер",
};
