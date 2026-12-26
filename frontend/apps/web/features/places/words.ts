import type { Place, PlaceBookingItem, PlaceSlot } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { count, t } from "@/lib/language";

export const bookingStates: Record<PlaceBookingItem["status"], string> = {
  get requested() {
    return t("Waits for the office");
  },
  get booked() {
    return t("Booked");
  },
  get declined() {
    return t("Not accepted");
  },
  get cancelled() {
    return t("Cancelled");
  },
};

/** How long one time of a place is: "2 hours", "1 day". */
export function length(minutes: number): string {
  if (minutes % 1440 === 0) return count(minutes / 1440, "day", "days");
  if (minutes % 60 === 0) return count(minutes / 60, "hour", "hours");
  return count(minutes, "minute", "minutes");
}

/** What a place costs, from its lowest price on. */
export function priceWords(
  place: Pick<Place, "price_minor" | "prices" | "slot_minutes">,
  currency: string,
): string {
  const all = [place.price_minor, ...place.prices.map((price) => price.price_minor)];
  const lowest = Math.min(...all);
  if (Math.max(...all) === 0) return t("Free");
  const values = { price: formatMoney(lowest, currency), length: length(place.slot_minutes) };
  return lowest === Math.max(...all)
    ? t("{price} for {length}", values)
    : t("From {price} for {length}", values);
}

/** What happens when a home cancels, before it books. */
export function cancelRules(
  rules: Pick<Place, "free_cancel_hours" | "keep_percent">,
  price: number,
): string {
  if (price === 0 || rules.keep_percent === 0) return t("You can cancel for free until it starts.");
  const first =
    rules.free_cancel_hours === 0
      ? ""
      : t("You can cancel for free until {value} before.", {
          value: length(rules.free_cancel_hours * 60),
        });
  if (rules.free_cancel_hours === 0) return t("You can cancel for free until it starts.");
  return `${first} ${
    rules.keep_percent === 100
      ? t("After that you pay the full price.")
      : t("After that you pay {percent}% of the price.", { percent: rules.keep_percent })
  }`;
}

/** How many times in a row can be booked from a slot on, and what they cost together. */
export function inARow(slots: PlaceSlot[], start: PlaceSlot, most: number): number[] {
  const totals: number[] = [];
  let next = start.starts_at;
  let total = 0;
  for (const slot of slots) {
    if (Date.parse(slot.starts_at) < Date.parse(start.starts_at)) continue;
    if (
      totals.length === most ||
      slot.state !== "free" ||
      Date.parse(slot.starts_at) !== Date.parse(next)
    )
      break;
    total += slot.price_minor;
    totals.push(total);
    next = slot.ends_at;
  }
  return totals;
}
