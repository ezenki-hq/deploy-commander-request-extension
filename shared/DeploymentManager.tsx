import React from "react";
import { RPC, STATUS_DONE, STATUS_FAILED, STATUS_QUEUED, STATUS_RUNNING } from "@ezenki/deploy-commander-installer-interface";
import type { Wire } from "@ezenki/deploy-commander-installer-interface";
import { createCoreActions, createRunEventSource } from "@ezenki/deploy-commander-manager-sdk-core";
import type { CommanderConnectionApproval } from "@ezenki/deploy-commander-connection-block-react";
import { shouldDisconnectCommanderConnection, shouldOfferConnectionCleanup } from "./deployment";
import { deleteSenderConnection, startLifecycleRun } from "./deployment-actions";
import { DeploymentActions } from "./DeploymentActions";
import { canApplyRunUpdate, isMainQueueRun } from "./run-state";

export function DeploymentManager({ wire, managerId, approval }: {
  wire: Wire;
  managerId: string;
  approval?: CommanderConnectionApproval;
}) {
  const core = React.useMemo(() => createCoreActions(wire), [wire]);
  const rpc = React.useMemo(() => RPC.SetupCheckedRPCCaller(wire), [wire]);
  const events = React.useMemo(() => createRunEventSource(async id => (await rpc.getRun(id)).run), [rpc]);
  const [lastRun, setLastRun] = React.useState<any>();
  const [acceptedRunId, setAcceptedRunId] = React.useState("");
  const acceptedRunRef = React.useRef("");
  const settledRunRef = React.useRef("");
  const [historyLoaded, setHistoryLoaded] = React.useState(false);
  const [historyError, setHistoryError] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [message, setMessage] = React.useState("");
  const [cleanupConnectionId, setCleanupConnectionId] = React.useState("");
  const [cleanupRunId, setCleanupRunId] = React.useState("");
  const [cleanupRequired, setCleanupRequired] = React.useState(false);
  const [connectionDeleted, setConnectionDeleted] = React.useState(false);
  const [disconnecting, setDisconnecting] = React.useState(false);
  const cleanupAttempt = React.useRef("");

  const refreshRun = React.useCallback(async (id: string) => {
    const expectedId = acceptedRunRef.current;
    try {
      const { run } = await rpc.getRun(id);
      if (run.id !== id || !isMainQueueRun(run) || !canApplyRunUpdate(run, expectedId, settledRunRef.current)) return;
      if (acceptedRunRef.current && acceptedRunRef.current !== id) return;
      if (run.status === STATUS_DONE || run.status === STATUS_FAILED) settledRunRef.current = run.id;
      acceptedRunRef.current = id;
      setAcceptedRunId(id);
      setLastRun(run);
    } catch {
      // Keep the action locked until Commander can confirm the accepted run.
    }
  }, [rpc]);

  const refreshLatest = React.useCallback(async () => {
    const expectedId = acceptedRunRef.current;
    try {
      const run = await core.getLastRun({});
      setHistoryLoaded(true);
      setHistoryError(false);
      if (!isMainQueueRun(run) || !canApplyRunUpdate(run, expectedId, settledRunRef.current)) return;
      if (acceptedRunRef.current && acceptedRunRef.current !== run?.id) return;
      if (run && (run.status === STATUS_DONE || run.status === STATUS_FAILED)) settledRunRef.current = run.id;
      setLastRun(run);
      if (run && (run.status === STATUS_RUNNING || run.status === STATUS_QUEUED)) {
        acceptedRunRef.current = run.id;
        setAcceptedRunId(run.id);
      }
    } catch {
      setHistoryError(true);
    }
  }, [core]);

  React.useEffect(() => {
    void refreshLatest();
    const listener = (message: Event) => {
      const event = (message as CustomEvent).detail;
      void events.receive(event).then(async () => {
        const runId = event.eventType === "run-start" ? event.data.id : event.data.type === "event" ? event.data.payload.run_id : "";
        if (runId && (!acceptedRunRef.current || acceptedRunRef.current === runId)) await refreshRun(runId);
      }).catch(() => undefined);
    };
    window.addEventListener("dc-run-update", listener);
    return () => window.removeEventListener("dc-run-update", listener);
  }, [events, refreshLatest, refreshRun, wire]);

  React.useEffect(() => {
    if (!acceptedRunId || lastRun?.status === STATUS_DONE || lastRun?.status === STATUS_FAILED) return;
    const timer = window.setInterval(() => void refreshRun(acceptedRunId), 1000);
    return () => window.clearInterval(timer);
  }, [acceptedRunId, lastRun?.status, refreshRun]);

  const running = Boolean(acceptedRunId) && (lastRun?.status === STATUS_RUNNING || lastRun?.status === STATUS_QUEUED);
  const disconnectCommander = React.useCallback(async (connectionId: string) => {
    if (!connectionId || disconnecting) return;
    setDisconnecting(true);
    try {
      await deleteSenderConnection(wire, connectionId);
      setConnectionDeleted(true);
      setCleanupConnectionId("");
      setCleanupRunId("");
      setCleanupRequired(false);
      setMessage("Sender removed and its Commander extension connection was deleted.");
    } catch {
      setCleanupRequired(true);
      setMessage("Sender teardown completed, but its Commander extension connection could not be deleted. Retry the disconnect action.");
    } finally {
      setDisconnecting(false);
    }
  }, [disconnecting, wire]);

  React.useEffect(() => {
    if (!shouldDisconnectCommanderConnection(lastRun, cleanupRunId) || !cleanupConnectionId) return;
    const key = lastRun.id + ":" + cleanupConnectionId;
    if (cleanupAttempt.current === key) return;
    cleanupAttempt.current = key;
    void disconnectCommander(cleanupConnectionId);
  }, [disconnectCommander, lastRun, cleanupConnectionId, cleanupRunId]);

  async function deploy(action: "setup" | "update" | "teardown") {
    if (busy || running) return;
    setBusy(true);
    setMessage("");
    try {
      const run = await startLifecycleRun(wire, action, managerId, approval, import.meta.env.VITE_SENDER_IMAGE || undefined);
      acceptedRunRef.current = run.id;
      settledRunRef.current = "";
      setAcceptedRunId(run.id);
      setLastRun({ id: run.id, status: run.status, action, sub_queue: undefined });
      setCleanupConnectionId(action === "teardown" ? approval?.connection.id || "" : "");
      setCleanupRunId(action === "teardown" ? run.id : "");
      setCleanupRequired(false);
      setConnectionDeleted(false);
      setMessage("Run " + run.id + " accepted.");
      void refreshRun(run.id);
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Run request failed.");
    } finally {
      setBusy(false);
    }
  }

  const needsDisconnect = shouldOfferConnectionCleanup(lastRun, Boolean(approval), cleanupRequired, cleanupConnectionId, connectionDeleted);
  return <>
    {approval && <p className="my-4 rounded-xl bg-emerald-50 p-4 text-emerald-800">Commander connection approved.</p>}
    {needsDisconnect && <section className="my-4 rounded-xl border border-amber-300 bg-amber-50 p-4"><p className="mb-3 text-amber-900">The runner removed the sender service. Disconnect its Commander extension connection to finish teardown.</p><button type="button" disabled={disconnecting} onClick={() => void disconnectCommander(approval!.connection.id)} className="rounded-lg border border-amber-700 px-4 py-2 text-amber-900 disabled:opacity-50 focus-visible:outline focus-visible:outline-2">{disconnecting ? "Disconnecting…" : "Disconnect extension"}</button></section>}
    <DeploymentActions lastRun={lastRun} historyLoaded={historyLoaded} historyError={historyError} onRefresh={() => void refreshLatest()} approvalReady={Boolean(approval)} busy={busy || running || disconnecting} onRun={action => void deploy(action)} />
    {message && <p role="status" className="mt-4 rounded-lg bg-slate-100 p-3">{message}</p>}
  </>;
}
