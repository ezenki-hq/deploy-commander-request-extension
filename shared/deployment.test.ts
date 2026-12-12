import { describe, expect, it } from "vitest";
import { BACKEND_IMAGE, RUNNER_IMAGE, buildDeploymentMetadata, buildRun, isCurrentSenderExtension, shouldDisconnectCommanderConnection, shouldOfferConnectionCleanup } from "./deployment";
import { STATUS_DONE, STATUS_FAILED, STATUS_QUEUED } from "@ezenki/deploy-commander-installer-interface";
import { commanderExtensionURL } from "./deployment";

const approval = {
  connection: { id: "connection-uuid" },
  platform_connection: { data: { network: "manager-network" } },
  manager_api: { host: "commander", port: 6080, tls: false },
};

describe("HTTP Sender deployment payload", () => {
  it("offers connection deletion after teardown reload, failure, and stops after success", () => {
    const completedTeardown = { action: "teardown", status: STATUS_DONE };
    expect(shouldOfferConnectionCleanup(completedTeardown, true, false, "", false)).toBe(true);
    expect(shouldOfferConnectionCleanup(completedTeardown, true, true, "connection-uuid", false)).toBe(true);
    expect(shouldOfferConnectionCleanup(completedTeardown, true, false, "", true)).toBe(false);
    expect(shouldOfferConnectionCleanup({ action: "teardown", status: STATUS_FAILED }, true, true, "", false)).toBe(false);
  });
  it("rehydrates only the current manager's registered sender endpoint", () => {
    const extension = { manager_id: "manager-uuid", kind: "sender", url: "http://http-sender-manager-uuid:8080/commander/extensions/sender" };
    expect(isCurrentSenderExtension(extension, "manager-uuid")).toBe(true);
    expect(isCurrentSenderExtension({ ...extension, manager_id: "other-manager" }, "manager-uuid")).toBe(false);
    expect(isCurrentSenderExtension({ ...extension, kind: "other" }, "manager-uuid")).toBe(false);
    expect(isCurrentSenderExtension({ ...extension, url: "http://stale:8080/commander/extensions/sender" }, "manager-uuid")).toBe(false);
  });
  it("uses a stable manager-derived extension endpoint", () => {
    expect(commanderExtensionURL("manager-uuid")).toBe("http://http-sender-manager-uuid:8080/commander/extensions/sender");
  });
  it("uses the standard runner, stable alias, approved network and connection secrets", () => {
    const metadata = buildDeploymentMetadata({ managerId: "manager-uuid", approval });
    expect(RUNNER_IMAGE).toBe("ezenki/deploy-commander-runner:latest");
    expect(metadata.values_version).toBe(1);
    expect(metadata.services?.sender).toMatchObject({
      image: BACKEND_IMAGE,
      aliases: ["http-sender-manager-uuid"],
      connections: [{ type: "Platform", data: { network: "manager-network" } }],
      environment: {
        COMMANDER_API: "http://commander:6080/api/v1",
        COMMANDER_PASSWORD: "[[secret:connection:connection-uuid:COMMANDER_PASSWORD]]",
        COMMANDER_EXTENSION_SIGNING_KEY: "[[secret:connection:connection-uuid:COMMANDER_EXTENSION_SIGNING_KEY]]",
      },
      health_check: { test: ["CMD", "/http-sender", "healthcheck"] },
    });
    expect(metadata.redirect).toEqual({ redirect: "http://http-sender-manager-uuid:8080" });
    expect(JSON.stringify(metadata)).not.toContain("password-value");
  });

  it("brackets an IPv6 Commander host and supports an image override", () => {
    const metadata = buildDeploymentMetadata({
      managerId: "manager-uuid",
      approval: { ...approval, manager_api: { host: "2001:db8::1", port: 6080, tls: true } },
      backendImage: "registry.example/sender:v2",
    });
    expect(metadata.services?.sender?.image).toBe("registry.example/sender:v2");
    expect(metadata.services?.sender?.environment?.COMMANDER_API).toBe("https://[2001:db8::1]:6080/api/v1");
  });

  it("requires approved connection details before setup or update", () => {
    expect(() => buildRun({ action: "setup", managerId: "manager-uuid" })).toThrow("Approve the Commander connection first.");
    expect(() => buildDeploymentMetadata({ managerId: " ", approval })).toThrow("Manager ID is required.");
  });

  it("teardown uses only the main queue action and no metadata", () => {
    expect(buildRun({ action: "teardown", managerId: "manager-uuid" })).toEqual({ action: "teardown" });
  });

  it("disconnects the Commander extension only after the tracked teardown completes", () => {
    expect(shouldDisconnectCommanderConnection({ id: "run-1", action: "teardown", status: STATUS_QUEUED }, "run-1")).toBe(false);
    expect(shouldDisconnectCommanderConnection({ id: "run-1", action: "teardown", status: STATUS_FAILED }, "run-1")).toBe(false);
    expect(shouldDisconnectCommanderConnection({ id: "run-2", action: "teardown", status: STATUS_DONE }, "run-1")).toBe(false);
    expect(shouldDisconnectCommanderConnection({ id: "run-1", action: "update", status: STATUS_DONE }, "run-1")).toBe(false);
    expect(shouldDisconnectCommanderConnection({ id: "run-1", action: "teardown", status: STATUS_DONE }, "run-1")).toBe(true);
  });
});
