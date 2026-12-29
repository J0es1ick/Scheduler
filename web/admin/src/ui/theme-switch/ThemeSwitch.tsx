import { LanguageSwitch } from "../../../../shared/i18n/LanguageSwitch";
import { translate } from "../../i18n";
import styles from "./ThemeSwitch.module.css";
import { Monitor, Moon, Sun } from "lucide-react";
import type { ThemeController } from "../../app/useTheme";

export function ThemeSwitch({ theme, preference, setPreference }: ThemeController) {
  return (
    <div className={styles["theme-control"]} role="group" aria-label={translate("Оформление")}>
      <LanguageSwitch />
      <span className={styles["theme-control-caption"]}>
        {preference === "system" ? translate("Как на устройстве") : translate("Выбрана вручную")}
      </span>
      <button
        type="button"
        className={styles["theme-switch"]}
        role="switch"
        aria-label={translate("Тёмная тема")}
        aria-checked={theme === "dark"}
        title={theme === "dark" ? translate("Включить светлую тему") : translate("Включить тёмную тему")}
        onClick={() => setPreference(theme === "dark" ? "light" : "dark")}
      >
        <span className={styles["theme-switch-track"]} aria-hidden="true">
          <Sun size={17} />
          <Moon size={17} />
          <span className={styles["theme-switch-thumb"]} />
        </span>
      </button>
      <button
        type="button"
        className={styles["theme-device-button"]}
        aria-label={translate("Использовать тему устройства")}
        aria-pressed={preference === "system"}
        title={translate("Использовать тему устройства")}
        onClick={() => setPreference("system")}
      >
        <Monitor size={17} aria-hidden="true" />
      </button>
    </div>
  );
}
