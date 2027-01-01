import { translate, formatLocale } from "../../../../i18n";
import sectionStyles from "../../../../shared/ui/section/Section.module.css";
import styles from "./StatusSection.module.css";
import statusStyles from "../../../../shared/ui/status/Status.module.css";
import { CheckCircle2, Clock3, ExternalLink } from "lucide-react";
import type { PublicSourceStatus } from "../../../../features/public-info/model";

const stateText: Record<PublicSourceStatus["state"], string> = {
  current: translate("данные актуальны"),
  stale: translate("обновление задерживается"),
  error: translate("источник временно недоступен"),
  disabled: translate("обновление приостановлено"),
};

const dateFormat = new Intl.DateTimeFormat(formatLocale, { dateStyle: "medium", timeStyle: "short" });

function lastUpdate(value: string | null) {
  if (!value) return translate("успешных обновлений ещё не было");
  const time = Date.parse(value);
  return Number.isFinite(time) ? dateFormat.format(time) : translate("время обновления неизвестно");
}

export function StatusSection({
  sources,
  universities,
}: {
  sources: PublicSourceStatus[];
  universities: string[];
}) {
  const names = new Set([...universities, ...sources.map((source) => source.university_name)]);
  return (
    <div id="status" className={styles["public-status-list"]}>
      {!names.size && (
        <p className={sectionStyles["public-empty-state"]}>{translate("Список вузов пока недоступен. Его можно проверить в боте.")}</p>
      )}
      {Array.from(names, (name) => {
        const source = sources.find((entry) => entry.university_name === name);
        if (!source)
          return (
            <article key={name}>
              <h3>{name}</h3>
            </article>
          );
        return (
          <article key={source.university_name} className={statusStyles[`is-${source.state}`]}>
            <span className={styles["public-status-icon"]}>
              {source.state === "current" ? <CheckCircle2 size={20} /> : <Clock3 size={20} />}
            </span>
            <div>
              <h3>{source.university_name}</h3>
              <p>{stateText[source.state]}</p>
            </div>
            <time>{lastUpdate(source.last_success_at)}</time>
            {source.schedule_url && (
              <a
                href={source.schedule_url}
                target="_blank"
                rel="noreferrer"
                aria-label={`${translate("Открыть источник") + " "}${source.university_name}`}
              >
                <ExternalLink size={17} />
              </a>
            )}
          </article>
        );
      })}
    </div>
  );
}
