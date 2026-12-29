import { language, switchLanguage, type Language } from "./locale";
import styles from "./LanguageSwitch.module.css";

type Props = {
  current?: Language;
  onChange?: (next: Language) => void;
};

export function LanguageSwitch({ current = language, onChange }: Props) {
  const next = current === "ru" ? "en" : "ru";
  const target = next === "en" ? "English" : "Русский";
  return (
    <button
      type="button"
      className={styles.language}
      aria-label={target}
      lang={next}
      title={target}
      onClick={() => switchLanguage(next, onChange)}
    >
      {next.toUpperCase()}
    </button>
  );
}
