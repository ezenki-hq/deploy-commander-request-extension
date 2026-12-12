import { STATUS_DONE, STATUS_FAILED, STATUS_QUEUED, STATUS_RUNNING } from "@ezenki/deploy-commander-installer-interface";
import type { RunSummary } from "@ezenki/deploy-commander-manager-sdk-core";
import type { LifecycleAction } from "./deployment";

export function selectLifecycleActions(lastRun: RunSummary | null | undefined) {
  const active = lastRun?.status === STATUS_QUEUED || lastRun?.status === STATUS_RUNNING;
  return {
    active,
    state: lastRun?.status === STATUS_DONE ? "complete" : lastRun?.status === STATUS_FAILED ? "failed" : active ? "running" : "ready",
  } as const;
}

export function DeploymentActions({
  lastRun,
  historyLoaded,
  historyError,
  onRefresh,
  approvalReady,
  busy,
  onRun,
}: {
  lastRun: RunSummary | null | undefined;
  historyLoaded: boolean;
  historyError: boolean;
  onRefresh(): void;
  approvalReady: boolean;
  busy: boolean;
  onRun(action: LifecycleAction): void;
}) {
  const selected = selectLifecycleActions(lastRun);
  const locked = busy || !historyLoaded || selected.active;
  return (
    <section className="rounded-2xl bg-white p-5 shadow">
      <h2 className="text-xl font-semibold">Deployment</h2>
      <p className="mt-2 text-slate-600">
        {lastRun ? `Latest run: ${lastRun.action} · ${selected.state}` : "No deployment run found."}
      </p>
      {!historyLoaded && <p role={historyError ? "alert" : "status"} className="mt-3 text-amber-800">{historyError ? "Could not load run history. Retry before starting another run." : "Loading deployment state…"}</p>}
      {historyError && <button type="button" onClick={onRefresh} className="mt-3 rounded-lg border px-3 py-2 focus-visible:outline focus-visible:outline-2">Retry status</button>}
      <div className="mt-5 flex flex-wrap gap-3">
        <button type="button" disabled={!approvalReady || locked} className="rounded-lg bg-indigo-700 px-4 py-2 text-white disabled:opacity-50" onClick={() => onRun("setup")}>Install</button>
        <button type="button" disabled={!approvalReady || locked} className="rounded-lg border px-4 py-2 disabled:opacity-50" onClick={() => onRun("update")}>Update</button>
        <button type="button" disabled={locked} className="rounded-lg border border-red-300 px-4 py-2 text-red-700 disabled:opacity-50" onClick={() => onRun("teardown")}>Remove</button>
      </div>
    </section>
  );
}
