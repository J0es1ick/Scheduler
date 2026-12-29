import { translate } from "../../i18n";
import { formatDate, number } from "../../shared/lib/format";
import { classNames } from "../../../../shared/classNames";
import layoutStyles from "../../ui/layout/Layout.module.css";
import styles from "./DataPage.module.css";
import stateStyles from "../../ui/state/State.module.css";
import formStyles from "../../ui/form/Form.module.css";
import tableStyles from "../../ui/table/Table.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import { useViewState } from "../../shared/hooks/useViewState";
import { useEffect, useRef, useState } from "react";
import {
  BookOpen,
  CalendarDays,
  Eye,
  Layers3,
  PauseCircle,
  PlayCircle,
  Trash2,
  UsersRound,
} from "lucide-react";
import { api } from "../../shared/api";
import {
  EmptyBlock,
  ErrorBlock,
  LoadingBlock,
  PaginationControls,
  SearchField,
  SectionTitle,
  SourceGlyph,
  type ToastMessage,
} from "../../ui";
import { useDebounced, useRemote } from "../../shared/hooks";
import type { GroupView } from "../../shared/model";
import { type GroupAction, GroupLifecycleDialog, GroupLifecycleStatus } from "./GroupLifecycle";

const lessonLabels: Record<string, string> = {
  lecture: translate("Лекция"),
  practice: translate("Практика"),
  lab: translate("Лабораторная"),
  seminar: translate("Семинар"),
  exam: translate("Экзамен"),
  credit: translate("Зачёт"),
  consultation: translate("Консультация"),
  other: translate("Другое"),
};

type GroupStatus = "active" | "inactive" | "all";
type GroupOrder = "name" | "newest" | "oldest";

export function DataPage({
  canManage = false,
  notify,
}: {
  canManage?: boolean;
  notify: (text: string, tone?: ToastMessage["tone"]) => void;
}) {
  const [tab, setTab] = useViewState<"groups" | "lessons">(
    "DataPage:tab",
    "groups",
  );
  const [query, setQuery] = useViewState("DataPage:query", "");
  const [university, setUniversity] = useViewState("DataPage:university", "");
  const [groupStatus, setGroupStatus] = useViewState<GroupStatus>(
    "DataPage:groupStatus",
    "active",
  );
  const [groupOrder, setGroupOrder] = useViewState<GroupOrder>(
    "DataPage:groupOrder",
    "name",
  );
  const [page, setPage] = useViewState("DataPage:page", 1);
  const [selectedGroup, setSelectedGroup] = useViewState<GroupView | null>(
    "DataPage:selectedGroup",
    null,
  );
  const [groupAction, setGroupAction] = useState<{
    group: GroupView;
    action: GroupAction;
  } | null>(null);
  const [busyGroup, setBusyGroup] = useState("");
  const debounced = useDebounced(query);
  const universities = useRemote(() => api.universities(), []);
  const groups = useRemote(
    () =>
      api.groups({
        page,
        q: debounced,
        university,
        status: groupStatus,
        order: groupOrder,
      }),
    [page, debounced, university, groupStatus, groupOrder],
    { enabled: tab === "groups" },
  );
  const lessons = useRemote(
    () =>
      api.lessons({ page, q: debounced, university, group: selectedGroup?.id }),
    [page, debounced, university, selectedGroup?.id],
    { enabled: tab === "lessons" },
  );

  const initialPage = useRef(true);
  useEffect(() => {
    if (initialPage.current) {
      initialPage.current = false;
      return;
    }
    setPage(1);
  }, [
    debounced,
    university,
    groupStatus,
    groupOrder,
    tab,
    selectedGroup?.id,
    setPage,
  ]);

  const openGroup = (group: GroupView) => {
    setSelectedGroup(group);
    setQuery("");
    setTab("lessons");
  };

  const switchTab = (nextTab: "groups" | "lessons") => {
    setTab(nextTab);
    setQuery("");
    if (nextTab === "groups") setSelectedGroup(null);
  };

  async function applyGroupAction() {
    if (!groupAction) return;
    const { group, action } = groupAction;
    setBusyGroup(group.id);
    try {
      if (action === "delete") {
        await api.deleteGroup(group.id);
        notify(`${translate("Группа") + " "}${group.name}${" " + translate("удалена")}`);
      } else {
        const active = action === "activate";
        await api.updateGroup(group.id, active);
        notify(
          active
            ? `${translate("Группа") + " "}${group.name}${" " + translate("снова активна")}`
            : `${translate("Группа") + " "}${group.name}${" " + translate("отключена")}`,
        );
      }
      setGroupAction(null);
      await groups.reload();
    } catch (caught) {
      notify(
        caught instanceof Error
          ? caught.message
          : translate("Не удалось изменить состояние группы"),
        "error",
      );
    } finally {
      setBusyGroup("");
    }
  }

  return (
    <div className={classNames(layoutStyles["page-stack"], styles["data-page"])}>
      <div
        className={classNames(styles["data-toolbar"], tab === "groups" ? stateStyles["has-group-status"] : undefined)}
      >
        <div className={formStyles["segmented-control"]}>
          <button
            className={tab === "groups" ? stateStyles["is-active"] : undefined}
            onClick={() => switchTab("groups")}
          >
            <UsersRound size={17} />{" " + translate("Группы")}</button>
          <button
            className={tab === "lessons" ? stateStyles["is-active"] : undefined}
            onClick={() => switchTab("lessons")}
          >
            <BookOpen size={17} />{" " + translate("Занятия")}</button>
        </div>
        <SearchField
          value={query}
          onChange={setQuery}
          placeholder={
            tab === "groups"
              ? translate("Номер группы или ID")
              : translate("Предмет, преподаватель, аудитория")
          }
        />
        <select
          className={formStyles["select-control"]}
          value={university}
          onChange={(event) => setUniversity(event.target.value)}
          aria-label={translate("Университет")}
        >
          <option value="">{translate("Все университеты")}</option>
          {(universities.data ?? []).map((item) => (
            <option value={item.id} key={item.id}>
              {item.name}
            </option>
          ))}
        </select>
        {tab === "groups" && (
          <>
            <select
              className={formStyles["select-control"]}
              value={groupStatus}
              onChange={(event) =>
                setGroupStatus(event.target.value as GroupStatus)
              }
              aria-label={translate("Состояние групп")}
            >
              <option value="active">{translate("Активные группы")}</option>
              <option value="inactive">{translate("Неактивные группы")}</option>
              <option value="all">{translate("Все группы")}</option>
            </select>
            <select
              className={formStyles["select-control"]}
              value={groupOrder}
              onChange={(event) =>
                setGroupOrder(event.target.value as GroupOrder)
              }
              aria-label={translate("Сортировка групп")}
            >
              <option value="name">{translate("По названию")}</option>
              <option value="newest">{translate("Сначала новые")}</option>
              <option value="oldest">{translate("Сначала старые")}</option>
            </select>
          </>
        )}
      </div>

      {selectedGroup && tab === "lessons" && (
        <div className={styles["active-filter"]}>
          <SourceGlyph name={selectedGroup.university_name} small />
          <span>{translate("Расписание группы") + " "}<strong>{selectedGroup.name}</strong>
          </span>
          <button onClick={() => setSelectedGroup(null)}>{translate("Показать все")}</button>
        </div>
      )}

      {tab === "groups" ? (
        <section className={classNames(layoutStyles["card-surface"], tableStyles["table-card"])}>
          <SectionTitle
            eyebrow={translate("Справочник")}
            title={translate("Учебные группы")}
            action={
              <span className={styles["directory-count"]}>
                {number.format(groups.data?.pagination.total ?? 0)}{" " + translate("групп")}</span>
            }
          />
          {groups.loading && !groups.data ? (
            <LoadingBlock rows={6} />
          ) : groups.error ? (
            <ErrorBlock message={groups.error} retry={groups.reload} />
          ) : !groups.data?.items.length ? (
            <EmptyBlock
              title={translate("Группы не найдены")}
              text={translate("Попробуйте изменить университет, состояние или поисковый запрос.")}
            />
          ) : (
            <>
              <div className={classNames(tableStyles["responsive-table"], styles["groups-table"])}>
                <div className={tableStyles["table-head"]}>
                  <span>{translate("Группа")}</span>
                  <span>{translate("Состояние")}</span>
                  <span>{translate("Университет")}</span>
                  <span>{translate("Связанные данные")}</span>
                  <span>{translate("Появилась")}</span>
                  <span>{translate("Действия")}</span>
                </div>
                {groups.data.items.map((group) => (
                  <div
                    className={classNames(tableStyles["table-row"], styles["group-directory-row"], group.is_active ? undefined : stateStyles["is-inactive"])}
                    key={group.id}
                  >
                    <div data-label={translate("Группа")}>
                      <SourceGlyph name={group.university_name} small />
                      <button
                        className={styles["group-name-button"]}
                        onClick={() => openGroup(group)}
                      >
                        <strong>{group.name}</strong>
                        <span>{group.id}</span>
                      </button>
                    </div>
                    <div data-label={translate("Состояние")}>
                      <GroupLifecycleStatus group={group} />
                    </div>
                    <div data-label={translate("Университет")}>
                      <strong>{group.university_name}</strong>
                    </div>
                    <div data-label={translate("Связанные данные")}>
                      <strong>
                        {number.format(group.lesson_count)}{" " + translate("занятий ·")}{" "}
                        {number.format(group.subscription_count)}{" " + translate("подписок")}</strong>
                      <span>{translate("Основная у") + " "}{number.format(group.default_group_count)}{" " + translate("· чатов") + " "}{number.format(group.chat_count)}{" " + translate("· правок")}{" "}
                        {number.format(group.override_count)}
                      </span>
                    </div>
                    <div data-label={translate("Появилась")}>
                      <strong>{formatDate(group.created_at)}</strong>
                      <span>{translate("Обновлена") + " "}{formatDate(group.updated_at)}</span>
                    </div>
                    <div className={styles["group-row-actions"]} data-label={translate("Действия")}>
                      {canManage &&
                        (group.is_active ? (
                          <button
                            className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                            onClick={() =>
                              setGroupAction({ group, action: "deactivate" })
                            }
                          >
                            <PauseCircle size={15} />{" " + translate("Отключить")}</button>
                        ) : group.manually_disabled && group.source_active ? (
                          <button
                            className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                            onClick={() =>
                              setGroupAction({ group, action: "activate" })
                            }
                          >
                            <PlayCircle size={15} />{" " + translate("Включить")}</button>
                        ) : null)}
                      {canManage && !group.source_active && (
                        <button
                          className={classNames(buttonStyles["button"], buttonStyles["button-danger-soft"])}
                          onClick={() =>
                            setGroupAction({ group, action: "delete" })
                          }
                        >
                          <Trash2 size={15} />{" " + translate("Удалить")}</button>
                      )}
                      <button
                        className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
                        onClick={() => openGroup(group)}
                      >
                        <Eye size={15} />{" " + translate("Занятия")}</button>
                    </div>
                  </div>
                ))}
              </div>
              <PaginationControls
                pagination={groups.data.pagination}
                onPage={setPage}
              />
            </>
          )}
        </section>
      ) : (
        <section className={styles["lesson-browser"]}>
          <SectionTitle
            eyebrow={translate("Снимок")}
            title={
              selectedGroup ? `${translate("Группа") + " "}${selectedGroup.name}` : translate("Все занятия")
            }
          />
          {lessons.loading && !lessons.data ? (
            <LoadingBlock rows={6} />
          ) : lessons.error ? (
            <ErrorBlock message={lessons.error} retry={lessons.reload} />
          ) : !lessons.data?.items.length ? (
            <EmptyBlock
              title={translate("Занятия не найдены")}
              text={translate("В актуальном снимке нет подходящих записей.")}
            />
          ) : (
            <>
              <div className={styles["lesson-grid"]}>
                {lessons.data.items.map((lesson) => (
                  <article className={styles["lesson-card"]} key={lesson.id}>
                    <div className={styles["lesson-time"]}>
                      <strong>{lesson.time_start}</strong>
                      <span>{lesson.time_end}</span>
                      <i />
                    </div>
                    <div className={styles["lesson-main"]}>
                      <span className={styles["lesson-type"]}>
                        {lessonLabels[lesson.type] ?? lesson.type}
                      </span>
                      <h3>{lesson.subject}</h3>
                      <p>
                        {lesson.teacher || translate("Преподаватель не указан")} ·{" "}
                        {lesson.room || translate("аудитория не указана")}
                      </p>
                      <div>
                        <span>
                          <Layers3 size={14} /> {lesson.group_name}
                        </span>
                        <span>
                          <CalendarDays size={14} />{" "}
                          {lesson.special_date
                            ? formatDate(lesson.special_date)
                            : `${formatDate(lesson.valid_from)} — ${formatDate(lesson.valid_to)}`}
                        </span>
                      </div>
                    </div>
                  </article>
                ))}
              </div>
              <PaginationControls
                pagination={lessons.data.pagination}
                onPage={setPage}
              />
            </>
          )}
        </section>
      )}

      {groupAction && (
        <GroupLifecycleDialog
          group={groupAction.group}
          action={groupAction.action}
          busy={busyGroup === groupAction.group.id}
          onCancel={() => setGroupAction(null)}
          onConfirm={() => void applyGroupAction()}
        />
      )}
    </div>
  );
}
