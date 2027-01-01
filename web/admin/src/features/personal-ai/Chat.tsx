import { translate } from "../../i18n";
import { announceChanges, type Selection } from "../personal-shared/events";
import { useState, useRef, useEffect, useLayoutEffect } from "react";
import { MessagesSquare, RotateCcw, ArrowUp, X } from "lucide-react";
import { request, login, PersonalError, type Profile } from "../personal-shared/api";
import styles from "./Chat.module.css";

type Reply = {
  text: string;
  ticket?: string;
  choice_id?: string;
  choices?: string[];
  changed?: string[];
  mine?: boolean;
  scope?: Selection;
  files?: { Name: string; Data: string }[];
};
type Input = {
  id: string;
  text: string;
  ticket?: string;
  choice_id?: string;
  target?: string;
  lesson?: string;
  date?: string;
};

function download(file: { Name: string; Data: string }) {
  const url = URL.createObjectURL(
    new Blob([Uint8Array.from(atob(file.Data), (x) => x.charCodeAt(0))]),
  );
  const link = document.createElement("a");
  link.download = file.Name;
  link.href = url;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
}
export function Chat({ profile, update }: { profile: Profile; update: (p: Profile) => void }) {
  const [open, setOpen] = useState(false);
  const [selection, select] = useState<Selection>();
  const [draft, setDraft] = useState("");
  const [pending, setPending] = useState(false);
  const [retry, setRetry] = useState<{ packet: Input; scope?: Selection }>();
  const [messages, setMessages] = useState<Reply[]>([
    {
      text: translate("Привет! Помогу разобраться с расписанием и внести личные правки."),
      choices: ["Сколько пар завтра?", "Когда следующая пара?", "Конфиденциальность"],
    },
  ]);
  const dialog = useRef<HTMLDialogElement>(null);
  const thread = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const element = dialog.current;
    if (!element || !open) return;
    const mobile = window.matchMedia("(max-width: 930px)");
    function show() {
      if (!element) return;
      if (element.open) element.close();
      if (mobile.matches) element.showModal();
      else element.show();
      element.focus({ preventScroll: true });
    }
    show();
    mobile.addEventListener("change", show);
    return () => {
      mobile.removeEventListener("change", show);
      element.close();
    };
  }, [open]);
  useEffect(() => {
    function choose(e: Event) {
      const next = (e as CustomEvent<Selection | undefined>).detail;
      select((current) =>
        current && next && current.lesson === next.lesson && current.target === next.target && current.date === next.date
          ? current
          : next,
      );
      if (next) setOpen(true);
    }
    window.addEventListener("scheduler:discuss", choose);
    return () => window.removeEventListener("scheduler:discuss", choose);
  }, []);
  useEffect(() => {
    window.dispatchEvent(new Event("scheduler:dialog-state"));
    if (!open) return;
    function close() {
      setOpen(false);
    }
    function key(e: KeyboardEvent) {
      if (e.key === "Escape") close();
    }
    window.addEventListener("scheduler:close-ai", close);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("scheduler:close-ai", close);
      window.removeEventListener("keydown", key);
    };
  }, [open]);
  useEffect(() => {
    if (open && thread.current) thread.current.scrollTop = thread.current.scrollHeight;
  }, [messages, open, pending, retry]);
  async function send(
    text: string,
    options: { ticket?: string; replay?: Input; label?: string; choice_id?: string } = {},
  ) {
    const { ticket, replay, label, choice_id } = options;
    if (pending || !text.trim()) return;
    const packet = replay ?? {
      id: crypto.randomUUID(),
      text: text.trim(),
      ticket,
      choice_id,
      target: choice_id ? undefined : selection?.target,
      date: choice_id ? undefined : selection?.date,
      lesson: choice_id ? undefined : selection?.lesson,
    };
    setPending(true);
    setRetry(undefined);
    if (!replay) setMessages((list) => [...list.slice(-49), { text: label ?? packet.text, mine: true }]);
    try {
      let reply: Reply;
      try {
        reply = await request<Reply>("chat", "POST", packet);
      } catch (error) {
        if (!(error instanceof PersonalError) || error.status !== 401) throw error;
        const fresh = await login(profile.id);
        update(fresh);
        reply = await request<Reply>("chat", "POST", packet);
      }
      setMessages((list) => text === "Начать заново" ? [reply] : [...list, { ...reply, scope: selection }]);
      if (!label) setDraft((current) => current === text ? "" : current);
      if (text === "Начать заново" || reply.changed?.length)
        select((current) => current === selection ? undefined : current);
      if (reply.changed?.length) {
        announceChanges(reply.changed);
        if (reply.changed.includes("profile"))
          void login(profile.id)
            .then(update)
            .catch(() => undefined);
      }
    } catch (error) {
      if (error instanceof PersonalError && error.status < 500 && ![408, 429].includes(error.status)) {
        setMessages((list) => [...list, { text: error.message }]);
      } else {
        setRetry({ packet, scope: selection });
      }
    } finally {
      setPending(false);
    }
  }
  return (
    <>
      <button
        className={styles.launch}
        onClick={() => setOpen(true)}
        aria-label="Scheduler AI"
        aria-haspopup="dialog"
        aria-expanded={open}
      >
        <MessagesSquare size={18} />
        <span>Scheduler</span> AI
      </button>
      {open && (
        <dialog
          ref={dialog}
          className={styles.chat}
          data-ai-open
          aria-label="Scheduler AI"
          onCancel={() => setOpen(false)}
        >
          <header>
            <MessagesSquare size={20} />
            <strong>Scheduler AI</strong>
            <button
              title={translate("Начать заново")}
              disabled={pending}
              onClick={() => void send("Начать заново")}
            >
              <RotateCcw size={17} />
            </button>
            <button aria-label={translate("Свернуть чат")} onClick={() => setOpen(false)}>
              <X size={20} />
            </button>
          </header>
          <div ref={thread} role="log" className={styles.thread}>
            {messages.map((m, i) => (
              <div key={i} className={m.mine ? styles.mine : styles.answer}>
                {m.text}
                {m.files?.map((file) => (
                  <button key={file.Name} onClick={() => download(file)}>
                    {file.Name}
                  </button>
                ))}
                {i === messages.length - 1 && (m.scope === selection || (!m.choice_id && !m.ticket)) &&
                  m.choices?.map((choice, index) => (
                    <button
                      key={index}
                      disabled={pending}
                      onClick={() => void send(m.choice_id ? String(index + 1) : choice, {
                        ticket: m.ticket,
                        choice_id: m.choice_id,
                        label: m.choice_id ? choice : translate(choice),
                      })}
                    >
                      {m.choice_id ? choice : translate(choice)}
                    </button>
                  ))}
              </div>
            ))}
            {pending && <small>{translate("Проверяю…")}</small>}
            {retry && retry.scope === selection && (
              <button onClick={() => void send(retry.packet.text, { replay: retry.packet })}>{translate("Нет ответа. Проверить ещё раз")}</button>
            )}
          </div>
          {selection && (
            <button className={styles.context} onClick={() => select(undefined)}>
              <span>{selection.label}</span>
              <X size={16} />
            </button>
          )}
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void send(draft);
            }}
          >
            <input
              value={draft}
              maxLength={1024}
              onChange={(e) => setDraft(e.target.value)}
              placeholder={translate("Спросите о расписании")}
              aria-label={translate("Сообщение")}
              disabled={pending}
            />
            <button aria-label={translate("Отправить")} disabled={!draft.trim() || pending}>
              <ArrowUp size={21} />
            </button>
          </form>
        </dialog>
      )}
    </>
  );
}
