import { describe, expect, it } from "vitest";

import { dayCount, daysOff, duration, leavePeriod, mondayOf, plusDays } from "./words";

describe("staff words", () => {
  it("finds the Monday of a week, on Sundays as well", () => {
    expect(mondayOf("2026-12-21")).toBe("2026-12-21");
    expect(mondayOf("2026-12-27")).toBe("2026-12-21");
    expect(mondayOf("2027-01-01")).toBe("2026-12-28");
    expect(plusDays("2026-12-28", 6)).toBe("2027-01-03");
  });

  it("writes times and days the way people say them", () => {
    expect([duration(45), duration(480), duration(455)]).toEqual(["45 min", "8 h", "7 h 35 min"]);
    expect([dayCount(0.5), dayCount(1), dayCount(2.5)]).toEqual([
      "half a day",
      "1 day",
      "2.5 days",
    ]);
    expect(daysOff([0, 6])).toBe("Saturday, Sunday");
    expect(daysOff([])).toBe("None");
  });

  it("names one day once", () => {
    const leave = { first_day: "2026-12-24", last_day: "2026-12-24", half_day: true };
    expect(leavePeriod(leave)).toMatch(/^Half of /);
    expect(leavePeriod({ ...leave, half_day: false })).not.toContain(" to ");
    expect(leavePeriod({ ...leave, half_day: false, last_day: "2026-12-26" })).toContain(" to ");
  });
});
