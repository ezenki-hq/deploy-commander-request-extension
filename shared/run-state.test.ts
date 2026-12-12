import { describe, expect, it } from "vitest";
import { STATUS_DONE, STATUS_RUNNING } from "@ezenki/deploy-commander-installer-interface";
import { canApplyRunUpdate, isMainQueueRun } from "./run-state";

describe("run state reconciliation", () => {
  it("does not replace an accepted run with stale history or a different run response", () => {
    expect(canApplyRunUpdate({ id: "old-run" }, "accepted-run")).toBe(false);
    expect(canApplyRunUpdate({ id: "accepted-run" }, "accepted-run")).toBe(true);
  });

  it("accepts history only when no run has been accepted yet", () => {
    expect(canApplyRunUpdate({ id: "latest-run" }, "")).toBe(true);
    expect(canApplyRunUpdate(undefined, "")).toBe(true);
  });

  it("recognizes default queue runs and ignores named queues", () => {
    expect(isMainQueueRun({ sub_queue: undefined })).toBe(true);
    expect(isMainQueueRun({ sub_queue: "" })).toBe(true);
    expect(isMainQueueRun({ sub_queue: "main" })).toBe(false);
  });

  it("keeps accepted work active until a matching terminal result arrives", () => {
    expect(canApplyRunUpdate({ id: "accepted-run", status: STATUS_RUNNING }, "accepted-run")).toBe(true);
    expect(canApplyRunUpdate({ id: "other-run", status: STATUS_DONE }, "accepted-run")).toBe(false);
    expect(canApplyRunUpdate({ id: "accepted-run", status: STATUS_RUNNING }, "accepted-run", "accepted-run")).toBe(false);
  });
});
