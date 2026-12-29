import { translate } from "../../i18n";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import styles from "./SourcesPage.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import tabsStyles from "../../ui/tabs/Tabs.module.css";
import stateStyles from "../../ui/state/State.module.css";
import { RefreshCw } from "lucide-react";
import { EmptyBlock, ErrorBlock, LoadingBlock, type ToastMessage } from "../../ui";
import { SnapshotReviewDialog } from "../../features/snapshot-review/SnapshotReviewDialog";
import { useSources } from "./useSources";
import { SourceCard } from "./SourceCard";
import { IdentityConflictDialog } from "./IdentityConflictDialog";
import { DeleteSourceDialog } from "./DeleteSourceDialog";

export function SourcesPage({
  canOperate = false,
  notify,
}: {
  notify: (text: string, tone?: ToastMessage["tone"]) => void;
  canOperate?: boolean;
}) {
  const {
    activeSources, archivedSources, visibleSources, listView, setListView, data, loading, error,
    reload, reloadSources, snapshotsLoading, snapshotsError, reloadSnapshots, busy, snapshots,
    reviewing, setReviewing, publishSnapshot, rejectSnapshot, deleteTarget, setDeleteTarget,
    removeSource, identityResolution, setIdentityResolution, resolveIdentityConflict,
    controls,
  } = useSources(notify);

  if (loading && !data) return <LoadingBlock rows={5} />;
  if (error && !data) return <ErrorBlock message={error} retry={reload} />;

  return (
    <div className={classNames(layoutStyles["page-stack"], styles["sources-page"])}>
      <div className={layoutStyles["page-intro"]}>
        <div>
          <h2>{translate("Подключённые источники")}</h2>
          <p>{translate("Интервал задаёт частоту полной синхронизации каждого сайта.")}</p>
        </div>
        <button className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])} onClick={() => void reload()}>
          <RefreshCw size={16} />{" " + translate("Обновить список")}</button>
      </div>

      {error && <ErrorBlock message={error} retry={reloadSources} />}
      {snapshotsLoading && !snapshots && (
        <p role="status">{translate("Снимки расписания загружаются…")}</p>
      )}
      {snapshotsError && (
        <ErrorBlock
          message={`${translate("Снимки расписания:") + " "}${snapshotsError}`}
          retry={reloadSnapshots}
        />
      )}

      <nav className={tabsStyles["lifecycle-tabs"]} aria-label={translate("Состояние источников")}>
        <button
          className={listView === "active" ? stateStyles["is-active"] : undefined}
          type="button"
          onClick={() => setListView("active")}
        >{translate("Рабочие") + " "}<span>{activeSources.length}</span>
        </button>
        <button
          className={listView === "archived" ? stateStyles["is-active"] : undefined}
          type="button"
          onClick={() => setListView("archived")}
        >{translate("Архив") + " "}<span>{archivedSources.length}</span>
        </button>
      </nav>

      <section className={styles["source-list"]}>
        {!visibleSources.length && (
          <EmptyBlock
            title={
              listView === "archived" ? translate("Архив пуст") : translate("Рабочих источников нет")
            }
            text={
              listView === "archived"
                ? translate("Архивированные источники появятся здесь и их можно будет восстановить.")
                : translate("Подключите источник или восстановите ранее архивированный.")
            }
          />
        )}
        {visibleSources.map((source) => (
          <SourceCard
            key={source.id}
            source={source}
            canOperate={canOperate}
            controls={controls}
          />
        ))}
      </section>
      {reviewing && (
        <SnapshotReviewDialog
          snapshot={reviewing.snapshot}
          sourceName={reviewing.sourceName}
          approvalOnly={reviewing.approvalOnly}
          busy={busy === reviewing.snapshot.id}
          onClose={() => setReviewing(null)}
          onPublish={() => publishSnapshot(reviewing.snapshot.id)}
          onReject={() => rejectSnapshot(reviewing.snapshot.id)}
        />
      )}
      {deleteTarget && (
        <DeleteSourceDialog
          source={deleteTarget}
          busy={busy === deleteTarget.id}
          onCancel={() => setDeleteTarget(null)}
          onConfirm={() => void removeSource(deleteTarget)}
        />
      )}
      {identityResolution && (
        <IdentityConflictDialog
          source={identityResolution.source}
          conflict={identityResolution.conflict}
          resolution={identityResolution.resolution}
          busy={busy === identityResolution.conflict.id}
          onCancel={() => setIdentityResolution(null)}
          onConfirm={() => void resolveIdentityConflict()}
        />
      )}
    </div>
  );
}
