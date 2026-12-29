import { translate } from "../../i18n";
import { formatDateTime, formatDuration, number, relativeTime } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import styles from "./SourcesPage.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import stateStyles from "../../ui/state/State.module.css";
import progressStyles from "../../ui/progress/Progress.module.css";
import {
  ArchiveRestore,
  ArrowRight,
  Check,
  Eye,
  ExternalLink,
  Info,
  PlugZap,
  Power,
  PowerOff,
  RefreshCw,
  RotateCcw,
  ShieldAlert,
  Trash2,
  Users,
  X,
} from "lucide-react";
import { SourceGlyph, StatusPill } from "../../ui";
import type { SourceView } from "../../shared/model";
import type { SourceControls } from "./useSources";

const adapterLabels: Record<string, string> = {
  isuct: "ISUCT",
  ispu: "ISPU",
  external_push: translate("Внешний коннектор"),
  "managed:ivgpu": translate("Управляемый парсер"),
  declarative_snapshot: translate("JSON по HTTPS"),
};

type SourceCardProps = {
  source: SourceView;
  canOperate: boolean;
  controls: SourceControls;
};

export function SourceCard({ source, canOperate, controls }: SourceCardProps) {
  const {
    busy, snapshots, intervalDrafts, setIntervalDrafts, commitInterval, sync, toggleSource,
    restoreSource, rollback, setDeleteTarget, setReviewing, setIdentityResolution,
    rejectSnapshot, publishSnapshot,
  } = controls;
  const archived = source.lifecycle_status === "archived";
  const externalConnector = source.adapter_type === "external_push";
  const reviewable =
    snapshots?.filter(
      (snapshot) =>
        snapshot.data_source_id === source.id &&
        (snapshot.status === "quarantined" ||
          snapshot.status === "staged"),
    ) ?? [];
  const isBusy = busy === source.id || source.running;
  const duration =
    source.latest_finished_at && source.latest_started_at
      ? formatDuration(
          new Date(source.latest_finished_at).getTime() -
            new Date(source.latest_started_at).getTime(),
        )
      : "—";
  return (
    <article
      className={classNames(styles["source-row"], layoutStyles["card-surface"], source.is_enabled ? undefined : stateStyles["is-disabled"], source.running ? stateStyles["is-running"] : undefined, archived ? stateStyles["is-archived"] : undefined)}
    >
      <div className={styles["source-identity"]}>
        <SourceGlyph name={source.university_name} />
        <div>
          <div className={styles.identityTitle}><h3>{source.university_name}</h3> {!archived && <StatusPill health={source.health} />}</div>
          <p>{source.university_full_name}</p>
          {source.insecure_transport && (
            <span className={styles["source-transport-warning"]}>
              <Info size={13} />{" " + translate("Официальный сайт использует HTTP")}</span>
          )}
          <span className={styles["source-adapter-label"]}>
            {adapterLabels[source.adapter_type] ?? source.adapter_type}
          </span>
        </div>
      </div>

      <div className={styles["source-row-stats"]}>
        <div>
          <span>
            {!source.is_enabled
              ? translate("Автообновление")
              : source.last_error
                ? translate("Следующая попытка")
                : translate("Последний запуск")}
          </span>
          <strong>
            {!source.is_enabled
              ? translate("Отключено")
              : formatDateTime(
                  source.last_error
                    ? source.next_retry_at
                    : source.last_run_at,
                )}
          </strong>
          <em>
            {!source.is_enabled
              ? translate("Данные в базе сохранены")
              : source.last_error
                ? `${number.format(source.consecutive_failures)}${" " + translate("ошибок подряд")}`
                : relativeTime(source.last_run_at)}
          </em>
        </div>
        <div>
          <span>{translate("Последняя публикация")}</span>
          <strong>
            {source.last_published_at
              ? formatDateTime(source.last_published_at)
              : translate("Ещё не опубликовано")}
          </strong>
          <em>{translate("Последняя попытка:") + " "}{duration}</em>
        </div>
        <div>
          <span>{translate("В базе")}</span>
          <strong>{number.format(source.lesson_count)}{" " + translate("занятий")}</strong>
          <em>{number.format(source.group_count)}{" " + translate("групп")}</em>
        </div>
      </div>

      <div className={styles["source-row-actions"]}>
        {archived ? (
          <>
            <span className={styles["source-archive-status"]}>{translate("Архивирован") + " "}{formatDateTime(source.archived_at)}
            </span>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
              disabled={!canOperate || busy === source.id}
              onClick={() => void restoreSource(source)}
            >
              <ArchiveRestore size={15} />{" " + translate("Восстановить")}</button>
          </>
        ) : (
          <>
            {externalConnector ? (
              <>
                <div className={styles["source-external-control"]}>
                  <span>{translate("Обновление")}</span>
                  <strong>{translate("Управляется внешним коннектором")}</strong>
                </div>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                  disabled={
                    !canOperate || isBusy || !source.current_snapshot_id
                  }
                  onClick={() => void rollback(source.id)}
                >
                  <RotateCcw size={15} />{" " + translate("Откатить снимок")}</button>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                  disabled={!canOperate}
                  onClick={() => {
                    window.location.hash = "/connectors";
                  }}
                >
                  <PlugZap size={15} />{" " + translate("Открыть коннектор")}</button>
              </>
            ) : (
              <>
                <label>
                  <span>{translate("Интервал, мин")}</span>
                  <input
                    type="number"
                    min={5}
                    max={10_080}
                    step={1}
                    inputMode="numeric"
                    value={
                      intervalDrafts[source.id] ??
                      String(source.update_interval / 60)
                    }
                    disabled={!canOperate || busy === source.id}
                    aria-label={`${translate("Интервал обновления") + " "}${source.university_name}${" " + translate("в минутах")}`}
                    onChange={(event) =>
                      setIntervalDrafts((current) => ({
                        ...current,
                        [source.id]: event.target.value,
                      }))
                    }
                    onBlur={() =>
                      void commitInterval(
                        source.id,
                        source.update_interval,
                      )
                    }
                    onKeyDown={(event) => {
                      if (event.key === "Enter")
                        event.currentTarget.blur();
                      if (event.key === "Escape") {
                        setIntervalDrafts((current) => {
                          const next = { ...current };
                          delete next[source.id];
                          return next;
                        });
                        event.currentTarget.blur();
                      }
                    }}
                  />
                </label>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                  disabled={!canOperate || isBusy || !source.is_enabled}
                  onClick={() => void sync(source.id)}
                >
                  <RefreshCw
                    size={16}
                    className={isBusy ? progressStyles["spin"] : undefined}
                  />{" "}
                  {source.running ? translate("Обновляется") : translate("Запустить")}
                </button>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                  disabled={
                    !canOperate || isBusy || !source.current_snapshot_id
                  }
                  onClick={() => void rollback(source.id)}
                >
                  <RotateCcw size={15} />{" " + translate("Откатить")}</button>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                  disabled={!canOperate || isBusy}
                  onClick={() => void toggleSource(source)}
                >
                  {source.is_enabled ? (
                    <>
                      <PowerOff size={15} />{" " + translate("Отключить")}</>
                  ) : (
                    <>
                      <Power size={15} />{" " + translate("Включить")}</>
                  )}
                </button>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-danger-soft"])}
                  disabled={!canOperate || isBusy}
                  onClick={() => setDeleteTarget(source)}
                >
                  <Trash2 size={15} />{" " + translate("В архив")}</button>
              </>
            )}
          </>
        )}
        {source.schedule_url && (
          <a
            href={source.schedule_url}
            target="_blank"
            rel="noreferrer"
          >{translate("Сайт расписания") + " "}<ExternalLink size={13} />
          </a>
        )}
      </div>

      {!archived &&
        (source.identity_conflicts ?? []).map((conflict) => (
          <div className={styles["identity-conflict"]} key={conflict.id}>
            <div className={styles["identity-conflict-heading"]}>
              <ShieldAlert size={20} />
              <div>
                <strong>{translate("Сайт изменил принадлежность ID группы")}</strong>
                <span>{translate("Требуется решение администратора перед следующим обновлением.")}</span>
              </div>
            </div>
            <div
              className={styles["identity-conflict-transition"]}
              aria-label={`${conflict.existing_name}${" " + translate("изменено на") + " "}${conflict.incoming_name}`}
            >
              <div>
                <span>{translate("Сейчас в базе")}</span>
                <strong>{conflict.existing_name}</strong>
              </div>
              <ArrowRight size={18} />
              <div>
                <span>{translate("Пришло с сайта")}</span>
                <strong>{conflict.incoming_name}</strong>
              </div>
            </div>
            <div className={styles["identity-conflict-meta"]}>
              <span>{translate("ID источника:") + " "}{conflict.external_group_id}</span>
              <span>{translate("Обнаружено:") + " "}{formatDateTime(conflict.first_seen_at)}
              </span>
              <span>{translate("Повторений:") + " "}{number.format(conflict.occurrences)}
              </span>
            </div>
            <div className={styles["identity-conflict-impact"]}>
              <Users size={15} />
              <span>
                {number.format(conflict.subscription_count)}{" " + translate("подписок ·")}{" "}
                {number.format(conflict.default_group_count)}{" " + translate("основных групп ·") + " "}{number.format(conflict.chat_count)}{" " + translate("групповых чатов ·") + " "}{number.format(conflict.lesson_count)}{" " + translate("старых занятий")}</span>
            </div>
            <div className={styles["identity-conflict-actions"]}>
              <button
                className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                disabled={
                  !canOperate || busy === conflict.id || source.running
                }
                onClick={() =>
                  setIdentityResolution({
                    source,
                    conflict,
                    resolution: "new_group",
                  })
                }
              >{translate("Создать новую группу")}</button>
              <button
                className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                disabled={
                  !canOperate || busy === conflict.id || source.running
                }
                onClick={() =>
                  setIdentityResolution({
                    source,
                    conflict,
                    resolution: "rename",
                  })
                }
              >{translate("Считать переименованием")}</button>
            </div>
          </div>
        ))}

      {!archived && source.last_error && (
        <div className={styles["source-error"]}>
          <strong>{translate("Последняя ошибка")}</strong>
          <span>{source.last_error}</span>
          {source.diagnostic_id && (
            <details className={styles["source-diagnostic"]}>
              <summary>{translate("Диагностика ответа источника")}</summary>
              <dl>
                <div>
                  <dt>{translate("Категория")}</dt>
                  <dd>{source.diagnostic_category}</dd>
                </div>
                <div>
                  <dt>{translate("Получено")}</dt>
                  <dd>
                    {formatDateTime(source.diagnostic_created_at)}
                  </dd>
                </div>
                <div>
                  <dt>HTTP</dt>
                  <dd>
                    {source.diagnostic_http_status || translate("нет ответа")}
                  </dd>
                </div>
                <div>
                  <dt>{translate("Тип ответа")}</dt>
                  <dd>
                    {source.diagnostic_content_type || translate("не указан")}
                  </dd>
                </div>
                <div>
                  <dt>{translate("Размер")}</dt>
                  <dd>
                    {number.format(source.diagnostic_response_size)}{" "}{translate("байт")}</dd>
                </div>
                <div>
                  <dt>{translate("Совпадений")}</dt>
                  <dd>
                    {number.format(source.diagnostic_occurrences)}
                  </dd>
                </div>
                <div>
                  <dt>{translate("Контрольная группа")}</dt>
                  <dd>{source.diagnostic_group_id || "—"}</dd>
                </div>
                <div>
                  <dt>SHA-256</dt>
                  <dd className={styles["diagnostic-hash"]}>
                    {source.diagnostic_response_sha256 || "—"}
                  </dd>
                </div>
              </dl>
              {source.diagnostic_response_preview && (
                <pre>{source.diagnostic_response_preview}</pre>
              )}
            </details>
          )}
        </div>
      )}

      {!archived &&
        reviewable.map((snapshot) => (
          <div className={styles["snapshot-quarantine"]} key={snapshot.id}>
            <div className={styles["snapshot-quarantine-heading"]}>
              <ShieldAlert size={20} />
              <div>
                <strong>
                  {snapshot.status === "staged"
                    ? translate("Тестовый снимок коннектора ожидает проверки")
                    : translate("Новый снимок ожидает проверки")}
                </strong>
                <span>
                  {formatDateTime(snapshot.created_at)} ·{" "}
                  {number.format(snapshot.group_count)}{" " + translate("групп ·")}{" "}
                  {number.format(snapshot.lesson_count)}{" " + translate("занятий")}</span>
              </div>
            </div>
            <ul>
              {snapshot.anomaly_reasons.map((reason) => (
                <li
                  key={`${snapshot.id}-${reason.code}-${reason.message}`}
                >
                  {reason.message}
                </li>
              ))}
            </ul>
            {!snapshot.publishable && (
              <p>{translate("Снимок содержит структурные ошибки и не может быть опубликован вручную.")}</p>
            )}
            <div className={styles["snapshot-quarantine-actions"]}>
              <button
                className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                disabled={busy === snapshot.id}
                onClick={() =>
                  setReviewing({
                    snapshot,
                    sourceName: source.university_name,
                    approvalOnly: source.lifecycle_status !== "active",
                  })
                }
              >
                <Eye size={15} />{" " + translate("Изучить данные")}</button>
              <button
                className={classNames(buttonStyles["button"], buttonStyles["button-danger-soft"])}
                disabled={busy === snapshot.id}
                onClick={() => void rejectSnapshot(snapshot.id)}
              >
                <X size={15} />{" " + translate("Отклонить")}</button>
              <button
                className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                disabled={busy === snapshot.id || !snapshot.publishable}
                onClick={() => void publishSnapshot(snapshot.id)}
              >
                <Check size={15} />{" "}
                {source.lifecycle_status === "active"
                  ? translate("Подтвердить публикацию")
                  : translate("Одобрить для активации")}
              </button>
            </div>
          </div>
        ))}
    </article>
  );
}
