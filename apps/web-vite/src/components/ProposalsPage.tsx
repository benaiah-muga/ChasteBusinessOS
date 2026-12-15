import { useCallback, useEffect, useMemo, useState } from "react";
import "./ProposalsPage.css";
import {
  fetchCapabilityGaps,
  fetchCreatorEnabled,
  fetchProposals,
  ProposalsApiError,
  submitEvolutionAction,
  submitProposalReview,
  verifyCandidateEvidence,
  type CapabilityGap,
  type CreatorProposal,
  type EvolutionAction,
  type EvolutionRetryScope,
} from "../api/proposals";
import "./ProposalsPage.css";

type Tab = "proposals" | "gaps" | "setup";
type Notice = { tone: "success" | "pending" | "error"; message: string };
/** Every governed write answers completed or pending; pending is not a failure. */
type GovernedOutcome = { kind: "pending"; reason: string } | { kind: "completed"; data: unknown };
type ModuleState =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; enabled: boolean };
type ProposalState =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; proposals: CreatorProposal[] };
type GapState =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; gaps: CapabilityGap[] };

const tabs: { id: Tab; label: string }[] = [
  { id: "proposals", label: "Proposals" },
  { id: "gaps", label: "Capability gaps" },
  { id: "setup", label: "Setup" },
];

function messageFor(error: unknown): string {
  if (error instanceof ProposalsApiError) return error.message;
  return "Could not reach the Creator service. Check your connection and try again.";
}

function timeAgo(iso: string): string {
  const seconds = Math.floor((Date.now() - new Date(iso).getTime()) / 1000);
  if (!Number.isFinite(seconds)) return "just now";
  if (seconds < 45) return "just now";
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d ago`;
  return new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
}

function statusTone(status: string): "green" | "red" | "amber" | "neutral" {
  const value = status.toLowerCase();
  if (/(executed|parsed|approved|merged|posted|paid|balanced|won)/.test(value)) return "green";
  if (/(failed|rejected|voided|lost|unbalanced|blocked)/.test(value)) return "red";
  if (/(draft|pending|in_review|review|open)/.test(value)) return "amber";
  return "neutral";
}

function humanStatus(status: string): string {
  return status.replace("_", " ");
}

function Diff({ text }: { text: string }) {
  const lines = useMemo(() => text.split("\n"), [text]);
  return (
    <pre className="cp-diff">
      {lines.map((line, index) => {
        const added = line.startsWith("+") && !line.startsWith("+++");
        const removed = line.startsWith("-") && !line.startsWith("---");
        const meta = line.startsWith("@@") || line.startsWith("diff") || line.startsWith("index ");
        const className = added ? "cp-diff-added" : removed ? "cp-diff-removed" : meta ? "cp-diff-meta" : undefined;
        return <div key={index} className={className}>{line || " "}</div>;
      })}
    </pre>
  );
}

function CopyDigest({ value, label = "Copy digest" }: { value: string; label?: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      className="cp-copy"
      aria-label={label}
      onClick={() => {
        void navigator.clipboard.writeText(value).then(() => {
          setCopied(true);
          setTimeout(() => setCopied(false), 1600);
        });
      }}
    >
      {copied ? "copied" : "copy"}
    </button>
  );
}

const codingAgentOptions = [
  { label: "Claude Code", install: "npm install -g @anthropic-ai/claude-code", auth: "Run claude in a terminal and sign in with your Anthropic account." },
  { label: "OpenAI Codex CLI", install: "npm install -g @openai/codex", auth: "Run codex in a terminal and sign in with your ChatGPT account." },
  { label: "Gemini CLI", install: "npm install -g @google/gemini-cli", auth: "Run gemini in a terminal and sign in with your Google account." },
  { label: "OpenCode", install: "curl -fsSL https://opencode.ai/install | bash", auth: "Run opencode in a terminal and sign in with your provider account." },
  { label: "Kilo Code", install: "npm install -g @kilocode/cli", auth: "Run kilo in a terminal and sign in with your Kilo account." },
  { label: "Aider", install: "python -m pip install aider-install && aider-install", auth: "Set an ANTHROPIC_API_KEY or OPENAI_API_KEY, then run aider." },
];

/** The browser cannot inspect the user's terminal, so setup is guidance only. */
function AgentSetupCard() {
  return (
    <section className="cp-agent-setup" aria-labelledby="cp-agent-setup-heading">
      <h2 id="cp-agent-setup-heading">Connect a coding agent to use Creator mode</h2>
      <p>
        Creator mode works by an agent proposing changes as reviewed diffs. This browser cannot inspect
        your terminal or verify which tools are installed. Install and sign in to one of these CLIs in
        your development environment, then use Creator mode from the console. This page does not install
        tools or verify their connection state.
      </p>
      <ol className="cp-agent-steps">
        {codingAgentOptions.map((agent) => (
          <li key={agent.label}>
            <b aria-hidden="true">•</b>
            <strong>{agent.label}</strong>
            <code>{agent.install}</code>
            <CopyDigest value={agent.install} label={`Copy ${agent.label} install command`} />
            <span>{agent.auth}</span>
          </li>
        ))}
      </ol>
    </section>
  );
}

export function ProposalsPage({ actorId, organizationId }: EvolutionRetryScope) {
  const [moduleState, setModuleState] = useState<ModuleState>({ status: "loading" });
  const [proposalState, setProposalState] = useState<ProposalState>({ status: "loading" });
  const [gapState, setGapState] = useState<GapState>({ status: "loading" });
  const [tab, setTab] = useState<Tab>("proposals");
  const [notice, setNotice] = useState<Notice | null>(null);
  const [busy, setBusy] = useState(false);
  const [openId, setOpenId] = useState<string | null>(null);
  const [artifactRefs, setArtifactRefs] = useState<Record<string, string>>({});
  const [evidenceRefs, setEvidenceRefs] = useState<Record<string, string>>({});

  const load = useCallback(async (signal?: AbortSignal) => {
    if (!signal) setProposalState({ status: "loading" });
    try {
      const proposals = await fetchProposals(signal);
      if (!signal?.aborted) setProposalState({ status: "ready", proposals });
    } catch (error) {
      if (!signal?.aborted) setProposalState({ status: "failed", message: messageFor(error) });
    }
  }, []);

  const loadGaps = useCallback(async (signal?: AbortSignal) => {
    if (!signal) setGapState({ status: "loading" });
    try {
      const gaps = await fetchCapabilityGaps(signal);
      if (!signal?.aborted) setGapState({ status: "ready", gaps });
    } catch (error) {
      if (!signal?.aborted) setGapState({ status: "failed", message: messageFor(error) });
    }
  }, []);

  const loadModules = useCallback(async (signal?: AbortSignal) => {
    if (!signal) setModuleState({ status: "loading" });
    try {
      const enabled = await fetchCreatorEnabled(signal);
      if (signal?.aborted) return;
      setModuleState({ status: "ready", enabled });
      if (!enabled) {
        setProposalState({ status: "ready", proposals: [] });
        setGapState({ status: "ready", gaps: [] });
        return;
      }
      await load(signal);
      await loadGaps(signal);
    } catch (error) {
      if (signal?.aborted) return;
      setModuleState({ status: "failed", message: messageFor(error) });
    }
  }, [load, loadGaps]);

  useEffect(() => {
    const controller = new AbortController();
    void loadModules(controller.signal);
    return () => controller.abort();
  }, [loadModules]);

  useEffect(() => {
    const requested = new URLSearchParams(window.location.search).get("tab");
    const known = (value: string | null): Tab | null => (value && tabs.some((entry) => entry.id === value) ? (value as Tab) : null);
    const target = known(requested) ?? (requested ? null : known(window.localStorage.getItem("chaste-app-tab:proposals")));
    if (target) setTab(target);
  }, []);

  useEffect(() => {
    try {
      window.localStorage.setItem("chaste-app-tab:proposals", tab);
    } catch {
      // Session-only memory when storage is unavailable.
    }
  }, [tab]);

  async function run(send: () => Promise<GovernedOutcome>): Promise<boolean> {
    if (busy) return false;
    setBusy(true);
    setNotice(null);
    try {
      const outcome = await send();
      if (outcome.kind === "pending") {
        setNotice({ tone: "pending", message: outcome.reason });
        return false;
      }
      await load();
      return true;
    } catch (error) {
      setNotice({ tone: "error", message: messageFor(error) });
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function review(id: string, decision: "approved" | "rejected"): Promise<void> {
    if (busy) return;
    setBusy(true);
    setNotice(null);
    try {
      const outcome = await submitProposalReview({ proposalId: id, decision });
      if (outcome.kind === "pending") setNotice({ tone: "pending", message: outcome.reason });
      else setNotice({ tone: "success", message: outcome.note });
      await load();
    } catch (error) {
      setNotice({ tone: "error", message: messageFor(error) });
    } finally {
      setBusy(false);
    }
  }

  async function evolution<Action extends EvolutionAction>(input: Action, completedText: string): Promise<boolean> {
    const accepted = await run(async (): Promise<GovernedOutcome> => {
      const outcome = await submitEvolutionAction(input, { actorId, organizationId });
      if (outcome.kind === "pending") {
        return { kind: "pending", reason: `Approval requested. Review it in the Approvals inbox before anything changes. ${outcome.reason}` };
      }
      return { kind: "completed", data: outcome.data };
    });
    if (accepted) setNotice({ tone: "success", message: completedText });
    return accepted;
  }

  const proposals = proposalState.status === "ready" ? proposalState.proposals : [];
  const openGapCount = gapState.status === "ready" ? gapState.gaps.filter((gap) => gap.status === "open").length : undefined;

  if (moduleState.status === "loading") {
    return <main className="cp-page"><p className="cp-wait" role="status">Checking whether Creator mode is available…</p></main>;
  }
  if (moduleState.status === "failed") {
    return (
      <main className="cp-page">
        <header className="cp-header"><p className="cp-eyebrow">Workspace settings unavailable</p><h1>Could not check Creator mode</h1></header>
        <section className="cp-error" role="alert"><h2>Creator mode is unavailable</h2><p>{moduleState.message}</p><button type="button" onClick={() => void loadModules()}>Try again</button></section>
      </main>
    );
  }
  if (!moduleState.enabled) {
    return (
      <main className="cp-page">
        <header className="cp-header"><p className="cp-eyebrow">Creator Mode</p><h1>Creator proposals</h1></header>
        <section className="cp-disabled">
          <h2>Proposals are disabled</h2>
          <p>This module is switched off for your organization. An org admin can re-enable it under Team &amp; roles → Modules.</p>
        </section>
      </main>
    );
  }

  return (
    <main className="cp-page">
      <header className="cp-header">
        <p className="cp-eyebrow">Creator Mode</p>
        <h1>Creator proposals</h1>
        <p>
          When you enable Creator Mode in the console, the agent can propose changes to this platform itself.
          Nothing merges automatically: your approval records the decision and the diff lands through a normal
          pull request where CI verifies it again.
        </p>
      </header>

      <div className="cp-tabs" role="tablist" aria-label="Creator mode sections">
        {tabs.map((entry) => {
          const count = entry.id === "proposals" ? (proposalState.status === "ready" ? proposals.length : 0) : entry.id === "gaps" ? (openGapCount ?? 0) : 0;
          return (
            <button
              key={entry.id}
              type="button"
              role="tab"
              id={`cp-${entry.id}-tab`}
              aria-selected={tab === entry.id}
              aria-controls={`cp-${entry.id}-panel`}
              tabIndex={tab === entry.id ? 0 : -1}
              className="cp-tab"
              onClick={() => setTab(entry.id)}
            >
              {entry.label}{count > 0 && <span>{count}</span>}
            </button>
          );
        })}
      </div>

      {notice && (
        <div className={`cp-notice cp-notice-${notice.tone}`} role={notice.tone === "error" ? "alert" : "status"}>
          <span>{notice.message}</span>
          <button type="button" aria-label="Dismiss notification" onClick={() => setNotice(null)}>Dismiss</button>
        </div>
      )}

      <div role="tabpanel" id={`cp-${tab}-panel`} aria-labelledby={`cp-${tab}-tab`} tabIndex={0}>
        {tab === "setup" && <AgentSetupCard />}

        {tab === "gaps" && (
          gapState.status === "loading"
            ? <p className="cp-wait" role="status">Loading capability gaps…</p>
            : gapState.status === "failed"
              ? <section className="cp-error" role="alert"><h2>Could not load capability gaps</h2><p>{gapState.message}</p><button type="button" onClick={() => void loadGaps()}>Try again</button></section>
              : gapState.gaps.length === 0
                ? <p className="cp-empty"><span aria-hidden="true">✓</span>No capability gaps. When Creator cannot honestly perform a requested action, it leaves the gap here without pretending it ran.</p>
                : (
                  <div className="cp-stack">
                    {gapState.gaps.map((gap) => (
                      <article className="cp-gap" key={gap.id}>
                        <div className="cp-gap-head">
                          <span className={`cp-badge ${gap.status === "open" ? "cp-badge-amber" : "cp-badge-neutral"}`}>{gap.status}</span>
                          <h2>{gap.title}</h2>
                          <time dateTime={gap.createdAt}>{timeAgo(gap.createdAt)}</time>
                        </div>
                        <pre>{gap.description}</pre>
                        <p className="cp-gap-id">gap {gap.id}</p>
                      </article>
                    ))}
                  </div>
                )
        )}

        {tab === "proposals" && (
          proposalState.status === "loading"
            ? <p className="cp-wait" role="status">Loading proposals…</p>
            : proposalState.status === "failed"
              ? <section className="cp-error" role="alert"><h2>Could not load proposals</h2><p>{proposalState.message}</p><button type="button" onClick={() => void load()}>Try again</button></section>
              : proposals.length === 0
                ? <p className="cp-empty"><span aria-hidden="true">⑂</span>No proposals yet. Switch on Creator mode in the Console and ask for an improvement; proposed changes arrive here for human review.</p>
                : (
                  <div className="cp-stack">
                    {proposals.map((proposal) => {
                      const verification = verifyCandidateEvidence(proposal.testEvidence);
                      const proposalGapTicketId = proposal.gapTicketId;
                      const expanded = openId === proposal.id;
                      return (
                        <article className="cp-panel" key={proposal.id}>
                          <div className="cp-panel-head">
                            <span className={`cp-badge cp-badge-${statusTone(proposal.status)}`}>{humanStatus(proposal.status)}</span>
                            <h2>{proposal.title}</h2>
                            <time dateTime={proposal.createdAt} title={new Date(proposal.createdAt).toLocaleString()}>{timeAgo(proposal.createdAt)}</time>
                          </div>
                          <p className="cp-summary">{proposal.summary}</p>

                          <p className={`cp-verify ${verification.state === "verified" ? "cp-verify-verified" : "cp-verify-unverified"}`}>
                            <strong>{verification.state === "verified" ? "Evidence verified." : "Evidence not verified."}</strong>
                            <span>
                              {verification.state === "verified"
                                ? `The candidate ran in isolation against baseline ${verification.evidence.baselineCommit} with no production credentials, across ${verification.evidence.files.length} file${verification.evidence.files.length === 1 ? "" : "s"}. Digest ${verification.digest.slice(0, 16)}… is the only artifact this release may reference.`
                                : verification.reason}
                            </span>
                          </p>

                          {expanded && (
                            <>
                              <Diff text={proposal.diffText} />
                              {proposal.testEvidence && (
                                <p className="cp-evidence cp-evidence-evidence"><strong>Test evidence.</strong> {proposal.testEvidence}</p>
                              )}
                              {proposal.riskAssessment && (
                                <p className="cp-evidence cp-evidence-risk"><strong>Risk assessment.</strong> {proposal.riskAssessment}</p>
                              )}
                              {proposal.releases.map((release) => {
                                const outcome = release.outcomes[0];
                                const releaseGapTicketId = release.gapTicketId;
                                const evidenceRef = evidenceRefs[release.id] ?? `evidence://canary/manual/${release.id}`;
                                return (
                                  <div className="cp-release" key={release.id}>
                                    <div className="cp-release-head">
                                      <strong>Controlled release</strong>
                                      <span className={`cp-badge ${release.status === "promoted" ? "cp-badge-green" : release.status === "rolled_back" ? "cp-badge-red" : "cp-badge-amber"}`}>{humanStatus(release.status)}</span>
                                      {outcome && <span className={`cp-badge ${outcome.verdict === "pass" ? "cp-badge-green" : "cp-badge-red"}`}>canary {outcome.verdict}</span>}
                                    </div>
                                    <div className="cp-release-facts">
                                      <div><span>Artifact:</span><code>{release.artifactRef}</code></div>
                                      <div><span>Digest:</span><code>{release.candidateDigest.slice(0, 16)}…</code><CopyDigest value={release.candidateDigest} /></div>
                                      <div><span>Gap ticket:</span><code>{releaseGapTicketId ?? "not linked"}</code></div>
                                      {outcome && <div><span>Evidence:</span><code>{outcome.evidenceRef}</code></div>}
                                    </div>
                                    <div className="cp-release-actions">
                                      {release.status === "staged" && (
                                        <button type="button" disabled={busy} onClick={() => void evolution({ action: "promote", releaseId: release.id, candidateDigest: release.candidateDigest }, "Promotion recorded. The approval inbox remains the authority and the digest is unchanged.") }>Request promotion</button>
                                      )}
                                      {release.status !== "rolled_back" && (
                                        <button type="button" className="cp-danger" disabled={busy} onClick={() => void evolution({ action: "rollback", releaseId: release.id, candidateDigest: release.candidateDigest }, "Rollback recorded through the governed release path. The proposal and its digest are untouched.") }>Request rollback</button>
                                      )}
                                      {release.status === "promoted" && !outcome && releaseGapTicketId && (
                                        <>
                                          <label className="sr-only" htmlFor={`cp-evidence-${release.id}`}>Canary evidence reference</label>
                                          <input id={`cp-evidence-${release.id}`} aria-label="Canary evidence reference" value={evidenceRef} onChange={(event) => setEvidenceRefs((current) => ({ ...current, [release.id]: event.currentTarget.value }))} />
                                          <button type="button" disabled={busy} onClick={() => void evolution({ action: "canary", releaseId: release.id, gapTicketId: releaseGapTicketId, candidateDigest: release.candidateDigest, verdict: "pass", evidenceRef }, "Canary pass recorded as evidence; the release remains promoted.") }>Record pass</button>
                                          <button type="button" className="cp-danger" disabled={busy} onClick={() => void evolution({ action: "canary", releaseId: release.id, gapTicketId: releaseGapTicketId, candidateDigest: release.candidateDigest, verdict: "fail", evidenceRef }, "Canary fail recorded as evidence; no automatic rollback occurred.") }>Record fail</button>
                                        </>
                                      )}
                                    </div>
                                    <p className="cp-release-note">Release actions request approval where required. Canary evidence never installs, executes, promotes, or rolls back source.</p>
                                  </div>
                                );
                              })}
                              <button type="button" className="cp-toggle" onClick={() => setOpenId(null)}>Hide diff &amp; evidence</button>
                            </>
                          )}

                          {!expanded && (
                            <button type="button" className="cp-toggle" onClick={() => setOpenId(proposal.id)}>Show diff &amp; evidence</button>
                          )}

                          {proposal.status === "in_review" && (
                            <div className="cp-actions">
                              <button type="button" disabled={busy} onClick={() => void review(proposal.id, "approved")}>Approve → open PR</button>
                              <button type="button" className="cp-danger" disabled={busy} onClick={() => void review(proposal.id, "rejected")}>Reject</button>
                            </div>
                          )}

                          {proposal.status === "approved" && proposal.releases.length === 0 && proposalGapTicketId && (
                            <div className="cp-lane">
                              {verification.state === "verified" ? (
                                <>
                                  <p>This approved candidate can enter the controlled release lane. The handoff records metadata only: the exact verified digest and an immutable artifact reference.</p>
                                  <div className="cp-release-actions">
                                    <label className="sr-only" htmlFor={`cp-artifact-${proposal.id}`}>Artifact reference</label>
                                    <input
                                      id={`cp-artifact-${proposal.id}`}
                                      aria-label="Artifact reference"
                                      value={artifactRefs[proposal.id] ?? `artifact://creator/candidate/${verification.digest}`}
                                      onChange={(event) => setArtifactRefs((current) => ({ ...current, [proposal.id]: event.currentTarget.value }))}
                                    />
                                    <button
                                      type="button"
                                      disabled={busy}
                                      onClick={() => void evolution(
                                        { action: "stage", proposalId: proposal.id, gapTicketId: proposalGapTicketId, candidateDigest: verification.digest, artifactRef: artifactRefs[proposal.id] ?? `artifact://creator/candidate/${verification.digest}` },
                                        "Candidate staged for controlled release. Nothing was installed or executed.",
                                      )}
                                    >
                                      Request staging
                                    </button>
                                  </div>
                                </>
                              ) : (
                                <p>
                                  <span>This approved candidate cannot enter the controlled release lane, and it is not offered as verified. </span>
                                  <span>{verification.reason} </span>
                                  <span>The server refuses staging until the proposal carries isolated candidate evidence that verifies against its own digest.</span>
                                </p>
                              )}
                            </div>
                          )}

                          {proposal.reviewComment && proposal.status !== "in_review" && (
                            <p className="cp-review-note">Review note: {proposal.reviewComment}</p>
                          )}
                        </article>
                      );
                    })}
                  </div>
                )
        )}
      </div>
    </main>
  );
}
