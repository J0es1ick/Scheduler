import { translate } from "../../../i18n";
import { useState } from "react";
import { labels, roles, type Overview, type Act } from "./model";
import styles from "./Assistant.module.css";

const reasons: Record<string, string> = {
  uncertain: translate("Низкая уверенность"),
  correction: translate("Исправление"),
  unknown: translate("Не распознано"),
  success: translate("Распознано"),
};

export function Management({
  panel,
  data,
  busy,
  act,
}: {
  panel: string;
  data: Overview;
  busy: boolean;
  act: Act;
}) {
  const [kind, setKind] = useState("university");
  return (
    <>
      {panel === "examples" && data.examples && (
        <section>
          <h3>{translate("Проверка примеров")}</h3>
          {!data.examples.length && <p>{translate("Пока нет обезличенных примеров.")}</p>}
          {data.examples.map((item) => (
            <form
              key={item.id}
              onSubmit={(e) => {
                e.preventDefault();
                void act("approve", {
                  id: item.id,
                  value: new FormData(e.currentTarget).get("label"),
                });
              }}
            >
              <label>
                {item.phrase}
                <small>{reasons[item.reason] ?? item.reason}</small>
                <select
                  name="label"
                  disabled={!!item.labels}
                  defaultValue={item.labels?.label || ""}
                  required
                >
                  <option value="">{translate("Выберите смысл запроса")}</option>
                  {Object.entries(labels).map(([v, name]) => (
                    <option key={v} value={v}>
                      {name}
                    </option>
                  ))}
                </select>
              </label>
              {!item.labels && <button disabled={busy}>{translate("Одобрить")}</button>}
              <button disabled={busy} type="button" onClick={() => void act("reject", { id: item.id })}>
                {item.labels ? translate("Исключить") : translate("Отклонить")}
              </button>
            </form>
          ))}
        </section>
      )}
      {panel === "dictionary" && data.dictionary && (
        <section>
          <h3>{translate("Словари")}</h3>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void act("alias", Object.fromEntries(new FormData(e.currentTarget)));
            }}
          >
            <select
              name="kind"
              aria-label={translate("Тип сокращения")}
              value={kind}
              onChange={(e) => setKind(e.target.value)}
            >
              <option value="university">{translate("Вуз")}</option>
              <option value="subject">{translate("Дисциплина")}</option>
            </select>
            {kind === "subject" && (
              <select name="university_id" aria-label={translate("Вуз дисциплины")}>
                <option value="">{translate("Все вузы")}</option>
                {data.universities?.map(({ id, name }) => (
                  <option key={id} value={id}>
                    {name}
                  </option>
                ))}
              </select>
            )}
            <input
              required
              name="id"
              maxLength={100}
              aria-label={translate("Сокращение")}
              placeholder={kind === "subject" ? translate("Например, матан") : translate("Сокращение вуза")}
            />
            <input
              required
              name="value"
              maxLength={512}
              aria-label={translate("Полное название")}
              placeholder={kind === "subject" ? translate("Название из расписания") : translate("Полное название")}
            />
            <button disabled={busy}>{translate("Сохранить")}</button>
          </form>
          {!data.dictionary.length && <p>{translate("Добавьте первое сокращение для поиска по вузу или предмету.")}</p>}
          {data.dictionary.map((row) => (
            <div key={JSON.stringify([row.university_id, row.alias])} className={styles.row}>
              <span className={styles.mapping}>
                {row.alias} → {row.value}
                <small>
                  {row.kind === "university"
                    ? translate("Вуз")
                    : row.university_id
                      ? (data.universities?.find((u) => u.id === row.university_id)?.name ??
                        row.university_id)
                      : translate("Все вузы")}
                </small>
              </span>
              <button
                disabled={busy}
                onClick={() => void act("remove_alias", { id: row.alias, university_id: row.university_id })}
              >{translate("Удалить")}</button>
            </div>
          ))}
        </section>
      )}
      {panel === "admins" && data.admins && (
        <section>
          <h3>{translate("Разрешения администраторов")}</h3>
          <p>{translate("Включать помощника, менять параметры обучения и публиковать версии может только владелец.")}</p>
          {!data.admins.length && <p>{translate("Других администраторов пока нет.")}</p>}
          {data.admins.map(({ id, name, ...rights }) => (
            <article key={id}>
              <strong>{name}</strong>
              <div className={styles.row}>
                {(Object.keys(roles) as (keyof typeof roles)[]).map((k) => (
                  <label key={k}>
                    <input
                      type="checkbox"
                      checked={rights[k]}
                      disabled={busy}
                      onChange={(e) =>
                        void act("permissions", {
                          id,
                          rights: { ...rights, [k]: e.target.checked },
                        })
                      }
                    />
                    {roles[k]}
                  </label>
                ))}
              </div>
            </article>
          ))}
        </section>
      )}
    </>
  );
}
