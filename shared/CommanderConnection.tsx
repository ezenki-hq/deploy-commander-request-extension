import { CommanderConnectionBlock, type CommanderConnectionApproval } from "@ezenki/deploy-commander-connection-block-react";
import type { Wire } from "@ezenki/deploy-commander-installer-interface";
import { createCoreActions } from "@ezenki/deploy-commander-manager-sdk-core";
import { RPC } from "@ezenki/deploy-commander-installer-interface";
import { commanderExtensionURL, isCurrentSenderExtension } from "./deployment";

export { type CommanderConnectionApproval };

export { commanderExtensionURL };

export function CommanderConnection({
  wire,
  managerId,
  onApproved,
}: {
  wire: Wire;
  managerId: string;
  onApproved(approval: CommanderConnectionApproval): void;
}) {
  if (!managerId) return <p role="status">Connecting to Deploy Commander…</p>;
  return (
    <CommanderConnectionBlock
      wire={wire}
      options={{
        mode: "manager",
        getRequest: () => ({
          extension: {
            kind: "sender",
            url: commanderExtensionURL(managerId),
            metadata: { version: 1 },
          },
        }),
      }}
      onApproved={onApproved}
    />
  );
}

/**
 * Rehydrate a previously approved Commander connection after an interface reload.
 * The IDs and connection descriptor are obtained through the manager-scoped SDK.
 */
export async function loadCommanderApproval(wire: Wire, managerId: string): Promise<CommanderConnectionApproval | undefined> {
  const caller = RPC.SetupRPCCaller(wire);
  const core = createCoreActions(wire);
  const managers = await caller.getManagers({ name: "commander", kind: "commander", limit: 10, offset: 0 });
  const commanderManagers = managers.items.filter((item) => item.name === "commander" && item.kind === "commander");
  if (commanderManagers.length !== 1) return undefined;
  const commanderManagerId = commanderManagers[0].id;
  const extension = await caller.getExtension(managerId);
  if (!isCurrentSenderExtension(extension, managerId)) return undefined;
  const resources = await core.getResources({ type: "commander", external: false, manager: commanderManagerId, limit: 50, offset: 0 });
  const commanderResources = resources.items.filter((item) => item.name === "commander" && item.type === "commander" && item.manager === commanderManagerId && !item.external);
  if (commanderResources.length !== 1) return undefined;
  const resourceId = commanderResources[0].id;
  const connections = await core.getMyConnections({ resource: resourceId, limit: 50, offset: 0 });
  const ownConnections = connections.items.filter((item) => item.manager === managerId && item.resource === resourceId && !item.external);
  if (ownConnections.length !== 1) return undefined;
  const [connection, resource] = await Promise.all([
    core.getConnection(ownConnections[0].id),
    caller.getResource(resourceId),
  ]);
  const metadata = connection.config.metadata;
  const managerAPI = resource.config.metadata?.manager_api;
  const platform = connection.config.platform_connection;
  if (!metadata || typeof metadata !== "object" || !managerAPI || typeof managerAPI !== "object" || !platform || typeof platform !== "object") return undefined;
  const api = managerAPI as Record<string, unknown>;
  const platformValue = platform as { type?: unknown; data?: unknown };
  if (typeof api.host !== "string" || typeof api.port !== "number" || typeof api.tls !== "boolean" || platformValue.type !== "Platform" || !platformValue.data || typeof platformValue.data !== "object" || typeof (platformValue.data as Record<string, unknown>).network !== "string") return undefined;
  return {
    connection: connection.connection,
    manager_api: { host: api.host, port: api.port, tls: api.tls },
    platform_connection: platformValue as CommanderConnectionApproval["platform_connection"],
  };
}
