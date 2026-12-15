# ChasteBusinessOS, Architecture Blueprint

> An agentic ERP where every human action can also be done by an AI agent, safely,
> auditably, and under human authority. The business owner describes their business in
> plain language; the system configures and operates as much as possible on their behalf.

---

## 1. Core Thesis

DeepSeek popularized **Agent = Model + Harness**. We extend it to business software:

```
ERP = Domain Model + Business Harness
```

- The **Domain Model** is deterministic double-entry accounting, inventory math,
  payroll rules, code that must never hallucinate.
- The **Business Harness** is everything that lets an AI (or human) act inside the
  domain model safely: capabilities, permissions, approvals, effect-tracking, audit,
  memory, and the loop.

The model proposes; **the harness disposes**. An LLM never writes a journal entry,
it calls a capability whose execution goes through validation, permission checks,
policy thresholds, and an append-only audit trail. This is why enterprises can trust it.

### Lessons adopted from DeepSeek Harness / Cordis

| Their idea | Our adaptation |
|---|---|
| "Everything is a plugin" (Cordis kernel) | Every ERP feature surface, tools, workflows, UI panels, report types, registers as a **Capability** in a typed registry. No hardcoded agent logic in modules. |
| **Temporal composability**, revertible effects | Every state-changing action carries a declared **inverse** (compensating action). Postings reverse via reversal entries; nothing is ever mutated destructively without an undo path. |
| **Spatial composability**, reactive coeffects | Capabilities declare dependencies (`requires`, `provides`, `invalidates`). Changing a customer's credit terms invalidates dependent open quotes reactively. |
| Append-only session log / Trajectory view | One **Event Ledger**: append-only, replayable, forkable record of everything the agent saw, decided, and did. Doubles as the enterprise audit log. |
| Running modes (Standard / PTC / Minimal / Creative) | **Assist**, **Autopilot** (policy-bounded autonomy), **Creator** (self-development, gated), each mode just re-composes capabilities. |
| KV-cache-friendly context engineering | Stable system prefix → org profile → module docs → task suffix. Cache hit rate is a first-class metric. |
| Honest about gaps | Missing capability ⇒ auto-filed **Ticket + build path**, never a hallucinated command. |

---

## 2. The Capability Kernel

The heart of the system. A `Capability` is the atomic unit, one thing an agent or
human can do:

```ts
interface Capability<I, O> {
  id: string                      // "accounting.postJournalEntry"
  title: string                   // human + LLM readable
  intent: string                  // natural-language description (embedded → vector)
  input: Schema<I>                // zod
  output: Schema<O>
  risk: RiskClass                 // read | write | money | identity | destructive | secret
  requiresPermission: PermissionRef
  approval?: Policy               // when human sign-off is forced
  inverse?: CapabilityId          // temporal composability: how to undo
  execute(ctx: ActionContext, input: I): Promise<Result<O>>
}
```

Every action, by human UI click or agent tool-call, funnels through the same
`Capability.execute`. There is exactly **one** execution path, so there is exactly one
place to enforce security, one place to audit, and the AI can do *everything* the human
can because they share the same contract.

Registration is also the agent discovery index: every supported, non-hidden
capability is merged into the model-facing catalog after its domain registers
it. A capability must carry a reviewed contract (title, intent, and a closed
input schema) in its spec, the migration manifest, or the hand-written tool
catalog; CI fails otherwise. Hiding a business capability from the agent
requires an explicit `humanOnly` or `agentHidden` reason, reviewed in the
conformance test. See [capability coverage](docs/CAPABILITY_COVERAGE.md).

### Governance pipeline (per action)

```
intent → resolve capability → validate input → check actor permissions
      → policy evaluation (risk class × amount thresholds × role)
      → [auto | require approval] → execute → record in Event Ledger
      → publish domain events → (reactions: projections, notifications, embeddings)
```

Risk classes and defaults (org-configurable):

- `read`, autonomous
- `write`, autonomous below policy thresholds
- `money`, approval required above configurable amount (e.g. > $500)
- `identity`, role assignment, permission grants → **always** human-approved
- `destructive`, deletion, period closing → always approved, always reversible-first
- `secret`, credential handling → never visible to models, only references

Approvals are themselves first-class workflow objects: proposed action rendered as
human-readable diff, approve/reject with comment, expiry, delegated authority.

---

## 3. The Agent Loop

ReAct-style single-agent loop with subagent fan-out for heavy work:

1. Assemble context (cache-ordered): identity+policy prefix → org profile → active
   module docs → retrieved memories → task.
2. Model selects capability calls (typed, schema-constrained).
3. Harness executes through governance pipeline.
4. Observations appended to trajectory; loop until done or blocked.
5. Blocked ≠ hallucinated: unknown capability ⇒ ticket creation + honest reply.

Three tiers of memory (context-rot aware):
- **Working**, current trajectory window
- **Session**, summarized mid-term state, persisted per conversation
- **Org memory**, pgvector-backed semantic store: business description, SOPs,
  preferences, past decisions ("we always give returning customers 2% discount")

Embeddings: NVIDIA NIM `nvidia/nv-embedqa-e5-v5` (free tier). Retrieval = vector
similarity + pg_trgm keyword fallback, tenant-scoped with row-level filtering.

### Proactive runs

The loop is not only reactive. **Routines** (ADR 0031) schedule the agent in
plain language ("every 30 minutes", "weekdays at 9am"), fire from the durable
job queue, and execute as headless replayable sessions under a fixed
least-privilege bundle (org reads + `messaging.write`). They stay silent on
`NO_ACTION` and surface findings as notifications. An external orchestrator can
trigger the same governed path through a per-routine webhook token.

---

## 4. Creator Mode (self-development)

Users with `platform.creator` permission switch modes; the agent then builds features
*for the platform itself*, but strictly inside a sandboxed workspace:

- Works on a git branch in a dev container; runs tests/linters itself.
- Produces a **Change Proposal**: diff + generated test evidence + risk assessment.
- Human merges; deployment is CI-gated. The agent never touches production runtime.
- New capabilities authored this way register through the same kernel contracts,
  the platform eats its own dog food.

This mirrors dsh's Creative Mode but adds the enterprise missing piece: proposals are
governed artifacts, not live patches.

---

## 5. Coding-Agent Federation

Chaste detects installed coding agents (`opencode`, `codex`, `claude`, `kilocode`,
`aider`, `gemini`, …) by scanning PATH natively plus known config dirs, and exposes
them as delegatable capabilities ("dispatch this implementation task to opencode").
Detection also resolves versions and flags config-only installs; it is unit-tested
against fixture homes and fake PATHs.

Hosted providers configured by API key sit beside these: NVIDIA NIM, OpenRouter,
Groq, Mistral, and Z.ai (GLM) - all OpenAI-compatible. One abstraction:
**ModelRef** = { provider: nim | openai-compat | local-cli }. `MODEL_PROVIDER`
selects the default, and an explicit model prefix (`groq/…`, `zai/…`) wins over
it, so a single process can route one call to a secondary provider.

Model routing (all via NVIDIA NIM unless overridden):
| Role | Model |
|---|---|
| Primary agent | `moonshotai/kimi-k2.6` (agentic, tool-use strong) |
| Fast loop / drafts | `meta/muse-glimmer-30b` |
| Heavy reasoning fallback | `nvidia/nemotron-3-ultra-550b-a55b` |
| Embeddings | `nvidia/nv-embedqa-e5-v5` |
| Guardrails | `nvidia/llama-3.1-nemoguard-8b-content-safety` |

---

## 6. Technology Decisions

| Layer | Choice | Why |
|---|---|---|
| Repo | Turborepo + pnpm workspaces | parallel builds, shared versioning, clean package boundaries |
| Language | TypeScript strict in the browser; Go for the business runtime | generated API types keep the boundary checked; no TypeScript server remains after cutover (ADR 0070) |
| Web | React 19 + Vite static client | faster client iteration and a separately compiled browser app; the Next.js server was retired on 2026-10-19 (ADR 0070) |
| API | Go HTTP service with validated, versioned contracts | one governed capability executor owns business writes; 163 API methods are Go-owned and verified, and the two Better Auth catch-all methods stay auth-owned and pending by design |
| DB | PostgreSQL 16 + Drizzle ORM | relational integrity is non-negotiable for accounting; SQL-native migrations |
| Vectors | pgvector | no extra infra; joins with transactional data; HNSW indexes |
| Auth | Go-owned, Better Auth-compatible sessions | preserve passwords, sessions, verified identity binding, and active-org behavior; unsupported Better Auth endpoints return 404 or 405 |
| UI | React 19 + Vite with token-driven in-repo primitives and a safe A2UI v1.0 Workmate surface renderer | preserve the brand and accessible controls; let agents compose briefings without gaining another execution path (ADR 0106) |
| Validation | Versioned API schemas with Go runtime validation and generated TypeScript types | reject contract drift at the HTTP boundary while retaining strict browser types |
| Jobs | Go worker over the existing PostgreSQL durable queue | preserve `FOR UPDATE SKIP LOCKED` claims, leases, retries, occurrence receipts, and existing rows |
| Observability | console logging + event ledger in DB | structured Go logs and OpenTelemetry traces are planned, not wired |
| Testing | Vitest, Go tests and vet, database integration proofs, and browser checks | retain the existing demo proofs and drive them through the migrated API; property-test ledger invariants |

Monorepo migration layout (current owner is recorded in
`docs/migration/route-ownership.json`; see ADR 0070):

```
apps/
  web-vite/       React + Vite browser client (HTTP to the Go API only)
  api/            Go HTTP API, capability executor, capability registry, and workers
packages/
  db/             drizzle schema + migrations (every domain)
  erp-core/       pure domain logic: posting rules, tax, inventory math (no IO)
```

Capabilities live in `apps/api/internal/capability`, grouped by domain:
money & trade (accounting, purchasing, sales, pos, inventory), operations
(manufacturing, projects, hr, documents), growth (crm, marketing, support),
platform (iam, messaging, creator, skills, routines), and intelligence
(signals, analytics). Each domain contributes its own capability specs,
parsers, and handlers; `apps/web-vite` consumes REST APIs only.

Two capability groups are cross-cutting rather than domain modules:

- **signals** hosts the needs-attention registry (ADR 0034). Domain producers
  contribute deterministically; `signals.list` aggregates them red-first
  with evidence and a suggested governed action. A failing producer degrades to
  missing signals, never a broken dashboard.
- **analytics** is the understanding layer (ADR 0039): `explainChange`
  decomposes a revenue delta with exact, property-tested contributions, and
  `askYourBusiness` answers from cited extracts and signals, ending in a
  *proposed* governed action rather than executing one.

Workmate can also compose a compact briefing with the built-in `show_surface`
tool. The server validates a closed A2UI v1.0 catalog (layout, text, cards, and
prompt buttons), the browser validates and processes the messages with
`@a2ui/web_core`, and a Chaste renderer draws them. A surface button sends a
follow-up message, never a capability call. Surfaces are trajectory events, so
they reappear when the session is resumed. The detailed constraint and the
deferred evaluation of the UI SDK are in ADR 0106.

Domain rule: `erp-core` is pure functions; capability handlers in Go query
through org-scoped transactions (`internal/dbx.WithOrgTx`); only humans
approve `identity/destructive`.

---

## 7. Data & Integrity Principles

1. **Append-only financial truth.** Journal entries post immutably; corrections are
   reversal entries. No UPDATE on posted documents, enforced by triggers + grants.
2. **Multi-tenant by row.** Every table carries `org_id`; RLS policies as defense-in-depth.
3. **Money as integer minor units.** Currency-aware, never floats.
4. **Ledger invariants as DB constraints.** A posting that unbalances its entry cannot
   be written at all, the agent literally cannot corrupt books if it wanted to.
5. **Event Ledger is sacred.** Hash-chained entries (pgcrypto) so audits detect tampering.

## 8. UX Principles

- **Conversation is a first-class UI**, not a sidebar bolt-on: ask anything, see the
  receipts (every answer links to its evidence rows).
- Progressive disclosure: beginners see a friendly home ("Describe your business"),
  power users get keyboard-driven tables. Same underlying capabilities.
- Approvals feel like reviewing a PR: clear before/after, one-key approve/reject.
- The assistant is proactive but polite: surfaces anomalies ("3 unpaid invoices >30d")
  and offers actions, never acts beyond policy silently.

## 9. Non-Goals (v1)

- Multi-currency consolidation, statutory localization packs (design hooks now).
- Offline/desktop app (Tauri later).
- Training/fine-tuning models (prompt/context/harness engineering first).
