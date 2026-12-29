import { translate } from "../../i18n";
import { useEffect, useState } from "react";
import { Check, ChevronRight, MessageCircle, Send, Unplug, University } from "lucide-react";
import { api } from "../../shared/api";
import type { UniversityOption } from "../../shared/model";
import {
  demo,
  getBots,
  registerWebhook,
  saveBot,
  type BotConfig,
  type BotList,
  type Channel,
} from "./messengers";
import styles from "./SettingsPage.module.css";

const names = { telegram: "Telegram", max: "MAX" };
function message(error: unknown) {
  return error instanceof Error ? error.message : translate("Не удалось выполнить запрос");
}
export function BotSettings() {
  const [list, setList] = useState<BotList>();
  const [drafts, setDrafts] = useState<BotConfig[]>([]);
  const [channel, select] = useState<Channel>("telegram");
  const [universities, setUniversities] = useState<UniversityOption[]>([]);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [retry, refetch] = useState(0);
  useEffect(() => {
    let current = true;
    Promise.all([getBots(), api.universities()])
      .then(([data, options]) => {
        if (!current) return;
        setList(data);
        setDrafts(data.items);
        setUniversities(options);
      })
      .catch((e) => {
        if (current) setError(message(e));
      });
    return () => {
      current = false;
    };
  }, [retry]);
  const changed = drafts.some((item, i) => item !== list?.items[i]);
  useEffect(() => {
    if (!changed) return;
    function confirmLeave(event: Event) {
      if (event.type === "beforeunload" || !window.confirm(translate("Выйти без сохранения настроек ботов?")))
        event.preventDefault();
    }
    window.addEventListener("scheduler:before-navigate", confirmLeave);
    window.addEventListener("beforeunload", confirmLeave);
    return () => {
      window.removeEventListener("scheduler:before-navigate", confirmLeave);
      window.removeEventListener("beforeunload", confirmLeave);
    };
  }, [changed]);
  const index = drafts.findIndex((item) => item.channel === channel);
  const draft = drafts[index];
  if (!list || !draft)
    return error ? (
      <div role="alert" className={styles.panel}>
        {error}
        <button
          className={styles.secondary}
          onClick={() => {
            setError("");
            refetch(retry + 1);
          }}
        >{translate("Повторить")}</button>
      </div>
    ) : (
      <p role="status">{translate("Загружаем настройки…")}</p>
    );
  const original = list.items[index];
  const max = channel === "max";
  const ready = !max || list.max_configured;
  const all = draft.all_universities;
  const ids = draft.university_ids;
  const invalid = draft.enabled && (!ready || (!all && ids.length === 0));
  function clear() {
    setError("");
    setNotice("");
  }
  function edit(next: BotConfig) {
    clear();
    setDrafts((items) => items.map((item) => (item.channel === channel ? next : item)));
  }
  async function run(action: () => Promise<void>) {
    clear();
    setBusy(true);
    try {
      await action();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  async function save() {
    if (!list || !draft || invalid || busy) return;
    if (
      original.enabled &&
      !draft.enabled &&
      !demo &&
      !window.confirm((translate("Остановить ответы и отправку сообщений в") + " ") + names[channel] + "?")
    )
      return;
    await run(async () => {
      const result = await saveBot({ ...draft, university_ids: all ? [] : ids });
      edit(result);
      setList({ ...list, items: list.items.map((item) => (item.channel === channel ? result : item)) });
      setNotice(
        demo ? translate("Сохранено в демо на этом устройстве") : (translate("Настройки") + " ") + names[channel] + (" " + translate("сохранены")),
      );
    });
  }
  return (
    <div className={styles.grid}>
      <div className={styles.rail}>
        <h2>{translate("Мессенджеры")}</h2>
        <p>{translate("У каждого бота свой список вузов.")}</p>
        <div className={styles.bots}>
          {list.items.map((item, i) => {
            const Icon = item.channel === "max" ? MessageCircle : Send;
            return (
              <button
                key={item.channel}
                disabled={busy}
                aria-pressed={channel === item.channel}
                onClick={() => {
                  clear();
                  select(item.channel);
                }}
              >
                <span className={styles.icon}>
                  <Icon size={20} />
                </span>
                <span>
                  <strong>{names[item.channel]}</strong>
                  <small data-on={item.enabled}>
                    {drafts[i] !== item ? translate("Есть правки") : item.enabled ? translate("Включён") : translate("Выключен")}
                  </small>
                </span>
                <ChevronRight size={17} />
              </button>
            );
          })}
        </div>
        {demo && (
          <p className={styles.info}>{translate("Демо сохраняет выбор в браузере. Рабочие боты не затрагиваются.")}</p>
        )}
      </div>
      <div className={styles.panel} key={channel}>
        <label className={styles.row}>
          <span>
            <strong className={styles.title}>{translate("Бот в") + " "}{names[channel]}</strong>
            <small>
              {max
                ? translate("Личные диалоги и расписание на сегодня и завтра")
                : translate("Команды, уведомления и рассылки")}
            </small>
          </span>
          <input
            type="checkbox"
            className={styles.toggle}
            checked={draft.enabled}
            disabled={busy || (!ready && !draft.enabled)}
            onChange={(event) => edit({ ...draft, enabled: event.target.checked })}
          />
        </label>
        {max && (
          <div className={styles.info}>
            <strong>
              {demo
                ? translate("Тестовое подключение")
                : ready
                  ? translate("Параметры MAX заданы")
                  : translate("Требуется настройка сервера")}
            </strong>
            {demo ? (
              <p>{translate("В этом режиме запросы в MAX не отправляются.")}</p>
            ) : ready ? (
              <>
                <p>{list.webhook_url}</p>
                <button
                  className={styles.secondary}
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      await registerWebhook();
                      setNotice(translate("MAX подтвердил подключение вебхука"));
                    })
                  }
                >
                  <Unplug size={16} />{translate("Подключить вебхук")}</button>
              </>
            ) : (
              <p>{translate("Задайте MAX_BOT_TOKEN, MAX_WEBHOOK_SECRET и публичный HTTPS-адрес ADMIN_PUBLIC_URL на сервере. Перезапустите админку и подключите вебхук.")}</p>
            )}
          </div>
        )}
        <hr />
        <div className={styles.heading}>
          <University size={19} />
          <h3>{translate("Доступные вузы")}</h3>
        </div>
        <div className={styles.mode}>
          <button
            disabled={busy}
            aria-pressed={all}
            onClick={() => {
              if (!all) edit({ ...draft, all_universities: true });
            }}
          >{translate("Все вузы")}</button>
          <button
            disabled={busy}
            aria-pressed={!all}
            onClick={() => {
              if (all) edit({ ...draft, all_universities: false });
            }}
          >{translate("Выбрать вручную")}</button>
        </div>
        <p>
          {all
            ? translate("Бот будет доступен во всех активных вузах, включая новые.")
            : translate("Бот будет доступен только в отмеченных вузах. Подписки остальных пользователей сохранятся.")}
        </p>
        <div className={styles.options}>
          {universities.map((u) => (
            <label key={u.id} className={styles.option}>
              <input
                type="checkbox"
                checked={all || ids.includes(u.id)}
                disabled={busy || all}
                onChange={(e) =>
                  edit({
                    ...draft,
                    university_ids: e.target.checked ? [...ids, u.id] : ids.filter((id) => id !== u.id),
                  })
                }
              />
              <span>
                <strong>
                  {u.name}
                  {u.is_active === false ? (" " + translate("· неактивен")) : ""}
                </strong>
                <small>{u.full_name}</small>
              </span>
            </label>
          ))}
        </div>
        {invalid && ready && (
          <p role="alert" className={styles.error}>{translate("Выберите хотя бы один вуз или выключите бота.")}</p>
        )}
        {error && (
          <p role="alert" className={styles.error}>
            {error}
          </p>
        )}
        {notice && (
          <p role="status" className={styles.notice}>
            {notice}
          </p>
        )}
        <div className={styles.actions}>
          <button
            className={styles.secondary}
            disabled={busy || draft === original}
            onClick={() => edit(original)}
          >{translate("Отменить")}</button>
          <button
            className={styles.primary}
            disabled={busy || draft === original || invalid}
            onClick={() => void save()}
          >
            <Check size={18} />{translate("Сохранить")}</button>
        </div>
      </div>
    </div>
  );
}
