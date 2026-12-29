import { translate } from "../../i18n";
import { ScheduleContours } from "../personal-shared/ScheduleContours";
import { dayOverview, type Agenda } from "./model";
import styles from "./NowNext.module.css";
import buttonStyles from "../../ui/button/Button.module.css";

import { useEffect, useState } from "react";
import { ArrowRight, Clock3, MapPin } from "lucide-react";
import { request, today, shiftDate, dateLabel, type Target } from "../personal-shared/api";

export function NowNext({ target, revision }: { target: Target; revision: number }) {
  const [agenda, setAgenda] = useState<Agenda>();
  const [error, setError] = useState("");
  const [now, setNow] = useState(() => new Date());
  const [refresh, setRefresh] = useState(0);
  useEffect(() => {
    const clock = window.setInterval(() => setNow(new Date()), 30000);
    const reload = () => {
      if (!document.hidden) setRefresh((n) => n + 1);
    };
    document.addEventListener("visibilitychange", reload);
    return () => {
      window.clearInterval(clock);
      document.removeEventListener("visibilitychange", reload);
    };
  }, []);
  const localDay = today(target.timezone);
  useEffect(() => {
    let active = true;
    void request<Agenda>(`agenda?target=${encodeURIComponent(target.id)}`)
      .then((value) => {
        if (active) {
          setAgenda(value);
          setError("");
        }
      })
      .catch(() => {
        if (active) setError(translate("Не удалось обновить сводку."));
      });
    return () => {
      active = false;
    };
  }, [target.id, revision, refresh, localDay]);
  if (!agenda)
    return (
      <section className={styles["personal-now"]} aria-label={translate("Сейчас и дальше")}>
        <p>{error || translate("Собираем ваш день…")}</p>
        {error && (
          <button className={buttonStyles["text-button"]} onClick={() => setRefresh((n) => n + 1)}>{translate("Повторить")}</button>
        )}
      </section>
    );
  const info = dayOverview(agenda, now);
  const published = !!agenda.freshness?.LastSuccess;
  const unavailable = !published && !agenda.days.some((day) => day.lessons.length);
  return (
    <section className={styles["personal-now"]} aria-label={translate("Сейчас и дальше")}>
      <ScheduleContours />
      <div className={styles["personal-now-heading"]}>
        <span>
          <Clock3 size={16} />{" " + translate("Сейчас и дальше")}</span>
        <small>{target.timezone}</small>
      </div>
      {unavailable ? (
        <>
          <h2>{translate("Расписание ещё не опубликовано")}</h2>
          <p>{translate("Проверим занятия после обновления источника.")}</p>
        </>
      ) : (
        <>
          <div className={styles.focus}>
            {info.current.length ? (
              info.current.map((item) => (
                <div key={item.original.ID}>
                  <h2>{translate("Сейчас:") + " "}{item.lesson.Subject}</h2>
                  <p>{translate("Сейчас · до") + " "}{item.lesson.TimeEnd}
                    {target.role === "teacher" && item.group_name ? ` · ${item.group_name}` : ""}
                    {item.lesson.Room ? ` · ${item.lesson.Room}` : ""}
                  </p>
                </div>
              ))
            ) : (
              <>
                <h2>{info.remaining.length ? translate("До следующей пары") : translate("Сегодня занятий больше нет")}</h2>
                {info.wait !== null && <p>{info.wait}{" " + translate("мин.")}</p>}
              </>
            )}
          </div>
          {info.next ? (
            <div className={styles["personal-next"]}>
              <ArrowRight size={20} />
              <div>
                <small>
                  {info.next.date === info.date
                    ? translate("Следующая")
                    : info.next.date === shiftDate(info.date, 1)
                      ? translate("Завтра")
                      : dateLabel(info.next.date)}
                </small>
                <strong>
                  {info.next.lesson.TimeStart} · {info.next.lesson.Subject}
                </strong>
                <span>
                  <MapPin size={14} />
                  {info.next.lesson.Room || translate("Аудитория не указана")}
                </span>
                {target.role === "teacher" && info.next.group_name && (
                  <span>{translate("Группа") + " "}{info.next.group_name}</span>
                )}
              </div>
            </div>
          ) : (
            <p>{translate("В ближайшие семь дней занятий не найдено.")}</p>
          )}
          {info.gap !== null && (
            <p>
              {info.gap >= 0
                ? `${translate("Между занятиями") + " "}${info.gap}${" " + translate("мин.")}`
                : `${translate("Занятия пересекаются на") + " "}${-info.gap}${" " + translate("мин.")}`}
            </p>
          )}
          {info.relocation && (
            <p className={styles["personal-transfer"]}>{translate("Смена корпуса:") + " "}{info.currentRoom} → {info.nextRoom}
            </p>
          )}
          {!!info.remaining.length && (
            <p className={styles["personal-now-footer"]}>{translate("Осталось занятий:") + " "}{info.remaining.length}{" " + translate("· до") + " "}{info.lastEnd}
            </p>
          )}
        </>
      )}
      {published && agenda.freshness?.State !== "current" && (
        <p>{translate("Показана последняя доступная версия. Источник сейчас не подтверждает актуальность.")}</p>
      )}
      {error && (
        <p role="status">
          {error}{" " + translate("Показаны ранее загруженные данные.")}{" "}
          <button className={buttonStyles["text-button"]} onClick={() => setRefresh((n) => n + 1)}>{translate("Повторить")}</button>
        </p>
      )}
    </section>
  );
}
