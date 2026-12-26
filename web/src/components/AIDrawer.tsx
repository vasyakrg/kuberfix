import { useEffect, useId, useRef, useState } from "react";
import type { FormEvent, KeyboardEvent } from "react";
import { Bot, RefreshCw, Send, Sparkles, X } from "lucide-react";
import type { AIChatMessage, AIStatus, Issue } from "../api/types";
import { areaLabel, cn, severityLabel } from "../lib/format";

interface AIDrawerProps {
  issue: Issue | null;
  contextName: string;
  messages: AIChatMessage[];
  pending: boolean;
  error: string | null;
  aiStatus: AIStatus | null;
  onClose: () => void;
  onSend: (content: string) => void;
  onRetry: () => void;
}

const FOCUSABLE_SELECTOR =
  "button:not([disabled]), input:not([disabled]), textarea:not([disabled]), select:not([disabled]), a[href], [tabindex]:not([tabindex='-1'])";

export function AIDrawer({ issue, contextName, messages, pending, error, aiStatus, onClose, onSend, onRetry }: AIDrawerProps) {
  const [draft, setDraft] = useState("");
  const titleId = useId();
  const dialogRef = useRef<HTMLElement>(null);
  const closeRef = useRef<HTMLButtonElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);

  const configured = aiStatus?.configured !== false;
  const provider = aiStatus?.provider || "ИИ";
  const model = aiStatus?.model || "модель не задана";
  const canSubmit = configured && !pending && draft.trim().length > 0;

  useEffect(() => {
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    closeRef.current?.focus();
    return () => {
      document.body.style.overflow = previousOverflow;
      previous?.focus();
    };
  }, []);

  useEffect(() => {
    const body = bodyRef.current;
    if (body) body.scrollTop = body.scrollHeight;
  }, [messages, pending, error]);

  const handleKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      onClose();
      return;
    }
    if (event.key !== "Tab") return;
    const elements = Array.from(dialogRef.current?.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR) ?? []).filter(
      (element) => element.offsetParent !== null,
    );
    if (elements.length === 0) return;
    const first = elements[0];
    const last = elements[elements.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  };

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!canSubmit) return;
    onSend(draft);
    setDraft("");
  };

  return (
    <div
      className="drawer-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <aside
        className="drawer"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-busy={pending}
        ref={dialogRef}
        onKeyDown={handleKeyDown}
      >
        <header className="drawer__head">
          <div className="drawer__head-copy">
            <div className="drawer__kicker">
              <Sparkles size={12} aria-hidden="true" />
              ИИ-разбор
              <span>{configured ? provider : "не настроен"}</span>
            </div>
            <h2 id={titleId}>{issue ? issue.title : "Вопрос по кластеру"}</h2>
            <div className="drawer__resource">
              {issue ? (
                <>
                  <span>{issue.resourceKind}</span>
                  <i>/</i>
                  <span>{issue.namespace ? issue.namespace + "/" + issue.resourceName : issue.resourceName}</span>
                  <i>/</i>
                  <span>{issue.age} назад</span>
                </>
              ) : (
                <>
                  <span>Кластер</span>
                  <i>/</i>
                  <span>{contextName}</span>
                  <i>/</i>
                  <span>снимок Kuberfix</span>
                </>
              )}
            </div>
          </div>
          <button
            className="icon-button drawer__close"
            type="button"
            ref={closeRef}
            onClick={onClose}
            aria-label="Закрыть ИИ-разбор"
            title="Закрыть"
          >
            <X size={18} aria-hidden="true" />
          </button>
        </header>

        <div className="drawer__body" ref={bodyRef}>
          <div className="drawer__statusline">
            {issue ? (
              <>
                <span className={cn("sev-pill", "sev-pill--" + issue.severity)}>{severityLabel(issue.severity)}</span>
                <span className="meta-pill">{areaLabel(issue.area)}</span>
              </>
            ) : (
              <span className="meta-pill">Весь кластер</span>
            )}
            <span className="drawer__model">{configured ? provider + " / " + model : "провайдер не настроен"}</span>
          </div>

          {configured && !issue && messages.length === 0 && !pending && !error ? (
            <div className="ai-notice">
              <strong>Свободный вопрос</strong>
              <p>Спросите о состоянии кластера, workloads, проблемах или истории метрик. ИИ может сам запрашивать read-only данные Kubernetes API.</p>
            </div>
          ) : null}

          {aiStatus?.configured === false ? (
            <div className="ai-notice ai-setup">
              <strong>ИИ-провайдер не настроен</strong>
              {aiStatus.detail ? <p>{aiStatus.detail}</p> : null}
              <p>
                Задайте KUBERFIX_AI_API_KEY в окружении и перезапустите kuberfix. Это работает и локально, и на
                хосте. Infisical остаётся необязательным fallback для разработки: проект kuberfix, окружение dev, путь /.
              </p>
              <p className="ai-notice__note">
                Провайдеру уходит контекст Kuberfix, история диалога и данные, запрошенные ИИ через read-only Kubernetes API. Инструменты не могут менять кластер, запускать exec или читать Secrets.
              </p>
            </div>
          ) : (
            <>
              {messages.length > 0 || pending ? (
                <div className="dialog__messages" role="log" aria-live="polite" aria-relevant="additions">
                  {messages.map((message, index) => (
                    <article
                      className={cn(
                        "chat-message",
                        message.role === "user" && "chat-message--user",
                        message.role === "assistant" && "chat-message--assistant",
                      )}
                      key={index}
                    >
                      <span className="chat-message__role">{message.role === "user" ? "Вы" : "ИИ"}</span>
                      <div className="chat-message__content">
                        <p className="chat-message__text">{message.content}</p>
                      </div>
                    </article>
                  ))}
                  {pending ? (
                    <article className="chat-message chat-message--assistant">
                      <span className="chat-message__role">ИИ</span>
                      <div className="chat-message__content">
                        <div className="thinking" role="status" aria-label="ИИ готовит ответ">
                          <i />
                          <i />
                          <i />
                        </div>
                      </div>
                    </article>
                  ) : null}
                </div>
              ) : null}

              {error ? (
                <div className="ai-notice ai-notice--error" role="alert">
                  <strong>Ответ не получен</strong>
                  <p>{error}</p>
                  <button className="button button--ghost" type="button" onClick={onRetry}>
                    <RefreshCw size={14} aria-hidden="true" />
                    Повторить
                  </button>
                </div>
              ) : null}
            </>
          )}
        </div>

        {configured ? (
          <form className="composer" onSubmit={submit}>
            <div className="composer__note">
              <span>Ответ ИИ. Проверяйте команды перед запуском.</span>
              <span>{provider} · {model}</span>
            </div>
            <div className="composer__row">
              <Bot size={16} aria-hidden="true" />
              <input
                value={draft}
                onChange={(event) => setDraft(event.target.value)}
                placeholder={issue ? "Спросить, что проверить дальше" : "Спросить о кластере"}
                aria-label={issue ? "Вопрос по выбранной проблеме" : "Вопрос по кластеру"}
                autoComplete="off"
                spellCheck={false}
                disabled={pending}
              />
              <button className="composer__send" type="submit" disabled={!canSubmit} aria-label="Отправить вопрос">
                <Send size={15} aria-hidden="true" />
              </button>
            </div>
          </form>
        ) : null}
      </aside>
    </div>
  );
}
