import type { Me } from "@/lib/api/client";

export type NavItem = {
  href: string;
  label: string;
  /** Other screens that belong to it. */
  also?: string[];
};

/** Screens the person can open in the active workspace. The API checks every call again. */
export function navigation(me: Me): NavItem[] {
  const can = (permission: string) => me.permissions.includes(permission);
  const { kind, society_id } = me.context;
  const items: (NavItem | false)[] = [
    kind === "platform" &&
      can("platform.tenant.view") && { href: "/accounts", label: "Customer accounts" },
    kind === "tenant" && can("tenant.society.view") && { href: "/societies", label: "Societies" },
    kind === "tenant" && can("tenant.society.view") && { href: "/companies", label: "Companies" },
    kind === "tenant" &&
      can("tenant.management.manage") && {
        href: "/managed-societies",
        label: "Societies of others",
      },
    ...(kind === "society" ? societyScreens(me, can) : []),
    kind === "society" &&
      can("society.settings.view") && {
        href: `/societies/${society_id}`,
        label: "Society details",
      },
    can("iam.membership.view") && { href: "/people", label: "People" },
    can("iam.role.view") && { href: "/roles", label: "Roles" },
    can(kind === "platform" ? "platform.audit.view" : "audit.event.view") && {
      href: "/audit",
      label: "Audit trail",
    },
  ];
  return items.filter((item) => item !== false);
}

function societyScreens(me: Me, can: (permission: string) => boolean): (NavItem | false)[] {
  if (onlyGuard(me)) {
    // Their role belongs to a gate. Lists of the whole society are closed to them.
    return [
      { href: "/gate", label: "Gate" },
      { href: "/messages", label: "Messages" },
      { href: "/incidents", label: "Incidents" },
      can("club.membership.check") && { href: "/club-cards", label: "Club cards" },
    ];
  }
  return [
    { href: "/", label: "Home" },
    { href: "/messages", label: "Messages" },
    can("visitor.entry.record") && { href: "/gate", label: "Gate" },
    can("visitor.pass.view") && { href: "/visitors", label: "Visitors" },
    can("resident.helper.view") && { href: "/helpers", label: "Household help" },
    can("security.parcel.view") && { href: "/parcels", label: "Parcels" },
    maintenance(me),
    can("finance.invoice.view") &&
      me.roles.includes("resident") && {
        href: "/my-bills",
        label: "Your bills",
        also: seesDues(can) ? [] : ["/bills", "/payments"],
      },
    finance(me),
    can("security.incident.view") && { href: "/incidents", label: "Incidents" },
    can("security.override.review") && { href: "/gate-log", label: "Gate log" },
    can("security.blocklist.manage") && { href: "/blocklist", label: "Not let in" },
    can("security.shift.view") && { href: "/gates", label: "Gates" },
    can("club.club.view") && {
      href: "/clubs",
      label: "Clubs",
      also: ["/club-memberships", "/bookings", "/club-events", "/club-bills", "/orders"],
    },
    decides(can) && { href: "/approvals", label: "Approvals" },
    can("society.notice.view") && { href: "/notices", label: "Notices" },
    can("property.unit.view") && {
      href: "/units",
      label: onlyResident(me) ? "Your units" : "Units",
    },
    can("resident.profile.view") && { href: "/residents", label: "Residents" },
    can("property.move_request.view") && { href: "/requests", label: "Household requests" },
    can("resident.vehicle.view") && { href: "/vehicles", label: "Vehicles" },
    can("resident.directory.view") && { href: "/neighbours", label: "Neighbours" },
    can("society.committee.view") && { href: "/committees", label: "Committees" },
    can("society.committee.view") && { href: "/meetings", label: "Meetings" },
    can("society.committee.view") && { href: "/resolutions", label: "Resolutions" },
  ];
}

/** One entry in the menu. The screens behind it are beside each other at the top of each of them. */
function maintenance(me: Me): NavItem | false {
  const [first, ...others] = maintenanceScreens(me).map((screen) => screen.href);
  return !!first && { href: first, label: "Maintenance", also: others };
}

export function maintenanceScreens(me: Me): NavItem[] {
  const can = (permission: string) => me.permissions.includes(permission);
  const screens: (NavItem | false)[] = [
    maintains(can) && { href: "/work", label: "Work" },
    can("maintenance.ticket.view") && { href: "/maintenance", label: "Requests" },
    can("maintenance.asset.view") && { href: "/equipment", label: "Equipment" },
    can("maintenance.plan.manage") && { href: "/plans", label: "Regular work" },
    can("maintenance.contract.manage") && { href: "/contracts", label: "Contracts" },
    can("maintenance.part.view") && { href: "/parts", label: "Spare parts" },
    can("society.department.view") && { href: "/teams", label: "Teams" },
    can("maintenance.settings.manage") && { href: "/maintenance-settings", label: "Settings" },
  ];
  return screens.filter((screen) => screen !== false);
}

/** Like maintenance: one entry in the menu, and its screens beside each other. */
function finance(me: Me): NavItem | false {
  const can = (permission: string) => me.permissions.includes(permission);
  // Someone may keep the books of a club only.
  const [first, ...others] = can("finance.report.view")
    ? financeScreens(can)
    : can("club.accounting.view")
      ? financeScreens(() => true, true)
      : [];
  return (
    !!first && {
      href: first.href,
      label: "Accounts",
      also: [first, ...others].flatMap(({ href, also = [] }) => [href, ...also]),
    }
  );
}

/** For those who see what every unit owes. An owner has the same permission for their own units only. */
export const seesDues = (can: (permission: string) => boolean) => can("finance.correction.view");

/** `can` is about the books on the screen. Clubs have no dues of units. */
export function financeScreens(can: (permission: string) => boolean, ofClub = false): NavItem[] {
  if (!can("finance.report.view")) return [];
  const screens: (NavItem | false)[] = [
    !ofClub && seesDues(can) && { href: "/dues", label: "Dues", also: ["/bills"] },
    !ofClub && can("finance.invoice.create") && { href: "/billing", label: "Monthly bills" },
    !ofClub && seesDues(can) && { href: "/payments", label: "Payments" },
    { href: "/expenses", label: "Expenses" },
    { href: "/bank", label: "Bank and cash", also: ["/comparisons"] },
    can("finance.journal.view") && { href: "/entries", label: "Entries" },
    seesDues(can) && { href: "/corrections", label: "Corrections" },
    { href: "/reports", label: "Reports" },
    { href: "/book-settings", label: "Settings" },
  ];
  return screens.filter((screen) => screen !== false);
}

/** For those who decide on what others ask for. */
export const decides = (can: (permission: string) => boolean) =>
  can("property.ownership.verify") ||
  can("society.resolution.approve") ||
  can("property.move_request.decide") ||
  can("finance.invoice.approve") ||
  can("finance.correction.approve") ||
  can("club.accounting.manage");

/** For those who do maintenance work or give it to others. */
export const maintains = (can: (permission: string) => boolean) =>
  can("maintenance.ticket.work") || can("maintenance.ticket.assign");

/** True for someone who is here only because of a unit, and so sees only their own. */
export const onlyResident = (me: Me) => me.roles.every((role) => role === "resident");

/** True for someone who works at gates and does nothing else here. */
export const onlyGuard = (me: Me) =>
  me.roles.length > 0 && me.roles.every((role) => role === "gate_guard");

/** Where a signed-in person must go before anything else, or null when they can carry on. */
export function requiredStep(me: Me | null): "/login" | "/verify" | "/workspaces" | null {
  if (!me) return "/login";
  if (me.mfa.enrolled && !me.mfa.verified) return "/verify";
  if (me.context.kind === "none") return "/workspaces";
  return null;
}
