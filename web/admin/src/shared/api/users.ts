import { request } from "./client";
import type { UserView, UserRestrictions } from "../model";

export const users = {
  users: async (q = "") => {
    const query = new URLSearchParams({ limit: "200" });
    if (q) query.set("q", q);
    return (await request<{ items: UserView[] }>(`/api/users?${query}`)).items;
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
