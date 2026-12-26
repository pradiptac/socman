import { refusals } from "@/features/gate/words";
import type { AccessCard, BarrierOpening, ConnectedDevice, DeviceEvent } from "@/lib/api/client";
import { t } from "@/lib/language";

export const deviceKinds: Record<ConnectedDevice["kind"], string> = {
  get code_reader() {
    return t("QR code reader");
  },
  get card_reader() {
    return t("Card reader");
  },
  get barrier() {
    return t("Barrier");
  },
  get attendance() {
    return t("Attendance machine");
  },
  get plate_camera() {
    return t("Number plate camera");
  },
  get camera() {
    return t("Camera");
  },
  get sensor() {
    return t("Sensor");
  },
};

export const directions: Record<NonNullable<ConnectedDevice["direction"]>, string> = {
  get in() {
    return t("Coming in");
  },
  get out() {
    return t("Going out");
  },
  get both() {
    return t("Both ways");
  },
};

const faults: Record<NonNullable<ConnectedDevice["fault"]>, string> = {
  get jammed() {
    return t("Jammed");
  },
  get power() {
    return t("No mains power");
  },
  get opened() {
    return t("Opened by somebody");
  },
  get other() {
    return t("Has a fault");
  },
};

/** What a device is doing, and whether somebody has to look after it. */
export function stateOf({ status, fault }: Pick<ConnectedDevice, "status" | "fault">): {
  words: string;
  attention: boolean;
} {
  if (status === "waiting") return { words: t("Not connected yet"), attention: false };
  if (status === "silent") return { words: t("Does not answer"), attention: true };
  if (status === "faulty") return { words: faults[fault ?? "other"], attention: true };
  return { words: t("Working"), attention: false };
}

export const sendsPeople = (kind: ConnectedDevice["kind"]) =>
  kind === "code_reader" || kind === "card_reader";
export const isReader = (kind: ConnectedDevice["kind"]) =>
  sendsPeople(kind) || kind === "plate_camera";

type Noticed = Pick<DeviceEvent, "kind" | "outcome" | "reason"> & { note?: string | null };

/** What came of something that a device noticed. */
export function outcomeOf({ kind, outcome, reason, note }: Noticed): string {
  if (kind === "unreadable") return t("Sent something that nobody understands");
  switch (outcome) {
    case "let_in":
      return t("Let in");
    case "let_out":
      return t("Let out");
    case "let_through":
      return t("Let through");
    case "ask_guard":
      return t("Sent to the guard. {value}.", { value: doubt(kind, reason) });
    case "ignored":
      return reason === "twice" ? t("Shown twice") : t("Unknown vehicle");
    case "refused":
      if (reason === "unknown") return t("Nobody has the staff number {note}", { note });
      return reason === "too_old" ? t("Too long ago to count") : t("Did not work here on that day");
    case "recorded":
      if (kind === "plate") return t("Recognised");
      if (kind === "sensor") return reason === "alarm" ? t("Alarm") : t("Reported");
      return t("Recorded");
  }
}

function doubt(kind: Noticed["kind"], reason: string | null): string {
  if (reason === "gate_closed") return t("The gate is closed");
  if (reason === "too_late") return t("It was shown while there was no connection");
  if (reason === "not_inside") return t("Nobody is inside with this code");
  if (kind !== "card") return refusals[reason ?? ""] ?? t("Somebody has to check");
  if (reason === "blocked") return t("The card is blocked");
  return reason === "left"
    ? t("Its holder does not live here any more")
    : t("The card belongs to nobody here");
}

const failures: Record<string, string> = {
  get jammed() {
    return t("It is jammed.");
  },
  get power() {
    return t("It has no power.");
  },
  get blocked() {
    return t("Something is in the way.");
  },
  get too_late() {
    return t("It heard of it too late.");
  },
};

/** What became of an opening. */
export function openingOf({ status, reason }: Pick<BarrierOpening, "status" | "reason">): string {
  if (status === "waiting") return t("Opening…");
  if (status === "done") return t("Opened");
  if (status === "no_answer") return t("The barrier did not answer.");
  return `${t("It did not open.")} ${failures[reason ?? ""] ?? ""}`.trim();
}

export const cardStatus: Record<AccessCard["status"], string> = {
  get valid() {
    return t("Valid");
  },
  get blocked() {
    return t("Blocked");
  },
  get left() {
    return t("Holder has left");
  },
};

export const blockReasons: Record<NonNullable<AccessCard["blocked_reason"]>, string> = {
  get lost() {
    return t("It is lost");
  },
  get stolen() {
    return t("It was stolen");
  },
  get returned() {
    return t("It was given back");
  },
  get other() {
    return t("Another reason");
  },
};
