import { translate } from "../../i18n";
import { classNames } from "../../../../shared/classNames";
import buttonStyles from "../../ui/button/Button.module.css";
import { ArrowLeft, Pause, Play, Send, ShieldCheck, TestTube2 } from "lucide-react";
import type { ConnectorClient, ConnectorStatus } from "../../shared/model";

export function ConnectorActions({
  item,
  busy,
  onTransition,
}: {
  item: ConnectorClient;
  busy: boolean;
  onTransition: (status: ConnectorStatus) => void;
}) {
  if (item.status === "draft")
    return (
      <>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
          disabled={busy}
          onClick={() => onTransition("testing")}
        >
          <TestTube2 size={15} />{" " + translate("Начать тестирование")}</button>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-danger-soft"])}
          disabled={busy}
          onClick={() => onTransition("archived")}
        >
          <Pause size={15} />{" " + translate("В архив")}</button>
      </>
    );
  if (item.status === "testing")
    return (
      <>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
          disabled={busy}
          onClick={() => onTransition("pending_review")}
        >
          <Send size={15} />{" " + translate("Передать на проверку")}</button>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
          disabled={busy}
          onClick={() => onTransition("draft")}
        >
          <ArrowLeft size={15} />{" " + translate("В черновик")}</button>
      </>
    );
  if (item.status === "pending_review")
    return (
      <>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
          disabled={busy}
          onClick={() => onTransition("active")}
        >
          <ShieldCheck size={15} />{" " + translate("Активировать проверенный снимок")}</button>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-ghost"])}
          disabled={busy}
          onClick={() => onTransition("testing")}
        >
          <ArrowLeft size={15} />{" " + translate("На доработку")}</button>
      </>
    );
  if (item.status === "active")
    return (
      <button
        className={classNames(buttonStyles["button"], buttonStyles["button-danger-soft"])}
        disabled={busy}
        onClick={() => onTransition("suspended")}
      >
        <Pause size={15} />{" " + translate("Приостановить")}</button>
    );
  if (item.status === "suspended")
    return (
      <>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
          disabled={busy}
          onClick={() => onTransition("testing")}
        >
          <Play size={15} />{" " + translate("Вернуть в тестирование")}</button>
        <button
          className={classNames(buttonStyles["button"], buttonStyles["button-danger-soft"])}
          disabled={busy}
          onClick={() => onTransition("archived")}
        >
          <Pause size={15} />{" " + translate("В архив")}</button>
      </>
    );
  if (item.status === "archived")
    return (
      <button
        className={classNames(buttonStyles["button"], buttonStyles["button-primary"])}
        disabled={busy}
        onClick={() => onTransition("draft")}
      >
        <ArrowLeft size={15} />{" " + translate("Вернуть в черновики")}</button>
    );
  return null;
}
