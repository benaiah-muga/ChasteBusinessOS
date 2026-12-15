import { useEffect, useState } from "react";
import { ArrowDown, Maximize2, X } from "lucide-react";
import { chatStore, useChat } from "../chat-store";
import { navigate } from "../navigation";
import { ChatComposer, MessageList, formatTokens, formatToolName, useAutoScroll } from "./ChatTranscript";
import { BrandMark } from "../ui/brand-mark";
import "./ChatDock.css";

/**
 * Floating workmate dock: a bubble on every page that expands into a panel
 * sharing the chat page's store. History and an in-flight stream survive
 * shrinking or expanding because both surfaces render the same conversation.
 */
export function ChatDock({ pathname, organizationId = null, actorId = null }: { pathname: string; organizationId?: string | null; actorId?: string | null }) {
  const { messages, busy, creator, queue, step, lastTool, sessionUsage } = useChat();
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState("");
  const { ref: scrollContainerRef, scrollRef, atBottom, onScroll, scrollToBottom } = useAutoScroll(messages);

  useEffect(() => {
    if (!open || !organizationId || !actorId) return;
    // Restore the last conversation lazily so opening the dock can continue
    // where the workmate left off, without a session read on every page load.
    void chatStore.restore(organizationId, actorId);
  }, [actorId, open, organizationId]);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open]);

  // The chat page is the expanded form of this dock; showing both at once
  // would put two composers on the same conversation.
  // The support desk owns a full-height workspace and composer; a floating
  // dock would cover the reply box. Workmate stays in the global rail.
  if (pathname === "/chat" || pathname === "/support" || pathname.startsWith("/support/")) return null;

  const statusLine = busy
    ? step
      ? `Step ${step.step}/${step.maxSteps}${lastTool ? ` · ${formatToolName(lastTool)}` : ""}`
      : "Working…"
    : creator
      ? "Creator mode"
      : "Assist mode";

  function submit() {
    const text = input.trim();
    if (!text) return;
    setInput("");
    void chatStore.send(text);
    scrollToBottom();
  }

  function jumpToLatest() {
    scrollToBottom();
    requestAnimationFrame(() => scrollRef.current?.focus({ preventScroll: true }));
  }

  return (
    <>
      {!open && (
        <button
          type="button"
          className="chat-dock-bubble"
          aria-label="Open chat"
          title="Chat with your workmate"
          onClick={() => setOpen(true)}
        >
          <BrandMark variant="gold" size="sm" />
          {busy && <span className="chat-dock-bubble-pulse" aria-hidden="true" />}
        </button>
      )}

      {open && (
        <section className="chat-dock-panel" role="dialog" aria-label="Chat with your workmate">
          <header className="chat-dock-head">
            <span className="chat-dock-avatar" aria-hidden="true">
              <BrandMark variant="gold" size="sm" />
              {busy && <span className="chat-dock-avatar-pulse" />}
            </span>
            <div className="chat-dock-title">
              <p>Workmate</p>
              <span className={busy ? "chat-dock-status chat-dock-status-busy" : "chat-dock-status"}>{statusLine}</span>
            </div>
            <button
              type="button"
              className="chat-dock-icon-button"
              aria-label="Open the full chat page"
              title="Open the full chat page"
              onClick={() => {
                setOpen(false);
                navigate("/chat");
              }}
            >
              <Maximize2 size={13} aria-hidden="true" />
            </button>
            <button
              type="button"
              className="chat-dock-icon-button"
              aria-label="Close chat"
              title="Close chat"
              onClick={() => setOpen(false)}
            >
              <X size={14} aria-hidden="true" />
            </button>
          </header>

          <div
            ref={scrollContainerRef}
            className="chat-dock-scroll"
            role="region"
            aria-label="Conversation transcript"
            tabIndex={-1}
            onScroll={onScroll}
          >
            <MessageList
              messages={messages}
              busy={busy}
              compact
              organizationId={organizationId}
              onFollowLatest={scrollToBottom}
            />
            {!atBottom && (
              <button type="button" className="chat-jump-latest" onClick={jumpToLatest}>
                <ArrowDown size={14} aria-hidden="true" /> Jump to latest
              </button>
            )}
          </div>

          {busy && (
            <div className="chat-console-strip" role="status">
              <span className="chat-strip-light" aria-hidden="true" />
              <span className="chat-strip-working">working</span>
              {step && (
                <span>
                  step {step.step}/{step.maxSteps}
                </span>
              )}
              {lastTool && <span className="chat-strip-tool">{formatToolName(lastTool)}</span>}
              <span className="chat-strip-tokens">{formatTokens(sessionUsage.input + sessionUsage.output)} tok</span>
            </div>
          )}

          {queue.length > 0 && (
            <div className="chat-queue" aria-label="Queued messages">
              <span className="chat-queue-label">queued</span>
              {queue.map((queued, index) => (
                <span key={`${index}:${queued}`} className="chat-queue-chip">
                  <span className="chat-queue-text">{queued}</span>
                  <button
                    type="button"
                    onClick={() => chatStore.removeQueued(index)}
                    aria-label={`Remove queued message: ${queued}`}
                  >
                    ×
                  </button>
                </span>
              ))}
            </div>
          )}

          <div className="chat-dock-composer">
            <ChatComposer
              value={input}
              onChange={setInput}
              onSend={submit}
              onStop={() => chatStore.stop()}
              busy={busy}
              autoFocus
            />
          </div>
        </section>
      )}
    </>
  );
}
