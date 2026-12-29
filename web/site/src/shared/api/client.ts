import { translate } from "../../i18n";
export async function requestJson<T>(
  path: string,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch(path, {
    headers: { Accept: "application/json" },
    signal,
  });

  if (!response.ok) {
    throw new Error(`${translate("Запрос завершился с кодом") + " "}${response.status}`);
  }

  return (await response.json()) as T;
}
