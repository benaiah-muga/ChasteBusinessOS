import { Fragment, useMemo, type CSSProperties } from "react";
import { MessageProcessor, STRICT_VALIDATION, type ComponentModel } from "@a2ui/web_core";
import { basicCatalog } from "@a2ui/web_core/catalogs/basic/v1";
import { MessageCircle, ShieldCheck } from "lucide-react";
import type { ChatSurface } from "../api/chat";
import { MarkdownLite, sanitizeReply } from "./SafeMarkdown";
import "./AgentSurface.css";

const ALLOWED_COMPONENTS = new Set(["Column", "Row", "Card", "List", "Text", "Button", "Divider"]);

const JUSTIFY_VALUES: Record<string, CSSProperties["justifyContent"]> = {
  start: "flex-start",
  center: "center",
  end: "flex-end",
  spaceBetween: "space-between",
  spaceAround: "space-around",
  spaceEvenly: "space-evenly",
  stretch: "stretch",
};

const ALIGN_VALUES: Record<string, CSSProperties["alignItems"]> = {
  start: "flex-start",
  center: "center",
  end: "flex-end",
  stretch: "stretch",
};

type SurfaceNode = Pick<ComponentModel, "type" | "properties">;

interface ParsedSurface {
  rootId: string;
  nodes: Map<string, SurfaceNode>;
}

function stringValue(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function stringList(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((item): item is string => typeof item === "string") : [];
}

function parseSurface(surface: ChatSurface): ParsedSurface | null {
  const processor = new MessageProcessor([basicCatalog], undefined, { validationConfig: STRICT_VALIDATION });
  try {
    processor.processMessages(
      surface.messages as unknown as Parameters<MessageProcessor["processMessages"]>[0],
    );
    const rendered = Array.from(processor.model.surfacesMap.values())[0];
    if (!rendered) return null;
    const nodes = new Map<string, SurfaceNode>();
    for (const [id, component] of rendered.componentsModel.entries) {
      if (!ALLOWED_COMPONENTS.has(component.type)) return null;
      nodes.set(id, { type: component.type, properties: component.properties });
    }
    return nodes.has(rendered.rootId) ? { rootId: rendered.rootId, nodes } : null;
  } catch {
    return null;
  } finally {
    processor.dispose();
  }
}

function buttonPrompt(node: SurfaceNode): string {
  const action = node.properties.action;
  if (action === null || typeof action !== "object" || Array.isArray(action)) return "";
  const event = (action as { event?: unknown }).event;
  if (event === null || typeof event !== "object" || Array.isArray(event)) return "";
  return sanitizeReply(stringValue((event as { name?: unknown }).name)).trim();
}

function SurfaceNodes({
  id,
  nodes,
  onAction,
  depth = 0,
}: {
  id: string;
  nodes: Map<string, SurfaceNode>;
  onAction?: (prompt: string) => void;
  depth?: number;
}) {
  if (depth > 14) return null;
  const node = nodes.get(id);
  if (!node) return null;
  const child = (childId: string) => (
    <SurfaceNodes id={childId} nodes={nodes} onAction={onAction} depth={depth + 1} />
  );
  switch (node.type) {
    case "Column":
    case "Row": {
      const children = stringList(node.properties.children);
      if (children.length === 0) return null;
      const justify = JUSTIFY_VALUES[stringValue(node.properties.justify)];
      const align = ALIGN_VALUES[stringValue(node.properties.align)];
      return (
        <div
          className={node.type === "Column" ? "a2ui-column" : "a2ui-row"}
          style={{ ...(justify ? { justifyContent: justify } : {}), ...(align ? { alignItems: align } : {}) }}
        >
          {children.map((childId) => <Fragment key={childId}>{child(childId)}</Fragment>)}
        </div>
      );
    }
    case "List": {
      const children = stringList(node.properties.children);
      if (children.length === 0) return null;
      const direction = stringValue(node.properties.direction) === "horizontal" ? "horizontal" : "vertical";
      const align = ALIGN_VALUES[stringValue(node.properties.align)];
      return (
        <div
          className={`a2ui-list a2ui-list-${direction}`}
          style={align ? { alignItems: align } : undefined}
        >
          {children.map((childId) => <Fragment key={childId}>{child(childId)}</Fragment>)}
        </div>
      );
    }
    case "Card":
      return <section className="a2ui-card">{child(stringValue(node.properties.child))}</section>;
    case "Text": {
      const text = stringValue(node.properties.text);
      if (!text.trim()) return null;
      const variant = stringValue(node.properties.variant) === "caption" ? "caption" : "body";
      return (
        <div className={`a2ui-text a2ui-text-${variant}`}>
          <MarkdownLite text={text} className="a2ui-markdown" />
        </div>
      );
    }
    case "Button": {
      const labelNode = nodes.get(stringValue(node.properties.child));
      const label = sanitizeReply(stringValue(labelNode?.properties.text))
        .replace(/^#{1,4}\s+/, "")
        .replace(/[*_`]/g, "")
        .replace(/\s+/g, " ")
        .trim();
      const prompt = buttonPrompt(node);
      if (!label || !prompt) return null;
      const variant = ["primary", "borderless"].includes(stringValue(node.properties.variant))
        ? stringValue(node.properties.variant)
        : "default";
      return (
        <button
          type="button"
          className={`a2ui-button a2ui-button-${variant}`}
          disabled={!onAction}
          title={`Sends to Workmate: ${prompt}`}
          onClick={() => onAction?.(prompt)}
        >
          <span>{label}</span>
          <MessageCircle size={13} aria-hidden="true" />
        </button>
      );
    }
    case "Divider":
      return stringValue(node.properties.axis) === "vertical"
        ? <span className="a2ui-divider-vertical" aria-hidden="true" />
        : <hr className="a2ui-divider" />;
    default:
      return null;
  }
}

/**
 * An A2UI v1.0 briefing composed by Workmate. The server and the A2UI core both
 * validate the message stream; this renderer draws only the small catalog and
 * turns buttons into follow-up messages, never governed actions.
 */
export function AgentSurface({
  surface,
  busy = false,
  onAction,
}: {
  surface: ChatSurface;
  busy?: boolean;
  onAction?: (prompt: string) => void;
}) {
  const parsed = useMemo(() => parseSurface(surface), [surface]);
  if (!parsed) {
    return (
      <section className="agent-surface agent-surface-unavailable" role="status">
        <p>This briefing could not be displayed. Ask Workmate to build it again.</p>
      </section>
    );
  }
  return (
    <section className="agent-surface" aria-label={`Briefing: ${surface.title}`}>
      <header className="agent-surface-head">
        <div>
          <p className="agent-surface-kicker">Briefing sheet</p>
          <h3>{surface.title}</h3>
        </div>
        <span className="agent-surface-source">Prepared by Workmate</span>
      </header>
      <div className="agent-surface-body">
        <SurfaceNodes id={parsed.rootId} nodes={parsed.nodes} onAction={busy ? undefined : onAction} />
      </div>
      <footer className="agent-surface-foot">
        <ShieldCheck size={13} aria-hidden="true" />
        <span>Buttons message Workmate. Approvals stay in the proposal card.</span>
      </footer>
    </section>
  );
}
