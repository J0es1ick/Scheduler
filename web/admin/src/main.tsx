import { translate } from "./i18n";
import "./app/styles/global.css";
import { lazy, StrictMode, Suspense } from "react";
import { createRoot } from "react-dom/client";
import App from "./app/App";
import { initializeTelegram } from "./app/telegram";
import { ErrorBoundary } from "./app/ErrorBoundary";

const access = window.location.hash.startsWith("#account=") ? window.location.hash.slice(9) : "";
if (access) window.history.replaceState(null, "", window.location.pathname);
const Account = lazy(() => import("./pages/account/Account"));
const PersonalApp = lazy(() => import("./pages/personal/PersonalApp"));

const root = createRoot(document.getElementById("root")!);
const application = (
  <StrictMode>
    <ErrorBoundary>
      {window.location.pathname.replace(/\/$/, "").endsWith("/app") ? (
        <Suspense fallback={<p>{translate("Загрузка…")}</p>}>
          {access ? <Account token={access} /> : <PersonalApp />}
        </Suspense>
      ) : (
        <App />
      )}
    </ErrorBoundary>
  </StrictMode>
);

void initializeTelegram().then(() => root.render(application));
