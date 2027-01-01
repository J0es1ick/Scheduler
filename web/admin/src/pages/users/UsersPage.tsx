import { translate } from "../../i18n";
import { formatDateTime } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import styles from "./UsersPage.module.css";
import stateStyles from "../../ui/state/State.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import { useViewState } from "../../shared/hooks/useViewState";
import { useState } from "react";
import { Shield } from "lucide-react";
import { api } from "../../shared/api";
import { EmptyBlock, ErrorBlock, LoadingBlock, PaginationControls, SearchField, type ToastMessage } from "../../ui";
import { useDebounced, useRemote } from "../../shared/hooks";
import type { AdminIdentity, AdminRole, UserRestrictions } from "../../shared/model";

const roleLabels: Record<AdminRole, string> = {
  none: translate("Нет доступа"),
  read_only: translate("Только просмотр"),
  support: translate("Поддержка"),
  editor: translate("Редактор"),
  reviewer: translate("Проверяющий"),
  operator: translate("Оператор"),
  owner: translate("Владелец"),
};

export function UsersPage({
  user,
  notify,
}: {
  user: AdminIdentity;
  notify: (text: string, tone?: ToastMessage["tone"]) => void;
}) {
  const [query, setQuery] = useViewState("users:query", "");
  const [busy, setBusy] = useState<Set<string>>(() => new Set());
  const markBusy = (id: string, value: boolean) =>
    setBusy((current) => {
      const next = new Set(current);
      if (value) next.add(id);
      else next.delete(id);
      return next;
    });
  const debounced = useDebounced(query);
  const [filter, setFilter] = useState("all");
  const [page, setPage] = useState(1);
  const users = useRemote(() => api.users(debounced, filter, page), [debounced, filter, page]);
  const visibleUsers = users.data?.items;
  const pagination = users.data?.pagination;
  const changePage = (next: number) => {
    setPage(next);
    window.scrollTo({ top: 0, behavior: "instant" });
  };
  const changeRole = async (id: string, role: AdminRole) => {
    markBusy(id, true);
    try {
      await api.updateUser(id, role);
      notify(`${translate("Назначена роль:") + " "}${roleLabels[role]}`);
      await users.reload();
    } catch (caught) {
      notify(
        caught instanceof Error ? caught.message : translate("Не удалось изменить роль"),
        "error",
      );
    } finally {
      markBusy(id, false);
    }
  };

  const changeRestriction = async (
    id: string,
    field: keyof UserRestrictions,
    value: boolean,
  ) => {
    markBusy(id, true);
    try {
      const result = await api.updateUserRestrictions(id, { [field]: value });
      users.setData((current) =>
        current && {
          ...current,
          items: current.items.map((item) => item.id === id ? { ...item, ...result } : item),
        },
      );
      notify(
        field === "bot_blocked"
          ? result.bot_blocked
            ? translate("Бот заблокирован для пользователя")
            : translate("Бот снова доступен пользователю")
          : result.support_blocked
            ? translate("Новые обращения запрещены")
            : translate("Новые обращения разрешены"),
      );
    } catch (caught) {
      notify(
        caught instanceof Error
          ? caught.message
          : translate("Не удалось изменить ограничение"),
        "error",
      );
    } finally {
      markBusy(id, false);
    }
  };

  return (
    <div className={classNames(layoutStyles["page-stack"], styles["users-page"])}>
      <div className={classNames(layoutStyles["page-intro"], layoutStyles["compact-intro"])}>
        <div>
          <h2>{translate("Пользователи и права")}</h2>
          <p>{translate("Права доступа и ограничения применяются сразу.")}</p>
          <details className={styles.help}>
            <summary>{translate("Как работают ограничения")}</summary>{translate("Для входа в админку нужна подтверждённая учётная запись Telegram. Блокировка бота отключает ответы и уведомления. Запрет обращений закрывает только горячую линию.")}</details>
        </div>
        <SearchField
          value={query}
          onChange={(value) => {
            setQuery(value);
            setPage(1);
          }}
          placeholder={translate("ID или username")}
        />
      </div>
      <section aria-label={translate("Пользователи")}>
        <div className={styles.filters} role="group" aria-label={translate("Фильтр пользователей")}>
          {Object.entries({all: translate("Все"), student: translate("Студенты"), teacher: translate("Преподаватели"), admin: translate("Администраторы")}).map(([id, title]) =>
            <button type="button" key={id} aria-pressed={id === filter} onClick={() => { setFilter(id); setPage(1); }}>{title}</button>)}
        </div>
        {query !== debounced || (users.loading && !users.data) ? (
          <LoadingBlock rows={6} />
        ) : users.error ? (
          <ErrorBlock message={users.error} retry={users.reload} />
        ) : !visibleUsers?.length ? (
          <EmptyBlock
            title={translate("Пользователей нет")}
            text={query || filter !== "all" ? translate("Измените запрос или выберите другой фильтр.") : translate("Они появятся после первого запуска бота.")}
          />
        ) : (
          <div className={styles["user-grid"]}>
            {visibleUsers.map((item) => (
              <article
                className={styles["user-card"]}
                key={item.id}
                aria-label={`${translate("Пользователь") + " "}${item.username || item.id}`}
              >
                <div
                  className={classNames(styles["user-avatar"], item.is_admin ? stateStyles["is-admin"] : undefined)}
                >
                  {(item.username || item.id).slice(0, 1).toUpperCase()}
                </div>
                <div className={styles["user-copy"]}>
                  <div>
                    <h3>
                      {item.username
                        ? `@${item.username.replace("@", "")}`
                        : `ID ${item.id}`}
                    </h3>
                    {item.is_admin && (
                      <span className={styles["admin-label"]}>
                        <Shield size={12} /> admin
                      </span>
                    )}
                  </div>
                  <p>Telegram ID: {item.id}</p>
                  <dl className={styles["user-details"]}>
                    <div>
                      <dt>{translate("Расписание")}</dt>
                      <dd>
                        {item.role === "teacher"
                          ? `${translate("Преподаватель ·") + " "}${item.teacher_name || translate("не выбран")}${item.teacher_university_name ? ` · ${item.teacher_university_name}` : ""}`
                          : `${translate("Студент ·") + " "}${item.default_group_name || translate("группа не выбрана")}${item.default_group_university_name ? ` · ${item.default_group_university_name}` : ""}`}
                      </dd>
                    </div>
                    <div>
                      <dt>{translate("Подписки на группы")}</dt>
                      <dd>{item.subscriptions}</dd>
                    </div>
                    <div>
                      <dt>{translate("Обновления сервиса")}</dt>
                      <dd>
                        {item.service_updates_consent == null
                          ? translate("Ответа нет")
                          : item.service_updates_consent
                            ? translate("Согласие получено")
                            : translate("Отказ")}
                      </dd>
                    </div>
                    <div>
                      <dt>{translate("Ежедневное расписание")}</dt>
                      <dd>
                        {item.daily_enabled
                          ? [item.daily_time, item.schedule_timezone].filter(Boolean).join(" · ")
                          : translate("Выключено")}
                      </dd>
                    </div>
                    <div>
                      <dt>{translate("Уведомления")}</dt>
                      <dd>
                        {item.notifications_enabled ? translate("Включены") : translate("Выключены")}
                      </dd>
                    </div>
                    <div>
                      <dt>{translate("Дата регистрации")}</dt>
                      <dd>{formatDateTime(item.created_at)}</dd>
                    </div>
                  </dl>
                </div>
                <div className={styles["user-actions"]}>
                  <label className={styles["role-select"]}>
                    <Shield size={15} />
                    <select
                      aria-label={translate("Административная роль")}
                      value={item.admin_role}
                      disabled={busy.has(item.id) || item.id === user.id}
                      onChange={(event) =>
                        void changeRole(
                          item.id,
                          event.target.value as AdminRole,
                        )
                      }
                    >
                      {Object.entries(roleLabels).map(([role, label]) => (
                        <option key={role} value={role}>
                          {label}
                        </option>
                      ))}
                    </select>
                  </label>
                  <div className={styles["user-restrictions"]}>
                    <span
                      className={item.bot_blocked ? classNames(styles["restriction-status"], stateStyles["is-blocked"]) : styles["restriction-status"]}
                    >{translate("Бот:") + " "}{item.bot_blocked ? translate("заблокирован") : translate("доступен")}
                    </span>
                    <button
                      type="button"
                      className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                      disabled={busy.has(item.id)}
                      onClick={() =>
                        void changeRestriction(
                          item.id,
                          "bot_blocked",
                          !item.bot_blocked,
                        )
                      }
                    >
                      {item.bot_blocked
                        ? translate("Разблокировать бота")
                        : translate("Заблокировать бота")}
                    </button>
                    <span
                      className={item.support_blocked ? classNames(styles["restriction-status"], stateStyles["is-blocked"]) : styles["restriction-status"]}
                    >{translate("Обращения:")}{" "}
                      {item.support_blocked ? translate("запрещены") : translate("разрешены")}
                    </span>
                    <button
                      type="button"
                      className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                      disabled={busy.has(item.id)}
                      onClick={() =>
                        void changeRestriction(
                          item.id,
                          "support_blocked",
                          !item.support_blocked,
                        )
                      }
                    >
                      {item.support_blocked
                        ? translate("Разрешить обращения")
                        : translate("Запретить обращения")}
                    </button>
                  </div>
                </div>
              </article>
            ))}
          </div>
        )}
        {pagination && query === debounced && (page > 1 || pagination.total > pagination.page_size) && (
          <PaginationControls pagination={pagination} onPage={changePage} />
        )}
      </section>
    </div>
  );
}
