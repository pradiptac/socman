import { describe, expect, it } from "vitest";

import type { ContextKind, Me } from "@/lib/api/client";

import { financeScreens, navigation, requiredStep } from "./navigation";

function person(kind: ContextKind, permissions: string[] = [], mfa: Partial<Me["mfa"]> = {}): Me {
  return {
    user: { id: "u", display_name: "Person", email: "person@example.com" },
    context: {
      kind,
      tenant_id: "t",
      tenant_name: "T",
      society_id: "s",
      society_name: "S",
      read_only: false,
    },
    roles: [],
    permissions,
    mfa: { enrolled: false, verified: false, needed: false, ...mfa },
  };
}

describe("navigation", () => {
  const labels = (me: Me) => navigation(me).map((item) => item.label);

  it("shows only the home screen without permissions", () => {
    expect(labels(person("society"))).toEqual(["Home", "Messages"]);
    expect(labels(person("tenant"))).toEqual([]);
  });

  it("calls a resident's own units theirs", () => {
    const me = person("society", ["property.unit.view", "society.notice.view"]);
    expect(labels({ ...me, roles: ["resident"] })).toEqual([
      "Home",
      "Messages",
      "Notices",
      "Your units",
    ]);
    expect(labels({ ...me, roles: ["resident", "treasurer"] })).toContain("Units");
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
    ]);
  });

  it("puts the screens of maintenance behind one entry", () => {
    const resident = person("society", ["maintenance.ticket.view", "maintenance.ticket.create"]);
    expect(navigation({ ...resident, roles: ["resident"] })).toContainEqual({
      href: "/maintenance",
      label: "Maintenance",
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
      also: ["/maintenance", "/equipment", "/parts"],
    });
  });

  it("shows owners their bills, and the office the accounts", () => {
    const owner = person("society", ["finance.invoice.view"]);
    expect(labels({ ...owner, roles: ["resident"] })).toEqual(["Home", "Messages", "Your bills"]);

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
      also: expect.arrayContaining(["/bills", "/payments", "/corrections", "/reports"]),
    });
    // Whoever only reads reports is not offered what units owe.
    const secretary = person("society", ["finance.report.view"]);
    expect(financeScreens((code) => secretary.permissions.includes(code))[0]?.href).toBe(
      "/expenses",
    );
  });

  it("offers the books of a club without those of the society", () => {
    const books = navigation(person("society", ["club.club.view", "club.accounting.view"])).find(
      (item) => item.label === "Accounts",
    );
    expect(books?.href).toBe("/expenses");
    expect(financeScreens(() => true, true).map((item) => item.label)).not.toContain("Dues");
    expect(labels(person("society", ["club.club.view"]))).toEqual(["Home", "Messages", "Clubs"]);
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
      "Society details",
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
