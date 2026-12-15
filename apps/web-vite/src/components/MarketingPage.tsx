import { useCallback, useEffect, useRef, useState } from "react";
import { z } from "zod";
import { currencyMinorUnits } from "@chaste/erp-core";
import "./MarketingPage.css";
import {
  fetchMarketingEnabled,
  fetchMarketingSnapshot,
  MarketingApiError,
  submitMarketingAction,
  type MarketingSnapshot,
} from "../api/marketing";
import "./MarketingPage.css";

const EmptyCampaignForm = { segmentId: "", name: "", subject: "", body: "" };
const PersistedCampaignFormSchema = z.object({
  campaignForm: z.object({
    segmentId: z.string(),
    name: z.string().max(120),
    subject: z.string().max(200),
    body: z.string().max(10000),
  }).strict(),
  unresolved: z.boolean(),
}).strict();

type SendResult = { recipients: number; skippedOptOut: number; skippedNoAddress: number; alreadySent: number };
type CampaignAnalytics = { campaignName: string; sentCount: number; queuedAt: string | null };

type ModuleState =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; enabled: boolean };
type DataState =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; snapshot: MarketingSnapshot };
type Notice = { tone: "success" | "pending" | "error"; message: string };

const emptySnapshot: MarketingSnapshot = { segments: [], campaigns: [], sendCounts: [], recentSends: [] };

function messageFor(error: unknown): string {
  if (error instanceof MarketingApiError) return error.message;
  return "Could not reach the marketing service. Check your connection and try again.";
}

function formatMoney(minor: number, currency: string): string {
  const units = currencyMinorUnits(currency) ?? 2;
  const amount = minor / 10 ** units;
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency }).format(amount);
  } catch {
    return `${currency} ${amount.toFixed(units)}`;
  }
}

/** Presentation-currency major units typed by a human become integer minor units. */
function parseMinor(value: string, minorUnits: number): number | null {
  const text = value.trim();
  if (!/^\d+(\.\d+)?$/.test(text)) return null;
  const minor = Math.round(Number(text) * 10 ** minorUnits);
  return Number.isSafeInteger(minor) ? minor : null;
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

function sendSummary(result: SendResult): string {
  const already = result.alreadySent ? `, ${result.alreadySent} already sent earlier` : "";
  return `Queued ${result.recipients} recipients, ${result.skippedOptOut} opted-out skipped, ${result.skippedNoAddress} without an address skipped${already}.`;
}

export function MarketingPage({ baseCurrency = null, actorId = null, organizationId = null }: { baseCurrency?: string | null; actorId?: string | null; organizationId?: string | null }) {
  const currency = baseCurrency ?? "USD";
  const minorUnits = currencyMinorUnits(currency) ?? 2;
  const [moduleState, setModuleState] = useState<ModuleState>({ status: "loading" });
  const [dataState, setDataState] = useState<DataState>({ status: "loading" });
  const [notice, setNotice] = useState<Notice | null>(null);
  const [busy, setBusy] = useState(false);
  const [segmentForm, setSegmentForm] = useState({ name: "", minSpend: "0.00" });
  const [campaignForm, setCampaignForm] = useState(EmptyCampaignForm);
  const campaignScopeIdentity = actorId?.trim() && organizationId?.trim()
    ? JSON.stringify({ actorId: actorId.trim(), organizationId: organizationId.trim() })
    : null;
  const previousCampaignScopeIdentityRef = useRef(campaignScopeIdentity);
  const campaignScopeGenerationRef = useRef(0);
  if (previousCampaignScopeIdentityRef.current !== campaignScopeIdentity) {
    previousCampaignScopeIdentityRef.current = campaignScopeIdentity;
    campaignScopeGenerationRef.current += 1;
  }
  const campaignScopeIdentityRef = useRef(campaignScopeIdentity);
  campaignScopeIdentityRef.current = campaignScopeIdentity;
  const [loadedScopeIdentity, setLoadedScopeIdentity] = useState(campaignScopeIdentity);
  const [campaignDraftStorageKey, setCampaignDraftStorageKey] = useState<string | null>(null);
  const [campaignDraftKeyScopeIdentity, setCampaignDraftKeyScopeIdentity] = useState<string | null>(null);
  const [campaignDraftStatus, setCampaignDraftStatus] = useState<"loading" | "ready" | "failed">("loading");
  const [campaignDraftLocked, setCampaignDraftLocked] = useState(false);
  const campaignDraftReady = Boolean(campaignScopeIdentity && campaignDraftStorageKey && campaignDraftKeyScopeIdentity === campaignScopeIdentity && campaignDraftStatus === "ready");
  const [sendResults, setSendResults] = useState<Record<string, SendResult>>({});
  const [analytics, setAnalytics] = useState<Record<string, CampaignAnalytics>>({});

  useEffect(() => {
    let active = true;
    setCampaignDraftStorageKey(null);
    setCampaignDraftKeyScopeIdentity(null);
    setCampaignDraftStatus("loading");
    setCampaignForm(EmptyCampaignForm);
    setCampaignDraftLocked(false);
    if (!campaignScopeIdentity) {
      setCampaignDraftStatus("failed");
      return () => { active = false; };
    }
    void crypto.subtle.digest("SHA-256", new TextEncoder().encode(campaignScopeIdentity)).then((digest) => {
      if (!active) return;
      const hex = Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
      setCampaignDraftStorageKey(`chaste.marketing.campaign-draft.v1:${hex}`);
      setCampaignDraftKeyScopeIdentity(campaignScopeIdentity);
    }).catch(() => {
      if (active) setCampaignDraftStatus("failed");
    });
    return () => { active = false; };
  }, [campaignScopeIdentity]);

  useEffect(() => {
    if (!campaignDraftStorageKey || !campaignScopeIdentity || campaignDraftKeyScopeIdentity !== campaignScopeIdentity) return;
    try {
      const raw = window.localStorage.getItem(campaignDraftStorageKey);
      if (raw === null) {
        setCampaignForm(EmptyCampaignForm);
        setCampaignDraftLocked(false);
      } else {
        const parsed = PersistedCampaignFormSchema.safeParse(JSON.parse(raw));
        if (!parsed.success) throw new Error("saved campaign draft has an invalid shape");
        setCampaignForm(parsed.data.campaignForm);
        setCampaignDraftLocked(parsed.data.unresolved);
      }
      setCampaignDraftStatus("ready");
    } catch {
      setCampaignDraftStatus("failed");
    }
  }, [campaignDraftKeyScopeIdentity, campaignDraftStorageKey, campaignScopeIdentity]);

  useEffect(() => {
    if (!campaignDraftStorageKey || !campaignScopeIdentity || campaignDraftKeyScopeIdentity !== campaignScopeIdentity || campaignDraftStatus !== "ready") return;
    try {
      const serialized = JSON.stringify({ campaignForm, unresolved: campaignDraftLocked });
      window.localStorage.setItem(campaignDraftStorageKey, serialized);
      if (window.localStorage.getItem(campaignDraftStorageKey) !== serialized) throw new Error("campaign draft did not persist");
    } catch {
      setCampaignDraftStatus("failed");
    }
  }, [campaignDraftKeyScopeIdentity, campaignDraftStorageKey, campaignDraftStatus, campaignDraftLocked, campaignDraftReady, campaignForm, campaignScopeIdentity]);

  const load = useCallback(async (signal?: AbortSignal, isCurrent: () => boolean = () => true) => {
    if (!signal && isCurrent()) setDataState({ status: "loading" });
    if (isCurrent()) {
      setSendResults({});
      setAnalytics({});
    }
    try {
      const snapshot = await fetchMarketingSnapshot(signal, { actorId, organizationId });
      if (!signal?.aborted && isCurrent()) setDataState({ status: "ready", snapshot });
    } catch (error) {
      if (!signal?.aborted && isCurrent()) setDataState({ status: "failed", message: messageFor(error) });
    }
  }, [actorId, organizationId]);

  const loadModules = useCallback(async (
    signal?: AbortSignal,
    scopeIdentity: string | null = campaignScopeIdentity,
    scopeGeneration: number = campaignScopeGenerationRef.current,
  ) => {
    const isCurrentScope = () => campaignScopeIdentityRef.current === scopeIdentity
      && campaignScopeGenerationRef.current === scopeGeneration;
    if (!signal && isCurrentScope()) setModuleState({ status: "loading" });
    try {
      const enabled = await fetchMarketingEnabled(signal, { actorId, organizationId });
      if (signal?.aborted || !isCurrentScope()) return;
      setModuleState({ status: "ready", enabled });
      if (enabled) await load(signal, isCurrentScope);
      else setDataState({ status: "ready", snapshot: emptySnapshot });
      if (!signal?.aborted && isCurrentScope()) setLoadedScopeIdentity(scopeIdentity);
    } catch (error) {
      if (signal?.aborted || !isCurrentScope()) return;
      setModuleState({ status: "failed", message: messageFor(error) });
      setLoadedScopeIdentity(scopeIdentity);
    }
  }, [actorId, campaignScopeIdentity, load, organizationId]);

  useEffect(() => {
    const scopeIdentity = campaignScopeIdentity;
    const scopeGeneration = campaignScopeGenerationRef.current;
    const controller = new AbortController();
    setLoadedScopeIdentity(null);
    setModuleState({ status: "loading" });
    setDataState({ status: "loading" });
    setNotice(null);
    setBusy(false);
    setSegmentForm({ name: "", minSpend: "0.00" });
    setCampaignForm(EmptyCampaignForm);
    setCampaignDraftLocked(false);
    setSendResults({});
    setAnalytics({});
    void loadModules(controller.signal, scopeIdentity, scopeGeneration);
    return () => controller.abort();
  }, [campaignScopeIdentity, loadModules]);

  async function run<Output>(label: string, send: () => Promise<{ kind: "pending"; reason: string } | { kind: "completed"; data: Output }>, lifecycle?: { onPending?: () => void; onError?: (error: unknown) => void; isCurrent?: () => boolean }): Promise<Output | null> {
    if (busy) return null;
    setBusy(true);
    setNotice(null);
    try {
      const outcome = await send();
      if (lifecycle?.isCurrent && !lifecycle.isCurrent()) return null;
      if (outcome.kind === "pending") {
        lifecycle?.onPending?.();
        setNotice({ tone: "pending", message: outcome.reason || `${label} needs human approval. It is in the Approvals inbox.` });
        return null;
      }
      await load(undefined, lifecycle?.isCurrent);
      if (lifecycle?.isCurrent && !lifecycle.isCurrent()) return null;
      return outcome.data;
    } catch (error) {
      if (lifecycle?.isCurrent && !lifecycle.isCurrent()) return null;
      lifecycle?.onError?.(error);
      setNotice({ tone: "error", message: messageFor(error) });
      return null;
    } finally {
      if (!lifecycle?.isCurrent || lifecycle.isCurrent()) setBusy(false);
    }
  }

  async function createSegment(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const name = segmentForm.name.trim();
    if (!name) return;
    const minSpendMinor = parseMinor(segmentForm.minSpend, minorUnits);
    if (minSpendMinor === null) {
      setNotice({ tone: "error", message: "Enter the minimum lifetime spend as a whole, non-negative amount." });
      return;
    }
    const operationScopeIdentity = campaignScopeIdentity;
    const operationScopeGeneration = campaignScopeGenerationRef.current;
    const isCurrentScope = () => campaignScopeIdentityRef.current === operationScopeIdentity
      && campaignScopeGenerationRef.current === operationScopeGeneration;
    const done = await run("Create segment", () => submitMarketingAction(
      { action: "createSegment", name, minSpendMinor },
      crypto.randomUUID(),
      { actorId, organizationId },
    ), { isCurrent: isCurrentScope });
    if (done && isCurrentScope()) {
      setNotice({ tone: "success", message: "Segment saved. Campaigns against it target the same people every time." });
      setSegmentForm({ name: "", minSpend: "0.00" });
    }
  }

  async function createCampaign(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const name = campaignForm.name.trim();
    const subject = campaignForm.subject.trim();
    const body = campaignForm.body;
    if (!campaignForm.segmentId || !name || !subject || !body.trim()) return;
    const operationScopeIdentity = campaignScopeIdentity;
    const operationScopeGeneration = campaignScopeGenerationRef.current;
    const isCurrentScope = () => campaignScopeIdentityRef.current === operationScopeIdentity
      && campaignScopeGenerationRef.current === operationScopeGeneration;
    if (!campaignDraftReady || !campaignDraftStorageKey) {
      setNotice({ tone: "error", message: "Wait for the scoped campaign draft to finish loading before submitting." });
      return;
    }
    try {
      const serialized = JSON.stringify({ campaignForm, unresolved: true });
      window.localStorage.setItem(campaignDraftStorageKey, serialized);
      if (window.localStorage.getItem(campaignDraftStorageKey) !== serialized) throw new Error("campaign draft did not persist");
      setCampaignDraftLocked(true);
    } catch {
      setCampaignDraftStatus("failed");
      setNotice({ tone: "error", message: "Browser storage could not save this campaign draft, so it was not submitted." });
      return;
    }
    const done = await run("Create campaign", () => submitMarketingAction({
      action: "createCampaign",
      segmentId: campaignForm.segmentId,
      name,
      subject,
      body,
    }, crypto.randomUUID(), { actorId, organizationId }), {
      onPending: () => {
        setCampaignDraftLocked(true);
      },
      onError: (error) => {
        const unresolved = error instanceof MarketingApiError && error.requestMayHaveReachedServer;
        setCampaignDraftLocked(unresolved);
        if (!unresolved && campaignDraftStorageKey) {
          try {
            const serialized = JSON.stringify({ campaignForm, unresolved: false });
            window.localStorage.setItem(campaignDraftStorageKey, serialized);
            if (window.localStorage.getItem(campaignDraftStorageKey) !== serialized) throw new Error("campaign draft did not persist");
          } catch {
            setCampaignDraftStatus("failed");
          }
        }
      },
      isCurrent: isCurrentScope,
    });
    if (done && isCurrentScope()) {
      setNotice({ tone: "success", message: "Campaign drafted. Nothing goes out until you press Send." });
      setCampaignForm(EmptyCampaignForm);
      setCampaignDraftLocked(false);
      if (campaignDraftStorageKey) {
        try {
          const serialized = JSON.stringify({ campaignForm: EmptyCampaignForm, unresolved: false });
          window.localStorage.setItem(campaignDraftStorageKey, serialized);
          if (window.localStorage.getItem(campaignDraftStorageKey) !== serialized) throw new Error("campaign draft did not persist");
        } catch {
          setCampaignDraftStatus("failed");
          setNotice({ tone: "error", message: "Campaign was created, but browser storage could not clear its saved draft. Reload after enabling browser storage." });
        }
      }
    }
  }

  async function sendCampaign(campaignId: string) {
    const operationScopeIdentity = campaignScopeIdentity;
    const operationScopeGeneration = campaignScopeGenerationRef.current;
    const isCurrentScope = () => campaignScopeIdentityRef.current === operationScopeIdentity
      && campaignScopeGenerationRef.current === operationScopeGeneration;
    const result = await run("Send campaign", () => submitMarketingAction({ action: "sendCampaign", campaignId }, crypto.randomUUID(), { actorId, organizationId }), { isCurrent: isCurrentScope });
    if (!result || !isCurrentScope()) return;
    setSendResults((current) => ({ ...current, [campaignId]: result }));
    setNotice({ tone: "success", message: sendSummary(result) });
  }

  async function loadAnalytics(campaignId: string) {
    const operationScopeIdentity = campaignScopeIdentity;
    const operationScopeGeneration = campaignScopeGenerationRef.current;
    const isCurrentScope = () => campaignScopeIdentityRef.current === operationScopeIdentity
      && campaignScopeGenerationRef.current === operationScopeGeneration;
    const stats = await run("Campaign analytics", () => submitMarketingAction(
      { action: "campaignAnalytics", campaignId },
      crypto.randomUUID(),
      { actorId, organizationId },
    ), { isCurrent: isCurrentScope });
    if (stats && isCurrentScope()) setAnalytics((current) => ({ ...current, [campaignId]: stats }));
  }

  if (loadedScopeIdentity !== campaignScopeIdentity || moduleState.status === "loading") {
    return <main className="mk-page"><p className="mk-wait" role="status">Checking whether marketing is available…</p></main>;
  }
  if (moduleState.status === "failed") {
    return (
      <main className="mk-page">
        <header className="mk-header"><p className="mk-eyebrow">Workspace settings unavailable</p><h1>Could not check marketing availability</h1></header>
        <section className="mk-error" role="alert"><h2>Marketing is unavailable</h2><p>{moduleState.message}</p><button type="button" onClick={() => void loadModules()}>Try again</button></section>
      </main>
    );
  }
  if (!moduleState.enabled) {
    return (
      <main className="mk-page">
        <header className="mk-header"><p className="mk-eyebrow">Workspace</p><h1>Marketing</h1></header>
        <section className="mk-disabled">
          <h2>Marketing is disabled</h2>
          <p>This module is switched off for your organization. An org admin can re-enable it under Team &amp; roles → Modules.</p>
        </section>
      </main>
    );
  }

  const snapshot = dataState.status === "ready" ? dataState.snapshot : emptySnapshot;
  const segments = snapshot.segments;
  const campaigns = snapshot.campaigns;
  const confirmedByCampaign = new Map(snapshot.sendCounts.map((row) => [row.campaignId, row.count]));
  const segmentName = (id: string) => segments.find((segment) => segment.id === id)?.name ?? "unknown segment";

  return (
    <main className="mk-page">
      <header className="mk-header">
        <p className="mk-eyebrow">Workspace</p>
        <h1>Marketing</h1>
        <p>Saved deterministic segments, campaigns, and the delivery log that is the only honest analytics here.</p>
      </header>

      {notice && (
        <div className={`mk-notice mk-notice-${notice.tone}`} role={notice.tone === "error" ? "alert" : "status"}>
          <span>{notice.message}</span>
          <button type="button" aria-label="Dismiss notification" onClick={() => setNotice(null)}>Dismiss</button>
        </div>
      )}

      <div className="mk-grid">
        <section className="mk-panel" aria-labelledby="mk-segments-heading">
          <h2 id="mk-segments-heading">Segments</h2>
          <form className="mk-form" onSubmit={(event) => void createSegment(event)}>
            <div className="mk-form-row">
              <label htmlFor="mk-segment-name">Segment name<input id="mk-segment-name" maxLength={120} placeholder="Big spenders" value={segmentForm.name} onChange={(event) => setSegmentForm({ ...segmentForm, name: event.currentTarget.value })} /></label>
              <label htmlFor="mk-segment-min-spend">Min lifetime spend<input id="mk-segment-min-spend" inputMode="decimal" placeholder="0.00" value={segmentForm.minSpend} onChange={(event) => setSegmentForm({ ...segmentForm, minSpend: event.currentTarget.value })} /></label>
            </div>
            <div><button type="submit" disabled={busy || !segmentForm.name.trim()}>{busy ? "Working…" : "Create segment"}</button></div>
          </form>
          {segments.length === 0 ? (
            <p className="mk-empty"><span aria-hidden="true">⌥</span>No segments yet. A segment is a deterministic filter: everyone whose lifetime spend clears the threshold.</p>
          ) : (
            <ul className="mk-list">
              {segments.map((segment) => (
                <li className="mk-row" key={segment.id}>
                  <span>{segment.name}</span>
                  <span className="mk-row-meta">spend ≥ {formatMoney(segment.minSpendMinor, currency)} · {timeAgo(segment.createdAt)}</span>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section className="mk-panel" aria-labelledby="mk-campaigns-heading">
          <h2 id="mk-campaigns-heading">Campaigns</h2>
          {campaignDraftStatus === "loading" && <p role="status" className="mk-form-hint">Loading the scoped campaign draft before enabling campaign actions.</p>}
          {campaignDraftStatus === "failed" && (
            <p role="alert" className="mk-error">
              {campaignScopeIdentity
                ? "Browser storage could not retain this scoped campaign draft. Enable browser storage and reload before submitting campaign actions."
                : "Wait for the active user and organization to load before using campaign actions."}
            </p>
          )}
          {campaignDraftReady && campaignDraftLocked && <p role="status" className="mk-form-hint">This create attempt is pending or uncertain. Its exact draft is locked; submit again to retry with the same intent.</p>}
          <form className="mk-form" onSubmit={(event) => void createCampaign(event)}>
            <div className="mk-form-row">
              <label htmlFor="mk-campaign-segment">Segment
                <select id="mk-campaign-segment" disabled={busy || !campaignDraftReady || campaignDraftLocked} value={campaignForm.segmentId} onChange={(event) => setCampaignForm({ ...campaignForm, segmentId: event.currentTarget.value })}>
                  <option value="">Pick a segment…</option>
                  {segments.map((segment) => <option key={segment.id} value={segment.id}>{segment.name}</option>)}
                </select>
              </label>
              <label htmlFor="mk-campaign-name">Campaign name<input id="mk-campaign-name" disabled={busy || !campaignDraftReady || campaignDraftLocked} maxLength={120} placeholder="Spring renewal" value={campaignForm.name} onChange={(event) => setCampaignForm({ ...campaignForm, name: event.currentTarget.value })} /></label>
            </div>
            <label htmlFor="mk-campaign-subject">Subject<input id="mk-campaign-subject" disabled={busy || !campaignDraftReady || campaignDraftLocked} maxLength={200} placeholder="Subject" value={campaignForm.subject} onChange={(event) => setCampaignForm({ ...campaignForm, subject: event.currentTarget.value })} /></label>
            <label htmlFor="mk-campaign-body">Body<textarea id="mk-campaign-body" disabled={busy || !campaignDraftReady || campaignDraftLocked} maxLength={10000} rows={3} placeholder="What every recipient will read" value={campaignForm.body} onChange={(event) => setCampaignForm({ ...campaignForm, body: event.currentTarget.value })} /></label>
            <p className="mk-form-hint">Drafting sends nothing. Delivery is a separate, logged step.</p>
            <div><button type="submit" disabled={busy || !campaignDraftReady || !campaignForm.segmentId || !campaignForm.name.trim() || !campaignForm.subject.trim() || !campaignForm.body.trim()}>{busy ? "Working…" : campaignDraftLocked ? "Retry campaign attempt" : "Create campaign"}</button></div>
          </form>
          {campaigns.length === 0 ? (
            <p className="mk-empty"><span aria-hidden="true">✉</span>No campaigns yet. Draft one against a saved segment; sending writes one append-only log row per recipient.</p>
          ) : (
            <ul className="mk-list">
              {campaigns.map((campaign) => {
                const sent = sendResults[campaign.id];
                const stats = analytics[campaign.id];
                return (
                  <li className="mk-campaign" key={campaign.id}>
                    <div className="mk-campaign-head">
                      <strong>{campaign.name}</strong>
                      <span className={`mk-badge ${campaign.queuedAt ? "mk-badge-queued" : "mk-badge-draft"}`}>{campaign.queuedAt ? "queued" : "draft"}</span>
                      <span className="mk-campaign-meta">to {segmentName(campaign.segmentId)} · {confirmedByCampaign.get(campaign.id) ?? 0} provider-confirmed</span>
                    </div>
                    <p className="mk-campaign-preview" title={`${campaign.subject}: ${campaign.body}`}>{campaign.subject} - {campaign.body}</p>
                    <div className="mk-campaign-actions">
                      <button type="button" disabled={busy || !campaignDraftReady || campaign.queuedAt !== null} onClick={() => void sendCampaign(campaign.id)}>Send</button>
                      <button type="button" disabled={busy} onClick={() => void loadAnalytics(campaign.id)}>Analytics</button>
                    </div>
                    {sent && (
                      <p className="mk-result">
                        {sendSummary(sent)}{" "}
                        {sent.recipients === 0
                          ? "Nothing was handed to the provider, so nothing counts as delivered."
                          : "Those rows are queued, not delivered: only the send log below can say a provider acknowledged them."}
                      </p>
                    )}
                    {stats && (
                      <p className="mk-result">
                        {stats.campaignName}: {stats.sentCount} provider-confirmed {stats.sentCount === 1 ? "delivery" : "deliveries"}
                        {stats.queuedAt ? ` · queued ${new Date(stats.queuedAt).toLocaleString()}` : " · not queued yet"}. Nothing else is counted.
                      </p>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      </div>

      <section className="mk-panel mk-log" aria-labelledby="mk-send-log-heading">
        <h2 id="mk-send-log-heading">Send log</h2>
        <p className="mk-honest">
          <strong>Honest analytics.</strong>
          <span>The durable delivery log below is the only tracking. No pixels, no open tracking, no click capture: a row reads as delivered only when the provider acknowledged the outbox operation. Anything still queued stays queued, and a failed delivery stays visible as failed.</span>
        </p>
        {snapshot.recentSends.length === 0 ? (
          <p className="mk-empty"><span aria-hidden="true">≋</span>Nothing sent yet. When a campaign is queued, every recipient operation is recorded here, permanently and auditably.</p>
        ) : (
          <ul className="mk-list">
            {snapshot.recentSends.map((entry) => {
              const deliveredAt = entry.status === "sent" ? entry.sentAt : null;
              const failed = entry.status === "failed";
              const label = deliveredAt ? "delivered" : failed ? "delivery failed" : "queued, not confirmed";
              return (
                <li className="mk-row" key={entry.id}>
                  <span>{entry.customerName}{entry.customerEmail ? ` · ${entry.customerEmail}` : ""}</span>
                  <span className="mk-row-meta">
                    {campaigns.find((campaign) => campaign.id === entry.campaignId)?.name ?? "campaign"} ·{" "}
                    <span className={`mk-send-status ${deliveredAt ? "mk-send-delivered" : failed ? "mk-send-failed" : "mk-send-queued"}`}>{label}</span>
                    {deliveredAt ? ` · ${timeAgo(deliveredAt)}` : ` · queued ${timeAgo(entry.queuedAt)}`}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </main>
  );
}
