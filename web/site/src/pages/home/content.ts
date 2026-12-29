import { translate } from "../../i18n";
import { Braces, Database, ShieldCheck, Waypoints, type LucideIcon } from "lucide-react";

export interface HomeContentGroup {
  title: string;
  icon: LucideIcon;
  items: string[];
}

export const technologyGroups: HomeContentGroup[] = [
  {
    title: translate("Сервис и парсеры"),
    icon: Braces,
    items: ["Go", "Parser SDK v1", "Telegram Bot API", translate("HTML/JSON-парсеры")],
  },
  {
    title: translate("Данные"),
    icon: Database,
    items: ["PostgreSQL 16", translate("Миграции"), translate("Очереди уведомлений"), translate("Снимки расписаний")],
  },
  {
    title: translate("Веб-приложение"),
    icon: Waypoints,
    items: ["React 19", "TypeScript", "Vite", "Mini App"],
  },
  {
    title: translate("Эксплуатация"),
    icon: ShieldCheck,
    items: ["Docker Compose", "Health checks", "Prometheus", translate("Аудит действий")],
  },
];
