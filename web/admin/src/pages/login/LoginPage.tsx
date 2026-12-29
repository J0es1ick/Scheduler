import { translate } from "../../i18n";
import styles from "./LoginPage.module.css";
import { ArrowRight, KeyRound, LockKeyhole } from "lucide-react";
import { FormEvent, useState, type ReactNode } from "react";
import { LogoMark } from "../../ui";

export function LoginPage({
  onLogin,
  onTelegramLogin,
  loading,
  telegramDetected,
  accessKeyEnabled,
  error,
  themeControl,
}: {
  onTelegramLogin?: () => Promise<void>;
  onLogin: (accessKey: string) => Promise<void>;
  loading: boolean;
  telegramDetected: boolean;
  accessKeyEnabled: boolean;
  error: string;
  themeControl: ReactNode;
}) {
  const [accessKey, setAccessKey] = useState("");

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!accessKey.trim() || loading) return;
    await onLogin(accessKey.trim());
  }

  return (
    <main className={styles["login-page"]}>
      <section className={styles["login-sheet"]}>
        <header>
          <LogoMark />
          <span>{translate("служебный доступ")}</span>
        </header>
        <div className={styles["login-sheet-copy"]}>
          <p>{translate("Администрирование расписаний")}</p>
          <h1>Scheduler</h1>
          <span>{translate("Источники, ручные правки, пользователи и журнал действий.")}</span>
        </div>
        <footer>{translate("Версия") + " "}{new Date().getFullYear()}</footer>
      </section>

      <section className={styles["login-panel-wrap"]}>
        <div className={styles["login-theme-control"]}>{themeControl}</div>
        <div className={styles["login-panel"]}>
          <span className={styles["login-panel-icon"]}>
            <LockKeyhole size={20} />
          </span>
          <h2>{translate("Вход в админку")}</h2>
          <p>
            {telegramDetected
              ? loading
                ? translate("Проверяем вашу учётную запись Telegram…")
                : translate("Нажмите «Войти через Telegram», чтобы продолжить.")
              : accessKeyEnabled
                ? translate("Введите аварийный ключ доступа из конфигурации сервиса.")
                : translate("Откройте админку из меню бота. Доступ проверяется по вашей роли в Telegram.")}
          </p>

          {onTelegramLogin && (
            <button
              type="button"
              className={styles["login-submit"]}
              disabled={loading}
              onClick={() => void onTelegramLogin()}
            >
              {loading ? translate("Проверяем…") : translate("Войти через Telegram")}
            </button>
          )}
          {accessKeyEnabled && (
            <form onSubmit={submit}>
              <label htmlFor="access-key">{translate("Ключ доступа")}</label>
              <div className={styles["login-input"]}>
                <KeyRound size={17} />
                <input
                  id="access-key"
                  type="password"
                  autoComplete="current-password"
                  value={accessKey}
                  onChange={(event) => setAccessKey(event.target.value)}
                  placeholder={translate("Введите ключ")}
                  autoFocus={!telegramDetected}
                />
              </div>
              <button
                className={styles["login-submit"]}
                disabled={loading || !accessKey.trim()}
              >
                <span>{loading ? translate("Проверяем…") : translate("Войти")}</span>
                <ArrowRight size={18} />
              </button>
            </form>
          )}

          {error && (
            <p className={styles["login-error"]} role="alert">
              {error}
            </p>
          )}

          <div className={styles["login-help"]}>{translate("В Mini App вход выполняется автоматически для пользователей с ролью администратора.")}</div>
        </div>
      </section>
    </main>
  );
}
