import { request } from "./client";
import type { SupportRequestView } from "../model";

export const support = {
  supportRequests: async (
    params: { status?: string; type?: string; q?: string } = {},
  ) => {
    const query = new URLSearchParams({ limit: "200" });
    if (params.status) query.set("status", params.status);
    if (params.type) query.set("type", params.type);
    if (params.q) query.set("q", params.q);
    return (
      await request<{ items: SupportRequestView[] }>(
        `/api/support-requests?${query}`,
      )
    ).items;
  },
  deleteSupportRequest: (id: string, status: SupportRequestView["status"]) =>
    request<{ deleted: boolean }>(
      `/api/support-requests/${encodeURIComponent(id)}?status=${status}`,
      { method: "DELETE" },
    ),
  resolveSupportRequest: (
    id: string,
    status: "approved" | "rejected",
    reviewNote: string,
  ) =>
    request<{ status: string }>(
      `/api/support-requests/${encodeURIComponent(id)}`,
      {
        method: "PATCH",
        body: JSON.stringify({ status, review_note: reviewNote }),
      },
    ),
};
