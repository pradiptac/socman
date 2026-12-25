import type { MoveRequest } from "@/lib/api/client";

type Kind = MoveRequest["kind"];

export const requestKinds: Record<Kind, string> = {
  join: "Someone joins the household",
  leave: "Someone leaves the household",
  move_in: "A household moves in",
  move_out: "The household moves out",
};

/** What the day of a request means. */
export const dayLabels: Record<Kind, string> = {
  join: "Lives here from",
  leave: "Day of departure",
  move_in: "Day of the move",
  move_out: "Day of the move",
};

export const requestStatus: Record<MoveRequest["status"], string> = {
  pending: "Waiting for the office",
  approved: "Approved",
  rejected: "Turned down",
  withdrawn: "Taken back",
};
