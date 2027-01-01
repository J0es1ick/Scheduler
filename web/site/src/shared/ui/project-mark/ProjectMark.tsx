import { translate } from "../../../i18n";
import { SchedulerMark } from "../../../../../shared/brand/SchedulerMark";
import styles from "./ProjectMark.module.css";

export function ProjectMark() {
  return (
    <a className={styles["public-brand"]} href="#about" aria-label={translate("Scheduler — главная")}>
      <SchedulerMark />
      <strong>Scheduler</strong>
    </a>
  );
}
