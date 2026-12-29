import { translate } from "../../i18n";
import { formatDateTime, formatDuration, number } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import logsPageStyles from "./LogsPage.module.css";
import styles from "./ParserRuns.module.css";
import tableStyles from "../../ui/table/Table.module.css";
import { useViewState } from "../../shared/hooks/useViewState";
import {
  AlertTriangle,
  CheckCircle2,
  Filter,
  LoaderCircle,
} from "lucide-react";
import { api } from "../../shared/api";
import { EmptyBlock, ErrorBlock, LoadingBlock, SectionTitle, StatusPill } from "../../ui";
import { useRemote } from "../../shared/hooks";

export function ParserRuns() {
  const [source, setSource] = useViewState("LogsPage:source", "");
  const [status, setStatus] = useViewState("LogsPage:status", "");
  const sources = useRemote(() => api.sources(), []);
  const logs = useRemote(() => api.logs(source, status), [source, status]);

  const items = logs.data ?? [];
  const successful = items.filter((item) => item.status === "success").length;
  const failed = items.filter((item) => item.status === "failed").length;
  const averageDuration = items.length
    ? items.reduce((sum, item) => sum + item.duration_ms, 0) / items.length
    : 0;

  return (
    <div className={classNames(layoutStyles["page-stack"], logsPageStyles["logs-page"])}>
      <section className={styles["log-summary"]}>
        <article>
          <CheckCircle2 size={21} />
          <div>
            <strong>{successful}</strong>
            <span>{translate("успешных")}</span>
          </div>
        </article>
        <article>
          <AlertTriangle size={21} />
          <div>
            <strong>{failed}</strong>
            <span>{translate("с ошибкой")}</span>
          </div>
        </article>
        <article>
          <LoaderCircle size={21} />
          <div>
            <strong>{formatDuration(averageDuration)}</strong>
            <span>{translate("среднее время")}</span>
          </div>
        </article>
      </section>

      <section className={classNames(layoutStyles["card-surface"], tableStyles["table-card"])}>
        <SectionTitle
          title={translate("Запуски парсеров")}
          action={
            <div className={styles["filter-row"]}>
              <Filter size={16} />
              <select
                aria-label={translate("Источник запусков")}
                value={source}
                onChange={(event) => setSource(event.target.value)}
              >
                <option value="">{translate("Все источники")}</option>
                {(sources.data ?? []).map((item) => (
                  <option value={item.id} key={item.id}>
                    {item.university_name}
                  </option>
                ))}
              </select>
              <select
                aria-label={translate("Статус запуска")}
                value={status}
                onChange={(event) => setStatus(event.target.value)}
              >
                <option value="">{translate("Все статусы")}</option>
                <option value="success">{translate("Успешно")}</option>
                <option value="failed">{translate("Ошибка")}</option>
                <option value="running">{translate("Выполняется")}</option>
                <option value="quarantined">{translate("Карантин")}</option>
              </select>
            </div>
          }
        />
        {logs.loading && !logs.data ? (
          <LoadingBlock rows={5} />
        ) : logs.error ? (
          <ErrorBlock message={logs.error} retry={logs.reload} />
        ) : items.length === 0 ? (
          <EmptyBlock
            title={translate("Ничего не найдено")}
            text={translate("Измените фильтры или запустите парсер.")}
          />
        ) : (
          <div className={classNames(tableStyles["responsive-table"], styles["logs-table"])}>
            <div className={tableStyles["table-head"]}>
              <span>{translate("Источник")}</span>
              <span>{translate("Начало")}</span>
              <span>{translate("Длительность")}</span>
              <span>{translate("Записи")}</span>
              <span>{translate("Результат")}</span>
            </div>
            {items.map((log) => (
              <article className={tableStyles["table-row"]} key={log.id}>
                <div data-label={translate("Источник")}>
                  <i className={classNames(styles["log-dot"], styles[`log-${log.status}`])} />
                  <div>
                    <strong>{log.university_name}</strong>
                    <span>{log.data_source_id}</span>
                  </div>
                </div>
                <div data-label={translate("Начало")}>
                  <strong>{formatDateTime(log.started_at)}</strong>
                  <span>{log.finished_at ? translate("завершён") : translate("в процессе")}</span>
                </div>
                <div data-label={translate("Длительность")}>
                  <strong>{formatDuration(log.duration_ms)}</strong>
                </div>
                <div data-label={translate("Записи")}>
                  <strong>{number.format(log.records_fetched)}</strong>
                </div>
                <div data-label={translate("Результат")}>
                  <StatusPill
                    health={
                      log.status === "success"
                        ? "success"
                        : log.status === "failed"
                          ? "failed"
                          : log.status === "quarantined"
                            ? "quarantined"
                            : "running"
                    }
                  />
                  {log.error_message && (
                    <span className={styles["row-error"]} title={log.error_message}>
                      {log.error_message}
                    </span>
                  )}
                </div>
              </article>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
