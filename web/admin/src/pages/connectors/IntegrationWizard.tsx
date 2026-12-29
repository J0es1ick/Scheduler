import { classNames } from "../../../../shared/classNames";
import styles from "./ConnectorsPage.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import stateStyles from "../../ui/state/State.module.css";
import dialogStyles from "../../ui/dialog/Dialog.module.css";
import formStyles from "../../ui/form/Form.module.css";
import { useUnsavedChanges } from "../../shared/hooks/useUnsavedChanges";
import { useMemo, useState } from "react";
import {
  ArrowLeft,
  ArrowRight,
  Braces,
  CloudDownload,
  FileJson,
  Plus,
  ServerCog,
  ShieldCheck,
  X,
} from "lucide-react";
import { api } from "../../shared/api";
import { DialogPortal, LoadingBlock, type ToastMessage } from "../../ui";
import type { ConnectorCredentials, IntegrationMode, ManagedParserCatalogItem } from "../../shared/model";
import { modeLabels } from "./labels";

type Draft = {
  integration_mode: IntegrationMode;
  parser_id: string;
  declarative_url: string;
  update_interval: number;
  university_id: string;
  university_name: string;
  university_full_name: string;
  schedule_url: string;
  timezone: string;
  locale: string;
  display_name: string;
  description: string;
  maintainer_name: string;
  maintainer_url: string;
};

const emptyDraft: Draft = {
  integration_mode: "managed_parser",
  parser_id: "",
  declarative_url: "",
  update_interval: 3600,
  university_id: "",
  university_name: "",
  university_full_name: "",
  schedule_url: "",
  timezone: "Europe/Moscow",
  locale: "ru-RU",
  display_name: "",
  description: "",
  maintainer_name: "",
  maintainer_url: "",
};

export function IntegrationWizard({
  catalog,
  catalogLoading,
  onClose,
  onCreated,
  notify,
}: {
  catalog: ManagedParserCatalogItem[];
  catalogLoading: boolean;
  onClose: () => void;
  onCreated: (credentials?: ConnectorCredentials) => Promise<void>;
  notify: (text: string, tone?: ToastMessage["tone"]) => void;
}) {
  const [step, setStep] = useState(1);
  const [draft, setDraft] = useState<Draft>(emptyDraft);
  const confirmClose = useUnsavedChanges(
    JSON.stringify(draft) !== JSON.stringify(emptyDraft),
  );
  const close = () => {
    if (confirmClose()) onClose();
  };
  const [busy, setBusy] = useState(false);
  const selected = catalog.find(
    (item) => item.manifest.parser_id === draft.parser_id,
  );
  const validInstitution = Boolean(
    draft.university_id && draft.university_name && draft.display_name,
  );
  const canContinue =
    step === 1
      ? true
      : step === 2
        ? draft.integration_mode !== "managed_parser" ||
          Boolean(selected && !selected.connected)
        : step === 3
          ? draft.integration_mode === "managed_parser"
            ? Boolean(selected)
            : validInstitution &&
              (draft.integration_mode !== "declarative_pull" ||
                Boolean(draft.declarative_url))
          : true;
  const rows = useMemo(
    () => [
      ["Способ", modeLabels[draft.integration_mode]],
      [
        "Учебное заведение",
        selected?.manifest.institution.name ??
          `${draft.university_name} (${draft.university_id})`,
      ],
      [
        "Обновление",
        `каждые ${Math.round((selected?.manifest.update_interval ?? draft.update_interval) / 60)} мин.`,
      ],
      [
        "Исполнение",
        draft.integration_mode === "external_push"
          ? "на стороне владельца"
          : "в Scheduler",
      ],
    ],
    [draft, selected],
  );

  function field(name: keyof Draft, label: string, placeholder = "") {
    return (
      <label>
        <span>{label}</span>
        <input
          value={String(draft[name])}
          placeholder={placeholder}
          onChange={(event) =>
            setDraft((current) => ({
              ...current,
              [name]:
                name === "update_interval"
                  ? Number(event.target.value)
                  : event.target.value,
            }))
          }
        />
      </label>
    );
  }

  async function create() {
    setBusy(true);
    try {
      const result = await api.createConnector(draft);
      notify(
        draft.integration_mode === "external_push"
          ? "Интеграция создана. Сохраните закрытый ключ"
          : "Интеграция создана в черновиках",
      );
      await onCreated(result.credentials);
    } catch (error) {
      notify(
        error instanceof Error
          ? error.message
          : "Не удалось создать интеграцию",
        "error",
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <DialogPortal>
      <div className={dialogStyles["dialog-backdrop"]} role="presentation">
        <section
          className={styles["connector-wizard"]}
          role="dialog"
          aria-modal="true"
          aria-labelledby="connector-wizard-title"
        >
          <header>
            <div>
              <span>Шаг {step} из 4</span>
              <h2 id="connector-wizard-title">Подключение расписания</h2>
            </div>
            <button data-dialog-dismiss onClick={close} aria-label="Закрыть">
              <X size={19} />
            </button>
          </header>
          <div className={classNames(styles["wizard-progress"], styles["wizard-progress-four"])}>
            <i className={step >= 1 ? stateStyles["active"] : undefined} />
            <i className={step >= 2 ? stateStyles["active"] : undefined} />
            <i className={step >= 3 ? stateStyles["active"] : undefined} />
            <i className={step >= 4 ? stateStyles["active"] : undefined} />
          </div>
          {step === 1 && (
            <div className={styles["wizard-fields"]}>
              <p>Выберите, кто будет запускать получение расписания.</p>
              <div className={styles["integration-mode-picker"]}>
                <button
                  className={draft.integration_mode === "managed_parser" ? stateStyles["is-selected"] : undefined}
                  onClick={() =>
                    setDraft((current) => ({
                      ...current,
                      integration_mode: "managed_parser",
                    }))
                  }
                >
                  <ServerCog size={22} />
                  <strong>Управляемый парсер</strong>
                  <span>
                    Рекомендуется. Автор передаёт код, Scheduler запускает его
                    сам.
                  </span>
                </button>
                <button
                  className={draft.integration_mode === "declarative_pull" ? stateStyles["is-selected"] : undefined}
                  onClick={() =>
                    setDraft((current) => ({
                      ...current,
                      integration_mode: "declarative_pull",
                    }))
                  }
                >
                  <FileJson size={22} />
                  <strong>JSON по HTTPS</strong>
                  <span>Источник уже отдаёт полный Schedule Snapshot v1.</span>
                </button>
                <button
                  className={draft.integration_mode === "external_push" ? stateStyles["is-selected"] : undefined}
                  onClick={() =>
                    setDraft((current) => ({
                      ...current,
                      integration_mode: "external_push",
                    }))
                  }
                >
                  <CloudDownload size={22} />
                  <strong>Внешний сервер</strong>
                  <span>
                    Владелец сам запускает парсер и отправляет снимки.
                  </span>
                </button>
              </div>
            </div>
          )}
          {step === 2 && (
            <div className={styles["wizard-fields"]}>
              {draft.integration_mode === "managed_parser" ? (
                <>
                  <p>
                    Выберите парсер, уже прошедший review и включённый в эту
                    сборку Scheduler.
                  </p>
                  {catalogLoading ? (
                    <LoadingBlock rows={2} />
                  ) : (
                    <div className={styles["managed-parser-picker"]}>
                      {catalog.map((item) => (
                        <button
                          disabled={item.connected}
                          className={draft.parser_id === item.manifest.parser_id ? stateStyles["is-selected"] : undefined}
                          key={item.manifest.parser_id}
                          onClick={() =>
                            setDraft((current) => ({
                              ...current,
                              parser_id: item.manifest.parser_id,
                            }))
                          }
                        >
                          <Braces size={19} />
                          <span>
                            <strong>{item.manifest.display_name}</strong>
                            <small>{item.manifest.description}</small>
                            <em>
                              v{item.manifest.version} ·{" "}
                              {item.connected ? "уже подключён" : "доступен"}
                            </em>
                          </span>
                        </button>
                      ))}
                    </div>
                  )}
                </>
              ) : (
                <>
                  <p>Создайте стабильную карточку учебного заведения.</p>
                  <div className={formStyles["form-grid"]}>
                    {field("university_id", "Slug", "university")}
                    {field("university_name", "Короткое название")}
                    {field("university_full_name", "Полное название")}
                    {field(
                      "schedule_url",
                      "Официальная страница расписания",
                      "https://…",
                    )}
                    {field("timezone", "Часовой пояс IANA")}
                    {field("locale", "Локаль")}
                  </div>
                </>
              )}
            </div>
          )}
          {step === 3 && (
            <div className={styles["wizard-fields"]}>
              {draft.integration_mode === "managed_parser" && selected ? (
                <div className={styles["wizard-summary"]}>
                  <p>
                    Код хранится в репозитории проекта. После создания
                    переведите интеграцию в тестирование и запустите первый
                    снимок.
                  </p>
                  <div>
                    <span>Парсер</span>
                    <strong>{selected.manifest.display_name}</strong>
                  </div>
                  <div>
                    <span>Контракт</span>
                    <strong>{selected.manifest.contract_version}</strong>
                  </div>
                  <div>
                    <span>Ответственный</span>
                    <strong>
                      {selected.manifest.maintainer_name ||
                        "сообщество проекта"}
                    </strong>
                  </div>
                </div>
              ) : (
                <>
                  <p>
                    {draft.integration_mode === "declarative_pull"
                      ? "Укажите HTTPS endpoint с готовым Schedule Snapshot v1. Внутренние и локальные адреса заблокированы."
                      : "Укажите владельца внешнего коннектора. После создания будет выпущен одноразово показываемый ключ."}
                  </p>
                  <div className={formStyles["form-grid"]}>
                    {draft.integration_mode === "declarative_pull" &&
                      field(
                        "declarative_url",
                        "URL снимка",
                        "https://schedule.example/snapshot.json",
                      )}
                    {field("display_name", "Название интеграции")}
                    {field("maintainer_name", "Ответственный")}
                    {field("maintainer_url", "Ссылка на проект или автора")}
                    {field("description", "Краткое описание")}
                    {field("update_interval", "Интервал, секунд", "3600")}
                  </div>
                </>
              )}
            </div>
          )}
          {step === 4 && (
            <div className={styles["wizard-summary"]}>
              <p>
                {draft.integration_mode === "external_push"
                  ? "Закрытый Ed25519-ключ будет показан один раз."
                  : "Первый запуск создаст тестовый снимок без автоматической публикации."}
              </p>
              {rows.map(([label, value]) => (
                <div key={label}>
                  <span>{label}</span>
                  <strong>{value}</strong>
                </div>
              ))}
              <div className={styles["wizard-safety"]}>
                <ShieldCheck size={18} />
                <span>
                  Любой способ использует одинаковые проверки структуры,
                  сравнение с последней доверенной версией и карантин аномалий.
                </span>
              </div>
            </div>
          )}
          <footer>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
              onClick={() =>
                step === 1 ? close() : setStep((value) => value - 1)
              }
            >
              <ArrowLeft size={15} /> {step === 1 ? "Отмена" : "Назад"}
            </button>
            {step < 4 ? (
              <button
                className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                disabled={!canContinue}
                onClick={() => setStep((value) => value + 1)}
              >
                Продолжить <ArrowRight size={15} />
              </button>
            ) : (
              <button
                className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                disabled={busy}
                onClick={() => void create()}
              >
                <Plus size={15} /> {busy ? "Создание…" : "Создать интеграцию"}
              </button>
            )}
          </footer>
        </section>
      </div>
    </DialogPortal>
  );
}
