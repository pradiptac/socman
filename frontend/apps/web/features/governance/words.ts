import type { Meeting, Notice, NoticeListItem, Resolution, Term } from "@/lib/api/client";

export const positions: Record<Term["position"], string> = {
  president: "President",
  vice_president: "Vice president",
  secretary: "Secretary",
  joint_secretary: "Joint secretary",
  treasurer: "Treasurer",
  member: "Member",
};

export const meetingKinds: Record<Meeting["kind"], string> = {
  general: "General meeting",
  special_general: "Special general meeting",
  committee: "Committee meeting",
};

export const meetingStatus: Record<Meeting["status"], string> = {
  scheduled: "Planned",
  held: "Held",
  cancelled: "Cancelled",
};

export const resolutionStatus: Record<Resolution["status"], string> = {
  draft: "Draft",
  in_review: "Waiting for approval",
  approved: "Approved, not published",
  published: "Published",
  withdrawn: "Withdrawn",
};

export const categories: Record<Notice["category"], string> = {
  general: "General",
  maintenance: "Maintenance",
  meeting: "Meeting",
  safety: "Safety",
  event: "Event",
};

export const audiences: Record<NoticeListItem["audience"], string> = {
  everyone: "Everyone",
  owners: "Owners only",
  tenants: "Tenants only",
};

/** Whom a notice is for, in the middle of a sentence: "the owners in A-101 and Tower B". */
export function audienceOf(notice: Pick<NoticeListItem, "audience" | "place_names">): string {
  const who = { everyone: "everyone", owners: "the owners", tenants: "the tenants" }[
    notice.audience
  ];
  if (notice.place_names.length === 0) return who;
  const shown = notice.place_names.slice(0, 3);
  if (notice.place_names.length > shown.length) return `${who} in ${shown.join(", ")} and more`;
  const last = shown.pop();
  return `${who} in ${shown.length ? `${shown.join(", ")} and ${last}` : last}`;
}
