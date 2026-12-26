import { expect, it } from "vitest";

import { example } from "./words";

it("shows how a message will read", () => {
  expect(example("Pay for {unit}: {title}, {due_date}", "bill_overdue")).toBe(
    "Pay for A-101: Maintenance for May, 10 May 2026",
  );
  expect(example("News: {title} {else}", "notice")).toBe("News: Water off on Tuesday {else}");
});
