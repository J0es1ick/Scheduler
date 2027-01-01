import { translate, formatLocale } from "../../i18n";
import { useUnsavedChanges } from "../../shared/hooks/useUnsavedChanges";
import { useRefresh } from "../personal-shared/events";
import { classNames } from "../../../../shared/classNames";
import styles from "./NotificationCenter.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import personalUIStyles from "../personal-shared/PersonalUI.module.css";
import { useEffect, useRef, useState } from "react";
import { Bell, Check, Moon, Send } from "lucide-react";
import { request, dateLabel, PersonalError } from "../personal-shared/api";

interface Preferences {
  changes: boolean;
  daily_enabled: boolean;
  daily_time: string;
  daily_day_offset: number;
  daily_weekdays: number;
  daily_skip_empty: boolean;
  paused_until: string;
  reminder_enabled: boolean;
  reminder_minutes: number;
  quiet_enabled: boolean;
  quiet_start: string;
  quiet_end: string;
  service_updates: boolean | null;
  version: string;
}
interface Settings { preferences: Preferences; timezone: string; preview: { kind: string; at: string; date: string; label: string }[] }
const weekdays = [translate("Пн"), translate("Вт"), translate("Ср"), translate("Чт"), translate("Пт"), translate("Сб"), translate("Вс")];

export function NotificationCenter() {
  const [data, setData] = useState<Settings>();
  const [draft, setDraft] = useState<Preferences>();
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  const [retry, setRetry] = useState(0);
  const editing = useRef(false);
  const saving = useRef(false);
  const sequence = useRef(0);
  const dirty = Boolean(draft && data && JSON.stringify(draft) !== JSON.stringify(data.preferences));
  useUnsavedChanges(dirty);
  useRefresh("notifications", setRetry);
  useRefresh("schedule", setRetry);

  useEffect(() => {
    const id = ++sequence.current;
    if (saving.current) return;
    let active = true;
    void request<Settings>("notifications")
      .then((result) => {
        if (!active || id !== sequence.current) return;
        setData(result);
        if (!editing.current) setDraft(result.preferences);
        setError("");
      })
      .catch((e: unknown) => {
        if (active && id === sequence.current)
          setError(e instanceof Error ? e.message : translate("Не удалось загрузить настройки"));
      });
    return () => { active = false; };
  }, [retry]);

  function update(fields: Partial<Preferences>) {
    if (!draft || !data) return;
    const next = { ...draft, ...fields };
    editing.current = JSON.stringify(next) !== JSON.stringify(data.preferences);
    setDraft(next);
    setSaved(false);
  }

  async function save() {
    if (saving.current || !dirty || !draft?.daily_weekdays || draft.version !== data?.preferences.version) return;
    saving.current = true;
    sequence.current++;
    setBusy(true);
    setError("");
    setSaved(false);
    try {
      const result = await request<Settings>("notifications", "PUT", draft);
      editing.current = false;
      setData(result);
      setDraft(result.preferences);
      setSaved(true);
    } catch (e) {
      if (e instanceof PersonalError && e.status === 409) setRetry((value) => value + 1);
      setError(e instanceof Error ? e.message : translate("Не удалось сохранить"));
    } finally {
      saving.current = false;
      setBusy(false);
    }
  }
  if (!data || !draft) return <section className={styles["personal-settings"]}><p>{error || translate("Загружаем настройки…")}</p>{error && <button className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])} onClick={() => setRetry((n) => n + 1)}>{translate("Повторить")}</button>}</section>;
  const p = data.preferences;
  return <section className={styles["personal-settings"]} aria-label={translate("Уведомления")}>
    <div className={styles["personal-settings-summary"]}><h2><Bell size={22} />{" " + translate("Что будет приходить")}</h2><ul>
      <li>{translate("Изменения вашего расписания и подгруппы —") + " "}{p.changes ? translate("сразу, с учётом тихих часов") : translate("выключены")}</li>
      <li>{translate("Расписание на") + " "}{p.daily_day_offset ? translate("завтра") : translate("сегодня")} — {p.daily_enabled ? `${p.daily_time} · ${weekdays.filter((_, i) => p.daily_weekdays & (1 << i)).join(", ")}` : translate("выключено")}</li>
      <li>{translate("Напоминания —") + " "}{p.reminder_enabled ? `${translate("за") + " "}${p.reminder_minutes}${" " + translate("мин.")}` : translate("выключены")}</li>
      <li>{translate("Тихие часы —") + " "}{p.quiet_enabled ? `${p.quiet_start}–${p.quiet_end}` : translate("выключены")}</li>
      <li>{translate("Новости Scheduler —") + " "}{p.service_updates ? translate("включены") : translate("выключены")}</li>
      {p.paused_until && <li>{translate("Уведомления о расписании возобновятся") + " "}{dateLabel(p.paused_until)}</li>}
    </ul><small>{translate("Все часы указаны по времени вуза:") + " "}{data.timezone}</small></div>
    <form onSubmit={(e) => { e.preventDefault(); void save(); }}>
      <fieldset disabled={busy}>
        <legend>{translate("Расписание и напоминания")}</legend>
        <label className={personalUIStyles["personal-check"]}><input type="checkbox" checked={draft.changes} onChange={(e) => update({ changes: e.target.checked })} />{translate("Сообщать об изменениях расписания")}</label>
        <label className={personalUIStyles["personal-check"]}><input type="checkbox" checked={draft.daily_enabled} onChange={(e) => update({ daily_enabled: e.target.checked })} />{translate("Присылать расписание по времени")}</label>
        <div className={personalUIStyles["personal-form-grid"]}><label>{translate("Какое расписание")}<select value={draft.daily_day_offset} onChange={(e) => update({ daily_day_offset: Number(e.target.value) })}><option value={0}>{translate("На сегодня")}</option><option value={1}>{translate("На завтра")}</option></select></label><label>{translate("Время отправки")}<input type="time" required value={draft.daily_time} onChange={(e) => update({ daily_time: e.target.value })} /></label></div>
        <div className={styles["personal-weekdays"]} role="group" aria-label={translate("Дни отправки")}>{weekdays.map((day, i) => <button type="button" key={day} aria-pressed={!!(draft.daily_weekdays & (1 << i))} onClick={() => update({ daily_weekdays: draft.daily_weekdays ^ (1 << i) })}>{day}</button>)}</div>
        {!draft.daily_weekdays && <p role="alert" className={personalUIStyles["personal-error"]}>{translate("Выберите хотя бы один день отправки.")}</p>}
        <p className={personalUIStyles["personal-note"]}>{translate("Выбраны дни отправки сообщения. Для режима «на завтра» расписание относится к следующему дню.")}</p>
        <label className={personalUIStyles["personal-check"]}><input type="checkbox" checked={draft.daily_skip_empty} onChange={(e) => update({ daily_skip_empty: e.target.checked })} />{translate("Пропускать дни без занятий")}</label>
        <label className={personalUIStyles["personal-check"]}><input type="checkbox" checked={draft.reminder_enabled} onChange={(e) => update({ reminder_enabled: e.target.checked })} />{translate("Напоминать перед парами")}</label>
        <label>{translate("За сколько минут")}<input type="number" min={5} max={180} required value={draft.reminder_minutes} onChange={(e) => update({ reminder_minutes: Number(e.target.value) })} /></label>
      </fieldset>
      <fieldset disabled={busy}><legend><Moon size={18} />{" " + translate("Тишина и пауза")}</legend>
        <label className={personalUIStyles["personal-check"]}><input type="checkbox" checked={draft.quiet_enabled} onChange={(e) => update({ quiet_enabled: e.target.checked })} />{translate("Включить тихие часы")}</label>
        <div className={personalUIStyles["personal-form-grid"]}><label>{translate("С")}<input type="time" required value={draft.quiet_start} onChange={(e) => update({ quiet_start: e.target.value })} /></label><label>{translate("До")}<input type="time" required value={draft.quiet_end} onChange={(e) => update({ quiet_end: e.target.value })} /></label></div>
        <p className={personalUIStyles["personal-note"]}>{translate("Изменения подождут окончания тихих часов. Напоминания в это время пропускаются. Отправка расписания по времени — исключение: оно придёт в выбранный час.")}</p>
        <label>{translate("Пауза до даты — возобновить с")}<input type="date" value={draft.paused_until} onChange={(e) => update({ paused_until: e.target.value })} /></label>
        {draft.paused_until && <button type="button" className={buttonStyles["text-button"]} onClick={() => update({ paused_until: "" })}>{translate("Снять паузу")}</button>}
        <p className={personalUIStyles["personal-note"]}>{translate("Пауза действует на изменения расписания, ежедневную отправку и напоминания. Ответы поддержки и важные сообщения сервиса могут приходить.")}</p>
      </fieldset>
      <fieldset disabled={busy}><legend>{translate("Новости")}</legend><label className={personalUIStyles["personal-check"]}><input type="checkbox" checked={draft.service_updates === true} onChange={(e) => update({ service_updates: e.target.checked })} />{translate("Получать новости об обновлениях Scheduler")}</label></fieldset>
      {error && <p role="alert" className={personalUIStyles["personal-error"]}>{error} <button type="button" className={buttonStyles["text-button"]} onClick={() => setRetry((n) => n + 1)}>{translate("Загрузить сохранённые настройки")}</button></p>}
      {p.version !== draft.version && <p role="alert">{translate("Настройки обновились. Сверьте черновик со сводкой выше.") + " "}<button type="button" className={buttonStyles["text-button"]} onClick={() => { editing.current = false; setDraft(p); }}>{translate("Загрузить сохранённое")}</button> <button type="button" className={buttonStyles["text-button"]} onClick={() => setDraft({ ...draft, version: p.version })}>{translate("Оставить черновик")}</button></p>}
      <div className={styles["personal-save-bar"]}><button type="submit" className={classNames(buttonStyles["button"], buttonStyles["button-primary"])} disabled={busy || !dirty || p.version !== draft.version || !draft.daily_weekdays}>{busy ? translate("Сохраняем…") : translate("Сохранить настройки")}</button>{saved && <span role="status"><Check size={16} />{" " + translate("Сохранено")}</span>}</div>
    </form>
    <section className={styles["personal-preview"]}><h2><Send size={20} />{" " + translate("Ближайшие сообщения")}</h2><p className={personalUIStyles["personal-note"]}>{translate("Предпросмотр на 7 дней по сохранённым настройкам. Время может измениться вместе с расписанием.")}</p>{dirty && <p>{translate("Сохраните изменения, чтобы обновить предпросмотр.")}</p>}{!data.preview.length ? <p>{translate("Плановых сообщений в ближайшие 7 дней нет.")}</p> : <ol>{data.preview.map((item, i) => <li key={`${item.at}:${i}`}><time>{new Intl.DateTimeFormat(formatLocale, { timeZone: data.timezone, day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }).format(new Date(item.at))}</time><span>{item.kind === "reminder" ? `${translate("Напоминание:") + " "}${item.label}` : `${item.label} · ${dateLabel(item.date)}`}</span></li>)}</ol>}</section>
  </section>;
}
