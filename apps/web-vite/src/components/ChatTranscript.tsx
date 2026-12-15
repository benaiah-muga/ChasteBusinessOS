import { lazy, Suspense, useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { ArrowUp, Check, Copy, Layers3 } from "lucide-react";
import { answerChatAsk, chatStore, useChat, type AskPayload, type ChatMsg } from "../chat-store";
import { CHAT_MESSAGE_MAX_UNITS, type ChatUsage } from "../api/chat";
import { ApprovalCard } from "./ApprovalCard";
import { MarkdownLite, sanitizeReply } from "./SafeMarkdown";
import { WorkmateRecordCard } from "./WorkmateRecordCard";
import { BrandMark } from "../ui/brand-mark";
import "./ChatTranscript.css";

const AgentSurface = lazy(() => import("./AgentSurface").then((module) => ({ default: module.AgentSurface })));

const TOOL_MODULE_LABELS: Record<string, string> = {
  accounting: "Accounting",
  analytics: "Analytics",
  approval: "Approval",
  crm: "CRM",
  documents: "Documents",
  hr: "People",
  inventory: "Inventory",
  manufacturing: "Manufacturing",
  marketing: "Marketing",
  messaging: "Messages",
  pos: "Register",
  projects: "Projects",
  purchasing: "Purchasing",
  sales: "Sales",
  support: "Support",
};

/** Turns a capability id into a readable tool action for the transcript. */
export function formatToolName(name: string): string {
  if (name === "show_surface") return "Briefing sheet";
  const [module, ...rest] = name.split(".");
  const action = rest.join(".") || module || name;
  const label = action
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .replace(/[._-]+/g, " ")
    .replace(/^./, (letter) => letter.toUpperCase());
  const moduleLabel = TOOL_MODULE_LABELS[module ?? ""];
  return moduleLabel ? `${moduleLabel} · ${label}` : label;
}

/** Compact token counts for chips: 1234 -> "1.2k". */
export function formatTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}k`;
  return String(n);
}

export function UsageChip({ usage }: { usage: ChatUsage }) {
  const cachedPct = usage.input > 0 ? Math.min(100, Math.round((usage.cachedInput / usage.input) * 100)) : 0;
  return (
    <span
      title={`${formatTokens(usage.input)} prompt tokens, ${formatTokens(usage.output)} reply tokens${usage.cachedInput ? `, ${formatTokens(usage.cachedInput)} served from provider cache` : ""}`}
      className="chat-usage-chip"
    >
      <span>in {formatTokens(usage.input)}</span>
      <span aria-hidden="true">·</span>
      <span>out {formatTokens(usage.output)}</span>
      {cachedPct > 0 && (
        <>
          <span aria-hidden="true">·</span>
          <span>{cachedPct}% cached</span>
        </>
      )}
    </span>
  );
}

/** Clarification card: options to tap, or free text; locks after answering. */
function AskCard({ ask, answered, onAnswered }: { ask: AskPayload; answered?: string; onAnswered?: () => void }) {
  const [other, setOther] = useState("");
  const done = answered !== undefined;
  const answer = (choice: string) => {
    answerChatAsk(ask.id, choice);
    onAnswered?.();
  };
  return (
    <div className="chat-ask">
      <p className="chat-ask-question">{ask.question}</p>
      {done ? (
        <p className="chat-ask-answered">{answered}</p>
      ) : (
        <>
          {ask.options.length > 0 && (
            <div className="chat-ask-options">
              {ask.options.map((option) => (
                <button key={option} type="button" onClick={() => answer(option)}>
                  {option}
                </button>
              ))}
            </div>
          )}
          {ask.allowOther && (
            <form
              className="chat-ask-other"
              onSubmit={(event) => {
                event.preventDefault();
                const text = other.trim();
                if (text) answer(text);
              }}
            >
              <input
                value={other}
                onChange={(event) => setOther(event.target.value)}
                placeholder="Other…"
                aria-label="Other answer"
              />
              <button type="submit" disabled={!other.trim()} aria-label="Send answer">
                →
              </button>
            </form>
          )}
        </>
      )}
    </div>
  );
}

export function scrollChatToBottom(ref: RefObject<HTMLDivElement | null>) {
  requestAnimationFrame(() => {
    // scrollTop assignment works in jsdom too, where scrollTo does not exist.
    if (ref.current) ref.current.scrollTop = ref.current.scrollHeight;
  });
}

export function useAutoScroll(dependency: unknown) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const [scrollElement, setScrollElement] = useState<HTMLDivElement | null>(null);
  const [atBottom, setAtBottom] = useState(true);
  const atBottomRef = useRef(true);
  const userScrollRef = useRef(false);
  // The dock mounts its scroll container only while open, so a mount-time
  // effect would never see it. A callback ref rebinds when the element changes.
  const setScrollRef = useCallback((element: HTMLDivElement | null) => {
    scrollRef.current = element;
    setScrollElement(element);
  }, []);

  useEffect(() => {
    const element = scrollElement;
    if (!element) return;
    // A fresh scroll container (the dock opens and closes) starts following
    // the latest message instead of inheriting the previous container's state.
    userScrollRef.current = false;
    atBottomRef.current = true;
    setAtBottom(true);
    const markScroll = () => {
      userScrollRef.current = true;
    };
    const markPointerScroll = (event: PointerEvent) => {
      if (event.target === element) userScrollRef.current = true;
    };
    const scrollKeys = new Set([" ", "ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End"]);
    const markKeyScroll = (event: KeyboardEvent) => {
      if (!scrollKeys.has(event.key)) return;
      const target = event.target;
      if (target instanceof Element && target.closest("input, textarea, select, [contenteditable='true']")) return;
      userScrollRef.current = true;
    };
    const options: AddEventListenerOptions = { passive: true };
    element.addEventListener("wheel", markScroll, options);
    element.addEventListener("touchmove", markScroll, options);
    element.addEventListener("pointerdown", markPointerScroll, options);
    element.addEventListener("keydown", markKeyScroll);
    // Content can grow after layout, for example when a lazy briefing mounts
    // or a streamed line wraps. Keep a reader who is at the bottom there.
    const observer = new MutationObserver(() => {
      if (atBottomRef.current) scrollChatToBottom(scrollRef);
    });
    observer.observe(element, { childList: true, subtree: true });
    return () => {
      element.removeEventListener("wheel", markScroll);
      element.removeEventListener("touchmove", markScroll);
      element.removeEventListener("pointerdown", markPointerScroll);
      element.removeEventListener("keydown", markKeyScroll);
      observer.disconnect();
    };
  }, [scrollElement]);

  useLayoutEffect(() => {
    if (atBottom) scrollChatToBottom(scrollRef);
  }, [atBottom, dependency, scrollElement]);

  function onScroll() {
    const element = scrollRef.current;
    if (!element) return;
    const nearBottom = element.scrollHeight - element.scrollTop - element.clientHeight < 120;
    if (nearBottom) {
      userScrollRef.current = false;
      if (!atBottomRef.current) {
        atBottomRef.current = true;
        setAtBottom(true);
      }
      return;
    }
    if (atBottomRef.current && userScrollRef.current) {
      atBottomRef.current = false;
      setAtBottom(false);
    }
  }

  function scrollToBottom() {
    userScrollRef.current = false;
    atBottomRef.current = true;
    setAtBottom(true);
    scrollChatToBottom(scrollRef);
  }

  return { ref: setScrollRef, scrollRef, atBottom, onScroll, scrollToBottom };
}

/** Message transcript shared by the chat page and the dock. */
export function MessageList({
  messages,
  busy,
  compact = false,
  organizationId = null,
  onFollowLatest,
}: {
  messages: ChatMsg[];
  busy: boolean;
  compact?: boolean;
  organizationId?: string | null;
  onFollowLatest?: () => void;
}) {
  const [copiedIndex, setCopiedIndex] = useState<number | null>(null);

  async function copyReply(index: number, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedIndex(index);
      window.setTimeout(() => setCopiedIndex((current) => current === index ? null : current), 1600);
    } catch {
      setCopiedIndex(null);
    }
  }

  return (
    <div className={`chat-transcript${compact ? " chat-transcript-compact" : ""}`}>
      {messages.map((message, index) => {
        const isLast = index === messages.length - 1;
        if (message.role === "user") {
          return (
            <div key={index} className="chat-row chat-row-user">
              <div className="chat-bubble-user">
                {message.text}
                {(message.attachments?.length ?? 0) > 0 && (
                  <div className="chat-source-chips" aria-label="Attached sources">
                    {message.attachments!.map((attachment) => (
                      <span className="chat-source-chip" key={`${attachment.type}:${attachment.id}`}>{attachment.title}</span>
                    ))}
                  </div>
                )}
                {message.steered && <span className="chat-steered-note">steered into the running turn</span>}
              </div>
            </div>
          );
        }
        return (
          <div key={index} className="chat-row">
            <span aria-hidden="true" className="chat-avatar">
              <BrandMark variant="gold" size="sm" />
            </span>
            <div className="chat-message-body">
              {(message.activity?.length ?? 0) > 0 && (
                <div className="chat-activity">
                  {message.activity!.map((activity, activityIndex) => {
                    const pending = busy && isLast && activityIndex === message.activity!.length - 1;
                    return (
                      <span key={activityIndex} title={activity} className={pending ? "chat-activity-chip chat-activity-chip-pending" : "chat-activity-chip"}>
                        {formatToolName(activity)}
                      </span>
                    );
                  })}
                </div>
              )}
              {message.text ? (
                <div className={message.error ? "chat-error-text" : undefined}>
                  {message.role === "assistant" ? (
                    <MarkdownLite text={message.text} />
                  ) : (
                    <p className="whitespace-pre-wrap leading-relaxed">{sanitizeReply(message.text)}</p>
                  )}
                </div>
              ) : (
                !(message.activity?.length ?? 0) && (
                  <span className="chat-thinking" role="status">
                    <span className="chat-thinking-dots" aria-hidden="true">
                      <span />
                      <span />
                      <span />
                    </span>
                    Thinking…
                  </span>
                )
              )}
              {(message.surfaces ?? []).length > 0 && (
                <Suspense fallback={<div className="chat-surface-loading" role="status">Preparing briefing…</div>}>
                  {message.surfaces!.map((surface, surfaceIndex) => (
                    <AgentSurface
                      key={`${index}-${surfaceIndex}-${surface.title}`}
                      surface={surface}
                      busy={busy}
                      onAction={(prompt) => {
                        void chatStore.send(prompt);
                        onFollowLatest?.();
                      }}
                    />
                  ))}
                </Suspense>
              )}
              {message.compactedToMessages !== undefined && (
                <div className="chat-compaction" role="status">
                  <Layers3 size={13} aria-hidden="true" />
                  <span>Older context summarized to keep the session moving. {message.compactedToMessages} recent messages kept.</span>
                </div>
              )}
              {message.ask && <AskCard ask={message.ask} answered={message.answered} onAnswered={onFollowLatest} />}
              {message.card && <WorkmateRecordCard card={message.card} />}
              {message.proposal && <ApprovalCard proposal={message.proposal} organizationId={organizationId} />}
              <div className="chat-message-footer">
                {message.usage && <UsageChip usage={message.usage} />}
                {message.role === "assistant" && message.text && !message.error && (
                  <button
                    type="button"
                    className="chat-copy-reply"
                    aria-label={copiedIndex === index ? "Reply copied" : "Copy reply"}
                    onClick={() => void copyReply(index, sanitizeReply(message.text))}
                  >
                    {copiedIndex === index ? <Check size={12} aria-hidden="true" /> : <Copy size={12} aria-hidden="true" />}
                    <span>{copiedIndex === index ? "Copied" : "Copy"}</span>
                  </button>
                )}
              </div>
            </div>
          </div>
        );
      })}
    </div>
  );
}

export function ChatComposer({
  value,
  onChange,
  onSend,
  onStop,
  busy,
  placeholder,
  autoFocus = false,
}: {
  value: string;
  onChange: (value: string) => void;
  onSend: () => void;
  onStop: () => void;
  busy: boolean;
  placeholder?: string;
  autoFocus?: boolean;
}) {
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  useLayoutEffect(() => {
    if (autoFocus) textareaRef.current?.focus();
  }, [autoFocus]);

  return (
    <form
      className="chat-composer"
      onSubmit={(event) => {
        event.preventDefault();
        onSend();
      }}
    >
      <textarea
        ref={textareaRef}
        value={value}
        maxLength={CHAT_MESSAGE_MAX_UNITS}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Enter" && !event.shiftKey) {
            if (event.nativeEvent.isComposing || event.nativeEvent.keyCode === 229) return;
            event.preventDefault();
            onSend();
          }
        }}
        rows={1}
        aria-label="Message your workmate"
        placeholder={placeholder ?? (busy ? "Steer the run: it joins the next step…" : "Ask anything, or describe what you need done…")}
      />
      {busy && (
        <button type="button" className="chat-stop-button" onClick={onStop}>
          Stop
        </button>
      )}
      <button
        type="submit"
        className="chat-send-button"
        disabled={!value.trim()}
        aria-label={busy ? "Steer the running turn" : "Send message"}
      >
        <ArrowUp size={16} aria-hidden="true" />
      </button>
    </form>
  );
}

export function useChatSend() {
  const { busy } = useChat();
  return {
    busy,
    send: (text: string) => chatStore.send(text),
    stop: () => chatStore.stop(),
  };
}
