import { translate } from "../../../../i18n";
import { useState } from "react";
import { Bell, ChevronLeft, ChevronRight, MapPin, PencilLine, Check } from "lucide-react";
import { PreviewEditor, type Edit, type Sample } from "./preview-editor/PreviewEditor";
import styles from "./SchedulePreview.module.css";

const days = [translate("Понедельник"), translate("Вторник"), translate("Среда"), translate("Четверг"), translate("Пятница")];
const slots = [
  ["08:00", "09:30", translate("Лекция")],
  ["09:50", "11:20", translate("Практика")],
  ["12:10", "13:40", translate("Лабораторная")],
];
const student = [
  [translate("Высшая математика"), translate("А-203"), translate("Павлова Е. А.")],
  [translate("Иностранный язык"), translate("Б-401"), translate("Смирнов А. В.")],
  [translate("Программирование"), translate("А-312"), translate("Орлова Н. В.")],
  [translate("Физика"), translate("В-204"), translate("Соколов А. П.")],
  [translate("Информатика"), translate("Б-110"), translate("Орлова Н. В.")],
];
const teacher = [
  [translate("Высшая математика"), translate("А-203"), translate("ИВТ-21, ИВТ-22")],
  [translate("Математический анализ"), translate("А-102"), translate("ПИ-11")],
  [translate("Теория вероятностей"), translate("Б-315"), translate("ИВТ-31")],
  [translate("Линейная алгебра"), translate("Б-201"), translate("ПИ-21")],
  [translate("Дискретная математика"), translate("А-210"), translate("ИВТ-22")],
];

export function SchedulePreview() {
  const [teaching, setTeaching] = useState(false);
  const [day, setDay] = useState(0);
  const [daily, setDaily] = useState(true);
  const [edits, setEdits] = useState<Record<string, Edit | undefined>>({});
  const [editing, setEditing] = useState<{ key: string; source: HTMLButtonElement; sample: Sample }>();
  const subjects = teaching ? teacher : student;
  return (
    <div className={styles["public-hero-product"]} aria-label={translate("Пример расписания")} data-surface-light>
      <div className={styles.roles} data-teaching={teaching} role="group" aria-label={translate("Пример для роли")}>
        <button aria-pressed={!teaching} onClick={() => setTeaching(false)}>{translate("Студент")}</button>
        <button aria-pressed={teaching} onClick={() => setTeaching(true)}>{translate("Преподаватель")}</button>
      </div>
      <div className={styles.date}>
        <div key={day} aria-live="polite">
          <strong>{days[day]}</strong>
          <span>{teaching ? translate("Павлова Елена Андреевна") : translate("Группа ИВТ-21")}</span>
        </div>
        <button
          aria-label={translate("Предыдущий день")}
          onClick={() => setDay((day + days.length - 1) % days.length)}
        >
          <ChevronLeft size={18} />
        </button>
        <button aria-label={translate("Следующий день")} onClick={() => setDay((day + 1) % days.length)}>
          <ChevronRight size={18} />
        </button>
      </div>
      <div key={Number(teaching) + "-" + day} className={styles.lessons}>
        {slots.map(([start, end, type], index) => {
          const [subject, room, name] = subjects[(day + index) % subjects.length];
          const key = [teaching, day, index].join("-");
          const edit = edits[key];
          const sample = { subject, day: days[day], time: start + " — " + end, room, name, teaching };
          return (
            <article key={start} data-edited={!!edit} data-cancelled={edit?.cancelled}>
              <div>
                <time>{start}</time>
                <small>{end}</small>
              </div>
              <div>
                <span>{edit?.cancelled ? translate("Отменено для вас") : type}</span>
                <h3>{subject}</h3>
                <small>
                  <MapPin size={13} />
                  <span>
                    {edit?.room ?? room} · {edit?.name ?? name}
                  </span>
                </small>
              </div>
              <button
                type="button"
                className={styles.edit}
                aria-haspopup="dialog"
                aria-label={translate("Изменить занятие «") + subject + "»"}
                title={translate("Попробовать личную правку")}
                onClick={(event) => setEditing({ key, source: event.currentTarget, sample })}
              >
                {edit ? <Check size={16} /> : <PencilLine size={16} />}
              </button>
            </article>
          );
        })}
      </div>
      <button
        className={styles.reminder}
        role="switch"
        aria-checked={daily}
        onClick={() => setDaily(!daily)}
      >
        <Bell size={17} />{" " + translate("Каждый день в 07:00") + " "}<i />
      </button>
      {editing && (
        <PreviewEditor
          sample={editing.sample}
          source={editing.source}
          edit={edits[editing.key]}
          onClose={() => setEditing(undefined)}
          onApply={(value) => {
            setEdits((prev) => ({ ...prev, [editing.key]: value }));
            setEditing(undefined);
          }}
        />
      )}
    </div>
  );
}
