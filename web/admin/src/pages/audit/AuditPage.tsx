import { translate } from "../../i18n";
import { formatDateTime } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import styles from "./AuditPage.module.css";
import {
  KeyRound,
  RefreshCw,
  CalendarPlus,
  Pencil,
  RotateCcw,
  Trash2,
  Settings2,
  ShieldCheck,
  UserCog,
  MessagesSquare,
  Power,
  PowerOff,
} from "lucide-react";
import { api } from "../../shared/api";
import { EmptyBlock, ErrorBlock, LoadingBlock, SectionTitle } from "../../ui";
import { useRemote } from "../../shared/hooks";

const actionCopy: Record<string, { title: string; icon: typeof ShieldCheck }> =
  {
    login: { title: translate("Вход в админку"), icon: KeyRound },
    logout: { title: translate("Выход из админки"), icon: KeyRound },
    sync_requested: { title: translate("Запрошено обновление"), icon: RefreshCw },
    sync_completed: { title: translate("Обновление завершено"), icon: RefreshCw },
    sync_failed: { title: translate("Ошибка обновления"), icon: RefreshCw },
    update_interval: { title: translate("Изменён интервал"), icon: Settings2 },
    enable_source: { title: translate("Источник включён"), icon: Power },
    disable_source: { title: translate("Источник отключён"), icon: PowerOff },
    delete_source: { title: translate("Источник удалён"), icon: Trash2 },
    update_admin_role: { title: translate("Изменена роль"), icon: UserCog },
    create_lesson: { title: translate("Добавлено занятие"), icon: CalendarPlus },
    update_lesson: { title: translate("Изменено занятие"), icon: Pencil },
    delete_lesson: { title: translate("Удалено занятие"), icon: Trash2 },
    restore_lesson: { title: translate("Восстановлено занятие"), icon: RotateCcw },
    delete_support_request: { title: translate("Удалено обращение"), icon: Trash2 },
    resolve_support_request: {
      title: translate("Рассмотрено обращение"),
      icon: MessagesSquare,
    },
  };

export function AuditPage() {
  const audit = useRemote(() => api.audit(), []);
  return (
    <div className={classNames(layoutStyles["page-stack"], styles["audit-page"])}>
      <section className={classNames(layoutStyles["card-surface"], styles["audit-card"])}>
        <SectionTitle title={translate("Административные действия")} />
        {audit.loading && !audit.data ? (
          <LoadingBlock rows={6} />
        ) : audit.error ? (
          <ErrorBlock message={audit.error} retry={audit.reload} />
        ) : !audit.data?.length ? (
          <EmptyBlock
            title={translate("Журнал пока пуст")}
            text={translate("Первое действие появится после входа или ручного запуска.")}
          />
        ) : (
          <div className={styles["audit-timeline"]}>
            {audit.data.map((item) => {
              const copy = actionCopy[item.action] ?? {
                title: item.action,
                icon: ShieldCheck,
              };
              const Icon = copy.icon;
              return (
                <article key={item.id}>
                  <div className={styles["audit-icon"]}>
                    <Icon size={17} />
                  </div>
                  <div className={styles["audit-copy"]}>
                    <div>
                      <strong>{copy.title}</strong>
                      <span>{item.actor_name || item.actor_id}</span>
                    </div>
                    <p>{auditObjectLabel(item)}</p>
                  </div>
                  <div className={styles["audit-meta"]}>
                    <strong>{formatDateTime(item.created_at)}</strong>
                    <span>{item.ip_address || translate("локально")}</span>
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </section>
    </div>
  );
}

function auditObjectLabel(item: {
  action: string;
  object_type: string;
  object_id: string;
  details: Record<string, unknown>;
}) {
  if (item.action === "login") {
    return item.details.method === "telegram"
      ? "Telegram Mini App"
      : translate("Локальный ключ доступа");
  }
  if (item.action === "delete_support_request") {
    return `${translate("Заявка") + " "}${item.object_id}`;
  }
  if (item.action === "resolve_support_request") {
    const status =
      item.details.status === "approved" ? translate("принято в работу") : translate("отклонено");
    return `${translate("Обращение") + " "}${status}${item.object_id ? ` · ${item.object_id}` : ""}`;
  }
  return `${item.object_type}${item.object_id ? ` · ${item.object_id}` : ""}`;
}
