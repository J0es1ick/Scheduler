import { translate } from "../../i18n";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import styles from "./LogsPage.module.css";
import { useViewState } from "../../shared/hooks/useViewState";
import type { AdminRole } from "../../shared/model";
import { ServiceLogs } from "./ServiceLogs";
import { ParserRuns } from "./ParserRuns";
import { LogDelivery } from "./LogDelivery";
import { LogTabs } from "./LogTabs";

export type LogTab = "logs" | "parsers" | "delivery";

export function LogsPage({ role }: { role: AdminRole }) {
  const canReadLogs = role === "owner" || role === "operator";
  const [selection, setSelection] = useViewState<LogTab>(
    "LogsPage:tab",
    canReadLogs ? "logs" : "parsers",
  );
  const tab = selection === "logs" && !canReadLogs ? "parsers" : selection;
  const options = [
    ...(canReadLogs ? [{ value: "logs", label: translate("Логи") }] : []),
    { value: "parsers", label: translate("Запуски парсеров") },
    { value: "delivery", label: translate("Доставка") },
  ];
  return (
    <div className={classNames(layoutStyles["page-stack"], styles["logs-page"])}>
      <LogTabs
        id="diagnostic"
        label={translate("Разделы диагностики")}
        options={options}
        value={tab}
        onChange={(value) => setSelection(value as LogTab)}
      />
      <div
        role="tabpanel"
        id={`diagnostic-panel-${tab}`}
        aria-labelledby={`diagnostic-tab-${tab}`}
        className={styles["log-tab-panel"]}
      >
        {tab === "logs" ? (
          <ServiceLogs />
        ) : tab === "parsers" ? (
          <ParserRuns />
        ) : (
          <LogDelivery />
        )}
      </div>
    </div>
  );
}
