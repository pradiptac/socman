import type { Advert, AdvertListItem, AdvertReport } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { t } from "@/lib/language";

export type Kind = AdvertListItem["kind"];

export const advertKinds: Record<Kind, string> = {
  get sell() {
    return t("For sale");
  },
  get give() {
    return t("To give away");
  },
  get wanted() {
    return t("Wanted");
  },
  get service() {
    return t("Service");
  },
  get rent_out() {
    return t("Home to rent");
  },
  get sell_home() {
    return t("Home for sale");
  },
};

/** The kinds on each of the screens. */
export const lists = {
  things: ["sell", "give", "wanted"],
  services: ["service"],
  homes: ["rent_out", "sell_home"],
} satisfies Record<string, Kind[]>;

export const advertStates: Record<AdvertListItem["status"], string> = {
  get open() {
    return t("Can be seen");
  },
  get unseen() {
    return t("Nobody sees it now");
  },
  get over() {
    return t("Its time is over");
  },
  get hidden() {
    return t("Hidden until the office has decided");
  },
  get removed() {
    return t("Removed by the office");
  },
  get ended() {
    return t("Ended");
  },
};

export const per: Record<Advert["price_per"], string> = {
  get once() {
    return t("in total");
  },
  get hour() {
    return t("for an hour");
  },
  get visit() {
    return t("for a visit");
  },
  get day() {
    return t("for a day");
  },
  get month() {
    return t("for a month");
  },
};

export const reportReasons: Record<AdvertReport["reason"], string> = {
  get forbidden() {
    return t("It is not allowed here");
  },
  get cheating() {
    return t("Someone may be cheating");
  },
  get rude() {
    return t("It is rude or hurts someone");
  },
  get wrong() {
    return t("What it says is wrong");
  },
  get other() {
    return t("Something else");
  },
};

export function price(
  advert: Pick<Advert, "kind" | "price_minor" | "price_per" | "currency">,
): string {
  if (advert.kind === "give" || advert.price_minor === 0) return t("Free");
  if (advert.price_minor === null) return t("Price to be agreed");
  const amount = formatMoney(advert.price_minor, advert.currency);
  return advert.price_per === "once" ? amount : `${amount} ${per[advert.price_per]}`;
}
