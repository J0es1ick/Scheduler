import { translate } from "../../i18n";
import { request } from "./client";
import type { ServiceLogPage, ParseLogView } from "../model";

export const logs = {
  logs: async (source = "", status = "") => {
    const query = new URLSearchParams({ limit: "150" });
    if (source) query.set("source", source);
    if (status) query.set("status", status);
    return (await request<{ items: ParseLogView[] }>(`/api/logs?${query}`))
      .items;
  },
  serviceLogs: async (filters: Record<string, string>) => {
    const page = await request<ServiceLogPage>(
      `/api/service-logs?${new URLSearchParams(filters)}`,
    );
    if (
      !page ||
      ![page.entries, page.components, page.modules, page.warnings].every(
        Array.isArray,
      )
    ) {
      throw new Error(translate("Сервер вернул некорректный журнал. Повторите загрузку."));
    }
    return page;
  },
};
