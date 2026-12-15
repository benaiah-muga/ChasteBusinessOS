# Architecture Decision Records

Numbered, immutable records of significant design decisions. New ADRs take
the next number; superseded ones get a Status update, never deletion.

| # | Decision | Status |
|---|---|---|
| 0001 | Governed capability model | accepted |
| 0002 | Append-only hash-chained ledger | accepted |
| 0003 | Money in integer minor units | accepted |
| 0004 | Immutable postings; corrections via reversal | accepted |
| 0005 | Money risk threshold-governed, not blanket-capped | accepted |
| 0006 | Model-agnostic harness, NIM default | accepted |
| 0007 | Single execution path through the kernel | accepted |
| 0008 | pgvector for org memory | accepted |
| 0009 | Append-only stock ledger, GL deferred | accepted (GL deferral retired by 0033) |
| 0010 | Three-way matching on vendor bills | accepted |
| 0011 | Capability conformance validated at boot | accepted |
| 0012 | Creator Mode proposals are governed artifacts | accepted |
| 0013 | Document ingestion: deterministic coding, model-assisted extraction | accepted |
| 0014 | Payroll posts as one gated ledger entry | accepted |
| 0015 | Design system brand shell | accepted |
| 0016 | Org memory retrieval capability | accepted |
| 0017 | RLS everywhere | accepted |
| 0018 | Signed plugin manifests | accepted |
| 0019 | Cash basis and year-end close | accepted |
| 0020 | Trust spine hardening | accepted |
| 0021 | Multi-currency groundwork | accepted |
| 0022 | Ledger scaling | accepted |
| 0023 | Creator sandboxing | accepted |
| 0024 | Security audit remediation | accepted |
| 0025 | Customer care agent | accepted |
| 0026 | Manufacturing module split and full production lifecycle | accepted |
| 0027 | Next.js 16.3 upgrade and first-class AI-agent tooling | accepted |
| 0028 | Cache Components adoption (incremental) and Next.js Skills | accepted |
| 0029 | Governed analytics: datasets, declarative frames, report rendering | accepted |
| 0030 | OS navigation model and token-driven theme system | accepted |
| 0031 | Routines, the proactive agent, and Paperclip compatibility | accepted |
| 0032 | Postgres-first infrastructure | accepted |
| 0033 | Inventory to GL integration: periodic valuation summary | accepted (M7) |
| 0034 | Needs-attention signal registry | accepted (M8) |
| 0035 | Module composition conformance | accepted (M8) |
| 0036 | Sales-order fulfillment model | accepted (M9.2) |
| 0037 | Money integrity surfaces | accepted (M10) |
| 0038 | People, planning, and expense decisions | accepted (M11) |
| 0039 | The understanding layer | accepted (M12) |
| 0040 | Retail & reach | accepted (M13) |
| 0041 | Durable jobs: leases, fencing, recurring occurrence receipts | accepted |
| 0042 | Durable outbound notification outbox | accepted |
| 0043 | Marketing delivery through the provider-aware outbox | accepted |
| 0044 | Routine schedule contract | accepted |
| 0045 | Atomic routine occurrences | accepted |
| 0046 | The shared posting service owns the closed-period guard | accepted |
| 0047 | One availability budget per item identity, serialized on item rows | accepted |
| 0048 | Bank matching reconciles money, not identities | accepted |
| 0049 | Order-line budgets for receipts, returns, and bills | accepted |
| 0050 | One inventory command service with item locks and count watermarks | accepted |
| 0051 | Domain compensations, not generic journal reversal | accepted |
| 0052 | Commit-time ledger enforcement | accepted |
| 0053 | Identity lifecycle and widget containment | accepted |
| 0054 | Durable agent run checkpoints | accepted |
| 0055 | Read-only trajectory replay | accepted |
| 0056 | Capability-gap contracts | accepted |
| 0057 | Isolated Creator candidate pipeline | accepted |
| 0058 | Harness composition stays above the capability kernel | accepted |
| 0059 | Persist approved harness identity and inspect it by metadata | accepted |
| 0060 | Resolve approved profiles before creating durable runs | accepted |
| 0061 | Resolve approved harness bundles through explicit adapters | accepted |
| 0062 | Govern harness composition approval through the existing approval path | accepted |
| 0063 | Record controlled evolution release handoffs without executing Creator source | accepted |
| 0064 | Record Creator canary outcomes as release evidence | accepted |
| 0065 | Tenant model providers and currency presentation | accepted |
| 0066 | Document workspaces and virtual folders | accepted |
| 0067 | Business paper design system | accepted |
| 0068 | Messaging conversation UX and capabilities | accepted |
| 0069 | Accounting workbenches separate planning, review, submission, and settlement | accepted |
| 0070 | React Vite and Go runtime migration | accepted direction, implementation underway and gated by parity |
| 0071 | Temporary signed session assertions for Go reads | accepted for migration reads |
| 0072 | Dedicated least-privilege Go database runtime role | accepted for migration runtime |
| 0073 | Preserve the governed capability path in Go | accepted for implementation; public ownership gated by parity |
| 0074 | Preserve the CRM merge restore contract during runtime migration | accepted for migration parity |
| 0075 | Go webhook outbox worker privilege boundary | accepted |
| 0076 | Go capability jobs worker | accepted |
| 0077 | OpenAPI contract generation | accepted for the React and Go migration |
| 0078 | System money actions require human approval | accepted |
| 0079 | Go owns opt-in provider-neutral OIDC sign-in | accepted for migration; provider proofs and route cutover remain open |
| 0080 | Go owns opt-in federated auth and SCIM provisioning | accepted for migration; provider proofs and route cutover remain open |
| 0081 | Explicit coding-agent delegation for public support replies | accepted |
| 0082 | Verified-session organization bootstrap in Go | accepted |
| 0083 | Private message attachment staging bypasses approval payloads | accepted |
| 0084 | Go-owned asynchronous document parsing jobs | accepted |
| 0085 | Creator Mode scaffolds Go capability artifacts | accepted |
| 0086 | Replenishment planning is a read-only governed capability | accepted |
| 0087 | Workmate proposal cards render the stored approval payload | accepted |
| 0088 | Agent evaluations run live models against fixture tool results | accepted |
| 0089 | Money approvals are versioned proposals and quote awards carry lines | accepted |
| 0090 | Persistent operating records and read-only Workmate cards | accepted |
| 0091 | Brand system, command-first shell, and an inbox for human attention | accepted |
| 0092 | Workmate capability discovery, composed briefs, and honest action confirmation | accepted |
| 0093 | Tool-aware history, operating surfaces, and a high-throughput default provider | accepted |
| 0094 | Approval plans, cross-record search, and wider entity resolution | accepted |
| 0095 | Per-action session checkpoints and declared inverse plans | accepted |
| 0096 | Flat workspace navigation and content-shaped loading | accepted |
| 0097 | Agent sources, notification preferences, and turn reverts | accepted |
| 0098 | Capability parity by default and resumable Workmate sessions | accepted |
| 0099 | Workflow continuity through durable links, not a second orchestration engine | accepted |
| 0100 | Deterministic Workmate turn contract, enforced outside the prompt | accepted |
| 0101 | Resolve a customer to the surviving identity, with evidence | accepted |
| 0102 | Advertise three meta tools to coding agents, not the catalog | accepted |
| 0104 | Composable app surfaces and the Customer Support desk | accepted |
| 0105 | Shared settings workspace and support configuration | accepted |
| 0106 | Workmate briefings on A2UI, a safer agent renderer, and the interface refresh | accepted |

Gaps in numbering are intentional placeholders for decisions not yet
written down, if you made one of those calls, write the ADR.
