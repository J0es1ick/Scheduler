import { translate } from "../../i18n";
import { classNames } from "../../../../shared/classNames";
import styles from "./SourcesPage.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import dialogStyles from "../../ui/dialog/Dialog.module.css";
import { ShieldAlert } from "lucide-react";
import { DialogPortal } from "../../ui";
import type { GroupIdentityConflict, SourceView } from "../../shared/model";

export function IdentityConflictDialog({
  source,
  conflict,
  resolution,
  busy,
  onCancel,
  onConfirm,
}: {
  source: SourceView;
  conflict: GroupIdentityConflict;
  resolution: "rename" | "new_group";
  busy: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const rename = resolution === "rename";
  return (
    <DialogPortal>
      <div className={dialogStyles["dialog-backdrop"]} role="presentation">
        <section
          className={classNames(dialogStyles["confirm-dialog"], styles["identity-conflict-dialog"])}
          role="dialog"
          aria-modal="true"
          aria-labelledby="identity-conflict-title"
        >
          <span className={dialogStyles["dialog-warning-icon"]}>
            <ShieldAlert size={19} />
          </span>
          <h2 id="identity-conflict-title">
            {rename ? translate("Подтвердить переименование?") : translate("Создать новую группу?")}
          </h2>
          <p>{translate("Источник") + " "}{source.university_name}{" " + translate("использовал ID")}{" "}
            <strong>{conflict.external_group_id}</strong>{" " + translate("сначала для «")}{conflict.existing_name}{translate("», а теперь для «")}{conflict.incoming_name}».
          </p>
          {rename ? (
            <p className={dialogStyles["dialog-note"]}>{translate("Название существующей группы изменится. Все её подписки, настройки чатов, ручные правки и история останутся привязаны к той же группе.")}</p>
          ) : (
            <p className={dialogStyles["dialog-note"]}>
              «{conflict.existing_name}{translate("» сохранится как отдельная старая группа вместе с подписками и ручными правками. Для «")}{conflict.incoming_name}{translate("» будет создана новая группа.")}</p>
          )}
          <p>{translate("После подтверждения Scheduler сразу повторит обновление источника.")}</p>
          <div className={dialogStyles["dialog-actions"]}>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
              disabled={busy}
              data-dialog-dismiss
              onClick={onCancel}
            >{translate("Отмена")}</button>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
              disabled={busy}
              onClick={onConfirm}
            >
              {busy
                ? translate("Применение…")
                : rename
                  ? translate("Да, это переименование")
                  : translate("Да, создать новую")}
            </button>
          </div>
        </section>
      </div>
    </DialogPortal>
  );
}
