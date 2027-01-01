import { translate } from "../../../../i18n";
import { BookOpen, GraduationCap, Landmark, Users } from "lucide-react";
import { classNames } from "../../../../../../shared/classNames";
import styles from "./StatisticsSection.module.css";
import sectionStyles from "../../../../shared/ui/section/Section.module.css";
import type { PublicInfo } from "../../../../features/public-info/model";
import { Metric } from "../../../../shared/ui/metric/Metric";

interface StatisticsSectionProps {
  info: PublicInfo | null;
  loading: boolean;
  retry: () => void;
}

export function StatisticsSection({ info, loading, retry }: StatisticsSectionProps) {
  return (
    <section className={styles.stats} aria-label={translate("Статистика проекта")}>
      <div className={classNames(sectionStyles["public-container"], styles.metrics)} data-reveal>
        {!loading && !info ? (
          <p role="status">
            {translate("Статистика временно недоступна.")}{" "}
            <button type="button" onClick={retry}>{translate("Повторить загрузку")}</button>
          </p>
        ) : (
          <>
            <Metric
              icon={Landmark}
              value={info?.universities}
              label={translate("Подключено вузов")}
              loading={loading}
            />
            <Metric icon={Users} value={info?.users} label={translate("Пользователей")} loading={loading} />
            <Metric icon={GraduationCap} value={info?.groups} label={translate("Учебных групп")} loading={loading} />
            <Metric icon={BookOpen} value={info?.lessons} label={translate("Занятий в базе")} loading={loading} />
          </>
        )}
      </div>
    </section>
  );
}
