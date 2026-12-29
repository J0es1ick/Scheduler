import { translate } from "../../../i18n";
import { useState } from "react";
import { GraduationCap, Send, MessageCircle, Smartphone, Radio, Play } from "lucide-react";
import type { Settings, Act } from "./model";
import styles from "./Assistant.module.css";

const channels = [
  ["telegram", "Telegram", Send],
  ["max", "MAX", MessageCircle],
  ["mini", translate("Миниапп"), Smartphone],
] as const;

type Props = {
  config: Settings;
  busy: boolean;
  owner: boolean;
  act: Act;
  pending: boolean;
  connected: boolean;
};

export function Controls(props: Props) {
  const { config, busy, owner, act } = props;
  return (
    <div className={styles.grid}>
      <section>
        <h3>
          <Radio size={19} />{" " + translate("Каналы")}</h3>
        <p>{translate("Изменения применяются со следующего сообщения. Перезапуск не нужен.")}</p>
        <div>
          {channels.map(([surface, name, Icon]) => {
            const enabled = config[`${surface}_enabled`];
            const available = surface === "max" ? config.max_available : config.telegram_available;
            const status = !available
              ? translate("Бот выключен в настройках")
              : !config.enabled
                ? translate("Общая пауза")
                : enabled
                  ? props.connected
                    ? translate("Принимает запросы")
                    : translate("Модель недоступна")
                  : translate("AI выключен");
            return (
              <div className={styles.channel} key={surface}>
                <span className={styles.icon}>
                  <Icon size={20} />
                </span>
                <div>
                  <strong>{name}</strong>
                  <small>{status}</small>
                </div>
                <button
                  type="button"
                  className={styles.switch}
                  role="switch"
                  aria-label={surface === "mini" ? translate("AI в миниаппе") : (translate("AI в") + " ") + name}
                  disabled={busy || !owner}
                  aria-checked={enabled}
                  onClick={() => void act("toggle", { surface, enabled: !enabled, version: config.version })}
                />
              </div>
            );
          })}
        </div>
        {config.enabled &&
          !(
            (config.telegram_available && (config.telegram_enabled || config.mini_enabled)) ||
            (config.max_available && config.max_enabled)
          ) && (
            <p className={styles.warning}>{translate("Нет доступных каналов. Проверьте переключатели AI и настройки ботов.")}</p>
          )}
        <small>{translate("При отключении неподтверждённые действия помощника в выбранном канале отменяются.")}</small>
      </section>
      <Training key={[config.threshold, config.interval_days].join("-")} {...props} />
    </div>
  );
}

function Training({ config, busy, owner, act, pending }: Props) {
  const auto = config.auto_training;
  const [threshold, setThreshold] = useState(String(config.threshold));
  const [interval, setInterval] = useState(String(config.interval_days));
  const changed = +threshold !== config.threshold || +interval !== config.interval_days;
  return (
    <section>
      <div className={styles.row}>
        <h3>
          <GraduationCap size={21} />{" " + translate("Автообучение")}</h3>
        <button
          type="button"
          className={styles.switch}
          role="switch"
          aria-label={translate("Автообучение")}
          aria-checked={auto}
          disabled={busy || !owner}
          onClick={() =>
            void act("toggle", { surface: "auto_training", enabled: !auto, version: config.version })
          }
        />
      </div>
      <p>
        {auto
          ? translate("Обучение начнётся при достижении любого из двух условий.")
          : translate("Новые запуски по расписанию и числу примеров приостановлены. Ручной запуск доступен.")}
      </p>
      <form
        className={styles.training}
        onSubmit={(e) => {
          e.preventDefault();
          if (changed && owner && !busy)
            void act("settings", {
              threshold: +threshold,
              interval_days: +interval,
              version: config.version,
            });
        }}
      >
        <div className={styles.fields}>
          <label>{translate("Одобренных примеров")}<input
              type="number"
              min={1}
              max={1000000}
              required
              disabled={!owner || busy}
              value={threshold}
              onChange={(e) => setThreshold(e.target.value)}
            />
          </label>
          <label>{translate("Интервал в днях")}<input
              type="number"
              min={1}
              max={3650}
              required
              disabled={!owner || busy}
              value={interval}
              onChange={(e) => setInterval(e.target.value)}
            />
          </label>
        </div>
        {owner && (
          <div className={styles.actions}>
            <button className={styles.primary} disabled={busy || !changed}>{translate("Сохранить")}</button>
            <button type="button" disabled={busy || pending || changed} onClick={() => void act("train")}>
              <Play size={15} />
              {pending ? translate("Задание в очереди или в работе") : translate("Запустить вручную")}
            </button>
          </div>
        )}
        <small>
          {changed ? (translate("Есть несохранённые изменения.") + " ") : ""}{translate("Переключатель действует сразу. Текущее обучение продолжится независимо от ответов AI. Новую версию публикует владелец.")}</small>
      </form>
    </section>
  );
}
