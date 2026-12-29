import { translate } from "../../../i18n";
import { useState, useEffect, useRef } from "react";
import { BrainCircuit, Power, RefreshCw } from "lucide-react";
import { APIError, request } from "../../../shared/api/client";
import { demo, getBots } from "../messengers";
import { Controls } from "./Controls";
import { Management } from "./Management";
import { Versions } from "./Versions";
import type { Overview } from "./model";
import styles from "./Assistant.module.css";

const panels = {
  controls: translate("Управление"),
  versions: translate("Версии"),
  examples: translate("Примеры"),
  dictionary: translate("Словари"),
  admins: translate("Доступ"),
};
type Panel = keyof typeof panels;
async function load(signal?: AbortSignal) {
  const overview = await request<Overview>("/api/ai/overview", { signal });
  const settings = overview.settings?.[0];
  if (demo && settings) {
    const { items } = await getBots();
    for (const bot of items) settings[`${bot.channel}_available`] = bot.enabled;
  }
  return overview;
}
const messages: Record<string, string> = {
  settings: translate("Параметры обучения сохранены"),
  train: translate("Обучение добавлено в очередь"),
  refresh: translate("Данные обновлены"),
  publish: translate("Версия выбрана для публикации"),
  rollback: translate("Предыдущая версия выбрана для публикации"),
  permissions: translate("Права сохранены"),
  alias: translate("Сокращение сохранено"),
  remove_alias: translate("Сокращение удалено"),
  approve: translate("Пример одобрен"),
  reject: translate("Пример исключён"),
};

export function Assistant({ owner }: { owner: boolean }) {
  const [data, setData] = useState<Overview>();
  const [panel, select] = useState<Panel>("controls");
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [comparison, compare] = useState("");
  const inflight = useRef(false);
  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal)
      .then(setData)
      .catch(() => {
        if (!controller.signal.aborted) setError(translate("Не удалось загрузить настройки Scheduler AI."));
      });
    return () => controller.abort();
  }, []);
  const config = data?.settings?.[0];
  const pending = data?.runs?.some((r) => r.status === "queued" || r.status === "running");
  const selected = data?.runs?.find((r) => r.active);
  const switching = data?.configured && selected?.version && selected.version !== data.loaded_version;
  useEffect(() => {
    if ((!pending && !switching) || busy) return;
    const controller = new AbortController();
    const timer = window.setInterval(() => {
      if (!document.hidden && !inflight.current)
        void load(controller.signal)
          .then((result) => {
            if (!controller.signal.aborted && !inflight.current) setData(result);
          })
          .catch(() => {});
    }, 15000);
    return () => {
      window.clearInterval(timer);
      controller.abort();
    };
  }, [pending, switching, busy]);

  async function act(action: string, params: object = {}) {
    if (inflight.current) return;
    inflight.current = true;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      if (action !== "refresh") {
        const response = await request<unknown>("/api/ai/manage", {
          method: "POST",
          body: JSON.stringify({ action, ...params }),
        });
        if (action === "compare") {
          compare(JSON.stringify(response, null, 2));
          return;
        }
      }
      setData(await load());
      if (action === "toggle" && "surface" in params && params.surface === "auto_training") {
        setNotice(
          "enabled" in params && params.enabled ? translate("Автообучение включено") : translate("Автообучение приостановлено"),
        );
      } else {
        setNotice(messages[action] ?? translate("Изменения применены"));
      }
    } catch (e) {
      setError(
        e instanceof APIError && e.status === 409
          ? translate("Данные изменились или действие недоступно. Проверьте текущее состояние.")
          : e instanceof Error
            ? e.message
            : translate("Не удалось сохранить"),
      );
      if (action !== "refresh") {
        try {
          setData(await load());
        } catch {
          setData(undefined);
        }
      }
    } finally {
      inflight.current = false;
      setBusy(false);
    }
  }
  const visible = (Object.keys(panels) as Panel[]).filter((key) =>
    key === "controls"
      ? config
      : key === "versions"
        ? data?.runs
        : key === "admins"
          ? owner && data?.admins
          : data?.[key],
  );
  const active = visible.includes(panel) ? panel : visible[0];
  const version = data?.loaded_version;
  return (
    <div className={styles.main}>
      <section className={styles.hero}>
        <div className={styles.row}>
          <div className={styles.heading}>
            <span className={styles.brain}>
              <BrainCircuit size={27} />
            </span>
            <div>
              <h2>Scheduler AI</h2>
              {config && (
                <span className={styles.status} data-on={config.enabled}>
                  {config.enabled ? translate("Включён") : translate("Выключен")}
                </span>
              )}
            </div>
          </div>
          <div className={styles.actions}>
            <button
              type="button"
              className={styles.refresh}
              title={translate("Обновить данные")}
              aria-label={translate("Обновить данные")}
              disabled={busy || (!data && !error)}
              onClick={() => void act("refresh")}
            >
              <RefreshCw size={17} />
            </button>
            {owner && config && (
              <button
                className={styles.power}
                data-enabled={config.enabled}
                disabled={busy}
                onClick={() =>
                  void act("toggle", { surface: "all", enabled: !config.enabled, version: config.version })
                }
              >
                <Power size={17} />
                {config.enabled ? translate("Выключить AI") : translate("Включить AI")}
              </button>
            )}
          </div>
        </div>
        {config && (
          <div className={styles.info}>
            <p>
              {config.enabled
                ? translate("Помощник включён для выбранных каналов.")
                : translate("Помощник на паузе во всех каналах. Выбранные настройки сохранены.")}{" "}{translate("Команды и уведомления бота работают независимо.")}</p>
            <div className={styles.service} data-ready={!!version}>
              <span>
                {version
                  ? translate("Модель на связи")
                  : data?.configured
                    ? translate("Нет связи с моделью")
                    : translate("Модель не подключена")}
              </span>
              {version && <code title={version}>{version.slice(0, 10)}</code>}
            </div>
          </div>
        )}
        {config && !version && (
          <p className={styles.warning}>
            {data?.configured
              ? translate("Проверьте сервис модели и обновите данные.")
              : translate("Подключите сервис модели к боту и админке на сервере.")}{" "}{translate("Пока доступны только встроенные сценарии.")}</p>
        )}
        {switching && version && (
          <p>{translate("Ожидаем загрузку версии") + " "}{selected?.version?.slice(0, 10)}{translate(". Сейчас отвечает") + " "}{version.slice(0, 10)}.
          </p>
        )}
        {demo && <small>{translate("Демо · Тестовые данные. Изменения не влияют на рабочие боты.")}</small>}
        {!data && !error && <p role="status">{translate("Загружаем настройки…")}</p>}
        {data && visible.length === 0 && (
          <p>{translate("Для управления помощником нужно индивидуальное разрешение владельца.")}</p>
        )}
      </section>
      {visible.length > 1 && (
        <nav aria-label={translate("Настройки Scheduler AI")} className={styles.tabs}>
          {visible.map((key) => (
            <button
              key={key}
              aria-pressed={key === active}
              onClick={() => {
                select(key);
                setNotice("");
                setError("");
              }}
            >
              {panels[key]}
            </button>
          ))}
        </nav>
      )}
      {error && (
        <p role="alert" className={styles.warning}>
          {error}
        </p>
      )}
      {notice && (
        <p role="status" className={styles.notice}>
          {notice}
        </p>
      )}
      {data && (
        <div className={styles.body} key={active}>
          {active === "controls" && config && (
            <Controls
              config={config}
              busy={busy}
              owner={owner}
              act={act}
              pending={!!pending}
              connected={!!version}
            />
          )}
          {active === "versions" && (
            <Versions
              data={data}
              busy={busy}
              owner={owner}
              act={act}
              comparison={comparison}
              clear={() => compare("")}
            />
          )}
          {active && <Management data={data} panel={active} busy={busy} act={act} />}
        </div>
      )}
    </div>
  );
}
