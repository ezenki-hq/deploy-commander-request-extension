export type DomainRegistration = { manager_id: string; domain: string; status: string };

export function filterRegistrations(
  registrations: readonly DomainRegistration[],
  manager: string,
  domain: string,
  status: string,
): DomainRegistration[] {
  const managerNeedle = manager.trim().toLowerCase();
  const domainNeedle = domain.trim().toLowerCase();
  return registrations.filter((row) => {
    return row.manager_id.toLowerCase().includes(managerNeedle) &&
      row.domain.toLowerCase().includes(domainNeedle) &&
      (!status || row.status === status);
  });
}
