import { requestJson } from "../../shared/api/client";
import type { PublicInfo } from "./model";

export async function getPublicInfo(signal?: AbortSignal): Promise<PublicInfo> {
  const info = await requestJson<PublicInfo>("/api/public-info", signal);
  const names = info?.university_names ?? [];
  const sources = info?.sources ?? [];
  if (
    !info ||
    ![info.universities, info.groups, info.lessons, info.users].every(
      (count) => Number.isSafeInteger(count) && count >= 0,
    ) ||
    !Array.isArray(names) ||
    !names.every((name) => typeof name === "string") ||
    !Array.isArray(sources) ||
    !sources.every((source) => typeof source?.university_name === "string")
  ) {
    throw new Error("Invalid public info response");
  }
  return { ...info, university_names: names, sources };
}
