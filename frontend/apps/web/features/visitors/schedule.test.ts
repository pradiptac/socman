import { expect, it } from "vitest";

import { toMinutes, whenOf } from "./schedule";

const day = {
  first_day: "2026-03-02",
  last_day: "2026-03-02",
  weekdays: null,
  from_minute: 540,
  until_minute: 1020,
};

it("puts the time of a pass in words", () => {
  expect(whenOf(day)).toBe("Mar 2, 2026, 09:00 to 17:00");
  expect(whenOf({ ...day, from_minute: 0, until_minute: 1440 })).toBe("Mar 2, 2026, all day");
  expect(whenOf({ ...day, from_minute: 1320, until_minute: 360 })).toBe(
    "Mar 2, 2026, 22:00 to 06:00 the next day",
  );
  expect(whenOf({ ...day, last_day: "2026-04-01", weekdays: [1, 7] })).toBe(
    "Mar 2, 2026 to Apr 1, 2026, only Monday, Sunday, 09:00 to 17:00",
  );
});

it("reads a time field", () => {
  expect(toMinutes("09:05")).toBe(545);
  expect(toMinutes("00:00")).toBe(0);
});
