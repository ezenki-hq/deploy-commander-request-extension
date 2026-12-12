import { describe, expect, it } from "vitest";
import { filterRegistrations, type DomainRegistration } from "./domain-filters";

const registrations: DomainRegistration[] = [
  { manager_id: "manager-a", domain: "api.example.com", status: "pending" },
  { manager_id: "manager-b", domain: "assets.example.com", status: "approved" },
  { manager_id: "manager-a", domain: "billing.example.net", status: "denied" },
];

describe("filterRegistrations", () => {
  it("filters by manager and hostname independently", () => {
    expect(filterRegistrations(registrations, "MANAGER-A", "", "").map((row) => row.domain)).toEqual([
      "api.example.com", "billing.example.net",
    ]);
    expect(filterRegistrations(registrations, "", "assets.example", "").map((row) => row.manager_id)).toEqual([
      "manager-b",
    ]);
  });

  it("combines manager, domain, and status filters", () => {
    expect(filterRegistrations(registrations, "", "", "approved").map((row) => row.domain)).toEqual([
      "assets.example.com",
    ]);
    expect(filterRegistrations(registrations, "manager-a", "billing", "denied").map((row) => row.domain)).toEqual([
      "billing.example.net",
    ]);
  });

  it("returns no results for unmatched values", () => {
    expect(filterRegistrations(registrations, "missing", "", "pending")).toEqual([]);
  });
});
