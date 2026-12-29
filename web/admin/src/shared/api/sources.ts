import { request } from "./client";
import type {
  GroupIdentityConflict,
  ParserSnapshot,
  SnapshotPreview,
  SnapshotScheduleComparison,
  SourceView,
} from "../model";

export const sources = {
  sources: async () =>
    (await request<{ items: SourceView[] }>("/api/sources")).items,
  updateSource: (
    id: string,
    settings: { update_interval?: number; is_enabled?: boolean },
  ) =>
    request(`/api/sources/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(settings),
    }),
  deleteSource: (id: string) =>
    request(`/api/sources/${encodeURIComponent(id)}`, { method: "DELETE" }),
  restoreSource: (id: string) =>
    request(`/api/sources/${encodeURIComponent(id)}/restore`, {
      method: "POST",
    }),
  syncSource: (id: string) =>
    request(`/api/sources/${encodeURIComponent(id)}/sync`, { method: "POST" }),
  resolveGroupIdentityConflict: (
    sourceID: string,
    conflictID: string,
    resolution: "rename" | "new_group",
  ) =>
    request<GroupIdentityConflict>(
      `/api/sources/${encodeURIComponent(sourceID)}/group-identity-conflicts/${encodeURIComponent(conflictID)}/resolve`,
      {
        method: "POST",
        body: JSON.stringify({ resolution }),
      },
    ),
  rollbackSource: (id: string) =>
    request<ParserSnapshot>(`/api/sources/${encodeURIComponent(id)}/rollback`, {
      method: "POST",
    }),
  parserSnapshots: async (source = "", status = "") => {
    const query = new URLSearchParams({ limit: "100" });
    if (source) query.set("source", source);
    if (status) query.set("status", status);
    return (
      await request<{ items: ParserSnapshot[] }>(
        `/api/parser-snapshots?${query}`,
      )
    ).items;
  },
  parserSnapshotPreview: (id: string) =>
    request<SnapshotPreview>(
      `/api/parser-snapshots/${encodeURIComponent(id)}/preview`,
    ),
  parserSnapshotSchedule: (id: string, groupID: string) => {
    const query = new URLSearchParams({ group: groupID });
    return request<SnapshotScheduleComparison>(
      `/api/parser-snapshots/${encodeURIComponent(id)}/schedule?${query}`,
    );
  },
  publishParserSnapshot: (id: string, reviewNote = "") =>
    request<ParserSnapshot>(
      `/api/parser-snapshots/${encodeURIComponent(id)}/publish`,
      {
        method: "POST",
        body: JSON.stringify({ review_note: reviewNote }),
      },
    ),
  rejectParserSnapshot: (id: string, reviewNote: string) =>
    request<{ status: string }>(
      `/api/parser-snapshots/${encodeURIComponent(id)}/reject`,
      {
        method: "POST",
        body: JSON.stringify({ review_note: reviewNote }),
      },
    ),
};
