import { expect, test } from "vitest";

import { price } from "./words";

const advert = { kind: "sell", price_minor: 250000, price_per: "once", currency: "INR" } as const;

test("a price says for what it is", () => {
  expect(price(advert)).toBe("₹2,500.00");
  expect(price({ ...advert, kind: "service", price_per: "visit" })).toBe("₹2,500.00 for a visit");
  expect(price({ ...advert, price_minor: null })).toBe("Price to be agreed");
  expect(price({ ...advert, price_minor: 0 })).toBe("Free");
  expect(price({ ...advert, kind: "give", price_minor: null })).toBe("Free");
});
