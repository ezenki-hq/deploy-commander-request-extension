import { describe, expect, it } from "vitest";
import type { Wire } from "@ezenki/deploy-commander-installer-interface";
import { deleteSenderConnection, startLifecycleRun } from "./deployment-actions";

const approval = {
  connection: { id: "commander-connection" },
  platform_connection: { data: { network: "manager-network" } },
  manager_api: { host: "commander", port: 6080, tls: false },
};

describe("shared deployment run dispatch", () => {
  it.each([
    ["setup", "setup"],
    ["update", "update"],
    ["teardown", "teardown"],
  ] as const)("sends %s through the SDK on the default queue", async (action, expectedAction) => {
    const calls: unknown[] = [];
    const wire = {
      sendRPC: async (call: unknown) => {
        calls.push(call);
        return { ok: true, result: { id: "run-1", status: 0 } };
      },
    } as unknown as Wire;

    await startLifecycleRun(wire, action, "sender-manager", approval);

    expect(calls).toHaveLength(1);
    expect(calls[0]).toMatchObject({
      request: "start",
      payload: {
        action: expectedAction,
        runner: "ezenki/deploy-commander-runner:latest",
        platform: "docker",
      },
    });
    expect((calls[0] as { payload: Record<string, unknown> }).payload).not.toHaveProperty("sub_queue");
    if (action === "teardown") {
      expect((calls[0] as { payload: Record<string, unknown> }).payload).not.toHaveProperty("metadata");
    } else {
      expect((calls[0] as { payload: Record<string, unknown> }).payload.metadata).toMatchObject({
        services: {
          sender: {
            image: "ezenki/deploy-commander-request-extension:latest",
            environment: { MANAGER_ID: "sender-manager" },
          },
        },
      });
    }
  });

  it("deletes the approved connection through the owner-scoped Commander wire", async () => {
    const calls: unknown[] = [];
    const wire = {
      sendRPC: async (call: unknown) => {
        calls.push(call);
        return { ok: true, result: undefined };
      },
    } as unknown as Wire;

    await deleteSenderConnection(wire, "commander-connection");

    expect(calls).toEqual([{ request: "deleteConnection", payload: { id: "commander-connection" } }]);
  });
});
