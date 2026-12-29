import { number } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import styles from "./DataPage.module.css";
import stateStyles from "../../ui/state/State.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import dialogStyles from "../../ui/dialog/Dialog.module.css";
import { AlertTriangle, Trash2 } from "lucide-react";
import { DialogPortal } from "../../ui";
import type { GroupView } from "../../shared/model";

export type GroupAction = "activate" | "deactivate" | "delete";

export function GroupLifecycleStatus({ group }: { group: GroupView }) {
  if (group.is_active) {
    return (
      <span className={classNames(styles["group-lifecycle"], stateStyles["is-active"])}>
        <strong>Активна</strong>
        <span>есть в актуальном снимке</span>
      </span>
    );
  }
  if (group.manually_disabled) {
    return (
      <span className={classNames(styles["group-lifecycle"], stateStyles["is-manual"])}>
        <strong>Отключена вручную</strong>
        <span>
          {group.source_active
            ? "источник продолжает публиковать"
            : "источник больше не публикует"}
        </span>
      </span>
    );
  }
  return (
    <span className={classNames(styles["group-lifecycle"], stateStyles["is-archived"])}>
      <strong>Неактивна</strong>
      <span>нет в актуальном снимке</span>
    </span>
  );
}

export function GroupLifecycleDialog({
  group,
  action,
  busy,
  onCancel,
  onConfirm,
}: {
  group: GroupView;
  action: GroupAction;
  busy: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const deleting = action === "delete";
  const activating = action === "activate";
  return (
    <DialogPortal>
      <div className={dialogStyles["dialog-backdrop"]} role="presentation">
        <section
          className={classNames(dialogStyles["confirm-dialog"], styles["group-lifecycle-dialog"])}
          role="dialog"
          aria-modal="true"
          aria-labelledby="group-lifecycle-title"
        >
          <span
            className={deleting ? dialogStyles["dialog-danger-icon"] : dialogStyles["dialog-warning-icon"]}
          >
            {deleting ? <Trash2 size={19} /> : <AlertTriangle size={19} />}
          </span>
          <h2 id="group-lifecycle-title">
            {deleting
              ? `Удалить группу ${group.name}?`
              : activating
                ? `Включить группу ${group.name}?`
                : `Отключить группу ${group.name}?`}
          </h2>
          {deleting ? (
            <>
              <p>
                Группа отсутствует в последнем снимке источника. Она и её
                рабочие данные будут удалены без возможности восстановления.
              </p>
              <div className={styles["group-impact-summary"]}>
                <span>{number.format(group.lesson_count)} занятий</span>
                <span>{number.format(group.subscription_count)} подписок</span>
                <span>
                  {number.format(group.default_group_count)} основных групп
                </span>
                <span>{number.format(group.chat_count)} групповых чатов</span>
                <span>{number.format(group.override_count)} ручных правок</span>
              </div>
              <p className={dialogStyles["dialog-note"]}>
                Подписки будут удалены, пользователи потеряют выбор основной
                группы, а настройки связанных чатов — очищены. Исторические
                снимки и журнал аудита сохранятся.
              </p>
            </>
          ) : activating ? (
            <p>
              Ручное отключение будет снято. Группа снова появится у
              пользователей, потому что она присутствует в актуальном снимке.
            </p>
          ) : (
            <>
              <p>
                Группа исчезнет из поиска и расписания пользователей, даже если
                источник продолжит её публиковать.
              </p>
              <p className={dialogStyles["dialog-note"]}>
                Занятия, подписки, ручные правки и настройки чатов сохранятся.
                Группу можно будет включить позднее.
              </p>
            </>
          )}
          <div className={dialogStyles["dialog-actions"]}>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
              disabled={busy}
              data-dialog-dismiss
              onClick={onCancel}
            >
              Отмена
            </button>
            <button
              className={classNames(buttonStyles["button"], deleting ? buttonStyles["button-danger"] : buttonStyles["button-primary"])}
              disabled={busy}
              onClick={onConfirm}
            >
              {busy
                ? "Применение…"
                : deleting
                  ? "Удалить навсегда"
                  : activating
                    ? "Включить"
                    : "Отключить"}
            </button>
          </div>
        </section>
      </div>
    </DialogPortal>
  );
}
