import { translate } from "../../i18n";
import type { AdminIdentity } from "../model";

export class APIError extends Error {
  status: number;
  code: string;
  requestID: string;

  constructor(status: number, message: string, code = "", requestID = "") {
    const guidance =
      status === 401
        ? translate("Сессия истекла. Войдите снова.")
        : status === 403
          ? translate("Нет права на это действие.")
          : status >= 500
            ? translate("Сервис временно недоступен. Повторите попытку.")
            : message;
    super(`${guidance}${requestID ? `${" " + translate("· Запрос") + " "}${requestID}` : ""}`);
    this.status = status;
    this.code = code;
    this.requestID = requestID;
  }
}

let csrfToken = "";
const requestTimeoutMS = 25_000;

export function getCSRFToken(): string {
  return csrfToken;
}

export async function request<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  const method = (options.method ?? "GET").toUpperCase();
  const headers = new Headers(options.headers);
  if (options.body && !(options.body instanceof FormData))
    headers.set("Content-Type", "application/json");
  if (!["GET", "HEAD", "OPTIONS"].includes(method) && csrfToken) {
    headers.set("X-CSRF-Token", csrfToken);
  }

  const controller = new AbortController();
  let timedOut = false;
  let requestID = "";
  const abortFromCaller = () => controller.abort();
  if (options.signal?.aborted) abortFromCaller();
  else
    options.signal?.addEventListener("abort", abortFromCaller, { once: true });
  const timer = window.setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, requestTimeoutMS);

  try {
    const response = await fetch(path, {
      ...options,
      headers,
      credentials: "include",
      signal: controller.signal,
    });
    requestID = response.headers.get("X-Request-ID") ?? "";
    if (response.status === 401 && !path.startsWith("/api/auth/")) {
      window.dispatchEvent(new CustomEvent("scheduler:session-expired"));
    }
    if (!response.ok) {
      let message = `${translate("Ошибка") + " "}${response.status}`;
      let code = "";
      try {
        const payload = (await response.json()) as {
          error?: string;
          code?: string;
          request_id?: string;
        };
        if (payload.error) message = translate(payload.error);
        if (payload.code) code = payload.code;
        if (payload.request_id) requestID = payload.request_id;
      } catch {
        // Апи всё ещё может возвращать пустой ответ для ошибок уровня прокси.
      }
      throw new APIError(response.status, message, code, requestID);
    }
    if (response.status === 204) return undefined as T;
    return (await response.json()) as T;
  } catch (caught) {
    if (timedOut) {
      const recovery = ["GET", "HEAD", "OPTIONS"].includes(method)
        ? translate("Повторите загрузку.")
        : translate("Проверьте результат перед повтором действия.");
      throw new APIError(
        408,
        `${translate("Сервер не ответил за 25 секунд.") + " "}${recovery}`,
        "request_timeout",
        requestID,
      );
    }
    throw caught;
  } finally {
    window.clearTimeout(timer);
    options.signal?.removeEventListener("abort", abortFromCaller);
  }
}

function rememberUser(user: AdminIdentity): AdminIdentity {
  csrfToken = user.csrf_token;
  return user;
}

export const session = {
  authConfig: () =>
    request<{ access_key_enabled: boolean }>("/api/auth/config"),
  async me() {
    const payload = await request<{ user: AdminIdentity }>("/api/auth/me");
    return rememberUser(payload.user);
  },

  async loginWithAccessKey(accessKey: string) {
    const payload = await request<{ user: AdminIdentity }>(
      "/api/auth/access-key",
      {
        method: "POST",
        body: JSON.stringify({ access_key: accessKey }),
      },
    );
    return rememberUser(payload.user);
  },

  async loginWithTelegram(initData: string) {
    const payload = await request<{ user: AdminIdentity }>(
      "/api/auth/telegram",
      {
        method: "POST",
        body: JSON.stringify({ init_data: initData }),
      },
    );
    return rememberUser(payload.user);
  },

  async logout() {
    await request<void>("/api/auth/logout", { method: "POST" });
    csrfToken = "";
  },
};
