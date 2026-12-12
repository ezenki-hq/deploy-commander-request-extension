import { describe, expect, it, vi } from "vitest";
import {
  approvalActions,
  approvalViewState,
  connectionLabel,
  displayManagerName,
  isCurrentRequest,
  loadRegistrationPage,
} from "./approval-view";

describe("domain approval view helpers", () => {
  it("represents loading, error, empty, and populated states", () => {
    expect(approvalViewState(true, false, 0)).toBe("loading");
    expect(approvalViewState(false, true, 0)).toBe("error");
    expect(approvalViewState(false, false, 0)).toBe("empty");
    expect(approvalViewState(false, false, 2)).toBe("rows");
  });

  it("shows a known manager name and preserves a UUID fallback", () => {
    expect(displayManagerName({ "manager-a": "Billing" }, "manager-a")).toBe("Billing");
    expect(displayManagerName({}, "manager-unknown")).toBe("Unknown manager");
    expect(connectionLabel("")).toBe("Connecting…");
    expect(connectionLabel("sender-manager")).toBe("Commander connected");
  });

  it("offers only the action appropriate to each approval state", () => {
    expect(approvalActions("pending")).toEqual([
      { label: "Approve", to: "approved" },
      { label: "Deny", to: "denied" },
    ]);
    expect(approvalActions("approved")).toEqual([{ label: "Revoke", to: "denied" }]);
    expect(approvalActions("denied")).toEqual([{ label: "Reconsider", to: "pending" }]);
    expect(approvalActions("unknown")).toEqual([]);
  });

  it("ignores an outdated list response", () => {
    expect(isCurrentRequest(4, 4)).toBe(true);
    expect(isCurrentRequest(3, 4)).toBe(false);
  });

  it("loads an authenticated page and surfaces forbidden access without response details", async () => {
    const okFetch = vi.fn<typeof fetch>().mockResolvedValue(new Response(JSON.stringify({ items: [] }), { status: 200 }));
    await expect(loadRegistrationPage(okFetch, "/admin/domains", "manager-token")).resolves.toEqual({ items: [] });
    expect(okFetch).toHaveBeenCalledWith("/admin/domains", { headers: { Authorization: "Bearer manager-token" } });

    const forbiddenFetch = vi.fn<typeof fetch>().mockResolvedValue(new Response("private server diagnostic", { status: 403 }));
    await expect(loadRegistrationPage(forbiddenFetch, "/admin/domains", "token")).rejects.toThrow("Could not load approvals.");
  });
});
