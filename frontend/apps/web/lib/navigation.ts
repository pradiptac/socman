import type { Me } from "@/lib/api/client";
import { t } from "@/lib/language";

export type NavItem = {
  href: string;
  label: string;
  /** Its place in the menu, where `href` leads to whichever of its screens the person may open. */
  place?: string;
  /** Other screens that belong to it. */
  also?: string[];
};

/** Screens the person can open in the active workspace. The API checks every call again. */
export function navigation(me: Me): NavItem[] {
  const can = (permission: string) => me.permissions.includes(permission);
  const { kind, society_id } = me.context;
  const items: (NavItem | false)[] = [
    kind === "platform" &&
      can("platform.tenant.view") && { href: "/accounts", label: t("Customer accounts") },
    kind === "platform" &&
      can("platform.billing.view") && { href: "/invoices", label: t("Invoices") },
    kind === "platform" &&
      can("platform.billing.view") && { href: "/pricing", label: t("Plans and prices") },
    kind === "platform" &&
      can("platform.support.view") && { href: "/support", label: t("Support access") },
    kind === "platform" &&
      can("platform.support.view") && {
        href: "/passed-problems",
        label: t("Reports from societies"),
      },
    kind === "platform" &&
      can("platform.usage.view") && {
        href: "/societies-in-use",
        label: t("Societies in use"),
      },
    kind === "platform" &&
      can("platform.recovery.view") && { href: "/recovery", label: t("Account recovery") },
    kind === "platform" &&
      can("platform.installation.view") && { href: "/installations", label: t("Installations") },
    kind === "tenant" &&
      can("tenant.society.view") && { href: "/societies", label: t("Societies") },
    kind === "tenant" &&
      can("tenant.society.view") && { href: "/companies", label: t("Companies") },
    kind === "tenant" &&
      can("tenant.management.manage") && {
        href: "/managed-societies",
        label: t("Societies of others"),
      },
    kind === "tenant" &&
      can("tenant.subscription.view") && { href: "/plan", label: t("Plan and invoices") },
    kind === "tenant" &&
      can("tenant.support.view") && { href: "/support-access", label: t("Support access") },
    ...(kind === "society" ? societyScreens(me, can) : []),
    kind === "society" &&
      can("society.settings.view") && {
        href: `/societies/${society_id}`,
        label: t("Society details"),
        place: "/society",
      },
    kind === "society" &&
      bringsIn(can) && {
        href: "/bring-in",
        label: t("Bring in lists"),
      },
    kind === "society" &&
      can("society.settings.view") && { href: "/setup", label: t("First steps") },
    kind === "society" &&
      can("society.problem.manage") && { href: "/problems", label: t("Reported problems") },
    can("iam.membership.view") && { href: "/people", label: t("People") },
    can("iam.role.view") && { href: "/roles", label: t("Roles") },
    can(kind === "platform" ? "platform.audit.view" : "audit.event.view") && {
      href: "/audit",
      label: t("Audit trail"),
    },
  ];
  return items.filter((item) => item !== false);
}

function societyScreens(me: Me, can: (permission: string) => boolean): (NavItem | false)[] {
  const work = can("hr.self.view") && {
    href: "/my-work",
    label: t("My work"),
    // For supervisors, who find the screens of their people through it.
    also: looksAfterStaff(can) ? [] : ["/staff"],
  };
  const sells = can("procurement.portal.view") && { href: "/vendor", label: t("Orders and bills") };
  if (onlyWorker(me)) return [work, sells, { href: "/messages", label: t("Messages") }];
  if (onlyGuard(me)) {
    // Their role belongs to a gate. Lists of the whole society are closed to them.
    return [
      { href: "/gate", label: t("Gate") },
      can("security.patrol.walk") && { href: "/patrol", label: t("Patrol") },
      can("security.emergency.raise") && {
        href: "/safety",
        label: t("Safety"),
        also: ["/emergencies"],
      },
      work,
      { href: "/messages", label: t("Messages") },
      { href: "/incidents", label: t("Incidents") },
      can("club.membership.check") && { href: "/club-cards", label: t("Club cards") },
      can("security.helper.list") && { href: "/find-help", label: t("Household help") },
    ];
  }
  return [
    { href: "/", label: t("Home") },
    { href: "/messages", label: t("Messages") },
    can("security.emergency.view") && {
      href: "/safety",
      label: t("Safety"),
      also: ["/emergencies"],
    },
    work,
    sells,
    can("visitor.entry.record") && { href: "/gate", label: t("Gate") },
    can("visitor.pass.view") && { href: "/visitors", label: t("Visitors") },
    can("resident.helper.view") && {
      href: "/helpers",
      label: t("Household help"),
      also: ["/find-help", "/helper-pay"],
    },
    can("security.parcel.view") && { href: "/parcels", label: t("Parcels") },
    can("security.work.view") && { href: "/works", label: t("Renovation work") },
    can("security.material.view") && { href: "/material", label: t("Things that leave") },
    maintenance(me),
    can("finance.invoice.view") &&
      me.roles.includes("resident") && {
        href: "/my-bills",
        label: t("Your bills"),
        also: seesDues(can) ? [] : ["/bills", "/payments", "/payment-reports", "/deposits"],
      },
    finance(me),
    can("procurement.requisition.view") && {
      href: "/purchasing/requests",
      label: t("Purchasing"),
      also: ["/purchasing"],
    },
    looksAfterStaff(can) && {
      // Whoever only keeps the accounts sees what is paid, and not who works here.
      href: can("hr.summary.view") || can("hr.roster.manage") ? "/staff/people" : "/staff/payroll",
      label: t("Staff"),
      also: ["/staff"],
    },
    seesReports(can) && { href: "/reports", label: t("Reports") },
    can("security.incident.view") && { href: "/incidents", label: t("Incidents") },
    can("security.override.review") && { href: "/gate-log", label: t("Gate log") },
    can("security.blocklist.manage") && { href: "/blocklist", label: t("Not let in") },
    can("security.patrol.view") && {
      href: "/patrols",
      label: t("Patrols"),
      also: ["/patrol-rounds"],
    },
    can("security.shift.view") && { href: "/gates", label: t("Gates") },
    can("integrations.device.view") && { href: "/devices", label: t("Devices") },
    // A household sees its own cards with its unit.
    (can("security.card.manage") || can("integrations.gate_device.watch")) && {
      href: "/access-cards",
      label: t("Gate cards"),
    },
    can("club.club.view") && {
      href: "/clubs",
      label: t("Clubs"),
      also: ["/club-memberships", "/bookings", "/club-events", "/club-bills", "/orders"],
    },
    can("amenity.place.view") && {
      href: "/places",
      label: t("Shared places"),
      also: ["/place-bookings", "/place-settings"],
    },
    can("community.advert.view") && {
      href: "/adverts",
      label: t("Buy, sell and services"),
      also: [
        "/services",
        "/homes-on-offer",
        "/my-adverts",
        "/reported-adverts",
        "/reported-posts",
        "/advert-talks",
        "/shops",
        "/shop-orders",
      ],
    },
    can("community.pet.view") && { href: "/pets", label: t("Pets") },
    { href: "/calendar", label: t("Calendar") },
    can("society.task.view") && { href: "/tasks", label: t("Tasks") },
    decides(can) && { href: "/approvals", label: t("Approvals") },
    can("society.notice.view") && { href: "/notices", label: t("Notices") },
    can("society.poll.view") && { href: "/polls", label: t("Polls") },
    can("society.group.view") && { href: "/groups", label: t("Groups") },
    can("documents.document.view") && { href: "/documents", label: t("Documents") },
    can("society.letter.view") && { href: "/letters", label: t("Letters") },
    can("property.unit.view") && {
      href: "/units",
      label: onlyResident(me) ? t("Your units") : t("Units"),
    },
    can("property.agreement.manage") && {
      href: "/rental-agreements",
      label: t("Rental agreements"),
    },
    can("resident.profile.view") && { href: "/residents", label: t("Residents") },
    can("property.move_request.view") && { href: "/requests", label: t("Household requests") },
    can("resident.vehicle.view") && { href: "/vehicles", label: t("Vehicles") },
    // Residents find their own place beside their vehicles.
    can("property.parking.view") && !onlyResident(me) && { href: "/parking", label: t("Parking") },
    can("resident.directory.view") && { href: "/neighbours", label: t("Neighbours") },
    can("society.committee.view") && { href: "/committees", label: t("Committees") },
    can("society.committee.view") && { href: "/meetings", label: t("Meetings") },
    can("society.committee.view") && { href: "/resolutions", label: t("Resolutions") },
    // Whoever has another role gets to their own by the message about it.
    can("society.handover.view") && { href: "/handovers", label: t("Handing over") },
  ];
}

/** One entry in the menu. The screens behind it are beside each other at the top of each of them. */
function maintenance(me: Me): NavItem | false {
  const [first, ...others] = maintenanceScreens(me).map((screen) => screen.href);
  return !!first && { href: first, label: t("Maintenance"), place: "/maintenance", also: others };
}

export function maintenanceScreens(me: Me): NavItem[] {
  const can = (permission: string) => me.permissions.includes(permission);
  const screens: (NavItem | false)[] = [
    maintains(can) && { href: "/work", label: t("Work") },
    can("maintenance.ticket.view") && { href: "/maintenance", label: t("Requests") },
    can("maintenance.asset.view") && { href: "/equipment", label: t("Equipment") },
    can("maintenance.plan.manage") && { href: "/plans", label: t("Regular work") },
    can("maintenance.contract.manage") && { href: "/contracts", label: t("Contracts") },
    // The stock of a club is with the club.
    can("maintenance.part.view") && !onlyInClubs(me) && { href: "/parts", label: t("Spare parts") },
    can("society.department.view") && { href: "/teams", label: t("Teams") },
    can("maintenance.settings.manage") && { href: "/maintenance-settings", label: t("Settings") },
  ];
  return screens.filter((screen) => screen !== false);
}

export function marketScreens(me: Me): NavItem[] {
  const can = (permission: string) => me.permissions.includes(permission);
  const screens: (NavItem | false)[] = [
    { href: "/adverts", label: t("Buy and sell") },
    { href: "/services", label: t("Local services") },
    { href: "/homes-on-offer", label: t("Homes") },
    { href: "/shops", label: t("Small shops") },
    can("community.advert.create") && { href: "/shop-orders", label: t("Orders") },
    can("community.advert.create") && { href: "/my-adverts", label: t("Your adverts") },
    can("community.advert.moderate") && { href: "/reported-adverts", label: t("Reported adverts") },
    can("community.advert.moderate") && { href: "/reported-posts", label: t("Reported messages") },
  ];
  return screens.filter((screen) => screen !== false);
}

export function helpScreens(me: Me): NavItem[] {
  const can = (permission: string) => me.permissions.includes(permission);
  const screens: (NavItem | false)[] = [
    can("resident.helper.view") && {
      href: "/helpers",
      label: onlyResident(me) ? t("Works for you") : t("Registered"),
      also: ["/helper-pay"],
    },
    can("security.helper.search") && { href: "/find-help", label: t("Find someone") },
  ];
  return screens.filter((screen) => screen !== false);
}

export function placeScreens(me: Me): NavItem[] {
  const can = (permission: string) => me.permissions.includes(permission);
  const screens: (NavItem | false)[] = [
    { href: "/places", label: t("Book a place") },
    can("amenity.booking.view") && { href: "/place-bookings", label: t("Bookings") },
    can("amenity.place.manage") && { href: "/place-settings", label: t("Settings") },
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
      label: t("Accounts"),
      place: "/finance",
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
    !ofClub && seesDues(can) && { href: "/dues", label: t("Dues"), also: ["/bills"] },
    !ofClub &&
      can("finance.invoice.create") && {
        href: "/billing",
        label: t("Monthly bills"),
        also: ["/meters"],
      },
    !ofClub &&
      seesDues(can) && {
        href: "/payments",
        label: t("Payments"),
        also: ["/payment-reports", "/deposits"],
      },
    !ofClub &&
      seesDues(can) && {
        href: "/payers",
        label: t("Shops and others"),
        also: ["/payer-bills"],
      },
    { href: "/expenses", label: t("Expenses") },
    { href: "/budget", label: t("Budget") },
    {
      href: "/bank",
      label: t("Bank and cash"),
      also: ["/comparisons", "/bank-lines", "/fixed-deposits"],
    },
    can("finance.journal.view") && { href: "/entries", label: t("Entries") },
    seesDues(can) && { href: "/corrections", label: t("Corrections") },
    { href: "/statements", label: t("Statements") },
    { href: "/book-settings", label: t("Settings") },
  ];
  return screens.filter((screen) => screen !== false);
}

/** `can` is about the place that is shown, without the "procurement." that all of these begin with. */
export function purchasingScreens(can: (permission: string) => boolean): NavItem[] {
  const screens: (NavItem | false)[] = [
    can("requisition.view") && { href: "/purchasing/requests", label: t("Requests") },
    can("purchase_order.view") && { href: "/purchasing/orders", label: t("Orders") },
    can("vendor.view") && { href: "/purchasing/bills", label: t("Bills of vendors") },
    can("vendor.view") && { href: "/purchasing/vendors", label: t("Vendors") },
    can("contract.view") && { href: "/purchasing/contracts", label: t("Contracts") },
    can("requisition.view") && { href: "/purchasing/settings", label: t("Settings") },
  ];
  return screens.filter((screen) => screen !== false);
}

/** For those who do more than see their own work. */
const looksAfterStaff = (can: (permission: string) => boolean) =>
  can("hr.summary.view") || can("hr.roster.manage") || can("hr.payroll.view");

/** `can` is about one place, without "hr.". `leads` is true for the supervisor of somebody in it. */
export function staffScreens(can: (permission: string) => boolean, leads: boolean): NavItem[] {
  const sees = can("employee.view") || leads;
  const screens: (NavItem | false)[] = [
    (sees || can("summary.view")) && { href: "/staff/people", label: t("People") },
    sees && { href: "/staff/roster", label: t("Roster") },
    (can("attendance.record") || leads) && { href: "/staff/attendance", label: t("Attendance") },
    (can("leave.approve") || leads) && { href: "/staff/leave", label: t("Leave") },
    (can("payroll.view") || can("payroll.approve")) && { href: "/staff/payroll", label: t("Pay") },
    can("employee.manage") && { href: "/staff/settings", label: t("Settings") },
  ];
  return screens.filter((screen) => screen !== false);
}

/** For those who may bring in units, people or unpaid dues from a table. */
export const bringsIn = (can: (permission: string) => boolean) =>
  can("property.unit.manage") ||
  can("finance.meter.record") ||
  ((can("finance.invoice.create") || can("finance.payment.record")) && seesDues(can));

/** For those who decide on what others ask for. */
export const decides = (can: (permission: string) => boolean) =>
  can("property.ownership.verify") ||
  can("society.resolution.approve") ||
  can("property.move_request.decide") ||
  can("finance.invoice.approve") ||
  can("finance.correction.approve") ||
  can("procurement.vendor.approve") ||
  can("procurement.purchase_order.approve") ||
  can("procurement.purchase_order.confirm") ||
  can("procurement.bill.approve") ||
  can("hr.payroll.approve") ||
  can("club.accounting.manage");

/** For those who see a whole society or club in some way. Which reports they get, the API says. */
const seesReports = (can: (permission: string) => boolean) =>
  can("finance.report.view") ||
  can("club.accounting.view") ||
  can("club.booking.checkin") ||
  can("security.override.review") ||
  can("maintenance.settings.manage") ||
  can("hr.employee.manage");

/** What the office sees beside its own messages. */
export function messageScreens(can: (permission: string) => boolean): NavItem[] {
  const screens: (NavItem | false)[] = [
    { href: "/messages", label: t("Your messages") },
    can("communications.message.manage") && { href: "/messages/delivery", label: t("Delivery") },
    can("communications.message.manage") && { href: "/messages/wording", label: t("Wording") },
    can("communications.channel.manage") && {
      href: "/messages/channels",
      label: t("SMS and WhatsApp"),
    },
  ];
  return screens.filter((screen) => screen !== false);
}

/** For those who do maintenance work or give it to others. */
export const maintains = (can: (permission: string) => boolean) =>
  can("maintenance.ticket.work") || can("maintenance.ticket.assign");

/** True for someone who is here only because of a unit, and so sees only their own. */
export const onlyResident = (me: Me) =>
  me.roles.every((role) => role === "resident" || forThemselves.includes(role));

/** These roles show people their own work, and nothing of the society. */
const forThemselves = ["employee", "vendor"];

/** For those who can look for any home, person, bill or vehicle. A visit for support reads only, and this asks. */
export const findsRecords = (me: Me) =>
  me.context.kind === "society" &&
  !me.context.read_only &&
  me.permissions.includes("property.unit.view") &&
  !onlyResident(me) &&
  !onlyInClubs(me);

/** True for a vendor or a member of the staff without any other role. */
export const onlyWorker = (me: Me) =>
  me.roles.length > 0 && me.roles.every((role) => forThemselves.includes(role));

/** True for someone who works for clubs, and not for the society. */
const onlyInClubs = (me: Me) =>
  me.roles.length > 0 &&
  me.roles.every(
    (role) => role.startsWith("club_") || role === "resident" || forThemselves.includes(role),
  );

/** True for someone who works at gates and does nothing else here. */
export const onlyGuard = (me: Me) =>
  me.roles.includes("gate_guard") &&
  me.roles.every((role) => role === "gate_guard" || role === "employee");

/** Where a signed-in person must go before anything else, or null when they can carry on. */
export function requiredStep(me: Me | null): "/login" | "/verify" | "/workspaces" | null {
  if (!me) return "/login";
  if (me.mfa.enrolled && !me.mfa.verified) return "/verify";
  if (me.context.kind === "none") return "/workspaces";
  return null;
}
