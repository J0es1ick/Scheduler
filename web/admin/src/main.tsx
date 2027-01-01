import { translate } from "./i18n";
import "./app/styles/global.css";
import { lazy, StrictMode, Suspense } from "react";
import { createRoot } from "react-dom/client";
import { initializeTelegram } from "./app/telegram";
import { ErrorBoundary } from "./app/ErrorBoundary";

const personal = window.location.pathname.replace(/\/$/, "").endsWith("/app");
const access = personal && window.location.hash.startsWith("#account=")
  ? window.location.hash.slice(9)
  : "";
if (access) window.history.replaceState(null, "", window.location.pathname);

const AdminApp = lazy(() => import("./app/App"));
const Account = lazy(() => import("./pages/account/Account"));
const PersonalApp = lazy(() => import("./pages/personal/PersonalApp"));

const root = createRoot(document.getElementById("root")!);
const application = (
  <StrictMode>
    <ErrorBoundary>
      <Suspense fallback={<p role="status">{translate("Загрузка…")}</p>}>
        {!personal ? <AdminApp /> : access ? <Account token={access} /> : <PersonalApp />}
      </Suspense>
    </ErrorBoundary>
  </StrictMode>
);

void initializeTelegram().then(() => root.render(application));
