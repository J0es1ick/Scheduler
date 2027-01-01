import { translate, formatLocale } from "../../../../i18n";
import type { CSSProperties } from "react";
import styles from "./CallToActionSection.module.css";
import linkStyles from "../../../../shared/ui/link/Link.module.css";
import { ArrowUpRight } from "lucide-react";
import { Sculpture } from "../../sculptures/Sculpture";

const formatNumber = new Intl.NumberFormat(formatLocale);
const name = "Scheduler";

interface CallToActionSectionProps {
  botURL: string;
  users?: number;
}

export function CallToActionSection({ botURL, users }: CallToActionSectionProps) {
  return (
    <section className={styles["public-final-cta"]} data-scene>
      <h2 data-motion-title aria-label={name}>
        <span className={styles.word} aria-hidden="true">
          {Array.from(name, (letter, index) => (
            <span key={index} style={{ "--distance": index - (name.length - 1) / 2 } as CSSProperties}>
              {letter}
            </span>
          ))}
        </span>
        <Sculpture kind="algebra" className={styles.knot} />
        <Sculpture kind="physics" className={styles.orbit} />
      </h2>
      <div className={styles.actions} data-reveal>
        <p>{translate("Расписание всегда под рукой")}</p>
        <a className={linkStyles["public-primary-button"]} href={botURL} target="_blank" rel="noreferrer">
          {translate("Запустить Scheduler")} <ArrowUpRight size={20} />
        </a>
        {users !== undefined && <span>{translate("Уже используют:")} {formatNumber.format(users)}</span>}
      </div>
    </section>
  );
}
