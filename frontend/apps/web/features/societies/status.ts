import type { Society } from "@/lib/api/client";
import { t } from "@/lib/language";

export const statusNames: Record<Society["status"], string> = {
  get onboarding() {
    return t("Being set up");
  },
  get active() {
    return t("Active");
  },
  get suspended() {
    return t("Suspended");
  },
  get archived() {
    return t("Archived");
  },
};
