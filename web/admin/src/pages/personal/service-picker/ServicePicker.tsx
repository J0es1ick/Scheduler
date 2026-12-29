import { translate } from "../../../i18n";
import { ArrowUpRight, CalendarDays, Shield } from "lucide-react";
import { ScheduleContours } from "../../../features/personal-shared/ScheduleContours";
import styles from "./ServicePicker.module.css";

export function ServicePicker({ onPersonal }: { onPersonal: () => void }) {
  return (
    <section className={styles.picker} aria-labelledby="service-title">
      <h1 id="service-title">{translate("Куда перейдём?")}</h1>
      <div className={styles.options}>
        <button type="button" className={styles.personal} onClick={onPersonal}>
          <ScheduleContours />
          <CalendarDays className={styles.icon} aria-hidden="true" />
          <strong>{translate("Личное расписание")}</strong>
          <span>{translate("Ваши занятия, заметки и напоминания")}</span>
          <ArrowUpRight className={styles.arrow} aria-hidden="true" />
        </button>
        <a href="/#/editor">
          <Shield className={styles.icon} aria-hidden="true" />
          <strong>{translate("Админка")}</strong>
          <span>{translate("Общее расписание, источники и пользователи")}</span>
          <ArrowUpRight className={styles.arrow} aria-hidden="true" />
        </a>
      </div>
    </section>
  );
}
