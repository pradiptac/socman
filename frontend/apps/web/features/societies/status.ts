import type { Society } from "@/lib/api/client";

export const statusNames: Record<Society["status"], string> = {
  onboarding: "Being set up",
  active: "Active",
  suspended: "Suspended",
  archived: "Archived",
};
