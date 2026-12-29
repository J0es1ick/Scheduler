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
            {rename ? "Подтвердить переименование?" : "Создать новую группу?"}
          </h2>
          <p>
            Источник {source.university_name} использовал ID{" "}
            <strong>{conflict.external_group_id}</strong> сначала для «
            {conflict.existing_name}», а теперь для «{conflict.incoming_name}».
          </p>
          {rename ? (
            <p className={dialogStyles["dialog-note"]}>
              Название существующей группы изменится. Все её подписки, настройки
              чатов, ручные правки и история останутся привязаны к той же
              группе.
            </p>
          ) : (
            <p className={dialogStyles["dialog-note"]}>
              «{conflict.existing_name}» сохранится как отдельная старая группа
              вместе с подписками и ручными правками. Для «
              {conflict.incoming_name}» будет создана новая группа.
            </p>
          )}
          <p>
            После подтверждения Scheduler сразу повторит обновление источника.
          </p>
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
              className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
              disabled={busy}
              onClick={onConfirm}
            >
              {busy
                ? "Применение…"
                : rename
                  ? "Да, это переименование"
                  : "Да, создать новую"}
            </button>
          </div>
        </section>
      </div>
    </DialogPortal>
  );
}
