import type {
  DeskVisit,
  GateEvent,
  HelperListItem,
  IncidentListItem,
  NewSocietyVisit,
  Parcel,
  VisitListItem,
  VisitorPass,
} from "@/lib/api/client";
import { dates, joined, t } from "@/lib/language";

/** What someone can say a visitor comes for. */
export const purposes: Record<VisitorPass["purpose"], string> = {
  get guest() {
    return t("Guest");
  },
  get delivery() {
    return t("Delivery");
  },
  get service() {
    return t("Repair or service");
  },
  get other() {
    return t("Something else");
  },
};

/** What somebody comes for who visits nobody's home. */
export const societyPurposes: Record<NewSocietyVisit["purpose"], string> = {
  get water() {
    return t("Water tanker");
  },
  get waste() {
    return t("Waste collection");
  },
  get school_bus() {
    return t("School bus");
  },
  get office() {
    return t("Visits the office");
  },
  get delivery() {
    return t("Delivery");
  },
  get service() {
    return t("Repair or service");
  },
  get other() {
    return t("Something else");
  },
};

export const visitPurposes: Record<DeskVisit["purpose"], string> = joined(
  purposes,
  societyPurposes,
  {
    get helper() {
      return t("Household help");
    },
    get emergency() {
      return t("Emergency");
    },
  },
);

export const visitStatus: Record<VisitListItem["status"], string> = {
  get waiting() {
    return t("Waiting at the gate");
  },
  get approved() {
    return t("May come in");
  },
  get denied() {
    return t("The household said no");
  },
  get turned_away() {
    return t("Did not come in");
  },
  get inside() {
    return t("Inside");
  },
  get left() {
    return t("Has left");
  },
  get lapsed() {
    return t("Nobody answered");
  },
};

export const passStatus: Record<VisitorPass["status"], string> = {
  get active() {
    return t("Valid");
  },
  get used() {
    return t("Used");
  },
  get cancelled() {
    return t("Cancelled");
  },
  get over() {
    return t("Over");
  },
};

export const eventKinds: Record<GateEvent["kind"], string> = {
  get asked() {
    return t("Asked the household");
  },
  get approved() {
    return t("Household said yes");
  },
  get denied() {
    return t("Household said no");
  },
  get entered() {
    return t("Came in");
  },
  get left() {
    return t("Left");
  },
  get turned_away() {
    return t("Did not come in");
  },
  get refused() {
    return t("Code refused");
  },
  get checked() {
    return t("Came by the desk of a building");
  },
};

export const flags: Record<NonNullable<GateEvent["flag"]>, string> = {
  get emergency() {
    return t("Let in without a pass");
  },
  get no_answer() {
    return t("Let in although nobody answered");
  },
  get offline_used() {
    return t("Code was already used");
  },
  get offline_revoked() {
    return t("Pass had been cancelled");
  },
  get offline_closed() {
    return t("Outside the time of the pass");
  },
  get offline_blocked() {
    return t("Person or vehicle is not to be let in");
  },
  get offline_expired() {
    return t("Recorded outside the time for which the device was prepared");
  },
  get offline_clock() {
    return t("Clock of the device was wrong");
  },
  get offline_unknown() {
    return t("Does not match any visitor");
  },
  get offline_other() {
    return t("Sent by someone else than the guard on shift");
  },
};

export const refusals: Record<string, string> = {
  get unknown() {
    return t("The code is not known");
  },
  get used() {
    return t("The pass had been used");
  },
  get old() {
    return t("The code was for another day");
  },
  get cancelled() {
    return t("The pass was cancelled");
  },
  get closed() {
    return t("Outside the time of the pass");
  },
  get inside() {
    return t("Someone was inside with this code");
  },
  get blocked() {
    return t("Person or vehicle is not to be let in");
  },
  get no_work() {
    return t("Works for nobody here now");
  },
};

/** The reason of an event. Those of refusals are codes, and everything else is what someone typed. */
export const reasonOf = (event: Pick<GateEvent, "kind" | "reason">) =>
  event.kind === "refused" && event.reason
    ? (refusals[event.reason] ?? event.reason)
    : event.reason;

export const helperKinds: Record<HelperListItem["kind"], string> = {
  get cleaner() {
    return t("Cleaning");
  },
  get cook() {
    return t("Cooking");
  },
  get driver() {
    return t("Driving");
  },
  get childcare() {
    return t("Childcare");
  },
  get nurse() {
    return t("Nursing");
  },
  get gardener() {
    return t("Gardening");
  },
  get other() {
    return t("Something else");
  },
};

export const parcelStatus: Record<Parcel["status"], string> = {
  get at_gate() {
    return t("At the gate");
  },
  get handed_over() {
    return t("Handed over");
  },
  get returned() {
    return t("Went back");
  },
};

export const incidentKinds: Record<IncidentListItem["category"], string> = {
  get intrusion() {
    return t("Someone got in");
  },
  get theft() {
    return t("Theft");
  },
  get damage() {
    return t("Damage");
  },
  get safety() {
    return t("Danger to people");
  },
  get dispute() {
    return t("Dispute");
  },
  get other() {
    return t("Something else");
  },
};

export const people = (count: number) =>
  count === 1 ? t("1 person") : t("{count} people", { count });

const clock = dates({ hour: "2-digit", minute: "2-digit" });
const shortDay = dates({ day: "numeric", month: "short" });

/** A time of today, or the day and the time. */
export function atTime(iso: string, now = new Date()): string {
  const at = new Date(iso);
  const time = clock.format(at);
  return at.toDateString() === now.toDateString() ? time : `${shortDay.format(at)}, ${time}`;
}
