import { translate } from "../i18n";
import styles from "./ErrorBoundary.module.css";
import layoutStyles from "../ui/layout/Layout.module.css";
import { Component, type ErrorInfo, type ReactNode } from "react";
import { getCSRFToken } from "../shared/api/client";

interface Props {
  children: ReactNode;
}

interface State {
  failed: boolean;
}

export class ErrorBoundary extends Component<Props, State> {
  state: State = { failed: false };

  static getDerivedStateFromError(): State {
    return { failed: true };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    void fetch("/api/client-errors", {
      method: "POST",
      credentials: "include",
      headers: {
        "Content-Type": "application/json",
        "X-CSRF-Token": getCSRFToken(),
      },
      body: JSON.stringify({
        message: error.message,
        stack: `${error.stack ?? ""}\n${info.componentStack ?? ""}`,
        url: window.location.origin + window.location.pathname,
      }),
    }).catch(() => undefined);
  }

  render() {
    if (this.state.failed) {
      return (
        <main className={styles["fatal-error"]}>
          <section>
            <p className={layoutStyles["eyebrow"]}>{translate("Ошибка интерфейса")}</p>
            <h1>{translate("Страница не смогла продолжить работу")}</h1>
            <p>{translate("Перезагрузите страницу и проверьте, сохранились ли последние изменения.")}</p>
            <button type="button" onClick={() => window.location.reload()}>{translate("Перезагрузить")}</button>
          </section>
        </main>
      );
    }
    return this.props.children;
  }
}
