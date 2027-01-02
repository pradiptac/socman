import type { Letter, LetterTemplate } from "@/lib/api/client";
import { t } from "@/lib/language";

export const letterKinds: Record<LetterTemplate["kind"], string> = {
  get no_dues() {
    return t("No dues");
  },
  get residence() {
    return t("Proof of residence");
  },
  get permission() {
    return t("Permission, for example to renovate");
  },
  get other() {
    return t("Something else");
  },
};

/** What became of a letter, and whether somebody has to do something. */
export const letterStatus: Record<Letter["status"], [words: string, waits: boolean]> = {
  get asked(): [string, boolean] {
    return [t("Waits for the office"), true];
  },
  get issued(): [string, boolean] {
    return [t("Issued"), false];
  },
  get declined(): [string, boolean] {
    return [t("Declined"), false];
  },
  get withdrawn(): [string, boolean] {
    return [t("Taken back"), false];
  },
  get cancelled(): [string, boolean] {
    return [t("No longer valid"), false];
  },
};
