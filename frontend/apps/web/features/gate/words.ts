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

/** What someone can say a visitor comes for. */
export const purposes: Record<VisitorPass["purpose"], string> = {
  guest: "Guest",
  delivery: "Delivery",
  service: "Repair or service",
  other: "Something else",
};

/** What somebody comes for who visits nobody's home. */
export const societyPurposes: Record<NewSocietyVisit["purpose"], string> = {
  water: "Water tanker",
  waste: "Waste collection",
  school_bus: "School bus",
  office: "Visits the office",
  delivery: "Delivery",
  service: "Repair or service",
  other: "Something else",
};

export const visitPurposes: Record<DeskVisit["purpose"], string> = {
  ...purposes,
  ...societyPurposes,
  helper: "Household help",
  emergency: "Emergency",
};

export const visitStatus: Record<VisitListItem["status"], string> = {
  waiting: "Waiting at the gate",
  approved: "May come in",
  denied: "The household said no",
  turned_away: "Did not come in",
  inside: "Inside",
  left: "Has left",
  lapsed: "Nobody answered",
};

export const passStatus: Record<VisitorPass["status"], string> = {
  active: "Valid",
  used: "Used",
  cancelled: "Cancelled",
  over: "Over",
};

export const eventKinds: Record<GateEvent["kind"], string> = {
  asked: "Asked the household",
  approved: "Household said yes",
  denied: "Household said no",
  entered: "Came in",
  left: "Left",
  turned_away: "Did not come in",
  refused: "Code refused",
  checked: "Came by the desk of a building",
};

export const flags: Record<NonNullable<GateEvent["flag"]>, string> = {
  emergency: "Let in without a pass",
  no_answer: "Let in although nobody answered",
  offline_used: "Code was already used",
  offline_revoked: "Pass had been cancelled",
  offline_closed: "Outside the time of the pass",
  offline_blocked: "Person or vehicle is not to be let in",
  offline_expired: "Recorded outside the time for which the device was prepared",
  offline_clock: "Clock of the device was wrong",
  offline_unknown: "Does not match any visitor",
  offline_other: "Sent by someone else than the guard on shift",
};

export const refusals: Record<string, string> = {
  unknown: "The code is not known",
  used: "The pass had been used",
  cancelled: "The pass was cancelled",
  closed: "Outside the time of the pass",
  inside: "Someone was inside with this code",
  blocked: "Person or vehicle is not to be let in",
  no_work: "Works for nobody here now",
};

/** The reason of an event. Those of refusals are codes, and everything else is what someone typed. */
export const reasonOf = (event: Pick<GateEvent, "kind" | "reason">) =>
  event.kind === "refused" && event.reason
    ? (refusals[event.reason] ?? event.reason)
    : event.reason;

export const helperKinds: Record<HelperListItem["kind"], string> = {
  cleaner: "Cleaning",
  cook: "Cooking",
  driver: "Driving",
  childcare: "Childcare",
  nurse: "Nursing",
  gardener: "Gardening",
  other: "Something else",
};

export const parcelStatus: Record<Parcel["status"], string> = {
  at_gate: "At the gate",
  handed_over: "Handed over",
  returned: "Went back",
};

export const incidentKinds: Record<IncidentListItem["category"], string> = {
  intrusion: "Someone got in",
  theft: "Theft",
  damage: "Damage",
  safety: "Danger to people",
  dispute: "Dispute",
  other: "Something else",
};

export const people = (count: number) => (count === 1 ? "1 person" : `${count} people`);

const clock = new Intl.DateTimeFormat(undefined, { hour: "2-digit", minute: "2-digit" });
const shortDay = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short" });

/** A time of today, or the day and the time. */
export function atTime(iso: string, now = new Date()): string {
  const at = new Date(iso);
  const time = clock.format(at);
  return at.toDateString() === now.toDateString() ? time : `${shortDay.format(at)}, ${time}`;
}
