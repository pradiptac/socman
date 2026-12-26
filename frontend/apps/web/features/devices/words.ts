import { refusals } from "@/features/gate/words";
import type { AccessCard, BarrierOpening, ConnectedDevice, DeviceEvent } from "@/lib/api/client";

export const deviceKinds: Record<ConnectedDevice["kind"], string> = {
  code_reader: "QR code reader",
  card_reader: "Card reader",
  barrier: "Barrier",
  attendance: "Attendance machine",
  plate_camera: "Number plate camera",
  camera: "Camera",
  sensor: "Sensor",
};

export const directions: Record<NonNullable<ConnectedDevice["direction"]>, string> = {
  in: "Coming in",
  out: "Going out",
  both: "Both ways",
};

const faults: Record<NonNullable<ConnectedDevice["fault"]>, string> = {
  jammed: "Jammed",
  power: "No mains power",
  opened: "Opened by somebody",
  other: "Has a fault",
};

/** What a device is doing, and whether somebody has to look after it. */
export function stateOf({ status, fault }: Pick<ConnectedDevice, "status" | "fault">): {
  words: string;
  attention: boolean;
} {
  if (status === "waiting") return { words: "Not connected yet", attention: false };
  if (status === "silent") return { words: "Does not answer", attention: true };
  if (status === "faulty") return { words: faults[fault ?? "other"], attention: true };
  return { words: "Working", attention: false };
}

export const sendsPeople = (kind: ConnectedDevice["kind"]) =>
  kind === "code_reader" || kind === "card_reader";
export const isReader = (kind: ConnectedDevice["kind"]) =>
  sendsPeople(kind) || kind === "plate_camera";

type Noticed = Pick<DeviceEvent, "kind" | "outcome" | "reason"> & { note?: string | null };

/** What came of something that a device noticed. */
export function outcomeOf({ kind, outcome, reason, note }: Noticed): string {
  if (kind === "unreadable") return "Sent something that nobody understands";
  switch (outcome) {
    case "let_in":
      return "Let in";
    case "let_out":
      return "Let out";
    case "let_through":
      return "Let through";
    case "ask_guard":
      return `Sent to the guard. ${doubt(kind, reason)}.`;
    case "ignored":
      return reason === "twice" ? "Shown twice" : "Unknown vehicle";
    case "refused":
      if (reason === "unknown") return `Nobody has the staff number ${note}`;
      return reason === "too_old" ? "Too long ago to count" : "Did not work here on that day";
    case "recorded":
      if (kind === "plate") return "Recognised";
      if (kind === "sensor") return reason === "alarm" ? "Alarm" : "Reported";
      return "Recorded";
  }
}

function doubt(kind: Noticed["kind"], reason: string | null): string {
  if (reason === "gate_closed") return "The gate is closed";
  if (reason === "too_late") return "It was shown while there was no connection";
  if (reason === "not_inside") return "Nobody is inside with this code";
  if (kind !== "card") return refusals[reason ?? ""] ?? "Somebody has to check";
  if (reason === "blocked") return "The card is blocked";
  return reason === "left"
    ? "Its holder does not live here any more"
    : "The card belongs to nobody here";
}

const failures: Record<string, string> = {
  jammed: "It is jammed.",
  power: "It has no power.",
  blocked: "Something is in the way.",
  too_late: "It heard of it too late.",
};

/** What became of an opening. */
export function openingOf({ status, reason }: Pick<BarrierOpening, "status" | "reason">): string {
  if (status === "waiting") return "Opening…";
  if (status === "done") return "Opened";
  if (status === "no_answer") return "The barrier did not answer.";
  return `It did not open. ${failures[reason ?? ""] ?? ""}`.trim();
}

export const cardStatus: Record<AccessCard["status"], string> = {
  valid: "Valid",
  blocked: "Blocked",
  left: "Holder has left",
};

export const blockReasons: Record<NonNullable<AccessCard["blocked_reason"]>, string> = {
  lost: "It is lost",
  stolen: "It was stolen",
  returned: "It was given back",
  other: "Another reason",
};
