import { translate } from "../../i18n";
import { classNames } from "../../../../shared/classNames";
import buttonStyles from "../../ui/button/Button.module.css";
import dialogStyles from "../../ui/dialog/Dialog.module.css";
import { Trash2 } from "lucide-react";
import { DialogPortal } from "../../ui";
import type { SourceView } from "../../shared/model";

export function DeleteSourceDialog({
  source,
  busy,
  onCancel,
  onConfirm,
}: {
  source: SourceView;
  busy: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  return (
    <DialogPortal>
      <div className={dialogStyles["dialog-backdrop"]} role="presentation">
        <section
          className={dialogStyles["confirm-dialog"]}
          role="dialog"
          aria-modal="true"
          aria-labelledby="delete-source-title"
        >
          <span className={dialogStyles["dialog-danger-icon"]}>
            <Trash2 size={19} />
          </span>
          <h2 id="delete-source-title">{translate("Архивировать источник") + " "}{source.university_name}?
          </h2>
          <p>{translate("Источник перестанет запускаться и исчезнет из рабочего списка. Настройки, история запусков, диагностика и снимки сохранятся.")}</p>
          <p className={dialogStyles["dialog-note"]}>{translate("Уже опубликованные группы и занятия останутся в базе и перестанут автоматически обновляться. Источник можно восстановить на вкладке «Архив».")}</p>
          <div className={dialogStyles["dialog-actions"]}>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
              disabled={busy}
              data-dialog-dismiss
              onClick={onCancel}
            >{translate("Отмена")}</button>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-danger"])}
              disabled={busy}
              onClick={onConfirm}
            >
              <Trash2 size={15} /> {busy ? translate("Архивация…") : translate("Перенести в архив")}
            </button>
          </div>
        </section>
      </div>
    </DialogPortal>
  );
}
