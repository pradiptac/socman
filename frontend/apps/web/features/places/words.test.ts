import { describe, expect, it } from "vitest";

import type { PlaceSlot } from "@/lib/api/client";

import { cancelRules, inARow, length, priceWords } from "./words";

const slot = (hour: number, state: PlaceSlot["state"] = "free", price_minor = 100): PlaceSlot => ({
  day: "2027-01-05",
  starts_at: `2027-01-05T${String(hour).padStart(2, "0")}:00:00Z`,
  ends_at: `2027-01-05T${String(hour + 1).padStart(2, "0")}:00:00Z`,
  state,
  free: 1,
  price_minor,
  yours: false,
  note: null,
});

describe("inARow", () => {
  it("stops at what is taken, at a break and at the most", () => {
    const slots = [slot(9), slot(10, "free", 200), slot(11), slot(12, "taken"), slot(13), slot(15)];
    expect(inARow(slots, slots[0]!, 5)).toEqual([100, 300, 400]);
    expect(inARow(slots, slots[0]!, 2)).toEqual([100, 300]);
    expect(inARow(slots, slots[4]!, 5)).toEqual([100]);
  });
});

describe("words about a place", () => {
  it("names the length of one time", () => {
    expect([length(1440), length(120), length(60), length(90)]).toEqual([
      "1 day",
      "2 hours",
      "1 hour",
      "90 minutes",
    ]);
  });
  it("names the lowest price", () => {
    const place = { price_minor: 50000, prices: [], slot_minutes: 60 };
    expect(priceWords(place, "INR")).toBe("₹500.00 for 1 hour");
    const evening = {
      name: "Evening",
      weekdays: [1],
      from_minute: 0,
      until_minute: 60,
      price_minor: 80000,
    };
    expect(priceWords({ ...place, prices: [evening] }, "INR")).toBe("From ₹500.00 for 1 hour");
    expect(priceWords({ ...place, price_minor: 0 }, "INR")).toBe("Free");
  });
  it("says what a late cancellation costs", () => {
    expect(cancelRules({ free_cancel_hours: 24, keep_percent: 50 }, 100)).toBe(
      "You can cancel for free until 1 day before. After that you pay 50% of the price.",
    );
    expect(cancelRules({ free_cancel_hours: 24, keep_percent: 50 }, 0)).toBe(
      "You can cancel for free until it starts.",
    );
  });
});
