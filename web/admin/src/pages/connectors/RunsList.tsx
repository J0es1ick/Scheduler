import { translate } from "../../i18n";
import runStatusStyles from "../../ui/run-status/RunStatus.module.css";
import { formatDateTime } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import styles from "./ConnectorsPage.module.css";
import { LoadingBlock } from "../../ui";
import type { ConnectorRun } from "../../shared/model";

export function RunsList({
  items,
  loading,
}: {
  items?: ConnectorRun[];
  loading: boolean;
}) {
  if (loading) return <LoadingBlock rows={2} />;
  if (!items?.length)
    return (
      <div className={styles["connector-empty-run"]}>{translate("Снимки ещё не отправлялись.")}</div>
    );
  return (
    <div className={styles["connector-runs"]}>
      {items.slice(0, 10).map((run) => (
        <div key={run.run_id}>
          <span
            className={classNames(runStatusStyles["run-dot"], runStatusStyles[`run-${run.status === "superseded" ? translate("Заменён новой публикацией") : run.status}`])}
          />
          <div>
            <strong>{run.external_snapshot_id}</strong>
            <span>
              {formatDateTime(run.received_at)} · {run.group_count}{" " + translate("групп ·")}{" "}
              {run.lesson_count}{" " + translate("занятий")}</span>
            {run.error && <p>{run.error}</p>}
          </div>
          <b>
            {run.status === "superseded"
              ? translate("Заменён новой публикацией")
              : run.status}
          </b>
        </div>
      ))}
    </div>
  );
}
