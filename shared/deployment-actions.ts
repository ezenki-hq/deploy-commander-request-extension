import type { Wire } from "@ezenki/deploy-commander-installer-interface";
import { createCoreActions } from "@ezenki/deploy-commander-manager-sdk-core";
import { RPC } from "@ezenki/deploy-commander-installer-interface";
import { buildRun, type DeploymentOptions } from "./deployment";

export async function startLifecycleRun(
  wire: Wire,
  action: "setup" | "update" | "teardown",
  managerId: string,
  approval?: DeploymentOptions["approval"],
  backendImage?: string,
) {
  const core = createCoreActions(wire);
  return core.startRun(buildRun({ action, managerId, approval, backendImage }));
}

export async function deleteSenderConnection(wire: Wire, connectionId: string): Promise<void> {
  await RPC.SetupRPCCaller(wire).deleteConnection(connectionId);
}
