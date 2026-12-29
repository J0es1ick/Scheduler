import { translate } from "../../../i18n";
import { classNames } from "../../../../../shared/classNames";
import dialogStyles from "../../../ui/dialog/Dialog.module.css";
import styles from "./LessonDialog.module.css";
import buttonStyles from "../../../ui/button/Button.module.css";
import { Check } from "lucide-react";
import { days, type LessonForm, weekLabels } from "../model";

export function ManualReview({
  form,
  busy,
  onBack,
  onConfirm,
}: {
  form: LessonForm;
  busy: boolean;
  onBack: () => void;
  onConfirm: () => Promise<void>;
}) {
  return (
    <div className={styles["manual-review"]}>
      <div className={styles["manual-review-notice"]}>
        <Check size={18} />
        <div>
          <strong>{translate("Подтвердите применение ручной версии")}</strong>
          <p>{translate("После подтверждения бот начнёт использовать эту запись вместо данных источника.")}</p>
        </div>
      </div>
      <dl>
        <div>
          <dt>{translate("Повторение")}</dt>
          <dd>
            {form.recurrence?.cycle_length
              ? `${translate("Цикл") + " "}${form.recurrence.cycle_length}${translate(": недели") + " "}${form.recurrence.cycle_weeks?.join(", ")}${translate("; отсчёт") + " "}${form.recurrence.anchor_date?.slice(0, 10)}`
              : weekLabels[form.week_type]}
          </dd>
        </div>
        <div>
          <dt>{translate("Предмет")}</dt>
          <dd>{form.subject}</dd>
        </div>
        <div>
          <dt>{translate("Когда")}</dt>
          <dd>
            {form.week_type === "date"
              ? form.special_date
              : days[form.day_of_week - 1]}{" "}
            · {form.time_start}–{form.time_end}
          </dd>
        </div>
        <div>
          <dt>{translate("Преподаватель")}</dt>
          <dd>{form.teacher || translate("Не указан")}</dd>
        </div>
        <div>
          <dt>{translate("Аудитория")}</dt>
          <dd>{form.room || translate("Не указана")}</dd>
        </div>
      </dl>
      <div className={dialogStyles["dialog-actions"]}>
        <button
          type="button"
          className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
          disabled={busy}
          onClick={onBack}
        >{translate("Вернуться к форме")}</button>
        <button
          type="button"
          className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
          disabled={busy}
          onClick={() => void onConfirm()}
        >
          <Check size={16} /> {busy ? translate("Применяем…") : translate("Подтвердить и применить")}
        </button>
      </div>
    </div>
  );
}
