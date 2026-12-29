export type Language = "ru" | "en";

const storageKey = "scheduler.language";

function readLanguage(): Language {
  if (typeof location === "undefined") return "ru";
  const params = new URLSearchParams(location.search);
  const query = params.get("lang");
  if (query === "en" || query === "ru") return query;
  const fallback = params.get("defaultLang") === "en" ? "en" : "ru";
  try {
    const stored = localStorage.getItem(storageKey);
    return stored === "en" || stored === "ru" ? stored : fallback;
  } catch {
    return fallback;
  }
}

export const language = readLanguage();
export const formatLocale = language === "en" ? "en-GB" : "ru-RU";
if (typeof document !== "undefined") document.documentElement.lang = language;

export function switchLanguage(next: Language, update?: (next: Language) => void) {
  const url = new URL(location.href);
  try {
    localStorage.setItem(storageKey, next);
    url.searchParams.delete("lang");
  } catch {
    url.searchParams.set("lang", next);
  }
  if (update) {
    document.documentElement.lang = next;
    history.replaceState(null, "", url);
    update(next);
    return;
  }
  location.replace(url);
}

export function translator(messages: Record<string, string>, selected = language) {
  return (source: string): string => {
    if (selected === "ru" || !Object.hasOwn(messages, source)) return source;
    return messages[source] || source;
  };
}
