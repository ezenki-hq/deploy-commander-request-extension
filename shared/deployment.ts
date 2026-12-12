import type { RunnerMetadata } from "@ezenki/deploy-commander-manager-sdk-core";
import { STATUS_DONE } from "@ezenki/deploy-commander-installer-interface";

export const RUNNER_IMAGE = "ezenki/deploy-commander-runner:latest";
export const BACKEND_IMAGE = "ezenki/http-sender-manager:latest";

export type LifecycleAction = "setup" | "update" | "teardown";

export function commanderExtensionURL(managerId: string): string {
  return `http://http-sender-${managerId}:8080/commander/extensions/sender`;
}

export function isCurrentSenderExtension(
  extension: { manager_id?: unknown; kind?: unknown; url?: unknown } | null | undefined,
  managerId: string,
): boolean {
  return Boolean(
    extension &&
      extension.manager_id === managerId &&
      extension.kind === "sender" &&
      extension.url === commanderExtensionURL(managerId),
  );
}

export interface CommanderApproval {
  connection: { id: string };
  platform_connection: { data: { network: string } };
  manager_api: { host: string; port: number; tls: boolean };
}

export interface DeploymentOptions {
  action: LifecycleAction;
  managerId: string;
  approval?: CommanderApproval;
  backendImage?: string;
}

export function buildDeploymentMetadata(
  options: Omit<DeploymentOptions, "action">,
): RunnerMetadata {
  const { approval } = options;
  if (!approval) throw new Error("Approve the Commander connection first.");
  if (!options.managerId.trim()) throw new Error("Manager ID is required.");
  if (!approval.connection.id.trim()) throw new Error("Commander connection is invalid.");
  if (!approval.platform_connection.data.network.trim()) throw new Error("Commander network connection is invalid.");

  const { host, port, tls } = approval.manager_api;
  if (!host.trim() || !Number.isInteger(port) || port < 1 || port > 65535)
    throw new Error("Commander API address is invalid.");
  const normalizedHost = host.includes(":") && !host.startsWith("[") ? `[${host}]` : host;
  const commanderOrigin = `${tls ? "https" : "http"}://${normalizedHost}:${port}`;
  const alias = `http-sender-${options.managerId}`;

  return {
    values_version: 1,
    services: {
      sender: {
        image: options.backendImage || BACKEND_IMAGE,
        aliases: [alias],
        connections: [{ type: "Platform", data: { network: approval.platform_connection.data.network } }],
        environment: {
          MANAGER_ID: options.managerId,
          COMMANDER_API: `${commanderOrigin}/api/v1`,
          COMMANDER_PASSWORD: `[[secret:connection:${approval.connection.id}:COMMANDER_PASSWORD]]`,
          COMMANDER_EXTENSION_SIGNING_KEY: `[[secret:connection:${approval.connection.id}:COMMANDER_EXTENSION_SIGNING_KEY]]`,
        },
        health_check: {
          test: ["CMD", "/http-sender", "healthcheck"],
          interval_seconds: 5,
          timeout_seconds: 2,
          retries: 12,
          wait_timeout_seconds: 90,
        },
      },
    },
    redirect: { redirect: `http://${alias}:8080` },
  };
}

export function buildRun(options: DeploymentOptions) {
  if (options.action === "teardown") return { action: "teardown" } as const;
  return {
    action: options.action,
    metadata: buildDeploymentMetadata(options),
  } as const;
}

export function shouldDisconnectCommanderConnection(
  run: { id?: string; action?: string; status?: number } | null | undefined,
  trackedTeardownRunId: string,
): boolean {
  return Boolean(run && trackedTeardownRunId && run.id === trackedTeardownRunId && run.action === "teardown" && run.status === STATUS_DONE);
}

export function shouldOfferConnectionCleanup(
  run: { action?: string; status?: number } | null | undefined,
  hasCommanderApproval: boolean,
  cleanupRequired: boolean,
  connectionId: string,
  connectionDeleted: boolean,
): boolean {
  return Boolean(
    hasCommanderApproval &&
      !connectionDeleted &&
      run?.action === "teardown" &&
      run.status === STATUS_DONE &&
      (cleanupRequired || !connectionId),
  );
}
