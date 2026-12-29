import { translate } from "../../i18n";
import { formatDateTime } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import styles from "./BroadcastsPage.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import tableStyles from "../../ui/table/Table.module.css";
import { useEffect, useRef, useState } from "react";
import { ArrowDown, ArrowLeft, ArrowUp, FileText, Plus, Send, Trash2 } from "lucide-react";
import {
  attachmentURL,
  broadcastAPI,
  type Broadcast,
  type BroadcastAudience,
  type BroadcastPreview,
} from "../../shared/api/broadcasts";
import { type ToastMessage } from "../../ui";
import { MessageEditor } from "../../features/message-editor/MessageEditor";
import { useUnsavedChanges } from "../../shared/hooks/useUnsavedChanges";
import { labels, audienceLabels, errorText } from "./model";

export function BroadcastComposer({
  initial,
  onBack,
  notify,
}: {
  initial: Broadcast;
  onBack: () => void;
  notify: (text: string, tone?: ToastMessage["tone"]) => void;
}) {
  const [broadcast, setBroadcast] = useState(initial);
  const [document, setDocument] = useState(initial.document);
  const [mode, setMode] = useState(initial.audience_mode);
  const [usernames, setUsernames] = useState(
    initial.recipients
      .map((r) => r.username)
      .filter(Boolean)
      .join("\n"),
  );
  const [userIDs, setUserIDs] = useState(
    initial.recipients.map((r) => r.user_id),
  );
  const [attachments, setAttachments] = useState(initial.attachments);
  const [audience, setAudience] = useState<BroadcastAudience | null>(null);
  const [preview, setPreview] = useState<BroadcastPreview | null>(null);
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [linkType, setLinkType] = useState<"photo" | "document">("photo");
  const sendKey = useRef("");
  const working = useRef(false);
  const canLeave = useUnsavedChanges(dirty);
  const draft = broadcast.status === "draft";
  const change = () => {
    setDirty(true);
    setPreview(null);
  };
  const run = async (action: () => Promise<void>) => {
    if (working.current) return;
    working.current = true;
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (error) {
      setError(errorText(error));
    } finally {
      working.current = false;
      setBusy(false);
    }
  };
  useEffect(() => {
    if (broadcast.status !== "sending") return;
    let alive = true;
    const timer = window.setInterval(() => {
      void broadcastAPI
        .get(broadcast.id)
        .then((b) => {
          if (alive) setBroadcast(b);
        })
        .catch((error) => {
          if (alive) setError(errorText(error));
        });
    }, 3000);
    return () => {
      alive = false;
      window.clearInterval(timer);
    };
  }, [broadcast.id, broadcast.status]);
  const save = async () => {
    const updated = await broadcastAPI.save(broadcast.id, {
      document,
      audience_mode: mode,
      user_ids: userIDs,
      attachment_ids: attachments.map((a) => a.id),
      version: broadcast.version,
    });
    setBroadcast(updated);
    setAttachments(updated.attachments);
    setDirty(false);
    return updated;
  };
  const upload = async (files: File[]) => {
    let current = broadcast;
    for (const file of files) {
      if (file.size > 10_000_000)
        throw new Error(`${file.name}${translate(": максимальный размер 10 МБ")}`);
      const kind =
        linkType === "photo" && ["image/jpeg", "image/png"].includes(file.type)
          ? "photo"
          : "document";
      current = await broadcastAPI.upload(
        current.id,
        current.version,
        file,
        kind,
      );
      setBroadcast(current);
      setAttachments((previous) => [
        ...previous.filter((a) =>
          current.attachments.some((next) => next.id === a.id),
        ),
        ...current.attachments.filter(
          (a) => !previous.some((existing) => existing.id === a.id),
        ),
      ]);
      setPreview(null);
    }
  };
  const move = (index: number, delta: number) => {
    const next = [...attachments];
    [next[index], next[index + delta]] = [next[index + delta], next[index]];
    setAttachments(next);
    change();
  };
  return (
    <div className={classNames(layoutStyles["page-stack"], styles["broadcasts-page"])}>
      <div className={layoutStyles["page-intro"]}>
        <div>
          <button
            className={buttonStyles["text-button"]}
            disabled={busy}
            onClick={() => {
              if (canLeave()) onBack();
            }}
          >
            <ArrowLeft size={15} />{" " + translate("Все рассылки")}</button>
          <h2>{draft ? translate("Новое сообщение") : translate("Результат рассылки")}</h2>
          {!draft && <p>{audienceLabels[broadcast.audience_mode]}</p>}
          <p>
            {labels[broadcast.status]} · {formatDateTime(broadcast.created_at)}
            {broadcast.author_id
              ? `${" " + translate("· Автор") + " "}${broadcast.author_id}`
              : (" " + translate("· Локальный администратор"))}
          </p>
        </div>
        {!draft && broadcast.status === "sending" && (
          <button
            className={classNames(buttonStyles["button"], buttonStyles["button-danger"])}
            disabled={busy}
            onClick={() =>
              void run(async () => {
                setBroadcast(await broadcastAPI.stop(broadcast.id));
                notify(translate("Оставшаяся отправка остановлена"));
              })
            }
          >{translate("Остановить отправку")}</button>
        )}
      </div>
      {error && (
        <div role="alert" className={styles["broadcast-error"]}>
          {error}
        </div>
      )}
      <div className={styles["broadcast-workspace"]}>
        <section className={styles["broadcast-compose"]} aria-label={translate("Редактор рассылки")}>
          {draft ? (
            <>
              <label className={styles["field-label"]}>{translate("Текст сообщения")}</label>
              <MessageEditor
                initial={initial.document}
                disabled={busy}
                onChange={(doc) => {
                  setDocument(doc);
                  change();
                }}
              />
              <section className={styles["broadcast-attachments"]}>
                <div className={styles["section-heading"]}>
                  <h3>{translate("Вложения")}</h3>
                  <span>{attachments.length} / 10</span>
                </div>
                <p>{translate("Текст придёт первым, затем фото и документы в этом порядке. До 10 МБ на файл, до 50 МБ всего.")}</p>
                <div className={styles["attachment-upload"]}>
                  <select
                    aria-label={translate("Как отправлять изображения")}
                    value={linkType}
                    disabled={busy}
                    onChange={(e) =>
                      setLinkType(e.target.value as "photo" | "document")
                    }
                  >
                    <option value="photo">{translate("Изображения как фото")}</option>
                    <option value="document">{translate("Все вложения как документы")}</option>
                  </select>
                  <label className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}>
                    <Plus size={16} />{" " + translate("Прикрепить файлы")}<input
                      type="file"
                      multiple
                      disabled={busy || attachments.length >= 10}
                      onChange={(e) => {
                        const files = Array.from(e.target.files ?? []);
                        e.target.value = "";
                        void run(() => upload(files));
                      }}
                    />
                  </label>
                </div>
                <ol className={styles["attachment-list"]}>
                  {attachments.map((a, i) => (
                    <li key={a.id}>
                      <FileText size={18} />
                      <a
                        href={attachmentURL(broadcast.id, a.id)}
                        target="_blank"
                        rel="noreferrer"
                      >
                        {a.filename}
                      </a>
                      <small>{(a.size / 1_000_000).toFixed(2)}{" " + translate("МБ")}</small>
                      <button
                        type="button"
                        aria-label={`${translate("Выше:") + " "}${a.filename}`}
                        disabled={busy || i === 0}
                        onClick={() => move(i, -1)}
                      >
                        <ArrowUp size={15} />
                      </button>
                      <button
                        type="button"
                        aria-label={`${translate("Ниже:") + " "}${a.filename}`}
                        disabled={busy || i === attachments.length - 1}
                        onClick={() => move(i, 1)}
                      >
                        <ArrowDown size={15} />
                      </button>
                      <button
                        type="button"
                        aria-label={`${translate("Удалить:") + " "}${a.filename}`}
                        disabled={busy}
                        onClick={() =>
                          void run(async () => {
                            const updated = await broadcastAPI.removeAttachment(
                              broadcast.id,
                              a.id,
                              broadcast.version,
                            );
                            setBroadcast(updated);
                            setAttachments(
                              attachments.filter((item) => item.id !== a.id),
                            );
                            setPreview(null);
                          })
                        }
                      >
                        <Trash2 size={15} />
                      </button>
                    </li>
                  ))}
                </ol>
              </section>
              <section className={styles["broadcast-audience"]}>
                <h3>{translate("Получатели")}</h3>
                <div className={styles["audience-mode"]}>
                  <label>
                    <input
                      type="radio"
                      name="audience"
                      checked={mode === "all"}
                      disabled={busy}
                      onChange={() => {
                        setMode("all");
                        setAudience(null);
                        change();
                      }}
                    />{" "}{translate("Все подписавшиеся")}</label>
                  <label>
                    <input
                      type="radio"
                      name="audience"
                      checked={mode === "selected"}
                      disabled={busy}
                      onChange={() => {
                        setMode("selected");
                        setAudience(null);
                        change();
                      }}
                    />{" "}{translate("По никам")}</label>
                  <label>
                    <input
                      type="radio"
                      name="audience"
                      checked={mode === "all_users"}
                      disabled={busy}
                      onChange={() => {
                        setMode("all_users");
                        setAudience(null);
                        change();
                      }}
                    />{" "}{translate("Все пользователи")}</label>
                </div>
                {mode === "selected" && (
                  <>
                    <textarea
                      aria-label={translate("Ники получателей")}
                      placeholder="@username, @another_user"
                      value={usernames}
                      disabled={busy}
                      onChange={(e) => {
                        setUsernames(e.target.value);
                        setAudience(null);
                        setUserIDs([]);
                        change();
                      }}
                    />
                    <button
                      className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                      disabled={busy || !usernames.trim()}
                      onClick={() =>
                        void run(async () => {
                          const result = await broadcastAPI.audience(
                            mode,
                            usernames,
                          );
                          setAudience(result);
                          setUserIDs(
                            result.recipients
                              .filter(
                                (r) =>
                                  r.status === "ready" &&
                                  r.reason !== "ambiguous",
                              )
                              .map((r) => r.user_id),
                          );
                          change();
                        })
                      }
                    >{translate("Проверить ники")}</button>
                  </>
                )}
                <p>
                  {mode === "all_users"
                    ? translate("Для важных объявлений: техработы, запуск сервиса и другие существенные новости. Сообщение получат и отказавшиеся от обновлений, и те, кто ещё не ответил.")
                    : translate("Обновления сервиса получают только согласившиеся пользователи, в том числе при выборе по нику.")}
                  {" "}{translate("Пользователи с заблокированным ботом исключаются.")}</p>
                {audience && (
                  <div className={styles["audience-results"]}>
                    {audience.recipients.map((r, i) => (
                      <label key={`${r.user_id}-${i}`}>
                        <input
                          type="checkbox"
                          disabled={busy || r.status !== "ready"}
                          checked={userIDs.includes(r.user_id)}
                          onChange={(e) => {
                            setUserIDs(
                              e.target.checked
                                ? [...userIDs, r.user_id]
                                : userIDs.filter((id) => id !== r.user_id),
                            );
                            change();
                          }}
                        />
                        <span>
                          @{r.username}
                          {r.reason === "ambiguous"
                            ? ` · ID ${r.user_id}${" " + translate("— выберите явно")}`
                            : ""}
                        </span>
                        <small>{labels[r.status]}</small>
                      </label>
                    ))}
                  </div>
                )}
                {mode === "selected" && (
                  <strong>{translate("Выбрано:") + " "}{userIDs.length}</strong>
                )}
              </section>
              <div className={styles["broadcast-actions"]}>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      await save();
                      notify(translate("Черновик сохранён"));
                    })
                  }
                >{translate("Сохранить черновик")}</button>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                  disabled={busy || (mode === "selected" && !userIDs.length)}
                  onClick={() =>
                    void run(async () => {
                      const saved = await save();
                      setPreview(await broadcastAPI.preview(saved.id));
                      sendKey.current = crypto.randomUUID();
                    })
                  }
                >{translate("Проверить и отправить")}</button>
                <button
                  className={buttonStyles["text-button"]}
                  disabled={busy}
                  onClick={() =>
                    void run(async () => {
                      if (window.confirm(translate("Удалить этот черновик?"))) {
                        await broadcastAPI.delete(broadcast.id);
                        setDirty(false);
                        onBack();
                      }
                    })
                  }
                >{translate("Удалить черновик")}</button>
              </div>
            </>
          ) : (
            <>
              <div className={styles["broadcast-result-counts"]}>
                {Object.entries(broadcast.counts).map(([status, count]) => (
                  <div key={status}>
                    <strong>{count}</strong>
                    <span>{labels[status] ?? status}</span>
                  </div>
                ))}
              </div>
              <div className={tableStyles["table-wrap"]}>
                <table>
                  <thead>
                    <tr>
                      <th>{translate("Получатель")}</th>
                      <th>{translate("Результат")}</th>
                      <th>{translate("Частей")}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {broadcast.recipients.map((r) => (
                      <tr key={r.user_id}>
                        <td>{r.username ? `@${r.username}` : r.user_id}</td>
                        <td>
                          {labels[r.status] ?? r.status}
                          {r.reason && <small>{r.reason}</small>}
                        </td>
                        <td>{r.parts}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </section>
        <aside
          className={styles["broadcast-preview"]}
          aria-label={translate("Предпросмотр сообщения")}
        >
          <div className={styles["section-heading"]}>
            <h3>
              {preview
                ? translate("Готово к отправке")
                : draft
                  ? translate("Перед отправкой")
                  : translate("Отправленное сообщение")}
            </h3>
          </div>
          {draft && !preview ? (
            <div className={styles["broadcast-preview-empty"]}>
              <Send size={25} />
              <p>{translate("Заполните сообщение и нажмите «Проверить и отправить».")}</p>
              <small>{translate("Здесь появятся точный текст, порядок вложений и число получателей.")}</small>
            </div>
          ) : (
            <>
              <div className={styles["telegram-message"]}>
                <strong className={styles["telegram-message-author"]}>Scheduler</strong>
                <div
                  className={styles["broadcast-body"]}
                  dangerouslySetInnerHTML={{
                    __html: preview?.body ?? broadcast.body,
                  }}
                />
                {(preview?.broadcast.audience_mode ?? broadcast.audience_mode) !== "all_users" && (
                  <div className={styles["telegram-message-unsubscribe"]}>{translate("Отключить обновления сервиса")}</div>
                )}
              </div>
              {(preview?.broadcast.attachments ?? broadcast.attachments).map(
                (a) => (
                  <div className={styles["telegram-attachment"]} key={a.id}>
                    {a.media_type === "photo" ? (
                      <img
                        src={attachmentURL(broadcast.id, a.id)}
                        alt={a.filename}
                      />
                    ) : (
                      <>
                        <FileText size={22} />
                        <a href={attachmentURL(broadcast.id, a.id)}>
                          {a.filename}
                        </a>
                      </>
                    )}
                  </div>
                ),
              )}
              {preview && draft && (
                <div className={styles["broadcast-confirm"]}>
                  <strong>{translate("Получат:") + " "}{preview.eligible}</strong>
                  <p>{translate("Аудитория:") + " "}{audienceLabels[preview.broadcast.audience_mode]}</p>
                  <p>{translate("Отправка начнётся сразу. После запуска изменить сообщение нельзя.")}</p>
                  <button
                    className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                    disabled={busy || !preview.eligible}
                    onClick={() =>
                      void run(async () => {
                        const sent = await broadcastAPI.send(
                          broadcast.id,
                          preview.broadcast.version,
                          sendKey.current,
                        );
                        setBroadcast(sent);
                        setDirty(false);
                        setPreview(null);
                        notify(translate("Рассылка запущена"));
                      })
                    }
                  >
                    <Send size={16} />{" " + translate("Отправить") + " "}{preview.eligible}{" "}{translate("пользователям")}</button>
                </div>
              )}
            </>
          )}
        </aside>
      </div>
    </div>
  );
}
