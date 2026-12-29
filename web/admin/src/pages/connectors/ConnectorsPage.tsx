import { formatDateTime } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import styles from "./ConnectorsPage.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import tabsStyles from "../../ui/tabs/Tabs.module.css";
import stateStyles from "../../ui/state/State.module.css";
import tableStyles from "../../ui/table/Table.module.css";
import statusPillStyles from "../../ui/status/StatusPill.module.css";
import dialogStyles from "../../ui/dialog/Dialog.module.css";
import { useViewState } from "../../shared/hooks/useViewState";
import { useState } from "react";
import {
  CloudDownload,
  ExternalLink,
  FileJson,
  KeyRound,
  PlugZap,
  Plus,
  RefreshCw,
  ServerCog,
  SlidersHorizontal,
  TestTube2,
  X,
} from "lucide-react";
import { api } from "../../shared/api";
import {
  DialogPortal,
  EmptyBlock,
  ErrorBlock,
  LoadingBlock,
  SectionTitle,
  type ToastMessage,
} from "../../ui";
import { useRemote } from "../../shared/hooks";
import type {
  ConnectorClient,
  ConnectorCredentials,
  ConnectorRun,
  ConnectorStatus,
  SnapshotPreview,
} from "../../shared/model";
import { modeLabels, statusLabels } from "./labels";
import { ConnectorActions } from "./ConnectorActions";
import { RunsList } from "./RunsList";
import { IntegrationWizard } from "./IntegrationWizard";
import { CredentialsDialog } from "./CredentialsDialog";
import { QualityPolicyDialog } from "./QualityPolicyDialog";

export function ConnectorsPage({
  notify,
}: {
  notify: (text: string, tone?: ToastMessage["tone"]) => void;
}) {
  const connectors = useRemote(() => api.connectors(), []);
  const catalog = useRemote(() => api.connectorCatalog(), []);
  const [activation, setActivation] = useState<{
    item: ConnectorClient;
    preview: SnapshotPreview;
  } | null>(null);
  const [wizardOpen, setWizardOpen] = useState(false);
  const [credentials, setCredentials] = useState<ConnectorCredentials | null>(
    null,
  );
  const [runs, setRuns] = useState<Record<string, ConnectorRun[]>>({});
  const [expanded, setExpanded] = useState("");
  const [busy, setBusy] = useState("");
  const [policyTarget, setPolicyTarget] = useState<ConnectorClient | null>(
    null,
  );
  const [listView, setListView] = useViewState<
    "working" | "draft" | "archived"
  >("connectors:list", "working");

  const allConnectors = connectors.data ?? [];
  const draftConnectors = allConnectors.filter(
    (item) => item.status === "draft",
  );
  const archivedConnectors = allConnectors.filter(
    (item) => item.status === "archived",
  );
  const workingConnectors = allConnectors.filter(
    (item) => item.status !== "draft" && item.status !== "archived",
  );
  const visibleConnectors =
    listView === "draft"
      ? draftConnectors
      : listView === "archived"
        ? archivedConnectors
        : workingConnectors;

  async function reloadAll() {
    await Promise.all([connectors.reload(), catalog.reload()]);
  }

  async function transition(
    item: ConnectorClient,
    status: ConnectorStatus,
    preview?: SnapshotPreview,
  ) {
    setBusy(item.id);
    try {
      if (status === "active" && !preview) {
        setActivation({
          item,
          preview: await api.connectorActivation(item.id),
        });
        return;
      }
      await api.updateConnector(item.id, {
        status,
        ...(preview
          ? {
              snapshot_id: preview.snapshot_id,
              expected_current_snapshot_id: preview.current_snapshot_id,
            }
          : {}),
      });
      setActivation(null);
      notify(`Состояние изменено: ${statusLabels[status]}`);
      await reloadAll();
      if (expanded === item.id && item.integration_mode === "external_push")
        await loadRuns(item.id);
    } catch (error) {
      notify(
        error instanceof Error
          ? error.message
          : "Не удалось изменить состояние",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  async function runTest(item: ConnectorClient) {
    setBusy(item.id);
    try {
      await api.syncSource(item.data_source_id);
      notify("Тестовый запуск начат. Снимок появится в разделе «Источники»");
    } catch (error) {
      notify(
        error instanceof Error ? error.message : "Не удалось запустить тест",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  async function loadRuns(id: string) {
    try {
      const items = await api.connectorRuns(id);
      setRuns((current) => ({ ...current, [id]: items }));
    } catch (error) {
      notify(
        error instanceof Error
          ? error.message
          : "Не удалось загрузить отправки",
        "error",
      );
    }
  }

  async function toggleRuns(id: string) {
    const next = expanded === id ? "" : id;
    setExpanded(next);
    if (next && !runs[id]) await loadRuns(id);
  }

  async function rotateKey(id: string) {
    if (!window.confirm("Старый ключ перестанет работать сразу. Продолжить?"))
      return;
    setBusy(id);
    try {
      const result = await api.rotateConnectorKey(id);
      setCredentials(result.credentials);
      notify("Ключ заменён. Сохраните новый закрытый ключ");
      await reloadAll();
    } catch (error) {
      notify(
        error instanceof Error ? error.message : "Не удалось заменить ключ",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  return (
    <div className={classNames(layoutStyles["page-stack"], styles["connectors-page"])}>
      <div className={layoutStyles["page-intro"]}>
        <div>
          <h2>Интеграции расписаний</h2>
          <p>
            Scheduler может сам запускать принятый парсер, забирать готовый JSON
            или принимать подписанные снимки от внешнего сервера.
          </p>
        </div>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
          onClick={() => setWizardOpen(true)}
        >
          <Plus size={16} /> Подключить источник
        </button>
      </div>

      <div className={styles["integration-mode-summary"]}>
        <article>
          <ServerCog size={19} />
          <div>
            <strong>Управляемый парсер</strong>
            <span>
              Основной путь: код проходит review, запуск и мониторинг берёт на
              себя Scheduler.
            </span>
          </div>
        </article>
        <article>
          <FileJson size={19} />
          <div>
            <strong>JSON по HTTPS</strong>
            <span>
              Без кода, если источник уже отдаёт Schedule Snapshot v1.
            </span>
          </div>
        </article>
        <article>
          <CloudDownload size={19} />
          <div>
            <strong>Внешний сервер</strong>
            <span>
              Для организаций, которые хотят самостоятельно отправлять
              подписанные снимки.
            </span>
          </div>
        </article>
      </div>

      <nav className={tabsStyles["lifecycle-tabs"]} aria-label="Состояние интеграций">
        <button
          className={listView === "working" ? stateStyles["is-active"] : undefined}
          onClick={() => setListView("working")}
        >
          В работе <span>{workingConnectors.length}</span>
        </button>
        <button
          className={listView === "draft" ? stateStyles["is-active"] : undefined}
          onClick={() => setListView("draft")}
        >
          Черновики <span>{draftConnectors.length}</span>
        </button>
        <button
          className={listView === "archived" ? stateStyles["is-active"] : undefined}
          onClick={() => setListView("archived")}
        >
          Архив <span>{archivedConnectors.length}</span>
        </button>
      </nav>

      <section className={classNames(layoutStyles["card-surface"], tableStyles["table-card"])}>
        <SectionTitle
          title={
            listView === "draft"
              ? "Черновики интеграций"
              : listView === "archived"
                ? "Архив интеграций"
                : "Интеграции в работе"
          }
        />
        {connectors.loading && !connectors.data ? (
          <LoadingBlock rows={4} />
        ) : connectors.error ? (
          <ErrorBlock message={connectors.error} retry={connectors.reload} />
        ) : !visibleConnectors.length ? (
          <EmptyBlock
            title={
              listView === "draft"
                ? "Черновиков нет"
                : listView === "archived"
                  ? "Архив пуст"
                  : "Рабочих интеграций пока нет"
            }
            text="Мастер предложит подходящий способ подключения и создаст тестовый контур."
          />
        ) : (
          <div className={styles["connector-list"]}>
            {visibleConnectors.map((item) => (
              <article className={styles["connector-card"]} key={item.id}>
                <header>
                  <span className={styles["connector-icon"]}>
                    {item.integration_mode === "managed_parser" ? (
                      <ServerCog size={19} />
                    ) : item.integration_mode === "declarative_pull" ? (
                      <FileJson size={19} />
                    ) : (
                      <PlugZap size={19} />
                    )}
                  </span>
                  <div>
                    <h3>{item.display_name}</h3>
                    <p>
                      {item.university_name} · {item.university_id}
                    </p>
                  </div>
                  <span className={classNames(styles["connector-status"], statusPillStyles[`status-${item.status}`])}>
                    {statusLabels[item.status]}
                  </span>
                </header>
                <div className={styles["integration-mode-badge"]}>
                  {modeLabels[item.integration_mode]}
                </div>
                {item.description && (
                  <p className={styles["connector-description"]}>{item.description}</p>
                )}
                <div className={styles["connector-facts"]}>
                  <span>
                    <strong>
                      {item.integration_mode === "external_push"
                        ? "Последний запрос"
                        : "Последний запуск"}
                    </strong>
                    {formatDateTime(item.last_seen_at)}
                  </span>
                  <span>
                    <strong>Последний снимок</strong>
                    {formatDateTime(item.last_snapshot_at)}
                  </span>
                  {item.integration_mode === "external_push" ? (
                    <>
                      <span>
                        <strong>Ключ</strong>
                        {item.key_id.slice(0, 18)}…
                      </span>
                      <span>
                        <strong>Лимит</strong>
                        {item.rate_limit_per_minute} запросов/мин.
                      </span>
                    </>
                  ) : (
                    <span>
                      <strong>Исполнение</strong>в инфраструктуре Scheduler
                    </span>
                  )}
                </div>
                <footer>
                  {item.integration_mode === "external_push" ? (
                    <button
                      className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                      onClick={() => void toggleRuns(item.id)}
                    >
                      <RefreshCw size={15} />{" "}
                      {expanded === item.id ? "Скрыть отправки" : "Отправки"}
                    </button>
                  ) : item.status === "testing" ||
                    item.status === "pending_review" ? (
                    <button
                      className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                      disabled={busy === item.id}
                      onClick={() => void runTest(item)}
                    >
                      <TestTube2 size={15} /> Запустить тест
                    </button>
                  ) : null}
                  {(item.status === "testing" ||
                    item.status === "pending_review") && (
                    <button
                      className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                      onClick={() => {
                        window.location.hash = "/sources";
                      }}
                    >
                      <ExternalLink size={15} /> Проверить снимок
                    </button>
                  )}
                  {item.integration_mode === "external_push" &&
                    item.status !== "archived" && (
                      <button
                        className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                        disabled={busy === item.id}
                        onClick={() => void rotateKey(item.id)}
                      >
                        <KeyRound size={15} /> Сменить ключ
                      </button>
                    )}
                  <button
                    className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                    disabled={busy === item.id}
                    onClick={() => setPolicyTarget(item)}
                  >
                    <SlidersHorizontal size={15} /> Правила качества
                  </button>
                  <ConnectorActions
                    item={item}
                    busy={busy === item.id}
                    onTransition={(status) => void transition(item, status)}
                  />
                </footer>
                {expanded === item.id &&
                  item.integration_mode === "external_push" && (
                    <RunsList items={runs[item.id]} loading={!runs[item.id]} />
                  )}
              </article>
            ))}
          </div>
        )}
      </section>

      {activation && (
        <DialogPortal>
          <div className={dialogStyles["dialog-backdrop"]}>
            <section
              className={styles["dialog"]}
              role="dialog"
              aria-modal="true"
              aria-labelledby="activation-title"
            >
              <header className={dialogStyles["dialog-header"]}>
                <h2 id="activation-title">Активировать и опубликовать</h2>
                <button
                  data-dialog-dismiss
                  aria-label="Закрыть"
                  disabled={!!busy}
                  onClick={() => setActivation(null)}
                >
                  <X size={20} />
                </button>
              </header>
              <div className={dialogStyles["dialog-body"]}>
                <p>
                  После подтверждения расписание сразу станет видно в боте.
                  Одобрение снимка само по себе не включает источник.
                </p>
                <p>
                  Заменяемый источник:{" "}
                  {activation.preview.current_data_source_id ||
                    "первая публикация"}
                </p>
                <table>
                  <thead>
                    <tr>
                      <th>Настройка</th>
                      <th>Сейчас</th>
                      <th>После публикации</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(
                      [
                        ["name", "Название"],
                        ["timezone", "Часовой пояс"],
                        ["schedule_url", "Сайт расписания"],
                        ["locale", "Язык"],
                      ] as const
                    ).map(([key, label]) => (
                      <tr key={key}>
                        <th>{label}</th>
                        <td>
                          {activation.preview.current_institution[key] || "—"}
                        </td>
                        <td>
                          {activation.preview.candidate_institution[key] || "—"}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                <p>
                  Группы: +{activation.preview.summary.added_groups}, −
                  {activation.preview.summary.removed_groups}, изменено{" "}
                  {activation.preview.summary.changed_groups}. Занятий:{" "}
                  {activation.preview.candidate_lesson_count}.
                </p>
                <p>
                  Снимок: {activation.preview.snapshot_id}. Если действующее
                  расписание изменится, потребуется новое сравнение.
                </p>
              </div>
              <footer className={dialogStyles["dialog-footer"]}>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-secondary"])}
                  data-dialog-dismiss
                  disabled={!!busy}
                  onClick={() => setActivation(null)}
                >
                  Отмена
                </button>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                  disabled={!!busy}
                  onClick={() =>
                    void transition(
                      activation.item,
                      "active",
                      activation.preview,
                    )
                  }
                >
                  Активировать и опубликовать
                </button>
              </footer>
            </section>
          </div>
        </DialogPortal>
      )}
      {wizardOpen && (
        <IntegrationWizard
          catalog={catalog.data ?? []}
          catalogLoading={catalog.loading}
          notify={notify}
          onClose={() => setWizardOpen(false)}
          onCreated={async (value) => {
            setWizardOpen(false);
            if (value) setCredentials(value);
            await reloadAll();
          }}
        />
      )}
      {credentials && (
        <CredentialsDialog
          value={credentials}
          onClose={() => setCredentials(null)}
          notify={notify}
        />
      )}
      {policyTarget && (
        <QualityPolicyDialog
          connector={policyTarget}
          onClose={() => setPolicyTarget(null)}
          onSaved={async () => {
            setPolicyTarget(null);
            await reloadAll();
          }}
          notify={notify}
        />
      )}
    </div>
  );
}
