import { language, translator } from "../../../shared/i18n/locale";
import messages from "./en.json" with { type: "json" };

export { formatLocale, language } from "../../../shared/i18n/locale";
export const translate = translator(messages);

if (language === "en") {
  document.title = "Scheduler — Your schedule on Telegram";
  document.querySelector('meta[name="description"]')?.setAttribute("content", "University schedules, personal changes and reminders on Telegram.");
}
