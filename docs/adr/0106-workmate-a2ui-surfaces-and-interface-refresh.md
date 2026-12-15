# ADR 0106: Workmate briefings on A2UI, a safer agent renderer, and the interface refresh

Date: 2026-12-15
Status: accepted

## Context

Workmate could return prose, tool activity, record cards, proposals, and
clarifications, but a complicated position still arrived as a wall of text. The
agent had no safe way to compose a compact briefing that a person could scan:
headline figures, grouped context, and a clear next question. The web client
also carried several years of accumulated dense typography, including many
labels below 12px, and Workmate did not support agent-driven interfaces despite
the capability kernel already producing structured data.

Two outside systems were evaluated for the gap:

- [A2UI](https://github.com/a2ui-project/a2ui) is a protocol for agents to
  stream declarative UI as data. The app controls the catalog, validation, and
  rendering. Its v1.0 wire format separates the surface, component graph, and
  data model, which fits Chaste's trust boundary better than generated HTML or
  React.
- [UI SDK](https://ui-sdk.dev/docs) is a beta behavior library for accessible
  components and a browser-side agent bridge. Chaste already owns a
  token-driven, Radix-backed primitive layer and a server-governed agent path.
  Adding a second component contract and a browser agent that could change
  local UI state would duplicate those mechanisms without strengthening
  authority, auditability, or reversals.

## Decision

### Workmate composes A2UI v1.0 briefings through a closed catalog

`show_surface` is a built-in chat tool, not a business capability and not an
approval path. Its output is first wrapped by the Go route into A2UI v1.0
`createSurface` and `updateComponents` messages. The server accepts only
`Column`, `Row`, `List`, `Card`, `Text`, `Button`, and `Divider` components with
literal properties. It rejects images, URLs, form inputs, data bindings,
function calls, cycles, unreachable components, and overlong or oversized
trees. Button labels and actions are plain follow-up messages the person sends
to Workmate; they never execute a capability directly.

The browser uses `@a2ui/web_core` with the published A2UI v1.0 basic catalog for
message validation and the official message processor. It does not use the
stock Lit renderer. A small Chaste React renderer draws only the same allowed
components with product tokens, safe markdown (no HTML and no links), and clear
affordances that distinguish a briefing from a governed approval. This keeps
the protocol and catalog validation while preserving design control, the
brand, and the budget for a lazy-loaded chunk.

Surfaces stream as a `surface` frame, are persisted as trajectory events, are
rebuilt when a session is resumed, and appear in the session timeline. The
agent prompt tells the model to ground numbers in tool results from the
current turn and to keep approvals in the existing proposal card.

### UI SDK adoption is deferred

The UI SDK is not added now. The product already has accessible Dialog, Menu,
Popover, Tooltip, Toast, and Command Palette primitives, and its highest-value
agent actions must cross the Go capability kernel rather than manipulate UI
state locally. A beta dependency would add a second interaction contract for
little user-visible gain. Revisit it if a Creator or builder surface needs
agent-editable components in a sandbox, or if the product adopts a
browser-agent operating mode that requires a standard page bridge.

### The interface refresh supports the product rather than replaces the brand

ADR 0091 established the warm paper, ink, and burnished gold identity. This
change keeps that palette and the existing governed navigation while
modernising the typography and surface craft:

- Inter Variable, Newsreader Variable, and JetBrains Mono Variable are bundled
  locally, avoiding runtime font hosts and keeping the public and product
  surfaces visually consistent.
- Display serif is reserved for public and welcome moments; the refreshed
  product surfaces use the UI face for headings and operator copy.
- The shared type scale removes the smallest labels from operator surfaces.
  Shared controls, cards, dialogs, menus, tables, and the shell use clearer
  hierarchy, focus rings, spacing, radii, and shadows. Stale inline style
  copies on Proposals, Marketing, and the Documents editor were removed so
  their refreshed stylesheets apply, and the remaining sub-11px labels were
  lifted to the floor.
- The Workmate header, welcome state, transcript, composer, dock, Dashboard,
  Inbox, and sign-in screen use the refreshed tokens. Typography was lifted
  across the remaining module stylesheets so operational data does not fall
  back to tiny text.
- Enter-to-submit handlers now respect IME composition. The Workmate and
  Messages composers use CSS `field-sizing` with a fixed-height fallback,
  removing scrollHeight-driven resizing. Workmate follows new output only
  while the reader is at the bottom. Sending a message, answering a
  clarification, or pressing a surface button returns the conversation to the
  latest point, and a jump-to-latest control is available after scrolling up.

## Consequences

- Briefings are visible in Workmate and the dock, reappear when a session is
  resumed, and appear in the session timeline.
- A surface cannot mint a new authority path. Every material action still
  chooses a tool on the next turn, where permissions, policy, approvals, and
  irreversible effects are checked by the executor.
- A briefing is model-authored presentation, not a capability receipt.
  `agentturn.Enforce` still checks final prose against capability effects; it
  does not validate every figure typed inside a surface. Server-rendered
  surface content from validated data is the next step for higher assurance.
- Reopening a session in Workmate redraws its briefings. The canonical replay
  timeline lists the surface title, while the copy controls cover message text
  only; neither renders or copies the full A2UI tree yet.
- The allowed catalog is deliberately small. Adding a component requires
  changing the Go allowlist, the renderer, and the tool guidance together.
- A2UI core is fetched lazily with the surface renderer, so a workspace that
  has not received a briefing does not pay for the A2UI runtime.
- The official A2UI renderer remains available for future custom catalogs. If
  its rendering and theming meet the product bar later, only the view layer
  needs to move.

## Alternatives considered

- **Let the model emit HTML or React.** Rejected: executable UI from untrusted
  model output would create a broad injection and phishing surface and could
  blur the distinction between a display and a governed action.
- **Render A2UI with the stock web components.** Rejected for this slice: the
  basic catalog's default look does not match Chaste's design system, and the
  stock text path supports links and richer markdown than a Workmate surface
  needs.
- **Adopt UI SDK across the primitive layer.** Rejected: Duplicates the
  existing Radix-backed primitives and adds a beta API to a beta product
  without replacing the server-governed execution path.
- **Replace the palette with a new theme.** Rejected: ADR 0091 made the mark,
  warm paper, ink, and gold the product identity, and the login and shell now
  carry that identity consistently.

## References

- [Brand system, command-first shell, and an inbox for human attention](0091-brand-system-command-shell-and-inbox.md)
- [Persistent operating records and read-only Workmate cards](0090-persistent-operating-records-and-cards.md)
- [Deterministic Workmate turn contract](0100-deterministic-workmate-turn-contract.md)
- [A2UI v1.0 protocol specification](https://a2ui.org/specification/v1.0-a2ui/)
- [UI SDK documentation](https://ui-sdk.dev/docs)
