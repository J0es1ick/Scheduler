import { intervalLabel } from "../../shared/lib/format";
import { useViewState } from "../../shared/hooks/useViewState";
import { useState } from "react";
import { api } from "../../shared/api";
import { type ToastMessage } from "../../ui";
import { useRemote } from "../../shared/hooks";
import type { GroupIdentityConflict, ParserSnapshot, SourceView } from "../../shared/model";

export function useSources(notify: (text: string, tone?: ToastMessage["tone"]) => void) {
  const {
    data,
    loading,
    error,
    reload: reloadSources,
  } = useRemote(api.sources, []);
  const {
    data: snapshots,
    loading: snapshotsLoading,
    error: snapshotsError,
    reload: reloadSnapshots,
  } = useRemote(() => api.parserSnapshots("", ""), []);
  const [busy, setBusy] = useState("");
  const [intervalDrafts, setIntervalDrafts] = useState<Record<string, string>>(
    {},
  );
  const [reviewing, setReviewing] = useState<{
    snapshot: ParserSnapshot;
    sourceName: string;
    approvalOnly: boolean;
  } | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<SourceView | null>(null);
  const [identityResolution, setIdentityResolution] = useState<{
    source: SourceView;
    conflict: GroupIdentityConflict;
    resolution: "rename" | "new_group";
  } | null>(null);
  const [listView, setListView] = useViewState<"active" | "archived">(
    "SourcesPage:listView",
    "active",
  );

  const allSources = data ?? [];
  const activeSources = allSources.filter(
    (source) => source.lifecycle_status !== "archived",
  );
  const archivedSources = allSources.filter(
    (source) => source.lifecycle_status === "archived",
  );
  const visibleSources =
    listView === "archived" ? archivedSources : activeSources;

  async function reload() {
    await Promise.all([reloadSources(), reloadSnapshots()]);
  }

  async function sync(id: string) {
    setBusy(id);
    try {
      await api.syncSource(id);
      notify("Обновление запущено");
      window.setTimeout(() => void reload(), 800);
    } catch (caught) {
      notify(
        caught instanceof Error
          ? caught.message
          : "Не удалось запустить обновление",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  async function updateInterval(id: string, seconds: number) {
    setBusy(id);
    try {
      await api.updateSource(id, { update_interval: seconds });
      notify(`Интервал изменён: ${intervalLabel(seconds)}`);
      await reload();
    } catch (caught) {
      notify(
        caught instanceof Error
          ? caught.message
          : "Не удалось изменить интервал",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  async function toggleSource(source: SourceView) {
    const nextState = !source.is_enabled;
    setBusy(source.id);
    try {
      await api.updateSource(source.id, { is_enabled: nextState });
      notify(
        nextState
          ? "Источник включён и будет обновлён ближайшим проходом воркера"
          : "Источник отключён. Опубликованное расписание сохранено",
      );
      await reload();
    } catch (caught) {
      notify(
        caught instanceof Error
          ? caught.message
          : "Не удалось изменить состояние источника",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  async function removeSource(source: SourceView) {
    setBusy(source.id);
    try {
      await api.deleteSource(source.id);
      setDeleteTarget(null);
      notify(`Источник ${source.university_name} перенесён в архив`);
      await reload();
    } catch (caught) {
      notify(
        caught instanceof Error
          ? caught.message
          : "Не удалось архивировать источник",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  async function restoreSource(source: SourceView) {
    setBusy(source.id);
    try {
      await api.restoreSource(source.id);
      notify(
        `${source.university_name} возвращён из архива. Перед автоматическим обновлением проверьте настройки и включите источник.`,
      );
      await reload();
    } catch (caught) {
      notify(
        caught instanceof Error
          ? caught.message
          : "Не удалось восстановить источник",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  async function publishSnapshot(id: string) {
    const snapshot = snapshots?.find((item) => item.id === id);
    const source = data?.find((item) => item.id === snapshot?.data_source_id);
    const approvalOnly = source?.lifecycle_status !== "active";
    if (
      !window.confirm(
        approvalOnly
          ? "Одобрить снимок для последующей активации источника? Боевое расписание пока не изменится."
          : "Опубликовать этот снимок несмотря на обнаруженные отклонения?",
      )
    ) {
      return false;
    }
    setBusy(id);
    try {
      await api.publishParserSnapshot(
        id,
        "Отклонения проверены администратором",
      );
      notify(
        approvalOnly
          ? "Снимок одобрен. Он будет применён атомарно при активации источника"
          : "Снимок опубликован",
      );
      await reload();
      return true;
    } catch (caught) {
      notify(
        caught instanceof Error
          ? caught.message
          : approvalOnly
            ? "Не удалось одобрить снимок"
            : "Не удалось опубликовать снимок",
        "error",
      );
      return false;
    } finally {
      setBusy("");
    }
  }

  async function rejectSnapshot(id: string) {
    const reason = window.prompt("Почему снимок отклонён?");
    if (!reason?.trim()) return false;
    setBusy(id);
    try {
      await api.rejectParserSnapshot(id, reason.trim());
      notify("Снимок отклонён, рабочие данные не изменены");
      await reload();
      return true;
    } catch (caught) {
      notify(
        caught instanceof Error
          ? caught.message
          : "Не удалось отклонить снимок",
        "error",
      );
      return false;
    } finally {
      setBusy("");
    }
  }

  async function rollback(id: string) {
    if (
      !window.confirm(
        "Восстановить предыдущий опубликованный снимок? Подписчики получат уведомления о фактических изменениях.",
      )
    ) {
      return;
    }
    setBusy(id);
    try {
      await api.rollbackSource(id);
      notify("Предыдущий снимок восстановлен");
      await reload();
    } catch (caught) {
      notify(
        caught instanceof Error ? caught.message : "Не удалось выполнить откат",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  async function resolveIdentityConflict() {
    if (!identityResolution) return;
    const { source, conflict, resolution } = identityResolution;
    setBusy(conflict.id);
    let resolved = false;
    try {
      await api.resolveGroupIdentityConflict(
        source.id,
        conflict.id,
        resolution,
      );
      resolved = true;
      setIdentityResolution(null);
      try {
        await api.syncSource(source.id);
      } catch (syncError) {
        notify(
          `Решение сохранено, но обновление не запустилось: ${
            syncError instanceof Error
              ? syncError.message
              : "неизвестная ошибка"
          }. Запустите источник вручную.`,
          "error",
        );
        await reload();
        return;
      }
      notify(
        resolution === "rename"
          ? `Группа переименована в ${conflict.incoming_name}. Обновление источника запущено`
          : `Для ${conflict.incoming_name} создана отдельная группа. Обновление источника запущено`,
      );
      window.setTimeout(() => void reload(), 900);
    } catch (caught) {
      if (resolved) return;
      notify(
        caught instanceof Error
          ? caught.message
          : "Не удалось разрешить конфликт группы",
        "error",
      );
    } finally {
      setBusy("");
    }
  }

  async function commitInterval(id: string, currentSeconds: number) {
    const draft = intervalDrafts[id];
    if (draft === undefined) return;

    const minutes = Number(draft);
    if (!Number.isInteger(minutes) || minutes < 5 || minutes > 10_080) {
      notify("Интервал должен быть целым числом от 5 до 10 080 минут", "error");
      setIntervalDrafts((current) => {
        const next = { ...current };
        delete next[id];
        return next;
      });
      return;
    }

    setIntervalDrafts((current) => {
      const next = { ...current };
      delete next[id];
      return next;
    });
    const seconds = minutes * 60;
    if (seconds !== currentSeconds) await updateInterval(id, seconds);
  }

  return {
    activeSources, archivedSources, visibleSources, listView, setListView, data, loading, error,
    reload, reloadSources, snapshotsLoading, snapshotsError, reloadSnapshots, busy, snapshots,
    reviewing, setReviewing, publishSnapshot, rejectSnapshot, deleteTarget, setDeleteTarget,
    removeSource, identityResolution, setIdentityResolution, resolveIdentityConflict,
    controls: {
      busy, snapshots, intervalDrafts, setIntervalDrafts, commitInterval, sync, toggleSource,
      restoreSource, rollback, setDeleteTarget, setReviewing, setIdentityResolution,
      rejectSnapshot, publishSnapshot,
    },
  };
}

export type SourceControls = ReturnType<typeof useSources>["controls"];
