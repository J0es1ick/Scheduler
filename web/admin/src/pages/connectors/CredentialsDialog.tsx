import { translate } from "../../i18n";
import { classNames } from "../../../../shared/classNames";
import styles from "./ConnectorsPage.module.css";
import buttonStyles from "../../ui/button/Button.module.css";
import dialogStyles from "../../ui/dialog/Dialog.module.css";
import { Check, Clipboard, ExternalLink, KeyRound } from "lucide-react";
import { DialogPortal, type ToastMessage } from "../../ui";
import type { ConnectorCredentials } from "../../shared/model";

export function CredentialsDialog({
  value,
  onClose,
  notify,
}: {
  value: ConnectorCredentials;
  onClose: () => void;
  notify: (text: string, tone?: ToastMessage["tone"]) => void;
}) {
  const config = JSON.stringify(
    {
      base_url: window.location.origin,
      connector_id: value.connector_id,
      key_id: value.key_id,
      private_key: value.private_key,
    },
    null,
    2,
  );
  async function copy() {
    await navigator.clipboard.writeText(config);
    notify(translate("Конфигурация скопирована"));
  }
  function download() {
    const link = document.createElement("a");
    link.href = URL.createObjectURL(
      new Blob([config], { type: "application/json" }),
    );
    link.download = `scheduler-connector-${value.connector_id}.json`;
    link.click();
    URL.revokeObjectURL(link.href);
  }
  return (
    <DialogPortal>
      <div className={dialogStyles["dialog-backdrop"]} role="presentation">
        <section className={styles["credentials-dialog"]} role="dialog" aria-modal="true">
          <span className={styles["credentials-icon"]}>
            <KeyRound size={20} />
          </span>
          <h2>{translate("Сохраните закрытый ключ")}</h2>
          <p>{translate("После закрытия это окно восстановить ключ невозможно. При утрате выпустите новый — старый будет отозван.")}</p>
          <pre>{config}</pre>
          <div className={dialogStyles["dialog-actions"]}>
            <button className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])} onClick={() => void copy()}>
              <Clipboard size={15} />{" " + translate("Копировать")}</button>
            <button className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])} onClick={download}>
              <ExternalLink size={15} />{" " + translate("Скачать JSON")}</button>
            <button
              className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
              data-dialog-dismiss
              onClick={onClose}
            >
              <Check size={15} />{" " + translate("Я сохранил ключ")}</button>
          </div>
        </section>
      </div>
    </DialogPortal>
  );
}
