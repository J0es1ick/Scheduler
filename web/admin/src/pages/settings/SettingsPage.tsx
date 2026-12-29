import { translate } from "../../i18n";
import { Assistant } from "./assistant/Assistant";
import { Bot, Palette, MessagesSquare } from "lucide-react";
import { BotSettings } from "./BotSettings";
import { AppearanceSettings } from "./AppearanceSettings";
import styles from "./SettingsPage.module.css";

interface SettingsProps {
  owner: boolean;
  hash: string;
  onNavigate: (hash: string) => void;
}

export function SettingsPage({ owner, hash, onNavigate }: SettingsProps) {
  const ai = hash === "#/settings/ai";
  const bots = owner && !ai && hash !== "#/settings/appearance";
  return (
    <section className={styles.page}>
      <div className={styles.tabs} role="group" aria-label={translate("Раздел настроек")}>
        {owner && (
          <button aria-pressed={bots} onClick={() => onNavigate("#/settings")}>
            <Bot size={18} />{translate("Боты")}</button>
        )}
        <button aria-pressed={!bots && !ai} onClick={() => onNavigate("#/settings/appearance")}>
          <Palette size={18} />{translate("Оформление")}</button>
        <button aria-pressed={ai} onClick={() => onNavigate("#/settings/ai")}>
          <MessagesSquare size={18} />
          Scheduler AI
        </button>
      </div>
      {owner && (
        <div hidden={!bots}>
          <BotSettings />
        </div>
      )}
      {!bots && !ai && <AppearanceSettings />}
      {ai && <Assistant owner={owner} />}
    </section>
  );
}
