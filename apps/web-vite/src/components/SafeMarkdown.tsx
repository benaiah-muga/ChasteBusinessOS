import type { ReactNode } from "react";

/**
 * Models occasionally answer with markdown and the odd em dash. Replace the
 * real dash characters so no em dash reaches the screen, while leaving
 * hyphens, list bullets, and code untouched.
 */
export function sanitizeReply(text: string): string {
  return text.replace(/\u2014/g, ", ").replace(/[\u2012\u2013\u2015]/g, "-").replace(/\u2011/g, "-").replace(/\u202f/g, " ");
}

function renderInline(text: string, keyPrefix: string): ReactNode[] {
  // Order matters: code spans first so their contents are untouched.
  const pattern = /(`[^`]+`)|(\*\*[^*]+\*\*)|(\*[^*\n]+\*)|(__[^_]+__)|(_[^_\n]+_)/g;
  const nodes: ReactNode[] = [];
  let last = 0;
  let match: RegExpExecArray | null;
  let index = 0;
  while ((match = pattern.exec(text)) !== null) {
    if (match.index > last) nodes.push(text.slice(last, match.index));
    const token = match[0];
    const key = `${keyPrefix}-${index++}`;
    if (token.startsWith("`")) {
      nodes.push(<code key={key}>{token.slice(1, -1)}</code>);
    } else if (token.startsWith("**") || token.startsWith("__")) {
      nodes.push(<strong key={key}>{token.slice(2, -2)}</strong>);
    } else {
      nodes.push(<em key={key}>{token.slice(1, -1)}</em>);
    }
    last = match.index + token.length;
  }
  if (last < text.length) nodes.push(text.slice(last));
  return nodes;
}

/**
 * A deliberately small markdown subset for agent prose and A2UI text. It
 * renders blocks and inline emphasis, never HTML and never links, so
 * model-authored text cannot inject markup or turn into a phishing surface.
 */
export function MarkdownLite({ text, className }: { text: string; className?: string }) {
  const lines = sanitizeReply(text).split("\n");
  const blocks: ReactNode[] = [];
  let list: { ordered: boolean; items: string[] } | null = null;

  const flushList = (key: string) => {
    if (!list) return;
    const items = list.items.map((item, index) => (
      <li key={index} className="leading-relaxed">
        {renderInline(item, `${key}-${index}`)}
      </li>
    ));
    blocks.push(list.ordered ? <ol key={key}>{items}</ol> : <ul key={key}>{items}</ul>);
    list = null;
  };

  lines.forEach((rawLine, index) => {
    const line = rawLine.trimEnd();
    const heading = /^(#{1,4})\s+(.+)$/.exec(line);
    if (heading) {
      flushList(`b${index}`);
      const text = heading[2]!;
      blocks.push(
        heading[1]!.length <= 2
          ? <h3 key={`h${index}`}>{renderInline(text, `h${index}`)}</h3>
          : <h4 key={`h${index}`}>{renderInline(text, `h${index}`)}</h4>,
      );
      return;
    }
    const bullet = /^\s*[-*•]\s+(.*)$/.exec(line);
    const numbered = /^\s*(\d+)[.)]\s+(.*)$/.exec(line);
    if (bullet) {
      if (!list || list.ordered) flushList(`b${index}`);
      list = list ?? { ordered: false, items: [] };
      list.items.push(bullet[1]!);
      return;
    }
    if (numbered) {
      if (!list || !list.ordered) flushList(`b${index}`);
      list = list ?? { ordered: true, items: [] };
      list.items.push(numbered[2]!);
      return;
    }
    flushList(`b${index}`);
    if (!line.trim()) return;
    blocks.push(
      <p key={`p${index}`} className="whitespace-pre-wrap leading-relaxed">
        {renderInline(line, `p${index}`)}
      </p>,
    );
  });
  flushList("b-end");

  return <div className={className ? `chat-markdown ${className}` : "chat-markdown"}>{blocks}</div>;
}
