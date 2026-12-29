import { language, translator } from "../../../shared/i18n/locale";
import messages from "./en.json" with { type: "json" };

export { formatLocale, language } from "../../../shared/i18n/locale";
export const forLanguage = (selected: typeof language) => translator(messages, selected);
export const translate = forLanguage(language);

if (language === "en") {
  document.title = "Scheduler";
  document.querySelector('meta[name="description"]')?.setAttribute("content", "Scheduler admin panel and personal schedule.");
}
