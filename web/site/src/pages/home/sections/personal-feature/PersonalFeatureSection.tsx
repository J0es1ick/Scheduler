import { translate } from "../../../../i18n";
import { classNames } from "../../../../../../shared/classNames";
import sectionStyles from "../../../../shared/ui/section/Section.module.css";
import styles from "./PersonalFeatureSection.module.css";
import { Sculpture } from "../../sculptures/Sculpture";
import linkStyles from "../../../../shared/ui/link/Link.module.css";
import { useState } from "react";
import {
  ArrowRight,
  ArrowUpRight,
  Check,
  MapPin,
  PencilLine,
  UserRound,
  CalendarX2,
} from "lucide-react";

const changes = [
  { title: translate("Аудитория"), from: translate("А-206"), to: translate("А-101"), icon: MapPin },
  {
    title: translate("Замена"),
    label: translate("Замена преподавателя"),
    from: translate("Павлова Е. А."),
    to: translate("Орлова Н. В."),
    icon: UserRound,
  },
  { title: translate("Отмена"), from: translate("По плану"), to: translate("Отменено"), icon: CalendarX2 },
];

export function PersonalFeatureSection({ botURL }: { botURL: string }) {
  const [selected, setSelected] = useState(0);
  const { icon: Icon, from, to } = changes[selected];
  return (
    <section
      id="personal" data-scene
      className={classNames(sectionStyles["public-section"], styles["public-personal-feature"])}
    >
      <h2 className={styles.headline} data-motion-title>
        <span>{translate("Общее расписание.")}</span>{" "}
        <em>{translate("Ваши детали.")}</em>
        <Sculpture kind="code" className={styles.layers} cue={selected} />
      </h2>
      <div className={classNames(sectionStyles["public-container"], styles["public-personal-grid"])}>
        <div className={styles.sheets} data-reveal>
          <div
            className={styles["public-personal-preview"]}
            data-surface-light
            aria-label={translate("Пример личной правки")}
          >
            <div className={styles["public-personal-caption"]}>
              <PencilLine size={18} />
              <span>{translate("Ваши правки")}</span>
              <small>{translate("Пример")}</small>
            </div>
            <div className={styles["public-personal-lesson"]}>
              <span>{translate("09:50 — 11:20 · Лекция")}</span>
              <strong>{translate("Информационные технологии")}</strong>
              <p>{translate("Павлова Е. А. · А-206")}</p>
            </div>
            <div className={styles.options} role="group" aria-label={translate("Примеры изменений")}>
              {changes.map(({ title, label }, i) => (
                <button
                  key={title}
                  aria-label={label}
                  aria-pressed={i === selected}
                  onClick={() => setSelected(i)}
                >
                  {title}
                </button>
              ))}
            </div>
            <div className={styles["public-room-change"]} aria-live="polite">
              <Icon size={18} />
              <s key={from}>{from}</s>
              <ArrowRight key={from + to} size={18} />
              <strong key={selected}>{to}</strong>
            </div>
            <div className={styles["public-change-result"]}>
              <Check size={16} />{" " + translate("Изменено только для вас")}</div>
          </div>
        </div>
        <div className={styles["public-personal-copy"]} data-reveal>
          <span className={sectionStyles["public-kicker"]}>{translate("Личные правки")}</span>
          <p>{translate("Другая аудитория, замена преподавателя или отмена пары — настройте расписание под себя в Mini App.")}</p>
          <ul>
            <li>
              <Check size={16} />{" " + translate("На одну дату или подтверждённые повторы")}</li>
            <li>
              <Check size={16} />{" " + translate("Те же правки в боте и напоминаниях")}</li>
            <li>
              <Check size={16} />{" " + translate("Расписание остальных остаётся прежним")}</li>
          </ul>
          <a className={linkStyles["public-text-link"]} href={botURL} target="_blank" rel="noreferrer">{translate("Открыть через бота") + " "}<ArrowUpRight size={18} />
          </a>
        </div>
      </div>
    </section>
  );
}
