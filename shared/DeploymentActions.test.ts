import { describe, expect, it } from "vitest";
import { STATUS_DONE, STATUS_FAILED, STATUS_QUEUED, STATUS_RUNNING } from "@ezenki/deploy-commander-installer-interface";
import { selectLifecycleActions } from "./DeploymentActions";

describe("deployment action state", () => {
  it("locks actions while an accepted run is queued or running", () => {
    expect(selectLifecycleActions({ status: STATUS_QUEUED } as any)).toMatchObject({ active: true, state: "running" });
    expect(selectLifecycleActions({ status: STATUS_RUNNING } as any)).toMatchObject({ active: true, state: "running" });
  });

  it("re-enables actions after a completed or failed run", () => {
    expect(selectLifecycleActions({ status: STATUS_DONE } as any)).toMatchObject({ active: false, state: "complete" });
    expect(selectLifecycleActions({ status: STATUS_FAILED } as any)).toMatchObject({ active: false, state: "failed" });
    expect(selectLifecycleActions(null)).toMatchObject({ active: false, state: "ready" });
  });
});
