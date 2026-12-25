import { describe, expect, it } from "vitest";

import { billState, bookingPrice, cancelRules, openingTimes, readHours, standing } from "./words";

describe("opening hours", () => {
  it("reads what people type", () => {
    expect(readHours("6-10, 16 – 20:30")).toEqual([
      { opens: 360, closes: 600 },
      { opens: 960, closes: 1230 },
    ]);
    expect(readHours("18.30-24:00")).toEqual([{ opens: 1110, closes: 1440 }]);
    expect(readHours(" ")).toEqual([]);
  });
  it.each(["10-6", "6", "6-25", "6:70-8", "6-10, 9-12", "6-8-10", "early-late"])(
    "refuses %s",
    (typed) => expect(readHours(typed)).toBeUndefined(),
  );
  it("puts equal days together", () => {
    const daily = Array.from({ length: 7 }, (_, weekday) => ({ weekday, opens: 360, closes: 600 }));
    expect(openingTimes(daily)).toEqual([["Every day", "6:00 AM to 10:00 AM"]]);
    expect(openingTimes(daily.filter((h) => h.weekday > 0))).toEqual([
      ["Monday to Saturday", "6:00 AM to 10:00 AM"],
      ["Sunday", "Closed"],
    ]);
  });
});

it("charges for the court once, and for the pool by person", () => {
  const rules = { price_minor: 200, guest_fee_minor: 50 };
  expect(bookingPrice({ ...rules, whole: true }, 3, 1)).toBe(250);
  expect(bookingPrice({ ...rules, whole: false }, 3, 1)).toBe(650);
});

it("explains what a cancellation costs", () => {
  const rules = { full_refund_hours: 24, part_refund_hours: 4, part_refund_percent: 50 };
  expect(cancelRules(rules)).toBe(
    "You can cancel for free until 24 hours before. Until 4 hours before, 50% is taken off the bill, and after that nothing.",
  );
  expect(cancelRules({ ...rules, full_refund_hours: 0 })).toContain("until it starts");
  expect(cancelRules({ ...rules, part_refund_percent: 0 })).toContain("the full price stays");
  expect(cancelRules({ ...rules, part_refund_hours: 0 })).toMatch(/After that 50% is taken/);
});

it("says what needs attention", () => {
  expect(standing({ state: "current", blocked: false })).toEqual(["Active", false]);
  expect(standing({ state: "current", blocked: true })[1]).toBe(true);
  const bill = { open_minor: 100, owed_back_minor: 0, total_minor: 200, due_on: "2026-05-01" };
  expect(billState(bill, "2026-05-01")).toEqual(["Partly paid", false]);
  expect(billState(bill, "2026-05-02")).toEqual(["Late", true]);
  expect(billState({ ...bill, open_minor: 0 }, "2026-05-02")).toEqual(["Settled", false]);
  expect(billState({ ...bill, owed_back_minor: 5 }, "2026-05-02")[0]).toBe("To pay back");
});
