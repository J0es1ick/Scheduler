import { translate } from "../../i18n";
import { formatDateTime } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import styles from "./BroadcastsPage.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import statusPillStyles from "../../ui/status/StatusPill.module.css";
import tableStyles from "../../ui/table/Table.module.css";
import { useState } from "react";
import { Plus, Send } from "lucide-react";
import { broadcastAPI, type Broadcast } from "../../shared/api/broadcasts";
import { ErrorBlock, LoadingBlock, type ToastMessage } from "../../ui";
import { useRemote } from "../../shared/hooks";
import { labels, audienceLabels, errorText, extractText } from "./model";
import { BroadcastComposer } from "./BroadcastComposer";

export function BroadcastsPage({
  notify,
}: {
  notify: (text: string, tone?: ToastMessage["tone"]) => void;
}) {
  const [offset, setOffset] = useState(0);
  const history = useRemote(() => broadcastAPI.list(offset), [offset]);
  const [active, setActive] = useState<Broadcast | null>(null);
  const [loading, setLoading] = useState(false);
  const open = async (id?: string) => {
    setLoading(true);
    try {
      const selected = id ?? (await broadcastAPI.create()).id;
      setActive(await broadcastAPI.get(selected));
    } catch (error) {
      notify(errorText(error), "error");
    } finally {
      setLoading(false);
    }
  };
  if (active)
    return (
      <BroadcastComposer
        key={active.id}
        initial={active}
        onBack={() => {
          setActive(null);
          void history.reload();
        }}
        notify={notify}
      />
    );
  return (
    <div className={classNames(layoutStyles["page-stack"], styles["broadcasts-page"])}>
      <div className={layoutStyles["page-intro"]}>
        <div>
          <h2>{translate("Сообщения пользователям")}</h2>
          <p>{translate("Обновления сервиса — подписавшимся, важные объявления — всем пользователям.")}</p>
        </div>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
          disabled={loading}
          onClick={() => void open()}
        >
          <Plus size={17} />{" " + translate("Новая рассылка")}</button>
      </div>
      {history.error && (
        <ErrorBlock message={history.error} retry={history.reload} />
      )}
      {history.loading && !history.data ? (
        <LoadingBlock rows={4} />
      ) : (
        <section className={styles["broadcast-history"]} aria-label={translate("История рассылок")}>
          {!history.data?.length && (
            <div className={styles["broadcast-empty"]}>
              <Send size={28} />
              <h3>{translate("Рассылок пока нет")}</h3>
              <p>{translate("Создайте сообщение, выберите получателей и проверьте его перед отправкой.")}</p>
            </div>
          )}
          {history.data?.map((item) => (
            <button
              key={item.id}
              className={styles["broadcast-history-row"]}
              disabled={loading}
              onClick={() => void open(item.id)}
            >
              <span className={classNames(styles["broadcast-status"], statusPillStyles[`status-${item.status}`])}>
                {labels[item.status]}
              </span>
              <span>
                <strong>
                  {extractText(item.document).slice(0, 100) ||
                    translate("Новое сообщение")}
                </strong>
                <small>
                  {audienceLabels[item.audience_mode]}
                </small>
              </span>
              <time>{formatDateTime(item.created_at)}</time>
            </button>
          ))}
        </section>
      )}
      <div className={tableStyles["table-pagination"]}>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
          disabled={offset === 0}
          onClick={() => setOffset(Math.max(0, offset - 50))}
        >{translate("Назад")}</button>
        <span>{translate("Страница") + " "}{offset / 50 + 1}</span>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
          disabled={(history.data?.length ?? 0) < 50}
          onClick={() => setOffset(offset + 50)}
        >{translate("Далее")}</button>
      </div>
    </div>
  );
}
