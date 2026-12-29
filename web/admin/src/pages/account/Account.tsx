import { forLanguage, language } from "../../i18n";
import { LanguageSwitch } from "../../../../shared/i18n/LanguageSwitch";
import { useEffect, useState } from "react";
import styles from "./Account.module.css";

type ResponseData = {
  message: string;
  code?: string;
  actions?: string[];
  options?: Record<string, [string, string]>;
};
const labels: Record<string, string> = {
  backup: "Выпустить резервный код",
  recover: "Восстановить аккаунт",
  export: "Скачать мои данные",
  delete: "Удалить аккаунт Scheduler",
  detach: "Отключить этот мессенджер",
  offer: "Подключить MAX",
  join: "Ввести код из Telegram",
  review: "Проверить объединение",
  cancel: "Отмена",
  confirm_detach: "Подтвердить отключение",
  confirm_delete: "Удалить безвозвратно",
  merge: "Объединить профили",
  restore: "Подтвердить восстановление",
};
const names: Record<string, string> = {
  role: "Активная роль",
  group: "Основная группа",
  teacher: "Преподаватель",
};
function accountMessage(message: string, translate: (key: string) => string) {
  return message.split("\n").map((line) => {
    const prefix = ["Ваш профиль — ", "Второй профиль — "].find((item) => line.startsWith(item)) ?? "";
    const text = line.slice(prefix.length);
    const fields = text.split(" · ");
    if (fields.length < 4) return translate(line);
    const role = fields.findIndex((field) => field === "Преподаватель" || field === "Студент");
    if (role >= 0) fields[role] = translate(fields[role]);
    for (let i = fields.length - 3; i < fields.length; i++) {
      fields[i] = fields[i].replace(/^(\d+) (подписок|правок|заметок)$/, (_, count, label) => count + " " + translate(label));
    }
    return translate(prefix) + fields.join(" · ");
  }).join("\n");
}

async function submit(
  token: string,
  action: string,
  code = "",
  choices: Record<string, boolean> = {},
) {
  const response = await fetch("/api/account/access", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ token, action, code, choices }),
    credentials: "omit",
  });
  if (!response.ok)
    throw new Error("Ссылка или код недействительны. Проверьте ввод или откройте /account заново.");
  if (action === "export" || action.startsWith("download:")) {
    const url = URL.createObjectURL(await response.blob());
    const a = document.createElement("a");
    a.href = url;
    a.download = action.split(":")[2] ?? "scheduler.json";
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 30000);
    return;
  }
  return (await response.json()) as ResponseData;
}
export default function Account({ token }: { token: string }) {
  const [current, setLanguage] = useState(language);
  const translate = forLanguage(current);
  const [result, setResult] = useState<ResponseData>();
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState("");
  const [error, setError] = useState("");
  const [code, setCode] = useState("");
  const [choices, choose] = useState<Record<string, boolean>>({});
  useEffect(() => {
    void submit(token, "status")
      .then(setResult)
      .catch((e) => setError(e instanceof Error ? e.message : String(e)));
  }, [token]);
  async function act(action: string) {
    if (["join", "recover", "backup"].includes(action) && !form) {
      setForm(action);
      setCode("");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const data = await submit(token, action, code, choices);
      if (data) {
        setResult(data);
        setForm("");
        setCode("");
        choose({});
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : translate("Не удалось выполнить действие"));
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <span>Scheduler</span>
        <LanguageSwitch current={current} onChange={setLanguage} />
      </header>
      <h1>{translate("Ваш аккаунт")}</h1>
      <p>{result && accountMessage(result.message, translate)}</p>
      {result?.code && <code>{result.code}</code>}
      {Object.entries(result?.options ?? {}).map(([key, values]) => (
        <label key={key}>
          {translate(names[key] || "Личная правка")}
          <select
            value={choices[key] ? "1" : "0"}
            onChange={(e) => choose({ ...choices, [key]: e.target.value === "1" })}
          >
            {values.map((v, i) => (
              <option key={i} value={i}>
                {key === "role" ? translate(v === "teacher" ? "Преподаватель" : "Студент") : key === "group" || key === "teacher" ? accountMessage(v, translate) : v}
              </option>
            ))}
          </select>
        </label>
      ))}
      {form ? (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void act(form);
          }}
        >
          {form === "backup" ? (
            <p>{translate("Прежний код перестанет действовать. Новый код будет показан один раз.")}</p>
          ) : (
            <label>
              {form === "join" ? translate("Код связывания") : translate("Резервный код")}
              <input
                required
                type="password"
                autoComplete="off"
                maxLength={128}
                value={code}
                onChange={(e) => setCode(e.target.value)}
              />
            </label>
          )}
          <button disabled={busy}>{translate("Продолжить")}</button>
          <button type="button" onClick={() => setForm("")}>{translate("Назад")}</button>
        </form>
      ) : (
        result?.actions?.map((action) => (
          <button
            key={action}
            data-danger={action.includes("delete")}
            disabled={busy}
            onClick={() => void act(action)}
          >
            {labels[action] ? translate(labels[action]) : `${translate("Скачать") + " "}${action.split(":")[2]}`}
          </button>
        ))
      )}
      {error && <p role="alert">{translate(error)}</p>}
    </main>
  );
}
