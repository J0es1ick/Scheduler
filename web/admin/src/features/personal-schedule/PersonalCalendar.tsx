import { translate, formatLocale } from "../../i18n";
import { classNames } from "../../../../shared/classNames";
import styles from "./PersonalCalendar.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import personalUIStyles from "../personal-shared/PersonalUI.module.css";
import stateStyles from "../../ui/state/State.module.css";
import { WeekOverview } from "./week-overview/WeekOverview";
import { clearLessonSelection, discuss } from "../personal-shared/events";
import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  NotebookPen,
  Share2,
  Check,
  ChevronLeft,
  ChevronRight,
  Pencil,
  MapPin,
  RefreshCw,
  Repeat2,
  Undo2,
  UserRound,
} from "lucide-react";
import { LoadingBlock } from "../../ui";
import {
  dateLabel,
  lessonTypes,
  request,
  shiftDate,
  today,
  type Change,
  type PersonalLesson,
  type Profile,
  type Target,
} from "../personal-shared/api";
import { LessonEditor } from "./lesson-editor/LessonEditor";
import { NowNext } from "../personal-agenda/NowNext";
import { NoteEditor, type Note } from "../personal-notes/Notes";
import { usePersonalSchedule } from "./usePersonalSchedule";

export function PersonalCalendar({ profile }: { profile: Profile }) {
  const [targetID, setTargetID] = useState(() =>
    new URLSearchParams(window.location.search).get("target"),
  );
  const target = profile.targets.find((t) => t.id === targetID) ??
    profile.targets.find((t) => t.primary) ?? profile.targets[0];
  function selectTarget(id: string) {
    clearLessonSelection();
    const url = new URL(window.location.href);
    url.searchParams.set("target", id);
    window.history.replaceState(window.history.state, "", url);
    setTargetID(id);
  }
  return !target ? (
    <section className={styles["personal-empty"]}>
      <h2>{translate("Сначала выберите расписание")}</h2>
      <p>{translate("Откройте бота и завершите настройку через /start. Затем вернитесь в приложение.")}</p>
    </section>
  ) : (
    <Calendar key={target.id} target={target} aiEnabled={profile.ai_enabled !== false}>
      <div className={styles["personal-context"]}>
        <label className={styles["personal-target"]}>{translate("Расписание")}<select value={target.id} onChange={(e) => selectTarget(e.target.value)}>
            {profile.targets.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
                {t.primary ? (" " + translate("· основное")) : ""}
              </option>
            ))}
          </select>
        </label>
        <div className={styles["personal-context-meta"]}>
          <span>{target.role === "teacher" ? translate("Преподаватель") : translate("Студент")}</span>
          <strong>{target.university_name}</strong>
          <small>{translate("Время вуза ·") + " "}{target.timezone}</small>
        </div>
        {target.share_url && (
          <a
            className={classNames(
              buttonStyles["button"],
              buttonStyles["button-ghost"],
              styles["personal-share"],
            )}
            href={`https://t.me/share/url?${new URLSearchParams({ url: target.share_url, text: `${target.university_name} · ${target.name}` })}`}
            target="_blank"
            rel="noreferrer"
          >
            <Share2 size={17} />{translate("Поделиться группой")}</a>
        )}
      </div>
    </Calendar>
  );
}

function Calendar({ target, children, aiEnabled }: { target: Target; children: ReactNode; aiEnabled: boolean }) {
  const [picked, setPicked] = useState(() => new URLSearchParams(location.search).get("day") ?? "");
  function jumpTo(day: string, focus: boolean) {
    const heading = document.getElementById("personal-day-" + day);
    if (!heading) return;
    if (day !== (picked || date)) clearLessonSelection();
    const url = new URL(window.location.href);
    if (day === date) url.searchParams.delete("day");
    else url.searchParams.set("day", day);
    window.history.replaceState(window.history.state, "", url);
    setPicked(day);
    heading.scrollIntoView({
      behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
        ? "instant"
        : "smooth",
      block: "start",
    });
    if (focus) heading.focus({ preventScroll: true });
  }
  const [date, selectDate] = useState(() => {
    const value = new URLSearchParams(window.location.search).get("date") || "";
    if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return today(target.timezone);
    const parsed = new Date(`${value}T12:00:00Z`);
    return !Number.isNaN(parsed.getTime()) && parsed.toISOString().slice(0, 10) === value
      ? value
      : today(target.timezone);
  });
  function setDate(next: string) {
    const url = new URL(window.location.href);
    if (next === date) return;
    clearLessonSelection();
    url.searchParams.delete("day");
    setPicked("");
    if (next === today(target.timezone)) url.searchParams.delete("date");
    else url.searchParams.set("date", next);
    window.history.replaceState(window.history.state, "", url);
    selectDate(next);
  }
  const [noteEditing, setNoteEditing] = useState<{
    date: string;
    item: PersonalLesson;
    note?: Note;
  }>();
  const { notes, notesError, current, loading, revision, refresh } =
    usePersonalSchedule(target, date);
  const restoreDay = useRef(picked);
  useEffect(() => {
    if (!restoreDay.current || !current?.data?.days.some((day) => day.date === restoreDay.current)) return;
    document.getElementById("personal-day-" + restoreDay.current)?.scrollIntoView({ block: "start", behavior: "instant" });
    restoreDay.current = "";
  }, [current?.data]);
  const [editing, setEditing] = useState<{
    publication: string;
    date: string;
    item: PersonalLesson;
  }>();
  const [reviewing, setReviewing] = useState(false);
  const [removing, setRemoving] = useState("");
  const [actionError, setActionError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => {
    if (!notice) return;
    const timeout = window.setTimeout(() => setNotice(""), 6000);
    return () => window.clearTimeout(timeout);
  }, [notice]);
  const localToday = today(target.timezone);
  const latest = current?.data?.days
    .find((day) => day.date === editing?.date)
    ?.lessons.find(({ original }) =>
      (original.personal_key || original.ID) ===
      (editing?.item.original.personal_key || editing?.item.original.ID)
    );
  const conflict = editing && current?.data &&
    (editing.publication !== current.data.publication ||
     JSON.stringify(latest?.changes) !== JSON.stringify(editing.item.changes));
  async function remove(change: Change) {
    if (
      !window.confirm(
        `${translate("Удалить личную правку") + " "}${change.scope === "day" ? (translate("на") + " ") + dateLabel(change.valid_from) : (translate("с") + " ") + dateLabel(change.valid_from) + (" " + translate("до") + " ") + dateLabel(change.valid_to)}${translate("? Остальные правки сохранятся.")}`,
      )
    )
      return;
    setRemoving(change.id);
    setActionError("");
    try {
      await request(`changes/${encodeURIComponent(change.id)}?version=${change.version}`, "DELETE");
      refresh();
      setNotice(translate("Правка удалена"));
    } catch (error) {
      setActionError(error instanceof Error ? error.message : translate("Не удалось удалить"));
    } finally {
      setRemoving("");
    }
  }
  async function resolveReview(action: "keep" | "discard") {
    const schedule = current?.data;
    if (!schedule?.review) return;
    if (
      action === "discard" &&
      !window.confirm(
        translate("Сбросить правки, затронутые обновлением? После этого вы сможете настроить занятия заново."),
      )
    )
      return;
    setReviewing(true);
    setActionError("");
    try {
      await request("review", "POST", {
        target_id: target.id,
        publication: schedule.publication,
        action,
        versions: Object.fromEntries(schedule.review.items.map((item) => [item.id, item.version])),
      });
      refresh();
      setNotice(
        action === "keep"
          ? translate("Правки перенесены на совпавшие слоты. Несовпавшие правки сброшены.")
          : translate("Правки сброшены. Можно настроить занятия заново."),
      );
    } catch (error) {
      setActionError(error instanceof Error ? error.message : translate("Не удалось согласовать правки"));
    } finally {
      setReviewing(false);
    }
  }
  return (
    <>
      <div className={styles["summary"]}>
        {children}
        <NowNext target={target} revision={revision} />
      </div>
      {notesError && (
        <p role="status" className={personalUIStyles["personal-note"]}>{translate("Не удалось загрузить заметки к занятиям.")}{" "}
          <button
            className={buttonStyles["text-button"]}
            onClick={refresh}
          >{translate("Повторить")}</button>
        </p>
      )}
      <div className={styles["personal-calendar-controls"]}>
        <nav className={styles["personal-date-nav"]} aria-label={translate("Период расписания")}>
          <div className={styles["personal-period-picker"]}>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
              aria-label={translate("Предыдущие 7 дней")}
              onClick={() => setDate(shiftDate(date, -7))}
            >
              <ChevronLeft size={18} />
            </button>
            <label>{translate("Начиная с")}<input
                aria-label={translate("Начиная с")}
                type="date"
                value={date}
                onChange={(e) => {
                  if (/^\d{4}-\d{2}-\d{2}$/.test(e.target.value)) setDate(e.target.value);
                }}
              />
            </label>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
              aria-label={translate("Следующие 7 дней")}
              onClick={() => setDate(shiftDate(date, 7))}
            >
              <ChevronRight size={18} />
            </button>
          </div>
          <div className={styles["personal-period-actions"]}>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
              onClick={() => {
                if (date === localToday) jumpTo(localToday, false);
                else setDate(localToday);
              }}
            >{translate("Сегодня")}</button>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
              aria-label={translate("Обновить расписание")}
              disabled={loading}
              onClick={refresh}
            >
              <RefreshCw
                size={17}
                className={loading ? stateStyles["is-loading"] : undefined}
                aria-hidden="true"
              />
              <span>{translate("Обновить")}</span>
            </button>
          </div>
        </nav>
        {current?.data && current.data.days.length > 1 && (
          <nav className={styles["personal-week-strip"]} aria-label={translate("Дни недели")}>
            {current.data.days.map((day) => (
              <button
                key={day.date}
                aria-label={`${translate("Перейти к") + " "}${dateLabel(day.date)}`}
                aria-current={day.date === localToday ? "date" : undefined}
                data-selected={
                  day.date === (current.data?.days.some((d) => d.date === picked) ? picked : date)
                }
                onClick={(event) => jumpTo(day.date, event.detail === 0)}
              >
                <span>
                  {new Date(`${day.date}T12:00:00`).toLocaleDateString(formatLocale, {
                    weekday: "short",
                  })}
                </span>
                <strong>{Number(day.date.slice(-2))}</strong>
                <i
                  className={
                    day.lessons.some((lesson) => !lesson.cancelled)
                      ? stateStyles["has-lessons"]
                      : undefined
                  }
                  aria-hidden="true"
                />
              </button>
            ))}
          </nav>
        )}
      </div>
      <div
        role="status"
        aria-live="polite"
        className={styles["personal-notice"]}
        data-visible={!!notice}
      >
        {notice && (
          <>
            <Check size={18} aria-hidden="true" />
            <span>{notice}</span>
          </>
        )}
      </div>
      {actionError && (
        <p role="alert" className={personalUIStyles["personal-error"]}>
          {actionError}
        </p>
      )}
      {current?.error && (
        <p role="alert" className={personalUIStyles["personal-error"]}>
          {current.error}{" "}
          <button className={buttonStyles["text-button"]} onClick={refresh}>{translate("Повторить загрузку")}</button>
        </p>
      )}
      {!current?.data && loading && (
        <div className={styles["personal-schedule-loading"]}>
          <LoadingBlock rows={3} />
        </div>
      )}
      {current?.data && (
        <>
          <div className={styles["weekInfo"]}>
            <div className={styles["personal-patterns"]}>
              {current.data?.patterns?.map((pattern) => (
                <details
                  className={styles["personal-pattern"]}
                  key={`${pattern.group_id}:${pattern.semester_id}`}
                >
                  <summary>
                    <Repeat2 size={16} aria-hidden="true" />
                    <strong>
                      {target.role === "teacher" ? `${pattern.group_name} · ` : ""}
                      {{
                        weekly: translate("Недельное"),
                        biweekly: translate("Двухнедельное"),
                        individual: translate("Индивидуальное"),
                      }[pattern.kind] || translate("Индивидуальное")}{" "}{translate("расписание")}</strong>
                    <ChevronRight size={16} aria-hidden="true" />
                  </summary>
                  <p>
                    {pattern.from && pattern.to
                      ? `${translate("Повторы подтверждены с") + " "}${dateLabel(pattern.from)}${" " + translate("по") + " "}${dateLabel(pattern.to)}`
                      : translate("Длительный повтор недель не подтверждён")}
                    {pattern.exceptions ? `${" " + translate("· недель с отличиями:") + " "}${pattern.exceptions}` : ""}
                  </p>
                </details>
              ))}
            </div>
            {current.data.days.length > 1 && (
              <WeekOverview days={current.data.days} onPick={(day) => jumpTo(day, true)} />
            )}
          </div>
          {current.data?.review && (
            <section className={styles["personal-review"]} aria-label={translate("Согласование правок")}>
              <h2>{translate("Вуз обновил расписание")}</h2>
              <p>{translate("Ваши правки приостановлены. Можно перенести их на занятия в тех же слотах: группа, день, время и подгруппа должны совпасть. Предмет и преподаватель в новом расписании могут отличаться.")}</p>
              <p>{translate("Совпало занятий:") + " "}{current.data.review.kept}{translate(". Нет однозначного совпадения:")}{" "}
                {current.data.review.dropped}.
              </p>
              <ul>
                {current.data.review.items.map((item) => (
                  <li key={item.id}>
                    {item.subject || translate("Занятие")}{" " + translate("· перенести:") + " "}{item.kept}{translate(", сбросить:") + " "}{item.dropped}
                  </li>
                ))}
              </ul>
              <div className={styles["personal-review-actions"]}>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
                  disabled={reviewing || !!removing}
                  onClick={() => void resolveReview("keep")}
                >{translate("Сохранить в совпавших слотах")}</button>
                <button
                  className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                  disabled={reviewing || !!removing}
                  onClick={() => void resolveReview("discard")}
                >{translate("Сбросить затронутые правки")}</button>
              </div>
            </section>
          )}
          <div className={styles["personal-days"]} aria-busy={loading} key={date}>
            {current.data?.days.map((day) => (
              <section key={day.date} className={styles["personal-day"]}>
                <h2 id={`personal-day-${day.date}`} tabIndex={-1}>
                  <span>
                    {new Date(day.date + "T12:00:00").toLocaleDateString(formatLocale, {
                      weekday: "long",
                    })}
                  </span>
                  {dateLabel(day.date)}
                  {day.date === localToday && (
                    <small className={styles["personal-today"]}>{translate("Сегодня")}</small>
                  )}
                </h2>
                <div className={styles["personal-day-lessons"]}>
                  {!day.lessons.length ? (
                    <p className={personalUIStyles["personal-empty-day"]}>
                      {current.data?.freshness && !current.data.freshness.LastSuccess
                        ? translate("Расписание ещё не опубликовано")
                        : translate("Занятий нет")}
                    </p>
                  ) : (
                    [...day.lessons]
                      .sort((a, b) => a.lesson.TimeStart.localeCompare(b.lesson.TimeStart))
                      .map((item) => (
                        <article
                          className={classNames(
                            styles["personal-lesson"],
                            item.cancelled ? stateStyles["is-cancelled"] : undefined,
                          )}
                          data-type={item.lesson.Type}
                          key={item.original.ID}
                        >
                          <div className={styles["personal-time"]}>
                            <strong>{item.lesson.TimeStart}</strong>
                            <span>{item.lesson.TimeEnd}</span>
                          </div>
                          <div className={styles["personal-lesson-copy"]}>
                            <small>
                              {lessonTypes[item.lesson.Type] || translate("Занятие")}
                              {item.group_name && target.role === "teacher"
                                ? ` · ${item.group_name}`
                                : ""}
                              {item.lesson.Subgroup ? `${" " + translate("· подгруппа") + " "}${item.lesson.Subgroup}` : ""}
                            </small>
                            <h3>{item.lesson.Subject}</h3>
                            <p>
                              <UserRound size={14} aria-hidden="true" />
                              {item.lesson.Teacher || translate("Преподаватель не указан")}
                            </p>
                            <p>
                              <MapPin size={14} aria-hidden="true" />
                              {item.lesson.Room
                                ? `${translate("Аудитория") + " "}${item.lesson.Room}`
                                : translate("Аудитория не указана")}
                            </p>
                            {item.changes.length > 0 && (
                              <span className={personalUIStyles["personal-tag"]}>
                                {item.cancelled ? translate("Отменено для вас") : translate("Личная правка")}
                              </span>
                            )}
                          </div>
                          <div className={styles["personal-lesson-actions"]}>
                            {aiEnabled && (
                              <button
                                className={classNames(
                                  buttonStyles.button,
                                  buttonStyles["button-ghost"],
                                )}
                                onClick={() =>
                                  discuss({
                                    target: target.id,
                                    date: day.date,
                                    lesson: item.original.personal_key || item.original.ID,
                                    label:
                                      item.lesson.Subject +
                                      " · " +
                                      dateLabel(day.date) +
                                      " · " +
                                      item.lesson.TimeStart,
                                  })
                                }
                              >{translate("Обсудить с AI")}</button>
                            )}
                            <button
                              className={classNames(
                                buttonStyles["button"],
                                buttonStyles["button-ghost"],
                              )}
                              disabled={loading}
                              onClick={() => setNoteEditing({ date: day.date, item })}
                            >
                              <NotebookPen size={16} />{translate("Заметка")}</button>
                            <button
                              className={classNames(
                                buttonStyles["button"],
                                buttonStyles["button-ghost"],
                                styles["personal-edit"],
                              )}
                              aria-label={`${translate("Изменить") + " "}${item.lesson.Subject}, ${dateLabel(day.date)}`}
                              disabled={loading || !!current.data?.review || reviewing}
                              onClick={() =>
                                setEditing({
                                  date: day.date,
                                  item,
                                  publication: current.data?.publication || "",
                                })
                              }
                            >
                              <Pencil size={16} aria-hidden="true" />
                              <span>{translate("Изменить")}</span>
                            </button>
                          </div>
                          {notes
                            .filter(
                              (note) =>
                                !note.completed &&
                                note.target_id === target.id &&
                                (note.current_date || note.lesson_date.slice(0, 10)) === day.date &&
                                (note.current_lesson_id === item.original.ID ||
                                  note.lesson_id ===
                                    (item.original.personal_key || item.original.ID)),
                            )
                            .map((note) => (
                              <button
                                className={styles["personal-attached-note"]}
                                key={note.id}
                                onClick={() => setNoteEditing({ date: day.date, item, note })}
                              >
                                <NotebookPen size={14} />
                                <span>{note.body}</span>
                                {note.due_date && <small>{translate("до") + " "}{dateLabel(note.due_date)}</small>}
                              </button>
                            ))}
                        </article>
                      ))
                  )}
                </div>
              </section>
            ))}
          </div>
          <details className={styles["personal-changes"]}>
            <summary>
              <Undo2 size={18} aria-hidden="true" />
              <span>{translate("Мои правки ·") + " "}{current.data?.changes.length || 0}</span>
              <ChevronRight size={18} aria-hidden="true" />
            </summary>
            <p className={personalUIStyles["personal-note"]}>{translate("Правка даты важнее правки семестра. Удалите правку, чтобы вернуть данные вуза или предыдущее правило. Правки снятых с публикации занятий хранятся здесь.")}</p>
            {current.data?.changes.map((change) => {
              const lesson = current.data?.days
                .flatMap((d) => d.lessons)
                .find((l) => (l.original.personal_key || l.original.ID) === change.lesson_id);
              return (
                <article key={change.id}>
                  <div>
                    <strong>
                      {lesson?.original.Subject ||
                        change.patch.subject ||
                        translate("Занятие вне выбранного периода")}
                    </strong>
                    <p>
                      {dateLabel(change.valid_from)}
                      {change.scope !== "day" ? ` — ${dateLabel(change.valid_to)}` : ""}{" "}
                      {change.needs_review ? (" " + translate("· ожидает согласования")) : ""}
                      {change.scope === "selected"
                        ? `${" " + translate("· выбранных дат:") + " "}${change.occurrences?.length || 0}`
                        : ""}
                      ·{" "}
                      {change.cancelled
                        ? translate("Отмена")
                        : Object.keys(change.patch)
                            .map(
                              (field) =>
                                ({
                                  subject: translate("предмет"),
                                  teacher: translate("преподаватель"),
                                  room: translate("аудитория"),
                                  type: translate("тип"),
                                  time_start: translate("начало"),
                                  time_end: translate("окончание"),
                                })[field] || field,
                            )
                            .join(", ") || translate("Без отмены")}
                    </p>
                  </div>
                  <button
                    className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                    disabled={!!removing || reviewing}
                    aria-label={`${translate("Удалить правку") + " "}${dateLabel(change.valid_from)}`}
                    onClick={() => void remove(change)}
                  >
                    <Undo2 size={16} />
                    {removing === change.id ? translate("Удаление…") : translate("Удалить")}
                  </button>
                </article>
              );
            })}
          </details>
        </>
      )}
      {noteEditing && (
        <NoteEditor
          note={noteEditing.note}
          selection={noteEditing.note ? undefined : { target: target.id, ...noteEditing }}
          onClose={() => setNoteEditing(undefined)}
          onSaved={() => {
            setNoteEditing(undefined);
            refresh();
            setNotice(translate("Заметка сохранена"));
          }}
        />
      )}
      {editing && (
        <LessonEditor
          key={`${editing.date}:${editing.item.original.ID}`}
          {...editing}
          target={target.id}
          conflict={!!conflict}
          latest={latest}
          onRebase={() => {
            if (latest && current?.data)
              setEditing({ ...editing, publication: current.data.publication, item: latest });
          }}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined);
            refresh();
            setNotice(translate("Правка сохранена. Расписание в боте тоже обновлено."));
          }}
        />
      )}
    </>
  );
}
