import { describe, expect, it } from "vitest";

import type { ContextKind, Me } from "@/lib/api/client";

import {
  financeScreens,
  messageScreens,
  navigation,
  onlyGuard,
  onlyResident,
  purchasingScreens,
  requiredStep,
  staffScreens,
} from "./navigation";

function person(kind: ContextKind, permissions: string[] = [], mfa: Partial<Me["mfa"]> = {}): Me {
  return {
    user: { id: "u", display_name: "Person", email: "person@example.com" },
    context: {
      kind,
      tenant_id: "t",
      tenant_name: "T",
      society_id: "s",
      society_name: "S",
      currency: "INR",
      read_only: false,
      support_until: null,
      logo_id: null,
    },
    roles: [],
    language: "en",
    own_language: null,
    permissions,
    mfa: { enrolled: false, verified: false, needed: false, ...mfa },
  };
}

describe("navigation", () => {
  const labels = (me: Me) => navigation(me).map((item) => item.label);

  it("shows only the home screen without permissions", () => {
    expect(labels(person("society"))).toEqual(["Home", "Messages", "Calendar"]);
    expect(labels(person("tenant"))).toEqual([]);
  });

  it("keeps our own invoices apart from the plan of a customer", () => {
    const billing = ["platform.tenant.view", "platform.billing.view", "platform.support.view"];
    expect(labels(person("platform", billing))).toEqual([
      "Customer accounts",
      "Invoices",
      "Plans and prices",
      "Support access",
      "Reports from societies",
    ]);
    const admin = person("tenant", ["tenant.subscription.view", "tenant.support.view"]);
    expect(labels(admin)).toEqual(["Plan and invoices", "Support access"]);
  });

  it("calls a resident's own units theirs", () => {
    const me = person("society", ["property.unit.view", "society.notice.view"]);
    expect(labels({ ...me, roles: ["resident"] })).toEqual([
      "Home",
      "Messages",
      "Calendar",
      "Notices",
      "Your units",
    ]);
    expect(labels({ ...me, roles: ["resident", "treasurer"] })).toContain("Units");
  });

  it("offers devices to who looks after them, and gate cards to who manages them", () => {
    const devices = person("society", ["integrations.device.view"]);
    expect(labels(devices)).toContain("Devices");
    expect(labels(devices)).not.toContain("Gate cards");
    // A household sees its own cards with its unit.
    expect(labels(person("society", ["security.card.view"]))).not.toContain("Gate cards");
    expect(labels(person("society", ["security.card.manage"]))).toContain("Gate cards");
  });

  it("offers a guard only what belongs to the gate", () => {
    const me = person("society", [
      "visitor.entry.record",
      "visitor.pass.view",
      "security.parcel.view",
      "security.incident.view",
    ]);
    expect(labels({ ...me, roles: ["gate_guard"] })).toEqual(["Gate", "Messages", "Incidents"]);
    expect(labels({ ...me, roles: ["security_supervisor"] })).toEqual([
      "Home",
      "Messages",
      "Gate",
      "Visitors",
      "Parcels",
      "Incidents",
      "Calendar",
    ]);
  });

  it("puts the screens of maintenance behind one entry", () => {
    const resident = person("society", ["maintenance.ticket.view", "maintenance.ticket.create"]);
    expect(navigation({ ...resident, roles: ["resident"] })).toContainEqual({
      href: "/maintenance",
      label: "Maintenance",
      place: "/maintenance",
      also: [],
    });
    const technician = person("society", [
      "maintenance.ticket.view",
      "maintenance.ticket.work",
      "maintenance.asset.view",
      "maintenance.part.view",
    ]);
    expect(navigation(technician)).toContainEqual({
      href: "/work",
      label: "Maintenance",
      place: "/maintenance",
      also: ["/maintenance", "/equipment", "/parts"],
    });
  });

  it("shows owners their bills, and the office the accounts", () => {
    const owner = person("society", ["finance.invoice.view"]);
    expect(labels({ ...owner, roles: ["resident"] })).toEqual([
      "Home",
      "Messages",
      "Your bills",
      "Calendar",
    ]);

    const president = person("society", [
      "finance.invoice.view",
      "finance.report.view",
      "finance.correction.view",
    ]);
    const both = navigation({ ...president, roles: ["resident", "president"] });
    expect(both.map((item) => item.label)).toContain("Your bills");
    expect(both).toContainEqual({
      href: "/dues",
      label: "Accounts",
      place: "/finance",
      also: expect.arrayContaining(["/bills", "/payments", "/corrections", "/statements"]),
    });
    // Whoever only reads reports is not offered what units owe.
    const secretary = person("society", ["finance.report.view"]);
    expect(financeScreens((code) => secretary.permissions.includes(code))[0]?.href).toBe(
      "/expenses",
    );
  });

  it("offers reports to those who answer for something, and never to residents", () => {
    const reads = (permission: string) =>
      labels(person("society", [permission])).includes("Reports");
    expect(reads("finance.report.view")).toBe(true);
    expect(reads("club.booking.checkin")).toBe(true);
    expect(reads("hr.employee.manage")).toBe(true);
    expect(reads("maintenance.ticket.work")).toBe(false);
    const resident = person("society", ["documents.document.view", "club.membership.view"]);
    expect(labels({ ...resident, roles: ["resident"] })).toEqual(
      expect.arrayContaining(["Documents"]),
    );
    expect(labels({ ...resident, roles: ["resident"] })).not.toContain("Reports");
  });

  it("shows the office what became of the messages", () => {
    const allowed = ["communications.message.manage"];
    expect(messageScreens((code) => allowed.includes(code)).map((item) => item.href)).toEqual([
      "/messages",
      "/messages/delivery",
      "/messages/wording",
    ]);
    expect(messageScreens(() => false)).toHaveLength(1);
  });

  it("offers the books of a club without those of the society", () => {
    const books = navigation(person("society", ["club.club.view", "club.accounting.view"])).find(
      (item) => item.label === "Accounts",
    );
    expect(books?.href).toBe("/expenses");
    expect(financeScreens(() => true, true).map((item) => item.label)).not.toContain("Dues");
    expect(labels(person("society", ["club.club.view"]))).toEqual([
      "Home",
      "Messages",
      "Clubs",
      "Calendar",
    ]);
  });

  it("shows vendors and staff their own work, beside whatever else they do", () => {
    const sells = person("society", ["procurement.portal.view", "society.notice.view"]);
    expect(labels({ ...sells, roles: ["vendor"] })).toEqual(["Orders and bills", "Messages"]);
    const works = person("society", ["hr.self.view", "hr.employee.view"]);
    expect(labels({ ...works, roles: ["employee"] })).toEqual(["My work", "Messages"]);

    const guard = {
      ...person("society", ["hr.self.view", "visitor.entry.record"]),
      roles: ["gate_guard", "employee"],
    };
    expect(onlyGuard(guard)).toBe(true);
    expect(labels(guard)).toEqual(["Gate", "My work", "Messages", "Incidents"]);
    expect(onlyGuard({ ...works, roles: ["employee"] })).toBe(false);

    const neighbour = { ...works, roles: ["resident", "employee"] };
    expect(onlyResident(neighbour)).toBe(true);
    expect(labels(neighbour)).toEqual(["Home", "Messages", "My work", "Calendar"]);
  });

  it("offers only what belongs to a place in purchasing and staff", () => {
    const asks = (permission: string) => permission === "requisition.view";
    expect(purchasingScreens(asks).map((item) => item.label)).toEqual(["Requests", "Settings"]);
    // A supervisor has no permission for everyone, but looks after some people.
    expect(staffScreens(() => false, true).map((item) => item.label)).toEqual([
      "People",
      "Roster",
      "Attendance",
      "Leave",
    ]);
    const pays = person("society", ["hr.self.view", "hr.employee.view", "hr.payroll.view"]);
    expect(navigation(pays).find((item) => item.label === "Staff")?.href).toBe("/staff/payroll");
  });

  it("keeps the stock of a club with the club", () => {
    const cook = person("society", ["club.club.view", "maintenance.part.view"]);
    expect(labels({ ...cook, roles: ["club_restaurant"] })).not.toContain("Maintenance");
    expect(labels({ ...cook, roles: ["purchasing_manager"] })).toContain("Maintenance");
  });

  it("shows platform staff only platform screens", () => {
    const me = person("platform", ["platform.tenant.view", "platform.audit.view"]);
    expect(labels(me)).toEqual(["Customer accounts", "Audit trail"]);
  });

  it("does not offer the list of societies inside one society", () => {
    const permissions = ["tenant.society.view", "society.settings.view", "iam.role.view"];
    expect(labels(person("society", permissions))).toEqual([
      "Home",
      "Messages",
      "Calendar",
      "Society details",
      "First steps",
      "Roles",
    ]);
    expect(labels(person("tenant", permissions))).toEqual(["Societies", "Companies", "Roles"]);
  });
});

describe("requiredStep", () => {
  it.each([
    ["nobody signed in", null, "/login"],
    ["a code is due", person("society", [], { enrolled: true }), "/verify"],
    ["no workspace yet", person("none"), "/workspaces"],
    ["complete", person("society", [], { enrolled: true, verified: true }), null],
    ["set-up still to do is shown inside", person("society", [], { needed: true }), null],
  ])("%s", (_, me, step) => {
    expect(requiredStep(me)).toBe(step);
  });
});
