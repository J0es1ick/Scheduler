import { translate } from "../../../i18n";
import { classNames } from "../../../../../shared/classNames";
import dialogStyles from "../../../ui/dialog/Dialog.module.css";
import styles from "./LessonDialog.module.css";
import layoutStyles from "../../../ui/layout/Layout.module.css";
import buttonStyles from "../../../ui/button/Button.module.css";
import formStyles from "../../../ui/form/Form.module.css";
import calendarPreviewStyles from "../calendar-preview/CalendarPreview.module.css";
import { type FormEvent, useMemo, useState } from "react";
import { useUnsavedChanges } from "../../../shared/hooks/useUnsavedChanges";
import { Check, X } from "lucide-react";
import { api } from "../../../shared/api";
import { DialogPortal } from "../../../ui";
import type { EditorLesson, SemesterOption } from "../../../shared/model";
import { days, formFromLesson, lessonTypes, type LessonForm, weekLabels } from "../model";
import { ManualReview } from "./ManualReview";

export function LessonDialog({
  lesson,
  conflict,
  onRebase,
  day,
  semesters,
  busy,
  onClose,
  onSave,
}: {
  lesson: EditorLesson | null;
  conflict?: EditorLesson | null;
  onRebase: () => void;
  day: number;
  semesters: SemesterOption[];
  busy: boolean;
  onClose: () => void;
  onSave: (form: LessonForm) => Promise<void>;
}) {
  const [form, setForm] = useState<LessonForm>(() =>
    formFromLesson(lesson, day, semesters),
  );
  const [preview, setPreview] = useState<string[] | null>(null);
  const [previewError, setPreviewError] = useState("");
  const [previewBusy, setPreviewBusy] = useState(false);
  const [previewFrom, setPreviewFrom] = useState(() =>
    (
      lesson?.valid_from ??
      semesters[0]?.start_date ??
      new Date().toISOString()
    ).slice(0, 10),
  );
  const [reviewing, setReviewing] = useState(false);
  const initial = useMemo(
    () => JSON.stringify(formFromLesson(lesson, day, semesters)),
    [lesson, day, semesters],
  );
  const dirty = JSON.stringify(form) !== initial;

  const canClose = useUnsavedChanges(dirty);

  function patch<K extends keyof LessonForm>(key: K, value: LessonForm[K]) {
    setPreview(null);
    setForm((current) => ({ ...current, [key]: value }));
  }

  const semester = semesters.find((item) => item.id === form.semester_id);
  const customCycle =
    form.week_type === "every" && !!form.recurrence?.cycle_length;
  function repetition(value: string) {
    const anchor =
      (semester?.start_date ?? new Date().toISOString()).slice(0, 10) +
      "T00:00:00Z";
    setPreview(null);
    setForm((current) => ({
      ...current,
      week_type:
        value === "cycle" ? "every" : (value as EditorLesson["week_type"]),
      recurrence:
        value === "cycle"
          ? { cycle_length: 3, cycle_weeks: [1], anchor_date: anchor }
          : value === "odd" || value === "even"
            ? {
                cycle_length: 2,
                cycle_weeks: [value === "odd" ? 1 : 2],
                anchor_date: anchor,
              }
            : {},
    }));
  }
  async function calculateDates() {
    setPreviewBusy(true);
    setPreviewError("");
    setPreview(null);
    try {
      setPreview(
        (
          await api.previewEditorLesson(
            {
              ...form,
              group_id: lesson?.group_id ?? "",
              subject: form.subject || translate("Предпросмотр"),
            },
            previewFrom,
            112,
            lesson?.id,
          )
        ).dates,
      );
    } catch (error) {
      setPreviewError(
        error instanceof Error ? error.message : translate("Не удалось рассчитать даты"),
      );
    } finally {
      setPreviewBusy(false);
    }
  }
  function close() {
    if (!canClose()) return;
    onClose();
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    setReviewing(true);
  }

  return (
    <DialogPortal>
      <div className={dialogStyles["dialog-backdrop"]} role="presentation">
        <section
          className={styles["lesson-dialog"]}
          role="dialog"
          aria-modal="true"
          aria-labelledby="lesson-dialog-title"
        >
          <header>
            <div>
              <span className={layoutStyles["eyebrow"]}>
                {lesson ? translate("Редактирование") : translate("Новое занятие")}
              </span>
              <h2 id="lesson-dialog-title">
                {lesson ? lesson.subject : days[form.day_of_week - 1]}
              </h2>
              {lesson?.base_lesson_id && (
                <p>{translate("Правка сохранится поверх версии с сайта.")}</p>
              )}
            </div>
            <button
              className={dialogStyles["dialog-close"]}
              data-dialog-dismiss
              onClick={close}
              aria-label={translate("Закрыть")}
            >
              <X size={18} />
            </button>
          </header>

          {conflict !== undefined && (
            <div className={styles["conflict-comparison"]} role="alert">
              <strong>{translate("Запись изменилась на сервере. Ваш ввод сохранён.")}</strong>
              {conflict ? (
                <>
                  <table>
                    <thead>
                      <tr>
                        <th>{translate("Поле")}</th>
                        <th>{translate("Ваш вариант")}</th>
                        <th>{translate("На сервере")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {(
                        [
                          "subject",
                          "teacher",
                          "room",
                          "time_start",
                          "time_end",
                          "week_type",
                          "recurrence",
                        ] as const
                      ).map((key) => (
                        <tr key={key}>
                          <th>
                            {
                              {
                                subject: translate("Предмет"),
                                teacher: translate("Преподаватель"),
                                room: translate("Аудитория"),
                                time_start: translate("Начало"),
                                time_end: translate("Конец"),
                                week_type: translate("Повторение"),
                                recurrence: translate("Цикл"),
                              }[key]
                            }
                          </th>
                          <td>
                            {typeof form[key] === "object"
                              ? JSON.stringify(form[key])
                              : form[key]}
                          </td>
                          <td>
                            {typeof conflict[key] === "object"
                              ? JSON.stringify(conflict[key])
                              : conflict[key]}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  <button
                    type="button"
                    className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                    onClick={() => {
                      onRebase();
                      setReviewing(false);
                    }}
                  >{translate("Сравнение выполнено — продолжить с моим вводом")}</button>
                </>
              ) : (
                <p>{translate("Занятие удалено. Закройте редактор и обновите расписание.")}</p>
              )}
            </div>
          )}
          {reviewing ? (
            <ManualReview
              form={form}
              busy={busy || conflict !== undefined}
              onBack={() => setReviewing(false)}
              onConfirm={() => onSave(form)}
            />
          ) : (
            <form onSubmit={submit}>
              <div className={formStyles["form-grid"]}>
                <label className={classNames(formStyles["field"], styles["field-wide"])}>
                  <span>{translate("Предмет")}</span>
                  <input
                    required
                    maxLength={300}
                    value={form.subject}
                    onChange={(event) => patch("subject", event.target.value)}
                    placeholder={translate("Название дисциплины")}
                  />
                </label>
                <label className={formStyles["field"]}>
                  <span>{translate("Тип занятия")}</span>
                  <select
                    value={form.type}
                    onChange={(event) => patch("type", event.target.value)}
                  >
                    {lessonTypes.map(([value, label]) => (
                      <option key={value} value={value}>
                        {label}
                      </option>
                    ))}
                  </select>
                </label>
                <label className={formStyles["field"]}>
                  <span>{translate("Семестр")}</span>
                  <select
                    value={form.semester_id}
                    onChange={(event) =>
                      patch("semester_id", event.target.value)
                    }
                    required
                  >
                    {semesters.map((semester) => (
                      <option key={semester.id} value={semester.id}>
                        {semester.name}
                      </option>
                    ))}
                  </select>
                </label>
                <label className={formStyles["field"]}>
                  <span>{translate("Повторение")}</span>
                  <select
                    value={customCycle ? "cycle" : form.week_type}
                    onChange={(event) => repetition(event.target.value)}
                  >
                    {Object.entries(weekLabels).map(([value, label]) => (
                      <option key={value} value={value}>
                        {label}
                      </option>
                    ))}
                    <option value="cycle">{translate("Произвольный цикл")}</option>
                  </select>
                </label>
                {form.week_type !== "date" && (
                  <div className={classNames(formStyles["field"], styles["field-wide"], styles["recurrence-summary"])}>
                    <span>{translate("Начало отсчёта недель:")}{" "}
                      {(
                        form.recurrence?.anchor_date ??
                        semester?.start_date ??
                        "—"
                      ).slice(0, 10)}
                    </span>
                    {!form.recurrence?.cycle_length &&
                      lesson &&
                      form.week_type !== "every" && (
                        <small>{translate("Историческое правило: первая дата")}{" "}
                          {form.valid_from || translate("по семестру")}{translate(". Оно сохранится при изменении реквизитов.")}</small>
                      )}
                    {customCycle && (
                      <>
                        <label>{translate("Длина цикла (недель)")}<input
                            type="number"
                            min={2}
                            max={16}
                            required
                            value={form.recurrence?.cycle_length ?? 3}
                            onChange={(event) =>
                              patch("recurrence", {
                                ...form.recurrence,
                                cycle_length: Number(event.target.value),
                                cycle_weeks: (
                                  form.recurrence?.cycle_weeks ?? [1]
                                ).filter(
                                  (week) => week <= Number(event.target.value),
                                ),
                              })
                            }
                          />
                        </label>
                        <fieldset>
                          <legend>{translate("Недели с занятиями")}</legend>
                          {Array.from(
                            { length: form.recurrence?.cycle_length ?? 3 },
                            (_, index) => index + 1,
                          ).map((week) => (
                            <label key={week}>
                              <input
                                type="checkbox"
                                checked={
                                  form.recurrence?.cycle_weeks?.includes(
                                    week,
                                  ) ?? false
                                }
                                onChange={(event) =>
                                  patch("recurrence", {
                                    ...form.recurrence,
                                    cycle_weeks: event.target.checked
                                      ? [
                                          ...(form.recurrence?.cycle_weeks ??
                                            []),
                                          week,
                                        ].sort((a, b) => a - b)
                                      : form.recurrence?.cycle_weeks?.filter(
                                          (value) => value !== week,
                                        ),
                                  })
                                }
                              />
                              {week}
                            </label>
                          ))}
                        </fieldset>
                      </>
                    )}
                    {!!form.recurrence?.cycle_length && (
                      <label>{translate("Начало отсчёта")}<input
                          type="date"
                          required
                          value={
                            form.recurrence.anchor_date?.slice(0, 10) ?? ""
                          }
                          onChange={(event) =>
                            patch("recurrence", {
                              ...form.recurrence,
                              anchor_date: event.target.value + "T00:00:00Z",
                            })
                          }
                        />
                      </label>
                    )}
                  </div>
                )}
                {form.week_type === "date" ? (
                  <label className={formStyles["field"]}>
                    <span>{translate("Дата занятия")}</span>
                    <input
                      type="date"
                      required
                      value={form.special_date}
                      onChange={(event) =>
                        patch("special_date", event.target.value)
                      }
                    />
                  </label>
                ) : (
                  <label className={formStyles["field"]}>
                    <span>{translate("День недели")}</span>
                    <select
                      value={form.day_of_week}
                      onChange={(event) =>
                        patch("day_of_week", Number(event.target.value))
                      }
                    >
                      {days.map((name, index) => (
                        <option key={name} value={index + 1}>
                          {name}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                <label className={formStyles["field"]}>
                  <span>{translate("Начало")}</span>
                  <input
                    type="time"
                    required
                    value={form.time_start}
                    onChange={(event) =>
                      patch("time_start", event.target.value)
                    }
                  />
                </label>
                <label className={formStyles["field"]}>
                  <span>{translate("Окончание")}</span>
                  <input
                    type="time"
                    required
                    value={form.time_end}
                    onChange={(event) => patch("time_end", event.target.value)}
                  />
                </label>
                {form.week_type !== "date" && (
                  <>
                    <label className={formStyles["field"]}>
                      <span>{translate("Действует с")}</span>
                      <input
                        type="date"
                        value={form.valid_from}
                        onChange={(event) =>
                          patch("valid_from", event.target.value)
                        }
                      />
                    </label>
                    <label className={formStyles["field"]}>
                      <span>{translate("Действует до")}</span>
                      <input
                        type="date"
                        value={form.valid_to}
                        onChange={(event) =>
                          patch("valid_to", event.target.value)
                        }
                      />
                    </label>
                  </>
                )}
                <label className={classNames(formStyles["field"], styles["field-wide"])}>
                  <span>{translate("Преподаватель")}</span>
                  <input
                    maxLength={200}
                    value={form.teacher}
                    onChange={(event) => patch("teacher", event.target.value)}
                    placeholder={translate("Фамилия и инициалы")}
                  />
                </label>
                <label className={formStyles["field"]}>
                  <span>{translate("Аудитория")}</span>
                  <input
                    maxLength={100}
                    value={form.room}
                    onChange={(event) => patch("room", event.target.value)}
                    placeholder={translate("Например, А-305")}
                  />
                </label>
                <label className={formStyles["field"]}>
                  <span>{translate("Подгруппа")}</span>
                  <select
                    value={form.subgroup}
                    onChange={(event) =>
                      patch("subgroup", Number(event.target.value))
                    }
                  >
                    <option value={0}>{translate("Вся группа")}</option>
                    <option value={1}>{translate("Подгруппа 1")}</option>
                    <option value={2}>{translate("Подгруппа 2")}</option>
                    <option value={3}>{translate("Подгруппа 3")}</option>
                  </select>
                </label>
              </div>
              <div className={calendarPreviewStyles["calendar-preview"]}>
                <label className={formStyles["field"]}>
                  <span>{translate("Просмотр дат за 112 дней, начиная с")}</span>
                  <input
                    type="date"
                    value={previewFrom}
                    onChange={(event) => {
                      setPreviewFrom(event.target.value);
                      setPreview(null);
                    }}
                  />
                </label>
                <button
                  type="button"
                  className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                  disabled={previewBusy}
                  onClick={() => void calculateDates()}
                >
                  {previewBusy ? translate("Рассчитываем…") : translate("Рассчитать даты занятий")}
                </button>
                {previewError && <p role="alert">{previewError}</p>}
                {preview && (
                  <p role="status">
                    {preview.length
                      ? preview.join(" · ")
                      : translate("В выбранном диапазоне занятий нет")}
                  </p>
                )}
              </div>
              <footer>
                <span>
                  {dirty ? translate("Есть несохранённые изменения") : translate("Изменений нет")}
                </span>
                <div className={dialogStyles["dialog-actions"]}>
                  <button
                    type="button"
                    className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                    data-dialog-dismiss
                    onClick={close}
                  >{translate("Отмена")}</button>
                  <button
                    className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                    disabled={busy || !form.subject.trim()}
                  >
                    <Check size={16} />{" " + translate("Проверить изменения")}</button>
                </div>
              </footer>
            </form>
          )}
        </section>
      </div>
    </DialogPortal>
  );
}
