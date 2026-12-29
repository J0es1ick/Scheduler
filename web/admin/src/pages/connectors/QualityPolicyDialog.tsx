import { classNames } from "../../../../shared/classNames";
import styles from "./ConnectorsPage.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import dialogStyles from "../../ui/dialog/Dialog.module.css";
import formStyles from "../../ui/form/Form.module.css";
import { useUnsavedChanges } from "../../shared/hooks/useUnsavedChanges";
import { useState } from "react";
import { Check, X } from "lucide-react";
import { api } from "../../shared/api";
import { DialogPortal, type ToastMessage } from "../../ui";
import type { ConnectorClient, SourceQualityPolicy } from "../../shared/model";

export function QualityPolicyDialog({
  connector,
  onClose,
  onSaved,
  notify,
}: {
  connector: ConnectorClient;
  onClose: () => void;
  onSaved: () => Promise<void>;
  notify: (text: string, tone?: ToastMessage["tone"]) => void;
}) {
  const [policy, setPolicy] = useState<SourceQualityPolicy>(
    connector.quality_policy,
  );
  const confirmClose = useUnsavedChanges(
    JSON.stringify(policy) !== JSON.stringify(connector.quality_policy),
  );
  const close = () => {
    if (confirmClose()) onClose();
  };
  const [busy, setBusy] = useState(false);
  function numericField(
    name: keyof SourceQualityPolicy,
    label: string,
    step: string,
  ) {
    return (
      <label>
        <span>{label}</span>
        <input
          type="number"
          min="0"
          max={name.includes("ratio") ? "10" : undefined}
          step={step}
          value={String(policy[name])}
          onChange={(event) =>
            setPolicy((current) => ({
              ...current,
              [name]: Number(event.target.value),
            }))
          }
        />
      </label>
    );
  }
  async function save() {
    setBusy(true);
    try {
      await api.updateConnector(connector.id, { quality_policy: policy });
      notify("Правила проверки снимков сохранены");
      await onSaved();
    } catch (error) {
      notify(
        error instanceof Error ? error.message : "Не удалось сохранить правила",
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
          className={classNames(styles["connector-wizard"], styles["quality-policy-dialog"])}
          role="dialog"
          aria-modal="true"
        >
          <header>
            <div>
              <span>{connector.university_name}</span>
              <h2>Правила качества снимка</h2>
            </div>
            <button
              data-dialog-dismiss
              disabled={busy}
              onClick={close}
              aria-label="Закрыть"
            >
              <X size={19} />
            </button>
          </header>
          <p>
            Снимок, выходящий за эти границы, попадёт в карантин и не заменит
            рабочее расписание без проверки.
          </p>
          <div className={formStyles["form-grid"]}>
            {numericField("minimum_groups", "Минимум групп", "1")}
            {numericField("minimum_lessons", "Минимум занятий", "1")}
            {numericField(
              "maximum_group_drop_ratio",
              "Допустимое уменьшение групп (0.3 = 30%)",
              "0.05",
            )}
            {numericField(
              "maximum_group_growth_ratio",
              "Допустимый рост групп",
              "0.05",
            )}
            {numericField(
              "maximum_lesson_drop_ratio",
              "Допустимое уменьшение занятий",
              "0.05",
            )}
            {numericField(
              "maximum_lesson_growth_ratio",
              "Допустимый рост занятий",
              "0.05",
            )}
          </div>
          <label className={styles["quality-policy-toggle"]}>
            <input
              type="checkbox"
              checked={policy.allow_empty}
              onChange={(event) =>
                setPolicy((current) => ({
                  ...current,
                  allow_empty: event.target.checked,
                }))
              }
            />
            <span>Разрешить публикацию полностью пустого расписания</span>
          </label>
          <footer>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
              disabled={busy}
              data-dialog-dismiss
              onClick={close}
            >
              Отмена
            </button>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
              disabled={busy}
              onClick={() => void save()}
            >
              <Check size={15} /> {busy ? "Сохранение…" : "Сохранить правила"}
            </button>
          </footer>
        </section>
      </div>
    </DialogPortal>
  );
}
