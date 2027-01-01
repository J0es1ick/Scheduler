import { request } from "./client";
import type { Page, UserView, UserRestrictions } from "../model";

export const users = {
  users: (q: string, role: string, page: number) => {
    const query = new URLSearchParams({ page_size: "50", page: String(page), role });
    if (q) query.set("q", q);
    return request<Page<UserView>>(`/api/users?${query}`);
  },
  updateUser: (id: string, adminRole: UserView["admin_role"]) =>
    request(`/api/users/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify({ admin_role: adminRole }),
    }),
  updateUserRestrictions: (id: string, patch: Partial<UserRestrictions>) =>
    request<UserRestrictions>(
      `/api/users/${encodeURIComponent(id)}/restrictions`,
      {
        method: "PATCH",
        body: JSON.stringify(patch),
      },
    ),
};
