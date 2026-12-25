import type { Meeting, Notice, Resolution, Term } from "@/lib/api/client";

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
