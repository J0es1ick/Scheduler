import { translate } from "../../i18n";
import { formatDateTime } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import tableStyles from "../../ui/table/Table.module.css";
import styles from "./ServiceLogs.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import parserRunsStyles from "./ParserRuns.module.css";
import stateStyles from "../../ui/state/State.module.css";
import themeSwitchStyles from "../../ui/theme-switch/ThemeSwitch.module.css";
import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronDown, List, RefreshCw, Search, SlidersHorizontal, Terminal } from "lucide-react";
import { api } from "../../shared/api";
import { EmptyBlock, ErrorBlock, LoadingBlock, SectionTitle } from "../../ui";
import { useRemote } from "../../shared/hooks";
import { useViewState } from "../../shared/hooks/useViewState";
import type { ServiceLogPage } from "../../shared/model";
import { LogTabs } from "./LogTabs";
import { LogConsole } from "./LogConsole";

const labels: Record<string, string> = {
  bot: translate("Telegram-бот"),
  admin: translate("Административный API"),
  site: translate("Публичный сайт"),
  "parser-worker": translate("Парсеры"),
  "privacy-worker": translate("Удаление данных"),
  backup: translate("Резервные копии"),
  postgres: "PostgreSQL",
  migrator: translate("Миграции"),
  "postgres-bootstrap": translate("Настройка PostgreSQL"),
  "log-reader": translate("Просмотр журналов"),
  notification: translate("Доставка сообщений"),
  reminder: translate("Напоминания"),
  connector: translate("Интеграции"),
  parser: translate("Парсинг"),
  privacy: translate("Удаление данных"),
};

function timeRange(minutes: string) {
  const until = new Date();
  return {
    since: new Date(until.getTime() - Number(minutes) * 60_000).toISOString(),
    until: until.toISOString(),
  };
}

export function ServiceLogs() {
  const [view, setView] = useViewState<"list" | "console">("ServiceLogs:view", "list");
  const [filters, setFilters] = useViewState("ServiceLogs:filters", {
    component: "",
    module: "",
    source: "",
    level: "",
    q: "",
    period: "60",
  });
  const [showFilters, setShowFilters] = useViewState("ServiceLogs:showFilters", true);
  const [search, setSearch] = useState(filters.q);
  const [range, setRange] = useState(() => timeRange(filters.period));
  const [cursors, setCursors] = useState<string[]>([""]);
  const [automatic, setAutomatic] = useState(false);
  const [page, setPage] = useState<ServiceLogPage | null>(null);
  const [catalog, setCatalog] = useState<Pick<ServiceLogPage, "components" | "modules">>({
    components: [],
    modules: [],
  });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const sequence = useRef(0);
  const sources = useRemote(() => api.sources(), []);
  const cursor = cursors[cursors.length - 1];
  const load = useCallback(async () => {
    const current = ++sequence.current;
    setLoading(true);
    setError("");
    try {
      const result = await api.serviceLogs({
        component: filters.component,
        module: filters.module,
        source: filters.source,
        level: filters.level,
        q: filters.q,
        ...range,
        cursor,
      });
      if (sequence.current === current) {
        setPage(result);
        setCatalog({ components: result.components, modules: result.modules });
      }
    } catch (caught) {
      if (sequence.current === current)
        setError(caught instanceof Error ? caught.message : translate("Не удалось загрузить журнал"));
    } finally {
      if (sequence.current === current) setLoading(false);
    }
  }, [filters.component, filters.module, filters.source, filters.level, filters.q, range, cursor]);

  useEffect(() => {
    const activeSequence = sequence;
    void load();
    return () => {
      activeSequence.current++;
    };
  }, [load]);

  const refresh = useCallback(() => {
    setCursors([""]);
    setRange(timeRange(filters.period));
  }, [filters.period]);

  useEffect(() => {
    if (!automatic) return;
    const timer = window.setInterval(() => {
      if (!document.hidden && !loading) refresh();
    }, 10_000);
    return () => window.clearInterval(timer);
  }, [automatic, loading, refresh]);

  function change(key: keyof typeof filters, value: string) {
    sequence.current++;
    setPage(null);
    setFilters({ ...filters, [key]: value });
    setCursors([""]);
    setRange(timeRange(key === "period" ? value : filters.period));
  }

  function selectStream(component: string) {
    sequence.current++;
    setPage(null);
    setFilters({ ...filters, component, module: "", source: "" });
    setCursors([""]);
    setRange(timeRange(filters.period));
  }

  const streams = [
    ...new Set([
      "bot",
      "admin",
      "postgres",
      ...catalog.components.map((item) => item.name),
      ...(filters.component ? [filters.component] : []),
    ]),
  ].map((component) => ({
    value: component,
    label: labels[component] ?? component,
  }));
  const stream = filters.component || "all";

  return (
    <section
      className={classNames(
        layoutStyles["card-surface"],
        tableStyles["table-card"],
        styles["service-logs"],
      )}
      aria-label={translate("Журналы компонентов")}
    >
      <div className={styles.logHeading}>
        <SectionTitle
          title={translate("Журналы компонентов")}
          action={
            <button className={buttonStyles["text-button"]} disabled={loading} onClick={refresh}>
              <RefreshCw size={15} />{" " + translate("Обновить журнал")}</button>
          }
        />
        <button
          className={styles.toggleFilters}
          aria-expanded={showFilters}
          aria-controls="log-filters"
          onClick={() => setShowFilters(!showFilters)}
        >
          <SlidersHorizontal size={15} />{" " + translate("Фильтры")}<ChevronDown size={14} />
        </button>
        <div className={parserRunsStyles["log-view-control"]} role="group" aria-label={translate("Вид журнала")}>
          <span className={view === "list" ? stateStyles["is-active"] : undefined}>{translate("Список")}</span>
          <button
            type="button"
            className={themeSwitchStyles["theme-switch"]}
            role="switch"
            aria-label={translate("Консольный вид логов")}
            aria-checked={view === "console"}
            onClick={() => {
              if (view === "list" && !filters.component) selectStream("bot");
              setView(view === "list" ? "console" : "list");
            }}
          >
            <span className={themeSwitchStyles["theme-switch-track"]} aria-hidden="true">
              <List size={14} />
              <Terminal size={14} />
              <span className={themeSwitchStyles["theme-switch-thumb"]} />
            </span>
          </button>
          <span className={view === "console" ? stateStyles["is-active"] : undefined}>{translate("Консоли")}</span>
        </div>
      </div>
      {view === "console" && (
        <LogTabs
          id="log-stream"
          label={translate("Потоки приложения")}
          options={[{ value: "all", label: translate("Все потоки") }, ...streams]}
          value={stream}
          onChange={(value) => selectStream(value === "all" ? "" : value)}
        />
      )}
      <form
        id="log-filters"
        hidden={!showFilters}
        className={styles["service-log-filters"]}
        onSubmit={(event) => {
          event.preventDefault();
          change("q", search);
        }}
      >
        {view === "list" && (
          <label>{translate("Компонент")}<select
              aria-label={translate("Компонент")}
              value={filters.component}
              onChange={(event) => change("component", event.target.value)}
            >
              <option value="">{translate("Все компоненты")}</option>
              {catalog.components.map((item) => (
                <option key={item.name} value={item.name}>
                  {labels[item.name] ?? item.name} · {item.state}
                </option>
              ))}
              {filters.component &&
                !catalog.components.some((item) => item.name === filters.component) && (
                  <option value={filters.component}>
                    {labels[filters.component] ?? filters.component}
                  </option>
                )}
            </select>
          </label>
        )}
        <label>{translate("Модуль")}<select
            aria-label={translate("Модуль")}
            value={filters.module}
            onChange={(event) => change("module", event.target.value)}
          >
            <option value="">{translate("Все модули")}</option>
            {[...new Set([...catalog.modules, ...(filters.module ? [filters.module] : [])])].map(
              (module) => (
                <option key={module} value={module}>
                  {labels[module] ?? module}
                </option>
              ),
            )}
          </select>
        </label>
        <label>{translate("Парсер / источник")}<select
            aria-label={translate("Парсер / источник")}
            value={filters.source}
            onChange={(event) => change("source", event.target.value)}
          >
            <option value="">{translate("Все источники")}</option>
            {(sources.data ?? []).map((source) => (
              <option key={source.id} value={source.id}>
                {source.university_name} · {source.adapter_type}
              </option>
            ))}
          </select>
        </label>
        <label>{translate("Уровень")}<select
            aria-label={translate("Уровень")}
            value={filters.level}
            onChange={(event) => change("level", event.target.value)}
          >
            <option value="">{translate("Все уровни")}</option>
            {[
              ["ERROR", translate("Ошибки")],
              ["WARN", translate("Предупреждения")],
              ["INFO", translate("Информация")],
              ["DEBUG", translate("Отладка")],
              ["UNKNOWN", translate("Без уровня")],
            ].map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </label>
        <label className={styles.period}>{translate("Период")}<select
            aria-label={translate("Период")}
            value={filters.period}
            onChange={(event) => change("period", event.target.value)}
          >
            {[
              ["15", translate("15 минут")],
              ["60", translate("Час")],
              ["360", translate("6 часов")],
              ["1440", translate("Сутки")],
              ["10080", translate("7 дней")],
            ].map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </label>
        <label className={styles["service-log-search"]}>{translate("Текст или request ID")}<input
            type="search"
            maxLength={300}
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            placeholder={translate("Например, timeout")}
          />
        </label>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
          type="submit"
        >
          <Search size={16} />{" " + translate("Найти")}</button>
      </form>
      {sources.error && <ErrorBlock message={sources.error} retry={sources.reload} />}
      <div className={styles["service-log-toolbar"]}>
        <label>
          <input
            type="checkbox"
            checked={automatic}
            onChange={(event) => {
              setAutomatic(event.target.checked);
              if (event.target.checked) refresh();
            }}
          />{" "}{translate("Обновлять каждые 10 секунд")}</label>
        <span>
          {page ? `${translate("Проверено:") + " "}${formatDateTime(page.checked_at)}` : ""}
          {loading && page ? (" " + translate("· обновление…")) : ""}
        </span>
      </div>
      <p className={styles["service-log-hint"]}>{translate("Часовой пояс:") + " "}{Intl.DateTimeFormat().resolvedOptions().timeZone}{translate(". Сбор начинается после подключения журналов. История хранится до 7 дней с ограничением объёма.")}</p>
      {error && <ErrorBlock message={error} retry={load} />}
      {error && page && <p role="status">{translate("Ниже показаны данные последней успешной загрузки.")}</p>}
      {page?.warnings.map((warning, index) => (
        <p className={styles["service-log-warning"]} role="status" key={`${index}:${warning}`}>
          {warning}
        </p>
      ))}
      {loading && !page ? (
        <LoadingBlock rows={4} />
      ) : (
        page && (
          <>
            {view === "console" ? (
              <div
                role="tabpanel"
                id={`log-stream-panel-${stream}`}
                aria-labelledby={`log-stream-tab-${stream}`}
              >
                <LogConsole
                  entries={page.entries}
                  label={labels[filters.component] ?? (filters.component || translate("Все потоки"))}
                />
              </div>
            ) : page.entries.length === 0 ? (
              <EmptyBlock
                title={translate("Записей не найдено")}
                text={
                  page.next_cursor
                    ? translate("В просмотренной части журнала совпадений нет. Перейдите к более ранним записям.")
                    : translate("Измените фильтры или период. Старые записи могли быть удалены при ротации.")
                }
              />
            ) : (
              <div className={styles["service-log-entries"]}>
                <div className={styles.columns} aria-hidden="true">
                  <span>{translate("Время")}</span>
                  <span>{translate("Уровень")}</span>
                  <span>{translate("Компонент / модуль")}</span>
                  <span>{translate("Сообщение")}</span>
                </div>
                {page.entries.map((entry) => (
                  <details
                    className={classNames(
                      styles["service-log-entry"],
                      styles[`service-log-${entry.level.toLowerCase()}`],
                    )}
                    key={entry.id}
                  >
                    <summary>
                      <span className={styles["service-log-meta"]}>
                        <time dateTime={entry.time}>{formatDateTime(entry.time)}</time>
                        <strong>{entry.level}</strong>
                        <span>
                          {labels[entry.component] ?? entry.component}
                          {entry.module !== entry.component
                            ? ` / ${labels[entry.module] ?? entry.module}`
                            : ""}
                        </span>
                      </span>
                      <span className={styles["service-log-message"]}>{entry.message}</span>
                      <ChevronDown size={16} aria-hidden="true" />
                    </summary>
                    {entry.source && (
                      <p>{translate("Источник:")}{" "}
                        {sources.data?.find((source) => source.id === entry.source)?.university_name ??
                          entry.source}
                      </p>
                    )}
                    <pre aria-label={translate("Поля записи")}>{JSON.stringify(entry.fields, null, 2)}</pre>
                  </details>
                ))}
              </div>
            )}
            <div className={styles["service-log-pagination"]}>
              <button
                className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                disabled={loading || cursors.length === 1}
                onClick={() => {
                  setAutomatic(false);
                  setPage(null);
                  setCursors(cursors.slice(0, -1));
                }}
              >{translate("Позже")}</button>
              <span>{translate("Страница") + " "}{cursors.length}{" " + translate("· Записей:") + " "}{page.entries.length}
              </span>
              <button
                className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                disabled={loading || !page.next_cursor}
                onClick={() => {
                  setAutomatic(false);
                  setPage(null);
                  setCursors([...cursors, page.next_cursor!]);
                }}
              >{translate("Раньше")}</button>
            </div>
          </>
        )
      )}
    </section>
  );
}
