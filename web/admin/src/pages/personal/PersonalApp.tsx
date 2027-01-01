import { translate } from "../../i18n";
import { Chat } from "../../features/personal-ai/Chat";
import { SchedulerMark } from "../../../../shared/brand/SchedulerMark";
import { classNames } from "../../../../shared/classNames";
import styles from "./PersonalApp.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import personalUIStyles from "../../features/personal-shared/PersonalUI.module.css";
import { PersonalCalendar } from "../../features/personal-schedule/PersonalCalendar";
import { useEffect, useState } from "react";
import { CalendarDays, Bell, NotebookPen, ArrowLeft } from "lucide-react";
import { useTheme } from "../../app/useTheme";
import { useMiniAppViewport } from "../../app/useMiniApp";
import { ThemeSwitch } from "../../ui/theme-switch/ThemeSwitch";
import { LoadingBlock } from "../../ui";
import { login, type Profile } from "../../features/personal-shared/api";

import { NotificationCenter } from "../../features/personal-notifications/NotificationCenter";
import { ServicePicker } from "./service-picker/ServicePicker";
import { Notes } from "../../features/personal-notes/Notes";

const sections = [
  { id: "schedule", label: translate("Расписание"), title: translate("Ваш день"), Icon: CalendarDays },
  { id: "notes", label: translate("Заметки"), title: translate("Ваши заметки"), Icon: NotebookPen },
  { id: "notifications", label: translate("Уведомления"), title: translate("Уведомления"), Icon: Bell },
] as const;

type Section = (typeof sections)[number]["id"];

function currentSection() {
  const requested = new URLSearchParams(window.location.search).get("section");
  return sections.find(({ id }) => id === requested)?.id;
}

export default function PersonalApp() {
  const theme = useTheme();
  useMiniAppViewport();
  const [profile, setProfile] = useState<Profile | null>(null);
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);
  const [section, setSection] = useState(currentSection);
  const chosen = section !== undefined;
  function navigate(next?: Section) {
    if (next !== currentSection() && !window.dispatchEvent(
      new Event("scheduler:before-navigate", { cancelable: true }),
    )) return;
    const url = new URL(window.location.href);
    if (next) url.searchParams.set("section", next);
    else url.searchParams.delete("section");
    window.history.replaceState(window.history.state, "", url);
    setSection(next);
    window.scrollTo({ top: 0, behavior: "instant" });
  }
  const active = sections.find((entry) => entry.id === section) ?? sections[0];
  const choosing = profile?.is_admin && !chosen;
  const showBack = profile?.is_admin && chosen;
  const inWorkspace = profile && (!profile.is_admin || chosen);
  useEffect(() => {
    const back = window.Telegram?.WebApp?.BackButton;
    const update = () => {
      if (
        document.querySelector("[data-ai-open]") ||
        showBack ||
        document.querySelector(`.${personalUIStyles["personal-dialog"]}[open]`)
      )
        back?.show();
      else back?.hide();
    };
    const onBack = () => {
      if (document.querySelector("[data-ai-open]")) {
        window.dispatchEvent(new Event("scheduler:close-ai"));
        return;
      }
      const dialog = document.querySelector<HTMLDialogElement>(
        `.${personalUIStyles["personal-dialog"]}[open]`,
      );
      if (dialog) dialog.dispatchEvent(new Event("cancel", { cancelable: true }));
      else if (showBack) navigate();
    };
    update();
    back?.onClick(onBack);
    window.addEventListener("scheduler:dialog-state", update);
    return () => {
      back?.offClick(onBack);
      window.removeEventListener("scheduler:dialog-state", update);
    };
  }, [showBack]);
  useEffect(() => {
    let active = true;
    const accountChanged = () => {
      active = false;
      setProfile(null);
      setError(translate("Аккаунт изменился. Откройте миниапп заново. Запрос не отправлен."));
    };
    window.addEventListener("scheduler:account-changed", accountChanged);
    window.Telegram?.WebApp?.ready?.();
    window.Telegram?.WebApp?.expand?.();
    void login()
      .then((result) => {
        if (active) {
          setProfile(result);
          setError("");
        }
      })
      .catch((caught) => {
        if (active) setError(caught instanceof Error ? caught.message : translate("Не удалось войти"));
      });
    return () => {
      active = false;
      window.removeEventListener("scheduler:account-changed", accountChanged);
    };
  }, [attempt]);
  return (
    <main className={styles["personal-app"]} data-choosing={choosing || undefined}>
      <header className={styles["personal-header"]}>
        <div className={styles["personal-brand"]}>
          {!inWorkspace ? (
            <SchedulerMark />
          ) : showBack ? (
            <>
              <button
                type="button"
                aria-label={translate("← К выбору сервиса")}
                title={translate("К выбору сервиса")}
                onClick={() => navigate()}
              >
                <ArrowLeft size={20} />
              </button>
              <SchedulerMark size={32} />
            </>
          ) : (
            <a href="/app" aria-label="Scheduler">
              <SchedulerMark size={29} />
            </a>
          )}
          {inWorkspace ? (
            <div>
              <small>Scheduler</small>
              <h1>{active.title}</h1>
            </div>
          ) : (
            <strong>Scheduler</strong>
          )}
        </div>
        {profile && inWorkspace && (
          <nav className={styles.navigation} aria-label={translate("Личное расписание")}>
            <div className={styles["personal-tabs"]} data-section={active.id}>
              {sections.map(({ id, label, Icon }) => (
                <button
                  key={id}
                  aria-current={active.id === id ? "page" : undefined}
                  onClick={() => navigate(id)}
                >
                  <Icon size={18} />
                  <span>{label}</span>
                </button>
              ))}
            </div>
            {profile.ai_enabled !== false && <Chat profile={profile} update={setProfile} />}
          </nav>
        )}
        <ThemeSwitch {...theme} />
      </header>
      {!profile ? (
        <section className={styles["personal-welcome"]}>
          <h1>{translate("Расписание под ваш день")}</h1>
          <p>{error || translate("Открываем ваш профиль…")}</p>
          {!error && <LoadingBlock rows={2} />}
          {error && (
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
              onClick={() => setAttempt((value) => value + 1)}
            >{translate("Повторить вход")}</button>
          )}
        </section>
      ) : choosing ? (
        <ServicePicker onPersonal={() => navigate("schedule")} />
      ) : (
        <div key={active.id} className={styles["personal-workspace"]}>
          {section === "notifications" ? (
            <NotificationCenter />
          ) : section === "notes" ? (
            <Notes targets={profile.targets} />
          ) : (
            <PersonalCalendar profile={profile} />
          )}
        </div>
      )}
    </main>
  );
}
