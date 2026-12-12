import type { DomainRegistration } from "./domain-filters";

export type ApprovalViewState = "loading" | "error" | "empty" | "rows";
export type ApprovalAction = { label: string; to: "approved" | "denied" | "pending" };

export function approvalViewState(loading: boolean, error: boolean, rowCount: number): ApprovalViewState {
  if (error) return "error";
  if (loading) return "loading";
  return rowCount === 0 ? "empty" : "rows";
}

export function displayManagerName(names: Record<string, string>, managerId: string): string {
  return names[managerId] || "Unknown manager";
}

export function connectionLabel(managerId: string): string {
  return managerId ? "Commander connected" : "Connecting…";
}

export function approvalActions(status: string): ApprovalAction[] {
  if (status === "pending") return [{ label: "Approve", to: "approved" }, { label: "Deny", to: "denied" }];
  if (status === "approved") return [{ label: "Revoke", to: "denied" }];
  if (status === "denied") return [{ label: "Reconsider", to: "pending" }];
  return [];
}

export function isCurrentRequest(requestNumber: number, currentRequestNumber: number): boolean {
  return requestNumber === currentRequestNumber;
}

export async function loadRegistrationPage(
  fetcher: typeof fetch,
  url: string,
  token: string,
): Promise<{ items: DomainRegistration[] }> {
  const response = await fetcher(url, { headers: { Authorization: `Bearer ${token}` } });
  if (!response.ok) throw new Error("Could not load approvals.");
  return response.json() as Promise<{ items: DomainRegistration[] }>;
}
