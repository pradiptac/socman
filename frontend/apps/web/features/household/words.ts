import type { MoveRequest } from "@/lib/api/client";
import { t } from "@/lib/language";

type Kind = MoveRequest["kind"];

export const requestKinds: Record<Kind, string> = {
  get join() {
    return t("Someone joins the household");
  },
  get leave() {
    return t("Someone leaves the household");
  },
  get move_in() {
    return t("A household moves in");
  },
  get move_out() {
    return t("The household moves out");
  },
};

/** What the day of a request means. */
export const dayLabels: Record<Kind, string> = {
  get join() {
    return t("Lives here from");
  },
  get leave() {
    return t("Day of departure");
  },
  get move_in() {
    return t("Day of the move");
  },
  get move_out() {
    return t("Day of the move");
  },
};

export const requestStatus: Record<MoveRequest["status"], string> = {
  get pending() {
    return t("Waiting for the office");
  },
  get approved() {
    return t("Approved");
  },
  get rejected() {
    return t("Turned down");
  },
  get withdrawn() {
    return t("Taken back");
  },
};
