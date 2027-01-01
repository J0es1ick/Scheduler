import { translate } from "../../../../i18n";
import { classNames } from "../../../../../../shared/classNames";
import sectionStyles from "../../../../shared/ui/section/Section.module.css";
import { MotionHeading } from "../../../../shared/ui/section/MotionHeading";
import styles from "./UniversitiesSection.module.css";
import linkStyles from "../../../../shared/ui/link/Link.module.css";
import { StatusSection } from "../status/StatusSection";
import type { PublicSourceStatus } from "../../../../features/public-info/model";
import { ArrowUpRight } from "lucide-react";
export function UniversitiesSection({
  botURL,
  universities,
  sources,
  loading,
}: {
  botURL: string;
  universities: string[];
  sources: PublicSourceStatus[];
  loading: boolean;
}) {
  return (
    <section
      className={classNames(sectionStyles["public-section"], styles["public-universities"])}
      id="universities" data-scene
    >
      <div
        className={classNames(sectionStyles["public-container"], styles["public-universities-grid"])}
        data-reveal
      >
        <div>
          <span className={sectionStyles["public-kicker"]}>{translate("Доступные вузы")}</span>
          <MotionHeading first={translate("Ваш вуз.")} second={translate("Ваше расписание.")} effect="turn" />
          <p>{translate("Расписание загружается из официальных источников. Доступные группы и преподавателей можно найти в боте.")}</p>
          <a className={linkStyles["public-text-link"]} href={botURL} target="_blank" rel="noreferrer">{translate("Найти своё расписание") + " "}<ArrowUpRight size={17} />
          </a>
        </div>
        <div className={styles["public-university-list"]}>
          {loading ? (
            <p role="status">{translate("Загружаем список вузов…")}</p>
          ) : (
            <StatusSection sources={sources} universities={universities} />
          )}
          <p>{translate("Нет вашего вуза? Предложите его через раздел «Горячая линия» в боте.")}</p>
        </div>
      </div>
    </section>
  );
}
