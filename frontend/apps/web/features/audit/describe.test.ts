import { expect, it } from "vitest";

import { actor, describe, facts } from "./describe";

it("puts known actions in words and shows the code of unknown ones", () => {
  expect(describe({ action: "iam.role.assign", outcome: "success" })).toBe("Gave a role");
  expect(describe({ action: "club.court.book", outcome: "success" })).toBe("club.court.book");
});

it("never presents a refused action as done", () => {
  expect(describe({ action: "iam.role.assign", outcome: "denied" })).toBe(
    "Was refused: Give and remove roles",
  );
});

it("leaves out ids and empty values", () => {
  expect(facts({ user_id: "x", id: "y", role: "resident", valid_until: null, paid: 0 })).toEqual([
    ["Role", "Resident"],
    ["Paid", "0"],
  ]);
});

it("shows amounts with their currency", () => {
  expect(facts({ amount_minor: 125050, currency: "INR" })).toEqual([["Amount", "₹1,250.50"]]);
});

it("shows what a field was and became", () => {
  expect(facts({ name: { from: "", to: "Lakeview" } })).toEqual([
    ["Name", "empty became Lakeview"],
  ]);
});

it("does not pass platform staff off as the system", () => {
  expect(actor({ actor_id: "a", actor_name: null })).toBe("CommunityOS staff");
  expect(actor({ actor_id: null, actor_name: null })).toBe("System");
});

it("puts what belongs together into words", () => {
  expect(facts({ days: [{ day: "2028-12-25", name: "Christmas", note: null }] })).toEqual([
    ["Days", "Day: 2028-12-25, Name: Christmas"],
  ]);
  expect(facts({ changes: [{ month: "2026-04-01", amount_minor: 10000 }] })[0]?.[1]).toContain(
    "₹100.00",
  );
});
