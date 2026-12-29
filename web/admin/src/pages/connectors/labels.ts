import { translate } from "../../i18n";
import type { ConnectorStatus, IntegrationMode } from "../../shared/model";

export const statusLabels: Record<ConnectorStatus, string> = {
  draft: translate("Черновик"),
  testing: translate("Тестирование"),
  pending_review: translate("Ожидает проверки"),
  active: translate("Активна"),
  suspended: translate("Приостановлена"),
  archived: translate("Архив"),
};

export const modeLabels: Record<IntegrationMode, string> = {
  managed_parser: translate("Управляемый парсер"),
  declarative_pull: translate("JSON по HTTPS"),
  external_push: translate("Внешний сервер"),
};
