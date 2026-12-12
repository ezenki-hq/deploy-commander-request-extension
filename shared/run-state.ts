export interface RunStateSummary {
  id?: string;
  status?: number;
  sub_queue?: string;
}

export function isMainQueueRun(run: RunStateSummary | null | undefined): boolean {
  return !run?.sub_queue;
}

export function canApplyRunUpdate(
  run: RunStateSummary | null | undefined,
  acceptedRunId: string,
  settledRunId = "",
): boolean {
  if (settledRunId && run?.id === settledRunId) return false;
  return !acceptedRunId || run?.id === acceptedRunId;
}
