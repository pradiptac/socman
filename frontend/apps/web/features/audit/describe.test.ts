import { expect, it } from "vitest";

import { actor, describe, facts } from "./describe";

it("puts known actions in words and shows the code of unknown ones", () => {
  expect(describe({ action: "iam.role.assign", outcome: "success" })).toBe("Gave a role");
  expect(describe({ action: "finance.journal.post", outcome: "success" })).toBe(
    "finance.journal.post",
  );
});

it("never presents a refused action as done", () => {
  expect(describe({ action: "iam.role.assign", outcome: "denied" })).toBe(
    "Was refused: iam.role.assign",
  );
});

it("leaves out ids and empty values", () => {
  expect(facts({ user_id: "x", id: "y", role: "resident", valid_until: null, paid: 0 })).toEqual([
    ["Role", "Resident"],
    ["Paid", "0"],
  ]);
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
