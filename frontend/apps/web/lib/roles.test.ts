import { describe, expect, it } from "vitest";

import { belongsToGate, isRoleOf, teamOf } from "./roles";

const role = (...assignable_scopes: string[]) => ({ assignable_scopes });

describe("where a role counts", () => {
  it("asks for a gate only when the role belongs to one", () => {
    expect(belongsToGate(role("gate"))).toBe(true);
    expect(belongsToGate(role("society", "gate"))).toBe(false);
  });

  it.each([
    [role("society"), "none"],
    [role("society", "department"), "possible"],
    [role("department"), "needed"],
  ])("%#: knows whether a team can or must be chosen", (given, team) => {
    expect(teamOf(given)).toBe(team);
  });

  it("offers roles of gates and teams inside a society only", () => {
    expect(isRoleOf(role("department"), "society")).toBe(true);
    expect(isRoleOf(role("gate"), "society")).toBe(true);
    expect(isRoleOf(role("department"), "tenant")).toBe(false);
    expect(isRoleOf(role("society"), "society")).toBe(true);
  });
});
