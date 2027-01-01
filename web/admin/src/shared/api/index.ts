import { translate } from "../../i18n";
import { request, session } from "./client";
import { sources } from "./sources";
import { logs } from "./logs";
import { timetable } from "./timetable";
import { editor } from "./editor";
import { users } from "./users";
import { connectors } from "./connectors";
import { support } from "./support";
import type { AuditLogView, Dashboard } from "../model";

export { APIError, getCSRFToken } from "./client";

export const api = {
  ...session,
  dashboard: async () => {
    const data = await request<Dashboard>("/api/dashboard");
    if (!data?.operations || !data.stats) throw new Error(translate("Не удалось загрузить обзор"));
    return {
      ...data,
      sources: data.sources ?? [],
      recent_logs: data.recent_logs ?? [],
      trend: data.trend ?? [],
      universities: data.universities ?? [],
    };
  },
  ...sources,
  ...logs,
  ...timetable,
  ...editor,
  ...users,
  ...connectors,
  ...support,
  audit: async () =>
    (await request<{ items: AuditLogView[] }>("/api/audit?limit=200")).items,
};
