import { describe, expect, it } from "vitest";

import { duration, invoiceStatus, listed, standing } from "./words";

const base = {
  status: "active" as const,
  trial_ends_on: "2026-03-31",
  plan_name: "Standard",
  period_ends_on: "2026-06-30",
  next_plan_name: null,
  next_term: null,
  grace_ends_on: null,
  suspended_on: null,
  open_minor: 0,
};

describe("standing", () => {
  it("says what comes after the trial", () => {
    const trial = { ...base, status: "trial" as const, plan_name: null };
    expect(standing(trial)).toContain("Choose a plan");
    expect(standing({ ...trial, next_plan_name: "Basic", next_term: "yearly" })).toContain(
      "Then Basic, paid yearly, starts",
    );
  });

  it("always says that the gate keeps working", () => {
    const late = { ...base, grace_ends_on: "2026-07-15", suspended_on: "2026-07-16" };
    expect(standing({ ...late, status: "grace" })).toMatch(/invoice is late.*gate keeps working/);
    expect(standing({ ...late, status: "suspended" })).toMatch(/gate keeps working.*is paid/);
    expect(standing({ ...late, status: "suspended", plan_name: null })).toContain("is chosen");
  });

  it("goes on by itself", () => {
    expect(standing(base)).toContain("goes on by itself");
  });
});

describe("invoiceStatus", () => {
  const invoice = { cancelled: false, open_minor: 100, paid_minor: 0, due_on: "2026-06-10" };
  it("is late only after the day", () => {
    expect(invoiceStatus(invoice, "2026-06-10")).toEqual(["To pay", false]);
    expect(invoiceStatus(invoice, "2026-06-11")).toEqual(["Late", true]);
    expect(invoiceStatus({ ...invoice, paid_minor: 5 }, "2026-06-01")[0]).toBe("Partly paid");
    expect(invoiceStatus({ ...invoice, open_minor: 0 }, "2026-06-11")[0]).toBe("Paid");
    expect(invoiceStatus({ ...invoice, cancelled: true }, "2026-06-11")[0]).toBe("Cancelled");
  });
});

describe("words for lines and lists", () => {
  it("puts months and days together", () => {
    expect(duration({ months: 1, days: 0, of_days: 1 })).toBe("1 month");
    expect(duration({ months: 11, days: 5, of_days: 30 })).toBe("11 months and 5 of 30 days");
    expect(duration({ months: 0, days: 5, of_days: 31 })).toBe("5 of 31 days");
  });
  it("joins names", () => {
    expect(listed([])).toBe("");
    expect(listed(["Gate"])).toBe("Gate");
    expect(listed(["Gate", "Clubs", "Staff"])).toBe("Gate, Clubs and Staff");
  });
});
