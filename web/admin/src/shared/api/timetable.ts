import { request } from "./client";
import type { GroupDeletionResult, GroupView, LessonView, Page, UniversityOption } from "../model";

export const timetable = {
  universities: async () =>
    (await request<{ items: UniversityOption[] }>("/api/universities")).items,
  groups: async (params: {
    page: number;
    q?: string;
    university?: string;
    status?: "active" | "inactive" | "all";
    order?: "name" | "newest" | "oldest";
    pageSize?: number;
    selector?: boolean;
  }) => {
    const query = new URLSearchParams({
      page: String(params.page),
      page_size: String(params.pageSize ?? 30),
    });
    if (params.q) query.set("q", params.q);
    if (params.university) query.set("university", params.university);
    if (params.status) query.set("status", params.status);
    if (params.order && params.order !== "name")
      query.set("order", params.order);
    if (params.selector) query.set("selector", "true");
    const page = await request<Page<GroupView>>(`/api/groups?${query}`);
    return { ...page, items: page.items ?? [] };
  },
  updateGroup: (id: string, isActive: boolean) =>
    request<GroupView>(`/api/groups/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify({ is_active: isActive }),
    }),
  deleteGroup: (id: string) =>
    request<GroupDeletionResult>(`/api/groups/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  lessons: async (params: {
    page: number;
    q?: string;
    university?: string;
    group?: string;
  }) => {
    const query = new URLSearchParams({
      page: String(params.page),
      page_size: "30",
    });
    if (params.q) query.set("q", params.q);
    if (params.university) query.set("university", params.university);
    if (params.group) query.set("group", params.group);
    const page = await request<Page<LessonView>>(`/api/lessons?${query}`);
    return { ...page, items: page.items ?? [] };
  },
};
